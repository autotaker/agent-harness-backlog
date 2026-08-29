"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawnSync } = require("node:child_process");
const { test } = require("node:test");

const REPOSITORY_ROOT = path.resolve(__dirname, "../..");
const GORELEASER_PATH = path.join(REPOSITORY_ROOT, ".goreleaser.yaml");
const WORKFLOW_PATH = path.join(REPOSITORY_ROOT, ".github/workflows/release.yml");
const NOTICES_PATH = path.join(REPOSITORY_ROOT, "THIRD_PARTY_NOTICES");

const TARGETS = [
  { goos: "darwin", goarch: "arm64" },
  { goos: "darwin", goarch: "amd64" },
  { goos: "linux", goarch: "amd64" },
  { goos: "linux", goarch: "arm64" },
  { goos: "windows", goarch: "amd64" }
];

const EXPECTED_MODULES = [
  "github.com/dustin/go-humanize",
  "github.com/google/uuid",
  "github.com/mattn/go-isatty",
  "github.com/ncruces/go-strftime",
  "github.com/remyoudompheng/bigfft",
  "golang.org/x/exp",
  "golang.org/x/sys",
  "modernc.org/libc",
  "modernc.org/mathutil",
  "modernc.org/memory",
  "modernc.org/sqlite"
];

const LICENSE_ARTIFACTS = new Map([
  ["github.com/dustin/go-humanize", ["LICENSE"]],
  ["github.com/google/uuid", ["LICENSE"]],
  ["github.com/mattn/go-isatty", ["LICENSE"]],
  ["github.com/ncruces/go-strftime", ["LICENSE"]],
  ["github.com/remyoudompheng/bigfft", ["LICENSE"]],
  ["golang.org/x/exp", ["LICENSE"]],
  ["golang.org/x/sys", ["LICENSE"]],
  ["modernc.org/libc", ["LICENSE", "LICENSE-GO", "COPYRIGHT-MUSL"]],
  ["modernc.org/mathutil", ["LICENSE"]],
  ["modernc.org/memory", ["LICENSE", "LICENSE-GO", "LICENSE-MMAP-GO"]],
  ["modernc.org/sqlite", ["LICENSE", "SQLITE-LICENSE"]]
]);

const NOTICE_ARTIFACTS = [
  {
    artifact: "LICENSE",
    heading: "## github.com/dustin/go-humanize v1.0.1 — MIT",
    module: "github.com/dustin/go-humanize"
  },
  {
    artifact: "LICENSE",
    heading: "## github.com/google/uuid v1.6.0 — BSD-3-Clause",
    module: "github.com/google/uuid"
  },
  {
    artifact: "LICENSE",
    heading: "## github.com/mattn/go-isatty v0.0.20 — MIT (Expat)",
    module: "github.com/mattn/go-isatty"
  },
  {
    artifact: "LICENSE",
    heading: "## github.com/ncruces/go-strftime v0.1.9 — MIT",
    module: "github.com/ncruces/go-strftime"
  },
  {
    artifact: "LICENSE",
    heading:
      "## github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec — BSD-3-Clause",
    module: "github.com/remyoudompheng/bigfft"
  },
  {
    artifact: "LICENSE",
    heading:
      "## golang.org/x/exp v0.0.0-20250620022241-b7579e27df2b — BSD-3-Clause",
    module: "golang.org/x/exp"
  },
  {
    artifact: "LICENSE",
    heading: "## golang.org/x/sys v0.34.0 — BSD-3-Clause",
    module: "golang.org/x/sys"
  },
  {
    artifact: "LICENSE",
    heading: "### modernc.org/libc/LICENSE",
    module: "modernc.org/libc"
  },
  {
    artifact: "LICENSE-GO",
    heading: "### modernc.org/libc/LICENSE-GO",
    module: "modernc.org/libc"
  },
  {
    artifact: "COPYRIGHT-MUSL",
    heading: "## modernc.org/libc/COPYRIGHT-MUSL",
    module: "modernc.org/libc"
  },
  {
    artifact: "LICENSE",
    heading: "## modernc.org/mathutil v1.7.1 — BSD-3-Clause",
    module: "modernc.org/mathutil"
  },
  {
    artifact: "LICENSE",
    heading: "### modernc.org/memory/LICENSE",
    module: "modernc.org/memory"
  },
  {
    artifact: "LICENSE-GO",
    heading: "### modernc.org/memory/LICENSE-GO",
    module: "modernc.org/memory"
  },
  {
    artifact: "LICENSE-MMAP-GO",
    heading: "### modernc.org/memory/LICENSE-MMAP-GO",
    module: "modernc.org/memory"
  },
  {
    artifact: "LICENSE",
    heading: "### modernc.org/sqlite/LICENSE",
    module: "modernc.org/sqlite"
  },
  {
    artifact: "SQLITE-LICENSE",
    heading: "### modernc.org/sqlite/SQLITE-LICENSE",
    module: "modernc.org/sqlite"
  }
];

