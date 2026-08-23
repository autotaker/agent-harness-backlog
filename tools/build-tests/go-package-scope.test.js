"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawnSync } = require("node:child_process");
const { test } = require("node:test");

const packageScope = require("../go-package-scope/run.js");

const REPOSITORY_ROOT = path.resolve(__dirname, "../..");
const MAKEFILE_PATH = path.join(REPOSITORY_ROOT, "Makefile");
const RUNNER_PATH = path.join(REPOSITORY_ROOT, "tools/go-package-scope/run.js");

function makeTemporaryDirectory(testContext) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "agent-harness-go-scope-"));
  testContext.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  return directory;
}

function writeFile(root, relativePath, content) {
  const filePath = path.join(root, relativePath);
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  fs.writeFileSync(filePath, content);
}

function relativePaths(root, paths) {
  const canonicalRoot = fs.realpathSync(root);
  return paths.map((target) => path.relative(canonicalRoot, target).split(path.sep).join("/"));
}

function targetRecipe(makefile, target) {
  const lines = makefile.split("\n");
  const start = lines.findIndex((line) => line.startsWith(`${target}:`));
  assert.notEqual(start, -1, `missing Makefile target ${target}`);
  const recipe = [];
  for (let index = start + 1; index < lines.length && lines[index].startsWith("\t"); index += 1) {
    recipe.push(lines[index]);
  }
  return recipe.join("\n");
}

function shellQuote(value) {
  return `'${value.replaceAll("'", `'\\''`)}'`;
}

function runMakeTarget(root, target) {
  const goFileScope = [process.execPath, RUNNER_PATH, "--root", root, "--files"]
    .map(shellQuote)
    .join(" ");
  return spawnSync("make", [
    "-f",
    MAKEFILE_PATH,
    `GO_FILE_SCOPE=${goFileScope}`,
    "GOFMT=gofmt",
    target
  ], {
    cwd: root,
    encoding: "utf8"
  });
}

test("discovers future repository packages without entering node_modules", (testContext) => {
  const root = makeTemporaryDirectory(testContext);
  writeFile(root, "go.mod", "module example.com/scope\n\ngo 1.24\n");
  writeFile(root, "owned/owned.go", "package owned\n");
  writeFile(root, "future/nested/new.go", "package nested\n");
  writeFile(root, "node_modules/dependency/broken.go", "this is intentionally not valid Go\n");
  writeFile(root, "owned/node_modules/nested/broken.go", "this is also not valid Go\n");
  writeFile(root, "vendor/dependency/broken.go", "this is intentionally not valid Go\n");
  writeFile(root, "testdata/fixture/broken.go", "this is intentionally not valid Go\n");
  writeFile(root, ".hidden/dependency/broken.go", "this is intentionally not valid Go\n");
  writeFile(root, "_generated/dependency/broken.go", "this is intentionally not valid Go\n");

  const sourceFiles = packageScope.discoverGoSourceFiles(root);
  assert.deepEqual(relativePaths(root, sourceFiles), ["future/nested/new.go", "owned/owned.go"]);
  const directories = packageScope.discoverGoPackageDirectories(root);
  assert.deepEqual(relativePaths(root, directories), ["future/nested", "owned"]);

  const packages = packageScope.listRepositoryPackages({ rootDirectory: root });
  assert.deepEqual(packages.map((packageRecord) => packageRecord.importPath), [
    "example.com/scope/future/nested",
    "example.com/scope/owned"
  ]);
});

test("fmt targets inspect and modify only repository-owned Go source files", (testContext) => {
  const root = makeTemporaryDirectory(testContext);
  const ownedSource = "package owned\n\nfunc Value( ) int {return 1}\n";
  const excludedSources = new Map([
    ["node_modules/dependency/unformatted.go", "package dependency\nfunc Value( )int{return 2}\n"],
    ["vendor/dependency/unformatted.go", "package dependency\nfunc Value( )int{return 3}\n"],
    ["testdata/fixture/unformatted.go", "package fixture\nfunc Value( )int{return 4}\n"],
    [".hidden/dependency/unformatted.go", "package dependency\nfunc Value( )int{return 5}\n"],
    ["_generated/dependency/unformatted.go", "package dependency\nfunc Value( )int{return 6}\n"]
  ]);
  writeFile(root, "owned/owned.go", ownedSource);
  for (const [relativePath, content] of excludedSources) {
    writeFile(root, relativePath, content);
  }

  const initialCheck = runMakeTarget(root, "fmt-check");
  const initialOutput = `${initialCheck.stdout}\n${initialCheck.stderr}`;
  assert.notEqual(initialCheck.status, 0, "fmt-check must reject the owned unformatted file");
  assert.match(initialOutput, /owned\/owned\.go/u);
  for (const relativePath of excludedSources.keys()) {
    assert.equal(initialOutput.includes(relativePath), false, `${relativePath} must not be inspected`);
  }

  const format = runMakeTarget(root, "fmt");
  assert.equal(format.status, 0, `${format.stdout}\n${format.stderr}`);
  assert.notEqual(fs.readFileSync(path.join(root, "owned/owned.go"), "utf8"), ownedSource);
  for (const [relativePath, content] of excludedSources) {
    assert.equal(fs.readFileSync(path.join(root, relativePath), "utf8"), content);
  }

  const finalCheck = runMakeTarget(root, "fmt-check");
  assert.equal(finalCheck.status, 0, `${finalCheck.stdout}\n${finalCheck.stderr}`);
});

test("covers every current repository-owned Go file and package while excluding node_modules", () => {
  const sourceFiles = packageScope.discoverGoSourceFiles(REPOSITORY_ROOT);
  const directories = packageScope.discoverGoPackageDirectories(REPOSITORY_ROOT);
  const packages = packageScope.listRepositoryPackages({ rootDirectory: REPOSITORY_ROOT });
  assert.equal(
    sourceFiles.some((sourceFile) => sourceFile.split(path.sep).includes("node_modules")),
    false
  );
  assert.deepEqual(
    packages.map((packageRecord) => packageRecord.directory).sort(),
    directories.slice().sort()
  );
  assert.equal(
    packages.some((packageRecord) => packageRecord.directory.split(path.sep).includes("node_modules")),
    false
  );
});

test("routes every recursive Go check through the package scope", () => {
  const makefile = fs.readFileSync(MAKEFILE_PATH, "utf8");
  for (const target of ["fmt", "fmt-check"]) {
    const recipe = targetRecipe(makefile, target);
    assert.match(recipe, /\$\(GO_FILE_SCOPE\)/u, `${target} must use GO_FILE_SCOPE`);
    assert.doesNotMatch(recipe, /\bfind\b/u, `${target} must not discover files independently`);
    assert.doesNotMatch(recipe, /\$\(GOFMT\) -l \./u, `${target} must not inspect the repository directly`);
  }
  for (const target of ["lint", "vet", "test", "test-race"]) {
    const recipe = targetRecipe(makefile, target);
    assert.match(recipe, /\$\(GO_PACKAGE_SCOPE\)/u, `${target} must use GO_PACKAGE_SCOPE`);
    assert.doesNotMatch(recipe, /\.\/\.\.\./u, `${target} must not use ./... directly`);
  }
  assert.match(targetRecipe(makefile, "go-files"), /\$\(GO_FILE_SCOPE\) --list/u);
  assert.match(makefile, /^check:.*\btest-build\b/mu);
});
