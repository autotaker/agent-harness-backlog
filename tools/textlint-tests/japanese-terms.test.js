"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawnSync } = require("node:child_process");
const { test } = require("node:test");

const japaneseTerms = require("../textlint-rules/japanese-terms.js");
const runner = require("../textlint/run.js");

const REPOSITORY_ROOT = path.resolve(__dirname, "../..");
const GLOSSARY_PATH = path.join(REPOSITORY_ROOT, "docs/glossary/japanese-terms.jsonl");
const POLICY_PATH = path.join(REPOSITORY_ROOT, "docs/guidelines/japanese-writing.md");
const TEXTLINT_ENTRY = require.resolve("textlint/bin/textlint.js");

const ADDITIONAL_ALLOWED_ENTRIES = [
  { term: "Apache-2.0", category: "proper_noun" },
  { term: "C", category: "proper_noun" },
  { term: "Cask", category: "untranslated" },
  { term: "CGO", category: "untranslated" },
  { term: "Cobra", category: "proper_noun" },
  { term: "Developer ID", category: "proper_noun" },
  { term: "Formula", category: "untranslated" },
  { term: "Gatekeeper", category: "proper_noun" },
  { term: "GoReleaser", category: "proper_noun" },
  { term: "GPL", category: "proper_noun" },
  { term: "GraphQL", category: "proper_noun" },
  { term: "Homebrew", category: "proper_noun" },
  { term: "Linux", category: "proper_noun" },
  { term: "macOS", category: "proper_noun" },
  { term: "MIT", category: "proper_noun" },
  { term: "OData", category: "untranslated" },
  { term: "PyPI", category: "proper_noun" },
  { term: "RFC 3339", category: "untranslated" },
  { term: "RFC 4180", category: "untranslated" },
  { term: "Rust", category: "proper_noun" },
  { term: "SHA-256", category: "untranslated" },
  { term: "Tap", category: "untranslated" },
  { term: "URI", category: "untranslated" },
  { term: "UUID", category: "untranslated" },
  { term: "Unix", category: "proper_noun" },
  { term: "Windows", category: "proper_noun" }
];

function makeTemporaryDirectory(testContext) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "agent-harness-textlint-"));
  testContext.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  return directory;
}

function runTextlint(filePath, additionalArguments = []) {
  return spawnSync(process.execPath, [
    TEXTLINT_ENTRY,
    "--rulesdir",
    path.join(REPOSITORY_ROOT, "tools/textlint-rules"),
    "--format",
    "json",
    "--no-color",
    ...additionalArguments,
    filePath
  ], {
    cwd: REPOSITORY_ROOT,
    encoding: "utf8"
  });
}

function readMessages(result) {
  if (result.stdout.trim() === "") {
    return [];
  }
  const parsed = JSON.parse(result.stdout);
  const results = Array.isArray(parsed) ? parsed : [parsed];
  return results.flatMap((item) => item.messages ?? []);
}

function createRuleContext(source, filePath = path.join(REPOSITORY_ROOT, "fixture.md")) {
  const reports = [];
  class RuleError {
    constructor(message, details) {
      this.message = message;
      this.padding = details.padding;
    }
  }
  return {
    context: {
      Syntax: { Document: "Document", Str: "Str" },
      RuleError,
      getConfigBaseDir: () => REPOSITORY_ROOT,
      getFilePath: () => filePath,
      getSource: (node) => node.source ?? source,
      locator: {
        range: (range) => ({ type: "TextlintRuleErrorPaddingLocation", range })
      },
      report: (node, error) => reports.push({ node, error })
    },
    reports
  };
}

function invokeRule(source, filePath) {
  const { context, reports } = createRuleContext(source, filePath);
  const visitors = japaneseTerms(context, { glossaryPath: "docs/glossary/japanese-terms.jsonl" });
  visitors.Str({ type: "Str", range: [0, source.length], source });
  return reports.map(({ error }) => ({
    message: error.message,
    range: error.padding.range
  }));
}

function glossaryEntry(term, category = "replace", preferred = "置換語", reason = "日本語で意味を明確に表せるため。") {
  return { schema: 1, term, category, preferred, reason };
}

function writeGlossary(directory, content) {
  const filePath = path.join(directory, "bad.jsonl");
  fs.writeFileSync(filePath, content);
  return filePath;
}