function readText(filePath) {
  return fs.readFileSync(filePath, "utf8");
}

function assertCommandSucceeded(result, command, args) {
  assert.equal(
    result.status,
    0,
    `${command} ${args.join(" ")} failed\n${result.stdout}\n${result.stderr}`
  );
}

function commandEnvironment(target) {
  return {
    ...process.env,
    CGO_ENABLED: "0",
    GOARCH: target.goarch,
    GOOS: target.goos,
    GOFLAGS: "-mod=readonly",
    GOPROXY: "off",
    GOSUMDB: "off",
    GOTOOLCHAIN: "local",
    GOWORK: "off"
  };
}

function makeTemporaryDirectory(testContext) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "agent-harness-release-"));
  testContext.after(() => fs.rmSync(directory, { force: true, recursive: true }));
  return directory;
}

function parseGoFiles(value) {
  const match = value.match(/^\[(.*)\]$/u);
  return match && match[1] ? match[1].split(/\s+/u) : [];
}

function listTargetTree(target) {
  const format =
    "{{if .Module}}{{.Module.Path}}|{{.Module.Version}}|{{.ImportPath}}|{{.Module.Dir}}|{{.Dir}}|{{.GoFiles}}{{end}}";
  const args = ["list", "-mod=readonly", "-deps", "-f", format, "./cmd/backlog"];
  const result = spawnSync("go", args, {
    cwd: REPOSITORY_ROOT,
    encoding: "utf8",
    env: commandEnvironment(target)
  });
  assertCommandSucceeded(result, "go", args);

  const records = result.stdout
    .split(/\r?\n/u)
    .filter(Boolean)
    .map((line) => {
      const [module, version, importPath, moduleRoot, packageDirectory, files] = line.split("|");
      return {
        files: parseGoFiles(files || ""),
        importPath,
        module,
        moduleRoot,
        packageDirectory,
        version
      };
    });
  assert.ok(records.length > 0, `${target.goos}/${target.goarch} dependency tree is empty`);
  return { records, target };
}

function parseNoticeInventory(notices) {
  const block = notices.match(
    /<!-- release-dependency-inventory -->\r?\n([\s\S]*?)\r?\n<!-- end-release-dependency-inventory -->/u
  );
  assert.ok(block, "THIRD_PARTY_NOTICES is missing its machine-readable inventory block");
  const records = block[1]
    .split(/\r?\n/u)
    .filter((line) => line.startsWith("| `"))
    .map((line) => {
      const row = line.match(/^\|\s*`([^`]+)`\s*\|\s*`([^`]+)`\s*\|\s*(.+?)\s*\|$/u);
      assert.ok(row, `malformed dependency inventory row: ${line}`);
      return { evidence: row[3], module: row[1], version: row[2] };
    });
  assert.deepEqual(
    records.map((record) => record.module).sort(),
    EXPECTED_MODULES.slice().sort(),
    "notice inventory must contain exactly the runtime module set"
  );
  for (const record of records) {
    assert.notEqual(record.evidence.trim(), "", `${record.module} is missing license evidence`);
  }
  return new Map(records.map((record) => [record.module, record]));
}

function moduleCommandEnvironment() {
  return {
    ...process.env,
    GOFLAGS: "-mod=readonly",
    GOPROXY: "off",
    GOSUMDB: "off",
    GOTOOLCHAIN: "local",
    GOWORK: "off"
  };
}

