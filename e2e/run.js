"use strict";

const fs = require("node:fs");
const net = require("node:net");
const os = require("node:os");
const path = require("node:path");
const { spawn, spawnSync } = require("node:child_process");

const DEFAULT_PORT = 14783;
const HEALTH_TIMEOUT_MS = 10_000;
const SERVER_SHUTDOWN_TIMEOUT_MS = 5_000;
const SERVER_FORCE_SHUTDOWN_WAIT_MS = 1_000;

function delay(milliseconds) {
  return new Promise((resolve) => setTimeout(resolve, milliseconds));
}

function parsePort(value) {
  const rawValue = value === undefined ? String(DEFAULT_PORT) : value.trim();
  if (!/^\d+$/.test(rawValue)) {
    throw new Error(`BACKLOG_E2E_PORT must be a positive port number: ${JSON.stringify(value)}`);
  }
  const port = Number(rawValue);
  if (!Number.isInteger(port) || port < 1 || port > 65_535) {
    throw new Error(`BACKLOG_E2E_PORT must be between 1 and 65535: ${JSON.stringify(value)}`);
  }
  return port;
}

function assertPortAvailable(port) {
  return new Promise((resolve, reject) => {
    const listener = net.createServer();
    let settled = false;
    listener.once("error", (error) => {
      if (settled) {
        return;
      }
      settled = true;
      reject(new Error(`BACKLOG_E2E_PORT ${port} is unavailable: ${error.message}`));
    });
    listener.listen({ host: "127.0.0.1", port, exclusive: true }, () => {
      listener.close((error) => {
        if (settled) {
          return;
        }
        settled = true;
        if (error) {
          reject(new Error(`could not release BACKLOG_E2E_PORT ${port}: ${error.message}`));
          return;
        }
        resolve();
      });
    });
  });
}

function formatCapturedOutput(value) {
  const output = value.trim();
  return output === "" ? "(none)" : output;
}