function readPolicyReplacementTable() {
  const source = fs.readFileSync(POLICY_PATH, "utf8");
  const sectionStart = source.indexOf("## 3. 優先する表記");
  const sectionEnd = source.indexOf("\n\n文章の意味に応じて", sectionStart);
  assert.notEqual(sectionStart, -1);
  assert.notEqual(sectionEnd, -1);
  return source.slice(sectionStart, sectionEnd).split("\n").flatMap((line) => {
    const match = line.match(/^\| `([^`]+)` \| (.+) \|$/);
    return match ? [{ term: match[1], preferred: match[2] }] : [];
  });
}

function sortByBytes(values) {
  return values.slice().sort((left, right) => Buffer.from(left).compare(Buffer.from(right)));
}

test("validates the canonical initial glossary", () => {
  const source = fs.readFileSync(GLOSSARY_PATH, "utf8");
  assert.equal(source.endsWith("\n"), true);
  assert.equal(source.includes("\r"), false);
  const lines = source.slice(0, -1).split("\n");
  const entries = japaneseTerms.loadGlossary(GLOSSARY_PATH);
  assert.equal(entries.length, 108);
  assert.deepEqual(Object.keys(JSON.parse(lines[0])), ["schema", "term", "category", "preferred", "reason"]);
  for (const line of lines) {
    const entry = JSON.parse(line);
    assert.equal(JSON.stringify(entry), line);
  }
  assert.equal(entries.find((entry) => entry.term === "Agent Backlog").category, "proper_noun");
  assert.equal(entries.find((entry) => entry.term === "GitHub").preferred, "GitHub");
  assert.equal(entries.find((entry) => entry.term === "workflow").preferred, "作業手順");
});

test("keeps every policy replacement synchronized with the glossary", () => {
  const policyRows = readPolicyReplacementTable();
  const entries = japaneseTerms.loadGlossary(GLOSSARY_PATH);
  const replacementEntries = entries.filter((entry) => entry.category === "replace");
  const glossaryByTerm = new Map(replacementEntries.map((entry) => [entry.term, entry]));

  for (const row of policyRows) {
    const entry = glossaryByTerm.get(row.term);
    assert.ok(entry, `missing replacement entry for ${row.term}`);
    assert.equal(entry.preferred, row.preferred, `preferred mismatch for ${row.term}`);
  }
  assert.deepEqual(
    sortByBytes(replacementEntries.map((entry) => `${entry.term}\u0000${entry.preferred}`)),
    sortByBytes(policyRows.map((row) => `${row.term}\u0000${row.preferred}`))
  );
});

test("allows added proper nouns and untranslated terms only in canonical spelling", () => {
  const entries = japaneseTerms.loadGlossary(GLOSSARY_PATH);
  const glossaryByTerm = new Map(entries.map((entry) => [entry.term, entry]));
  for (const expected of ADDITIONAL_ALLOWED_ENTRIES) {
    const entry = glossaryByTerm.get(expected.term);
    assert.ok(entry, `missing added entry for ${expected.term}`);
    assert.equal(entry.category, expected.category);
    assert.equal(entry.preferred, expected.term);
  }

  const canonicalSource = ADDITIONAL_ALLOWED_ENTRIES.map(({ term }) => term).join(" ");
  assert.deepEqual(invokeRule(canonicalSource), []);

  const caseVariantSource = ADDITIONAL_ALLOWED_ENTRIES.map(({ term }) => term.toLowerCase()).join(" ");
  const expectedDiagnostics = [];
  let offset = 0;
  for (const { term } of ADDITIONAL_ALLOWED_ENTRIES) {
    const actual = term.toLowerCase();
    expectedDiagnostics.push({
      message: `「${actual}」は許可表記「${term}」に直してください。`,
      range: [offset, offset + actual.length]
    });
    offset += actual.length + 1;
  }
  assert.deepEqual(invokeRule(caseVariantSource), expectedDiagnostics);
});

test("rejects malformed glossary configuration", (testContext) => {
  const directory = makeTemporaryDirectory(testContext);
  const validA = glossaryEntry("alpha");
  const validB = glossaryEntry("beta");
  const malformedCases = [
    "{\"term\":\"alpha\",\"schema\":1,\"category\":\"replace\",\"preferred\":\"置換語\",\"reason\":\"日本語で意味を明確に表せるため。\"}\n",
    `${JSON.stringify({ ...validA, schema: 2 })}\n`,
    `${JSON.stringify({ ...validA, term: " alpha" })}\n`,
    `${JSON.stringify({ ...validA, category: "unknown" })}\n`,
    `${JSON.stringify({ ...validA, preferred: "" })}\n`,
    JSON.stringify({ schema: 1, term: "alpha", category: "replace", preferred: "置換語", reason: "日本語で意味を明確に表せるため。" }, null, 0).replace("\":1,", "\": 1,"),
    "not-json\n",
    `${JSON.stringify(validA)}\n${JSON.stringify(validA).replace("alpha", "ALPHA")}\n`,
    `${JSON.stringify(validB)}\n${JSON.stringify(validA)}\n`,
    `${JSON.stringify(glossaryEntry("alpha", "proper_noun", "別名"))}\n`,
    `${JSON.stringify(glossaryEntry("alpha", "replace", "置換語", "English only."))}\n`,
    `${JSON.stringify(validA)}`,
    `\n`,
    `\ufeff${JSON.stringify(validA)}\n`,
    Buffer.from([0xff, 0x0a])
  ];
  for (const [index, content] of malformedCases.entries()) {
    const filePath = writeGlossary(directory, content);
    assert.throws(() => japaneseTerms.loadGlossary(filePath), /japanese-terms/, `case ${index}`);
  }
});

test("reports replacement, casing, and unregistered words with stable ranges", () => {
  const source = "workflow WORKFLOW github json worker events";
  const expected = [
    {
      message: "「workflow」は「作業手順」に置き換えてください。",
      range: [0, 8]
    },
    {
      message: "「WORKFLOW」は「作業手順」に置き換えてください。",
      range: [9, 17]
    },
    {
      message: "「github」は許可表記「GitHub」に直してください。",
      range: [18, 24]
    },
    {
      message: "「json」は許可表記「JSON」に直してください。",
      range: [25, 29]
    },
    {
      message: "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
      range: [30, 36]
    },
    {
      message: "未登録の英語「events」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
      range: [37, 43]
    }
  ];
  assert.deepEqual(invokeRule(source), expected);
  assert.deepEqual(invokeRule(source), expected);
});

test("uses word boundaries and longest glossary matches", () => {
  const source = "Agent Backlog events event_id tech lead read-only";
  const reports = invokeRule(source);
  assert.deepEqual(reports, [
    {
      message: "未登録の英語「events」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
      range: [14, 20]
    },
    {
      message: "未登録の英語「event」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
      range: [21, 26]
    },
    {
      message: "未登録の英語「id」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
      range: [27, 29]
    },
    {
      message: "「tech lead」は「技術責任者」に置き換えてください。",
      range: [30, 39]
    },
    {
      message: "「read-only」は「読み取り専用」に置き換えてください。",
      range: [40, 49]
    }
  ]);
});

test("checks Markdown Str nodes but excludes code, URLs, and image alternatives", (testContext) => {
  const directory = makeTemporaryDirectory(testContext);
  const filePath = path.join(directory, "fixture.md");
  fs.writeFileSync(filePath, [
    "# worker",
    "",
    "本文 worker と `worker` と [worker](https://example.com/worker)。",
    "",
    "> worker",
    "",
    "| worker |",
    "| --- |",
    "| worker |",
    "",
    "![worker](https://example.com/worker)",
    "",
    "```text",
    "worker",
    "```",
    ""
  ].join("\n"));
  const result = runTextlint(filePath);
  assert.equal(result.status, 1);
  const messages = readMessages(result);
  assert.equal(messages.length, 6);
  assert.deepEqual(messages.map((message) => message.message), [
    "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
    "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
    "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
    "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
    "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。",
    "未登録の英語「worker」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。"
  ]);
  assert.equal(messages.some((message) => message.message.includes("https://")), false);

  const passingPath = path.join(directory, "passing.md");
  fs.writeFileSync(passingPath, "GitHub と `worker`。 [日本語](https://example.com/worker) ![worker](https://example.com/worker)\n");
  const passingResult = runTextlint(passingPath);
  assert.equal(passingResult.status, 0);
  assert.deepEqual(readMessages(passingResult), []);
});