function resolveNoticeArtifacts(inventory) {
  const expectedArtifactKeys = [...LICENSE_ARTIFACTS.entries()]
    .flatMap(([module, artifacts]) => artifacts.map((artifact) => `${module}/${artifact}`))
    .sort();
  const noticeArtifactKeys = NOTICE_ARTIFACTS.map(
    (artifact) => `${artifact.module}/${artifact.artifact}`
  ).sort();
  assert.deepEqual(
    noticeArtifactKeys,
    expectedArtifactKeys,
    "notice artifact mapping must cover every dependency license artifact"
  );

  const moduleRoots = new Map();

  for (const artifact of NOTICE_ARTIFACTS) {
    const inventoryRecord = inventory.get(artifact.module);
    assert.ok(inventoryRecord, `notice inventory is missing ${artifact.module}`);
    if (moduleRoots.has(artifact.module)) continue;

    const args = [
      "list",
      "-mod=readonly",
      "-m",
      "-f",
      "{{.Version}}|{{.Dir}}",
      artifact.module
    ];
    const result = spawnSync("go", args, {
      cwd: REPOSITORY_ROOT,
      encoding: "utf8",
      env: moduleCommandEnvironment()
    });
    assertCommandSucceeded(result, "go", args);
    const [version, directory] = result.stdout.trim().split("|");
    assert.equal(version, inventoryRecord.version, `${artifact.module} source version is stale`);
    assert.ok(directory, `${artifact.module} source directory is missing`);
    moduleRoots.set(artifact.module, { directory, version });
  }

  return NOTICE_ARTIFACTS.map((artifact) => {
    const source = moduleRoots.get(artifact.module);
    const sourcePath = path.join(source.directory, artifact.artifact);
    assert.equal(fs.statSync(sourcePath).isFile(), true, `missing ${artifact.module}/${artifact.artifact}`);
    return {
      ...artifact,
      sourcePath,
      sourceText: readText(sourcePath),
      version: source.version
    };
  });
}

function noticeSectionRanges(notices) {
  const headings = [...notices.matchAll(/^#{2,3} [^\r\n]+/gmu)].map((match) => ({
    end: match.index + match[0].length,
    heading: match[0],
    start: match.index
  }));
  const ranges = new Map();
  for (let index = 0; index < headings.length; index += 1) {
    const heading = headings[index];
    const nextHeading = headings[index + 1];
    assert.equal(ranges.has(heading.heading), false, `duplicate notice heading: ${heading.heading}`);
    ranges.set(heading.heading, {
      bodyEnd: nextHeading ? nextHeading.start : notices.length,
      bodyStart: heading.end
    });
  }
  return ranges;
}

function normalizeLicenseText(value) {
  return value.replace(/\s+/gu, " ").trim();
}

function assertNoticeArtifactFidelity(notices, sourceArtifacts) {
  const sections = noticeSectionRanges(notices);
  for (const artifact of sourceArtifacts) {
    const section = sections.get(artifact.heading);
    assert.ok(section, `missing notice section: ${artifact.heading}`);
    assert.equal(
      normalizeLicenseText(notices.slice(section.bodyStart, section.bodyEnd)),
      normalizeLicenseText(artifact.sourceText),
      `${artifact.module}@${artifact.version}/${artifact.artifact} differs from module-cache source`
    );
  }
}

function mutateNoticeSection(notices, heading, mutateBody) {
  const section = noticeSectionRanges(notices).get(heading);
  assert.ok(section, `missing notice section: ${heading}`);
  const body = notices.slice(section.bodyStart, section.bodyEnd);
  const mutatedBody = mutateBody(body);
  assert.notEqual(mutatedBody, body, `mutation did not change ${heading}`);
  return notices.slice(0, section.bodyStart) + mutatedBody + notices.slice(section.bodyEnd);
}

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
}

function buildTargetBinary(target, outputDirectory) {
  const output = path.join(
    outputDirectory,
    `${target.goos}-${target.goarch}${target.goos === "windows" ? ".exe" : ""}`
  );
  const ldflags =
    "-s -w -X main.version=test-version -X main.commit=test-commit -X main.buildTime=2026-08-29T00:00:00Z";
  const args = ["build", "-trimpath", "-ldflags", ldflags, "-o", output, "./cmd/backlog"];
  const result = spawnSync("go", args, {
    cwd: REPOSITORY_ROOT,
    encoding: "utf8",
    env: commandEnvironment(target)
  });
  assertCommandSucceeded(result, "go", args);
  assert.equal(fs.statSync(output).isFile(), true, `${target.goos}/${target.goarch} binary missing`);
  return output;
}

function inspectBuildMetadata(binaryPath) {
  const args = ["version", "-m", binaryPath];
  const result = spawnSync("go", args, {
    cwd: REPOSITORY_ROOT,
    encoding: "utf8"
  });
  assertCommandSucceeded(result, "go", args);
  return result.stdout;
}