function runFixtureScript(root, temporaryRoot, binary, fixturePath) {
  const scriptPath = path.join(root, "e2e", "fixture.js");
  const fixtureEnvironment = { ...process.env };
  delete fixtureEnvironment.BACKLOG_DB;
  delete fixtureEnvironment.BACKLOG_ACTOR;
  const result = spawnSync(process.execPath, [scriptPath, temporaryRoot, binary, fixturePath], {
    cwd: temporaryRoot,
    env: fixtureEnvironment,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
  if (result.error) {
    throw new Error(`E2E fixture failed to start: ${result.error.message}`);
  }
  if (result.status !== 0) {
    throw new Error(
      `E2E fixture exited with ${result.status ?? "a signal"}: ${formatCapturedOutput(result.stderr)}`,
    );
  }
  if (!fs.statSync(fixturePath).isFile()) {
    throw new Error(`E2E fixture did not create ${fixturePath}`);
  }
}

function startServer(binary, temporaryRoot, databasePath, port) {
  const child = spawn(binary, ["serve", "--addr", `127.0.0.1:${port}`], {
    cwd: temporaryRoot,
    env: { ...process.env, BACKLOG_DB: databasePath },
    stdio: ["ignore", "pipe", "pipe"],
  });
  const server = {
    child,
    stdout: "",
    stderr: "",
    spawnError: null,
    exit: null,
    stopping: false,
    exitPromise: null,
  };
  server.exitPromise = new Promise((resolve) => {
    child.stdout.on("data", (chunk) => {
      server.stdout += chunk.toString();
    });
    child.stderr.on("data", (chunk) => {
      server.stderr += chunk.toString();
    });
    child.once("error", (error) => {
      server.spawnError = error;
    });
    child.once("close", (code, signal) => {
      server.exit = { code, signal };
      resolve(server.exit);
    });
  });
  return server;
}

function serverFailure(server, prefix) {
  const exit = server.exit;
  const state = exit ? `exit=${exit.code ?? "null"}, signal=${exit.signal ?? "none"}` : "running";
  const spawnError = server.spawnError ? ` spawn_error=${server.spawnError.message}` : "";
  return new Error(
    `${prefix} (${state}). stdout: ${formatCapturedOutput(server.stdout)}; stderr: ${formatCapturedOutput(server.stderr)}${spawnError}`,
  );
}

async function waitForHealth(server, baseURL) {
  const deadline = Date.now() + HEALTH_TIMEOUT_MS;
  let lastError = new Error("no health response");
  while (Date.now() < deadline) {
    if (server.spawnError || server.exit) {
      throw serverFailure(server, "backlog serve terminated before /healthz became ready");
    }
    try {
      const response = await fetch(`${baseURL}/healthz`, { signal: AbortSignal.timeout(500) });
      const body = await response.text();
      let payload;
      try {
        payload = JSON.parse(body);
      } catch (error) {
        throw new Error(`health response was not JSON: ${error.message}`);
      }
      if (response.status === 200 && payload.status === "ok") {
        return;
      }
      lastError = new Error(`health status ${response.status}`);
    } catch (error) {
      lastError = error;
    }
    await delay(100);
  }
  throw serverFailure(server, `backlog serve /healthz did not succeed within ${HEALTH_TIMEOUT_MS}ms: ${lastError.message}`);
}

function runPlaywright(playwrightPath, root, fixturePath, port) {
  return new Promise((resolve, reject) => {
    const child = spawn(playwrightPath, ["test"], {
      cwd: root,
      env: {
        ...process.env,
        BACKLOG_E2E_FIXTURE: fixturePath,
        BACKLOG_E2E_PORT: String(port),
      },
      stdio: "inherit",
    });
    child.once("error", (error) => {
      reject(new Error(`Playwright failed to start: ${error.message}`));
    });
    child.once("close", (code, signal) => {
      resolve({ code, signal });
    });
  });
}

async function stopServer(server) {
  if (!server || server.exit || server.child.exitCode !== null) {
    return null;
  }
  server.stopping = true;
  if (!server.child.kill("SIGINT")) {
    if (server.child.exitCode === null) {
      return serverFailure(server, "could not interrupt backlog serve");
    }
    return null;
  }
  const exit = await Promise.race([
    server.exitPromise,
    delay(SERVER_SHUTDOWN_TIMEOUT_MS).then(() => null),
  ]);
  if (exit !== null) {
    return null;
  }

  server.child.kill("SIGKILL");
  const forcedExit = await Promise.race([
    server.exitPromise,
    delay(SERVER_FORCE_SHUTDOWN_WAIT_MS).then(() => null),
  ]);
  if (forcedExit === null) {
    return serverFailure(server, `backlog serve did not terminate within ${SERVER_SHUTDOWN_TIMEOUT_MS}ms after SIGINT or ${SERVER_FORCE_SHUTDOWN_WAIT_MS}ms after SIGKILL`);
  }
  return new Error(`backlog serve required SIGKILL after exceeding the ${SERVER_SHUTDOWN_TIMEOUT_MS}ms termination limit`);
}

function removeDirectory(directoryPath) {
  fs.rmSync(directoryPath, { force: true, maxRetries: 2, recursive: true, retryDelay: 50 });
  if (fs.existsSync(directoryPath)) {
    throw new Error(`cleanup did not remove ${directoryPath}`);
  }
}

function cleanupArtifacts(root) {
  removeDirectory(path.join(root, "test-results"));
  removeDirectory(path.join(root, "playwright-report"));
}

function addFailure(current, additional) {
  if (!current) {
    return additional;
  }
  return new Error(`${current.message}; ${additional.message}`, { cause: current });
}

async function main() {
  const root = path.resolve(__dirname, "..");
  const binary = path.join(root, "bin", "backlog");
  const playwrightName = process.platform === "win32" ? "playwright.cmd" : "playwright";
  const playwrightPath = path.join(root, "node_modules", ".bin", playwrightName);
  const port = parsePort(process.env.BACKLOG_E2E_PORT);
  if (!fs.existsSync(binary)) {
    throw new Error(`built backlog binary is missing at ${binary}; run make build first`);
  }
  if (!fs.existsSync(playwrightPath)) {
    throw new Error(`local Playwright executable is missing at ${playwrightPath}; run npm ci first`);
  }

  await assertPortAvailable(port);
  cleanupArtifacts(root);

  const temporaryRoot = fs.mkdtempSync(path.join(os.tmpdir(), "agent-harness-backlog-e2e-"));
  const fixturePath = path.join(temporaryRoot, "fixture.json");
  const databasePath = path.join(temporaryRoot, ".backlog", "backlog.db");
  const baseURL = `http://127.0.0.1:${port}`;
  let server;
  let failure = null;
  try {
    runFixtureScript(root, temporaryRoot, binary, fixturePath);
    server = startServer(binary, temporaryRoot, databasePath, port);
    await waitForHealth(server, baseURL);

    const result = await runPlaywright(playwrightPath, root, fixturePath, port);
    if (result.code !== 0) {
      failure = new Error(`Playwright exited with ${result.code ?? "a signal"}${result.signal ? ` (${result.signal})` : ""}`);
    }
    await delay(0);
    if (server.exit && !server.stopping) {
      failure = addFailure(failure, serverFailure(server, "backlog serve terminated during the browser run"));
    }
  } catch (error) {
    failure = addFailure(failure, error);
  } finally {
    try {
      const stopError = await stopServer(server);
      if (stopError) {
        failure = addFailure(failure, stopError);
      }
    } catch (error) {
      failure = addFailure(failure, error);
    }
    try {
      removeDirectory(temporaryRoot);
    } catch (error) {
      failure = addFailure(failure, error);
    }
  }

  if (failure) {
    console.error(`E2E failed: ${failure.message}`);
    if (fs.existsSync(path.join(root, "test-results")) || fs.existsSync(path.join(root, "playwright-report"))) {
      console.error("Failure artifacts: test-results/ and playwright-report/");
    }
    process.exitCode = 1;
    return;
  }

  cleanupArtifacts(root);
  console.log(`E2E passed on http://127.0.0.1:${port}; temporary fixture cleaned up`);
}

main().catch((error) => {
  console.error(`E2E failed: ${error.message}`);
  process.exitCode = 1;
});

module.exports = { parsePort };