test("excludes a skills YAML frontmatter prefix and rejects an unclosed prefix", (testContext) => {
  const directory = makeTemporaryDirectory(testContext);
  const skillDirectory = path.join(directory, ".agents", "skills", "example");
  fs.mkdirSync(skillDirectory, { recursive: true });
  const skillPath = path.join(skillDirectory, "SKILL.md");
  fs.writeFileSync(skillPath, "---\nname: worker\n---\n本文 worker\n");
  const result = runTextlint(skillPath);
  assert.equal(result.status, 1);
  const messages = readMessages(result);
  assert.equal(messages.length, 1);
  assert.equal(messages[0].line, 4);
  assert.equal(messages[0].column, 4);

  const brokenDirectory = path.join(directory, ".agents", "skills", "broken");
  fs.mkdirSync(brokenDirectory, { recursive: true });
  const unclosedPath = path.join(brokenDirectory, "SKILL.md");
  fs.writeFileSync(unclosedPath, "---\nname: worker\n本文 worker\n");
  const unclosedResult = runTextlint(unclosedPath);
  assert.equal(unclosedResult.status, 1);
  assert.match(`${unclosedResult.stdout}\n${unclosedResult.stderr}`, /閉じる ---/);
});

test("preserves NUL-delimited paths and byte sorting in the runner", () => {
  const parsed = runner.parseNulSeparatedPaths(Buffer.from("b file.md\0a.md\0日本語.md\0"));
  assert.deepEqual(parsed, ["a.md", "b file.md", "日本語.md"]);
  const repositoryFiles = runner.collectMarkdownFiles(REPOSITORY_ROOT);
  assert.deepEqual(repositoryFiles, repositoryFiles.slice().sort((left, right) => Buffer.from(left).compare(Buffer.from(right))));
  assert.equal(repositoryFiles.includes("README.md"), true);
});
