"use strict";

const { spawnSync } = require("node:child_process");
const path = require("node:path");
const { TextDecoder } = require("node:util");

const REPOSITORY_ROOT = path.resolve(__dirname, "../..");
const TEXTLINT_BINARY = path.join(
  REPOSITORY_ROOT,
  "node_modules",
  ".bin",
  process.platform === "win32" ? "textlint.cmd" : "textlint"
);

function parseNulSeparatedPaths(output) {
  if (!Buffer.isBuffer(output)) {
    throw new TypeError("git output must be a Buffer");
  }
  const paths = [];
  let start = 0;
  for (let index = 0; index < output.length; index += 1) {
    if (output[index] !== 0) {
      continue;
    }
    if (index > start) {
      paths.push(output.subarray(start, index));
    }
    start = index + 1;
  }
  if (start !== output.length) {
    throw new Error("git file list was not NUL terminated");
  }
  return paths.sort(Buffer.compare).map((filePath) => {
    try {
      return new TextDecoder("utf-8", { fatal: true }).decode(filePath);
    } catch (error) {
      throw new Error("git file list contains a path that is not valid UTF-8");
    }
  });
}

function collectMarkdownFiles(repositoryRoot = REPOSITORY_ROOT) {
  const result = spawnSync("git", ["ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "*.md"], {
    cwd: repositoryRoot,
    encoding: null
  });
  if (result.error) {
    throw result.error;
  }
  if (result.status !== 0) {
    const stderr = result.stderr === null ? "" : result.stderr.toString("utf8");
    throw new Error(`git ls-files failed with status ${result.status}: ${stderr.trim()}`);
  }
  return parseNulSeparatedPaths(result.stdout);
}

function runTextlint(repositoryRoot = REPOSITORY_ROOT) {
  const markdownFiles = collectMarkdownFiles(repositoryRoot);
  if (markdownFiles.length === 0) {
    return 0;
  }
  const result = spawnSync(TEXTLINT_BINARY, ["--rulesdir", "tools/textlint-rules", ...markdownFiles], {
    cwd: repositoryRoot,
    stdio: "inherit"
  });
  if (result.error) {
    process.stderr.write(`textlint could not be started: ${result.error.message}\n`);
    return 1;
  }
  return result.status === null ? 1 : result.status;
}

if (require.main === module) {
  process.exitCode = runTextlint();
}

module.exports = {
  REPOSITORY_ROOT,
  collectMarkdownFiles,
  parseNulSeparatedPaths,
  runTextlint
};
