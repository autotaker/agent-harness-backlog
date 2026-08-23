"use strict";

const fs = require("node:fs");
const path = require("node:path");
const { spawnSync } = require("node:child_process");

const REPOSITORY_ROOT = path.resolve(__dirname, "../..");
const GO_LIST_TEMPLATE = "{{.Dir}}\t{{.ImportPath}}";
const MAX_OUTPUT_BYTES = 16 * 1024 * 1024;

function compareBytes(left, right) {
  return Buffer.from(left).compare(Buffer.from(right));
}

function excludesDirectory(name) {
  return name === "node_modules"
    || name === "vendor"
    || name === "testdata"
    || name.startsWith(".")
    || name.startsWith("_");
}

function isGoSourceFile(name) {
  return name.endsWith(".go") && !name.startsWith(".") && !name.startsWith("_");
}

function discoverGoSourceFiles(rootDirectory) {
  const root = fs.realpathSync(rootDirectory);
  const sourceFiles = [];

  function visit(directory) {
    const entries = fs.readdirSync(directory, { withFileTypes: true })
      .sort((left, right) => compareBytes(left.name, right.name));
    for (const entry of entries) {
      if (entry.isFile() && isGoSourceFile(entry.name)) {
        sourceFiles.push(path.join(directory, entry.name));
      }
    }
    for (const entry of entries) {
      if (!entry.isDirectory() || excludesDirectory(entry.name)) {
        continue;
      }
      visit(path.join(directory, entry.name));
    }
  }

  visit(root);
  return sourceFiles.sort(compareBytes);
}

function discoverGoPackageDirectories(rootDirectory) {
  const packageDirectories = new Set(
    discoverGoSourceFiles(rootDirectory).map((sourceFile) => path.dirname(sourceFile))
  );
  return [...packageDirectories].sort(compareBytes);
}

function repositoryArgument(root, target) {
  const relative = path.relative(root, target);
  return relative === "" ? "." : `./${relative.split(path.sep).join("/")}`;
}

function parseGoListOutput(output) {
  return output.split(/\r?\n/u).filter((line) => line !== "").map((line) => {
    const separator = line.indexOf("\t");
    if (separator < 1 || separator === line.length - 1) {
      throw new Error(`unexpected go list output: ${line}`);
    }
    return {
      directory: fs.realpathSync(line.slice(0, separator)),
      importPath: line.slice(separator + 1)
    };
  });
}

function listRepositoryPackages({
  rootDirectory = REPOSITORY_ROOT,
  goCommand = "go",
  environment = process.env,
  onDiagnostic = () => {}
} = {}) {
  const root = fs.realpathSync(rootDirectory);
  const expectedDirectories = discoverGoPackageDirectories(root);
  if (expectedDirectories.length === 0) {
    throw new Error(`no repository-owned Go package directories found under ${root}`);
  }

  const result = spawnSync(goCommand, [
    "list",
    "-f",
    GO_LIST_TEMPLATE,
    ...expectedDirectories.map((directory) => repositoryArgument(root, directory))
  ], {
    cwd: root,
    env: environment,
    encoding: "utf8",
    maxBuffer: MAX_OUTPUT_BYTES
  });
  if (result.error) {
    throw result.error;
  }
  if (result.stderr !== "") {
    onDiagnostic(result.stderr);
  }
  if (result.status !== 0) {
    throw new Error(`go list failed with exit ${result.status}: ${result.stderr.trim()}`);
  }

  const packages = parseGoListOutput(result.stdout);
  const expected = new Set(expectedDirectories);
  const actual = new Set();
  for (const packageRecord of packages) {
    const relative = path.relative(root, packageRecord.directory);
    const pathSegments = relative.split(path.sep);
    if (relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative)) {
      throw new Error(`go list returned a package outside the repository: ${packageRecord.directory}`);
    }
    if (pathSegments.includes("node_modules")) {
      throw new Error(`go list returned a package from node_modules: ${packageRecord.importPath}`);
    }
    if (actual.has(packageRecord.directory)) {
      throw new Error(`go list returned a duplicate package directory: ${packageRecord.directory}`);
    }
    actual.add(packageRecord.directory);
  }

  const missing = [...expected].filter((directory) => !actual.has(directory));
  const unexpected = [...actual].filter((directory) => !expected.has(directory));
  if (missing.length > 0 || unexpected.length > 0) {
    throw new Error(`Go package scope mismatch; missing=${missing.join(",")} unexpected=${unexpected.join(",")}`);
  }

  return packages.sort((left, right) => compareBytes(left.importPath, right.importPath));
}

function parseArguments(argumentsList) {
  let rootDirectory = REPOSITORY_ROOT;
  let goCommand = "go";
  let scope = "packages";
  let listOnly = false;
  let command = null;

  for (let index = 0; index < argumentsList.length; index += 1) {
    const argument = argumentsList[index];
    if (argument === "--") {
      command = argumentsList.slice(index + 1);
      break;
    }
    if (argument === "--list") {
      listOnly = true;
      continue;
    }
    if (argument === "--files") {
      scope = "files";
      continue;
    }
    if (argument === "--go" || argument === "--root") {
      const value = argumentsList[index + 1];
      if (!value) {
        throw new Error(`${argument} requires a value`);
      }
      if (argument === "--go") {
        goCommand = value;
      } else {
        rootDirectory = value;
      }
      index += 1;
      continue;
    }
    throw new Error(`unknown argument: ${argument}`);
  }

  if (listOnly && command !== null) {
    throw new Error("--list cannot be combined with a command");
  }
  if (!listOnly && (!command || command.length === 0)) {
    throw new Error("provide --list or a command after --");
  }
  return { rootDirectory, goCommand, scope, listOnly, command };
}

function main() {
  try {
    const options = parseArguments(process.argv.slice(2));
    const root = fs.realpathSync(options.rootDirectory);
    let displayTargets;
    let commandTargets;
    if (options.scope === "files") {
      const sourceFiles = discoverGoSourceFiles(root);
      if (sourceFiles.length === 0) {
        throw new Error(`no repository-owned Go source files found under ${root}`);
      }
      displayTargets = sourceFiles.map((sourceFile) => repositoryArgument(root, sourceFile));
      commandTargets = displayTargets;
    } else {
      const packages = listRepositoryPackages({
        rootDirectory: root,
        goCommand: options.goCommand,
        onDiagnostic: (diagnostic) => process.stderr.write(diagnostic)
      });
      displayTargets = packages.map((packageRecord) => packageRecord.importPath);
      commandTargets = packages.map((packageRecord) => repositoryArgument(root, packageRecord.directory));
    }
    if (options.listOnly) {
      process.stdout.write(`${displayTargets.join("\n")}\n`);
      return;
    }

    const [command, ...commandArguments] = options.command;
    const result = spawnSync(command, [
      ...commandArguments,
      ...commandTargets
    ], {
      cwd: root,
      env: process.env,
      stdio: "inherit"
    });
    if (result.error) {
      throw result.error;
    }
    process.exitCode = result.status === null ? 1 : result.status;
  } catch (error) {
    process.stderr.write(`go-package-scope: ${error.message}\n`);
    process.exitCode = 1;
  }
}

if (require.main === module) {
  main();
}

module.exports = {
  discoverGoPackageDirectories,
  discoverGoSourceFiles,
  listRepositoryPackages,
  parseArguments
};
