"use strict";

const fs = require("node:fs");
const path = require("node:path");
const { execFileSync, spawnSync } = require("node:child_process");

const FIXTURE_ACTOR = "e2e-fixture";
const WORKER_ACTOR = "e2e-worker";

function commandOutput(command, args, cwd) {
  const result = spawnSync(command, args, {
    cwd,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
  if (result.error) {
    throw new Error(`${command} ${args.join(" ")} failed to start: ${result.error.message}`);
  }
  if (result.status !== 0) {
    const diagnostics = result.stderr.trim();
    throw new Error(
      `${command} ${args.join(" ")} exited with ${result.status ?? "a signal"}${diagnostics ? `: ${diagnostics}` : ""}`,
    );
  }
  return result.stdout;
}

function runBacklog(binary, args, cwd) {
  const output = commandOutput(binary, args, cwd).trim();
  if (output === "") {
    throw new Error(`backlog ${args.join(" ")} returned empty output`);
  }
  try {
    return JSON.parse(output);
  } catch (error) {
    throw new Error(`backlog ${args.join(" ")} returned invalid JSON: ${error.message}`);
  }
}

function runGit(args, cwd) {
  return execFileSync("git", args, {
    cwd,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  }).trim();
}

function positiveID(value, description) {
  if (!Number.isInteger(value) || value < 1) {
    throw new Error(`${description} did not return a positive identifier`);
  }
  return value;
}

function createEpic(binary, cwd, title, shortDescription) {
  const args = ["--json", "--quiet", "epic", "create", "--title", title];
  if (shortDescription !== undefined) {
    args.push("--short-description", shortDescription);
  }
  const result = runBacklog(binary, args, cwd);
  return {
    id: positiveID(result.id, "epic"),
    title,
  };
}

function createBacklog(binary, cwd, epicID, title, options = {}) {
  const args = [
    "--json",
    "--quiet",
    "--actor",
    FIXTURE_ACTOR,
    "create",
    "--epic",
    `EP-${epicID}`,
    "--title",
    title,
  ];
  if (options.description !== undefined) {
    args.push("--description", options.description);
  }
  if (options.assignee !== undefined) {
    args.push("--assignee", options.assignee);
  }
  const result = runBacklog(binary, args, cwd);
  if (!result.backlog || typeof result.backlog !== "object") {
    throw new Error(`backlog create for ${title} returned no backlog`);
  }
  return {
    id: positiveID(result.backlog.id, "backlog"),
    title,
  };
}

function runMutation(binary, cwd, args, actor = WORKER_ACTOR) {
  return runBacklog(binary, ["--json", "--quiet", "--actor", actor, ...args], cwd);
}

function initializeRepository(root, binary) {
  runGit(["init", "--quiet"], root);
  runGit(["config", "user.name", "Agent Backlog E2E"], root);
  runGit(["config", "user.email", "agent-backlog-e2e@example.invalid"], root);
  fs.writeFileSync(path.join(root, ".gitignore"), ".backlog/\n");
  fs.writeFileSync(path.join(root, "fixture-base.txt"), "base fixture\n");
  runGit(["add", ".gitignore", "fixture-base.txt"], root);
  runGit(["commit", "--quiet", "-m", "fixture base"], root);

  commandOutput(binary, ["--quiet", "init"], root);
  const databasePath = path.join(root, ".backlog", "backlog.db");
  if (!fs.statSync(databasePath).isFile()) {
    throw new Error(`backlog init did not create ${databasePath}`);
  }
  return runGit(["rev-parse", "HEAD"], root);
}

function seedFixture(root, binary, metadataPath) {
  const startHead = initializeRepository(root, binary);
  const mainEpic = createEpic(binary, root, "Browser E2E fixture", "An epic with linked browser tasks.");
  const emptyEpic = createEpic(binary, root, "Empty browser E2E fixture");
  for (let index = 1; index <= 11; index += 1) {
    createEpic(binary, root, `Pagination fixture epic ${index}`, `Pagination page ${index}.`);
  }

  const actionable = createBacklog(binary, root, mainEpic.id, "Actionable review task");
  const prerequisite = createBacklog(binary, root, mainEpic.id, "Open prerequisite task");
  const blocked = createBacklog(binary, root, mainEpic.id, "Blocked dependency task");
  runMutation(binary, root, ["dependency", "add", `BL-${blocked.id}`, "--on", `BL-${prerequisite.id}`], FIXTURE_ACTOR);

  const progress = createBacklog(binary, root, mainEpic.id, "In progress review task", { assignee: WORKER_ACTOR });
  runMutation(binary, root, ["start", `BL-${progress.id}`]);

  const completed = createBacklog(binary, root, mainEpic.id, "Completed browser task", { assignee: WORKER_ACTOR });
  runMutation(binary, root, ["start", `BL-${completed.id}`]);
  fs.writeFileSync(path.join(root, "completion-evidence.txt"), "completion fixture\n");
  runGit(["add", "completion-evidence.txt"], root);
  runGit(["commit", "--quiet", "-m", "completion evidence"], root);
  const completionCommit = runGit(["rev-parse", "HEAD"], root);
  runMutation(binary, root, ["evidence", "add", `BL-${completed.id}`, "--commit", completionCommit]);
  runMutation(binary, root, ["complete", `BL-${completed.id}`]);

  const cancelled = createBacklog(binary, root, mainEpic.id, "Cancelled browser task");
  runMutation(binary, root, ["cancel", `BL-${cancelled.id}`, "--reason", "Fixture cancellation"], FIXTURE_ACTOR);

  const htmlTitle = '<script>alert("title")</script>';
  const htmlComment = '<script>alert("comment")</script>\nplain text';
  const escaped = createBacklog(binary, root, mainEpic.id, htmlTitle, {
    description: "Description with <strong>markup</strong>.",
  });
  runMutation(binary, root, ["comment", `BL-${escaped.id}`, htmlComment, "--kind", "progress"]);

  for (let index = 1; index <= 6; index += 1) {
    createBacklog(binary, root, mainEpic.id, `Additional browser task ${index}`);
  }

  const fixture = {
    mainEpicId: mainEpic.id,
    mainEpicTitle: mainEpic.title,
    emptyEpicId: emptyEpic.id,
    emptyEpicTitle: emptyEpic.title,
    actionableBacklogId: actionable.id,
    blockedBacklogId: blocked.id,
    progressBacklogId: progress.id,
    completedBacklogId: completed.id,
    cancelledBacklogId: cancelled.id,
    escapedBacklogId: escaped.id,
    htmlTitle,
    htmlComment,
    startHead,
    completionCommit,
  };
  fs.writeFileSync(metadataPath, `${JSON.stringify(fixture, null, 2)}\n`);
  return fixture;
}

function main() {
  const [root, binary, metadataPath] = process.argv.slice(2);
  if (!root || !binary || !metadataPath) {
    throw new Error("usage: node e2e/fixture.js <temporary-root> <binary> <metadata-path>");
  }
  seedFixture(root, binary, metadataPath);
}

if (require.main === module) {
  try {
    main();
  } catch (error) {
    console.error(`E2E fixture failed: ${error.message}`);
    process.exitCode = 1;
  }
}

module.exports = { seedFixture };