function auditGeneratedSources(trees, notices) {
  const auditedModules = new Set(["modernc.org/libc", "modernc.org/memory", "modernc.org/sqlite"]);
  const sourceFiles = new Map();
  const moduleRoots = new Map();

  for (const tree of trees) {
    for (const record of tree.records) {
      moduleRoots.set(record.module, record.moduleRoot);
      if (!auditedModules.has(record.module)) continue;
      for (const file of record.files) {
        const filePath = path.join(record.packageDirectory, file);
        const relative = path.relative(record.moduleRoot, filePath);
        assert.equal(
          path.isAbsolute(relative) || relative === ".." || relative.startsWith(`..${path.sep}`),
          false,
          `linked source escaped ${record.module}: ${filePath}`
        );
        assert.equal(fs.statSync(filePath).isFile(), true, `linked source is missing: ${filePath}`);
        sourceFiles.set(filePath, readText(filePath));
      }
    }
  }

  assert.ok(sourceFiles.size > 0, "no generated/ported source files were audited");
  assert.ok(
    [...sourceFiles.values()].some((source) => /copyright|generated|license|public domain/iu.test(source)),
    "audited generated/ported sources contain no attribution markers"
  );

  for (const [module, artifacts] of LICENSE_ARTIFACTS) {
    const moduleRoot = moduleRoots.get(module);
    assert.ok(moduleRoot, `dependency tree did not expose module root for ${module}`);
    for (const artifact of artifacts) {
      const artifactPath = path.join(moduleRoot, artifact);
      assert.equal(fs.statSync(artifactPath).isFile(), true, `missing ${module}/${artifact}`);
    }
  }

  assert.match(notices, /SQLite Is Public Domain/u);
  assert.match(notices, /musl as a whole is licensed/u);
  assert.match(notices, /LICENSE-MMAP-GO/u);
}

test("pins the Stage 7 release matrix and archive contract", () => {
  const goreleaser = readText(GORELEASER_PATH);
  const workflow = readText(WORKFLOW_PATH);
  const notices = readText(NOTICES_PATH);

  assert.match(goreleaser, /^version:\s*2\s*$/mu);
  assert.match(goreleaser, /project_name:\s*backlog/u);
  assert.match(goreleaser, /main:\s*\.\/cmd\/backlog/u);
  assert.match(goreleaser, /CGO_ENABLED=0/u);
  assert.match(goreleaser, /-trimpath/u);
  assert.match(
    goreleaser,
    /-s -w -X main\.version=\{\{ \.Version \}\} -X main\.commit=\{\{ \.Commit \}\} -X main\.buildTime=\{\{ \.Date \}\}/u
  );
  assert.deepEqual(
    [...goreleaser.matchAll(/^\s+- (darwin|linux|windows)\s*$/gmu)].map((match) => match[1]),
    ["darwin", "linux", "windows"]
  );
  assert.deepEqual(
    [...goreleaser.matchAll(/^\s+- (amd64|arm64)\s*$/gmu)].map((match) => match[1]),
    ["amd64", "arm64"]
  );
  assert.match(goreleaser, /goos:\s*windows\s*\n\s+goarch:\s*arm64/u);
  assert.match(goreleaser, /formats:\s*\n\s+- tar\.gz/u);
  assert.match(goreleaser, /goos:\s*windows\s*\n\s+formats:\s*\n\s+- zip/u);
  assert.match(goreleaser, /name_template:\s*"backlog_\{\{ \.Version \}\}_\{\{ \.Os \}\}_\{\{ \.Arch \}\}"/u);
  assert.match(goreleaser, /wrap_in_directory:\s*true/u);
  assert.match(goreleaser, /^\s+- LICENSE\s*$/mu);
  assert.match(goreleaser, /^\s+- THIRD_PARTY_NOTICES\s*$/mu);
  assert.match(goreleaser, /name_template:\s*checksums\.txt/u);
  assert.match(goreleaser, /algorithm:\s*sha256/u);
  assert.doesNotMatch(goreleaser, /sign/u);

  assert.match(workflow, /tags:\s*\n\s+- ['"]?v\*\.\*\.\*['"]?/u);
  assert.match(workflow, /grep -Eq '\^v\[0-9\]\+\\\.\[0-9\]\+\\\.\[0-9\]\+\$'/u);
  assert.match(workflow, /git merge-base --is-ancestor/u);
  assert.match(workflow, /git status --porcelain/u);
  assert.match(workflow, /node --test tools\/build-tests\/release-artifacts\.test\.js/u);
  assert.match(workflow, /make check/u);
  assert.match(workflow, /make build/u);
  assert.match(workflow, /args: check/u);
  assert.match(workflow, /args: release --clean/u);
  assert.match(workflow, /GITHUB_TOKEN/u);
  assert.doesNotMatch(workflow, /homebrew/iu);

  assert.match(readText(path.join(REPOSITORY_ROOT, "LICENSE")), /Copyright Taku Terao/u);
  assert.match(readText(path.join(REPOSITORY_ROOT, "LICENSE")), /Apache License\s*\n\s*Version 2\.0/u);
  parseNoticeInventory(notices);
});

test("matches every inventory-listed notice artifact to module-cache source", () => {
  const notices = readText(NOTICES_PATH);
  const inventory = parseNoticeInventory(notices);
  const sourceArtifacts = resolveNoticeArtifacts(inventory);

  assert.equal(sourceArtifacts.length, 16);
  assertNoticeArtifactFidelity(notices, sourceArtifacts);
});

test("release notice fidelity rejects mutated license bodies", () => {
  const notices = readText(NOTICES_PATH);
  const inventory = parseNoticeInventory(notices);
  const sourceArtifacts = resolveNoticeArtifacts(inventory);

  assert.doesNotThrow(() => assertNoticeArtifactFidelity(notices, sourceArtifacts));

  const warrantyArtifacts = sourceArtifacts.filter((artifact) =>
    artifact.sourceText.includes("MERCHANTABILITY AND FITNESS")
  );
  assert.equal(warrantyArtifacts.length, 11, "expected all 11 BSD-style warranty artifacts");
  for (const artifact of warrantyArtifacts) {
    const mutated = mutateNoticeSection(notices, artifact.heading, (body) => {
      assert.match(body, /MERCHANTABILITY AND FITNESS/u);
      return body.replace("MERCHANTABILITY AND FITNESS", "MERCHANTABILITY, FITNESS");
    });
    const mismatch = new RegExp(
      `${escapeRegExp(artifact.module)}@${escapeRegExp(artifact.version)}/${escapeRegExp(artifact.artifact)} differs`
    );
    assert.throws(() => assertNoticeArtifactFidelity(mutated, sourceArtifacts), mismatch);
  }

  const sqliteArtifact = sourceArtifacts.find(
    (artifact) => artifact.module === "modernc.org/sqlite" && artifact.artifact === "SQLITE-LICENSE"
  );
  assert.ok(sqliteArtifact, "sqlite public-domain notice artifact is missing");
  const mutatedSQLite = mutateNoticeSection(notices, sqliteArtifact.heading, (body) => {
    assert.match(body, /and so the licenses/u);
    return body.replace("and so the licenses", "and the licenses");
  });
  const sqliteMismatch = new RegExp(
    `${escapeRegExp(sqliteArtifact.module)}@${escapeRegExp(sqliteArtifact.version)}/${escapeRegExp(sqliteArtifact.artifact)} differs`
  );
  assert.throws(() => assertNoticeArtifactFidelity(mutatedSQLite, sourceArtifacts), sqliteMismatch);
});

test("audits all release dependency trees and binary build metadata", (testContext) => {
  const notices = readText(NOTICES_PATH);
  const inventory = parseNoticeInventory(notices);
  const trees = TARGETS.map(listTargetTree);
  const moduleVersions = new Map();

  for (const tree of trees) {
    assert.ok(tree.records.some((record) => record.module === "modernc.org/sqlite"));
    for (const record of tree.records) {
      if (!record.version) continue;
      const existingVersion = moduleVersions.get(record.module);
      if (existingVersion) {
        assert.equal(existingVersion, record.version, `${record.module} changed version across targets`);
      } else {
        moduleVersions.set(record.module, record.version);
      }
    }
  }

  assert.deepEqual([...moduleVersions.keys()].sort(), EXPECTED_MODULES.slice().sort());
  for (const [module, version] of moduleVersions) {
    assert.equal(inventory.get(module).version, version, `${module} notice version is stale`);
  }

  auditGeneratedSources(trees, notices);

  const outputDirectory = makeTemporaryDirectory(testContext);
  for (const target of TARGETS) {
    const targetModuleVersions = new Map(
      trees
        .find((tree) => tree.target === target)
        .records.filter((record) => record.version)
        .map((record) => [record.module, record.version])
    );
    const binaryPath = buildTargetBinary(target, outputDirectory);
    const metadata = inspectBuildMetadata(binaryPath);
    assert.match(metadata, /\tbuild\s+-trimpath=true\s*$/mu);
    assert.match(metadata, new RegExp(`\\tbuild\\s+CGO_ENABLED=0\\s*$`, "mu"));
    assert.match(metadata, new RegExp(`\\tbuild\\s+GOARCH=${target.goarch}\\s*$`, "mu"));
    assert.match(metadata, new RegExp(`\\tbuild\\s+GOOS=${target.goos}\\s*$`, "mu"));
    for (const [module, version] of targetModuleVersions) {
      const dependencyLine = new RegExp(
        `^\\s*dep\\s+${escapeRegExp(module)}\\s+${escapeRegExp(version)}(?:\\s|$)`,
        "mu"
      );
      assert.match(metadata, dependencyLine, `${target.goos}/${target.goarch} omits ${module}@${version}`);
    }
  }
});
