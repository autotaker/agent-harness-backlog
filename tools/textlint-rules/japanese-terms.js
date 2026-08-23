"use strict";

const fs = require("node:fs");
const path = require("node:path");
const { TextDecoder } = require("node:util");

const GLOSSARY_KEYS = ["schema", "term", "category", "preferred", "reason"];
const CATEGORIES = new Set(["replace", "proper_noun", "untranslated"]);
const ASCII_WORD_CHARACTER = /[A-Za-z0-9_]/;
const ENGLISH_WORD = /[A-Za-z][A-Za-z0-9]*(?:[-'][A-Za-z0-9]+)*/g;
const JAPANESE_SCRIPT = /[\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Han}]/u;
const CONTROL_CHARACTER = /[\u0000-\u001f\u007f]/;

function configurationError(message) {
  throw new Error(`japanese-terms: ${message}`);
}

function asciiLower(value) {
  return value.replace(/[A-Z]/g, (character) => character.toLowerCase());
}

function compareGlossaryEntries(left, right) {
  const normalizedComparison = Buffer.from(left.normalizedTerm).compare(Buffer.from(right.normalizedTerm));
  if (normalizedComparison !== 0) {
    return normalizedComparison;
  }
  return Buffer.from(left.term).compare(Buffer.from(right.term));
}

function isPlainObject(value) {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function validateTerm(entry, lineNumber) {
  if (typeof entry.term !== "string" || !/^[\x20-\x7e]+$/.test(entry.term)) {
    configurationError(`line ${lineNumber}: term must contain printable ASCII characters only`);
  }
  if (!/[A-Za-z]/.test(entry.term)) {
    configurationError(`line ${lineNumber}: term must contain an ASCII letter`);
  }
  if (entry.term.trim() !== entry.term || / {2,}/.test(entry.term) || entry.term.includes("`")) {
    configurationError(`line ${lineNumber}: term has invalid whitespace or backticks`);
  }
}

function validateReason(reason, lineNumber) {
  if (typeof reason !== "string") {
    configurationError(`line ${lineNumber}: reason must be a string`);
  }
  const characterCount = Array.from(reason).length;
  if (characterCount < 1 || characterCount > 200) {
    configurationError(`line ${lineNumber}: reason must contain 1 to 200 characters`);
  }
  if (CONTROL_CHARACTER.test(reason) || reason.includes("\n") || reason.includes("\r")) {
    configurationError(`line ${lineNumber}: reason must be a single printable line`);
  }
  if (!JAPANESE_SCRIPT.test(reason)) {
    configurationError(`line ${lineNumber}: reason must contain Japanese text`);
  }
}

function validateEntry(entry, lineNumber) {
  if (!isPlainObject(entry)) {
    configurationError(`line ${lineNumber}: entry must be a JSON object`);
  }
  if (Object.keys(entry).join("\u0000") !== GLOSSARY_KEYS.join("\u0000")) {
    configurationError(`line ${lineNumber}: keys must be exactly schema, term, category, preferred, reason in that order`);
  }
  if (entry.schema !== 1 || !Number.isInteger(entry.schema)) {
    configurationError(`line ${lineNumber}: schema must be integer 1`);
  }
  validateTerm(entry, lineNumber);
  if (typeof entry.category !== "string" || !CATEGORIES.has(entry.category)) {
    configurationError(`line ${lineNumber}: category must be replace, proper_noun, or untranslated`);
  }
  if (typeof entry.preferred !== "string" || entry.preferred.length === 0) {
    configurationError(`line ${lineNumber}: preferred must be a non-empty string`);
  }
  if (entry.preferred.includes("\n") || entry.preferred.includes("\r")) {
    configurationError(`line ${lineNumber}: preferred must be a single line`);
  }
  if (entry.category === "replace" && entry.preferred === entry.term) {
    configurationError(`line ${lineNumber}: replace preferred must differ from term`);
  }
  if (entry.category !== "replace" && entry.preferred !== entry.term) {
    configurationError(`line ${lineNumber}: ${entry.category} preferred must equal term`);
  }
  validateReason(entry.reason, lineNumber);
}

function decodeUtf8(buffer, filePath) {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(buffer);
  } catch (error) {
    configurationError(`glossary is not valid UTF-8: ${filePath}`);
  }
}

function loadGlossary(filePath) {
  let bytes;
  try {
    bytes = fs.readFileSync(filePath);
  } catch (error) {
    if (error && error.code === "ENOENT") {
      configurationError(`glossary file does not exist: ${filePath}`);
    }
    throw error;
  }
  if (bytes.subarray(0, 3).equals(Buffer.from([0xef, 0xbb, 0xbf]))) {
    configurationError("glossary must not contain a byte order mark");
  }
  const source = decodeUtf8(bytes, filePath);
  if (source.charCodeAt(0) === 0xfeff) {
    configurationError("glossary must not contain a byte order mark");
  }
  if (!source.endsWith("\n")) {
    configurationError("glossary must end with an LF newline");
  }
  if (source.includes("\r")) {
    configurationError("glossary must use LF newlines only");
  }

  const lines = source.slice(0, -1).split("\n");
  const entries = [];
  const normalizedTerms = new Set();
  for (const [index, line] of lines.entries()) {
    const lineNumber = index + 1;
    if (line.length === 0) {
      configurationError(`line ${lineNumber}: blank lines are not allowed`);
    }
    let entry;
    try {
      entry = JSON.parse(line);
    } catch (error) {
      configurationError(`line ${lineNumber}: invalid JSON`);
    }
    validateEntry(entry, lineNumber);
    if (JSON.stringify(entry) !== line) {
      configurationError(`line ${lineNumber}: entry is not canonical JSON`);
    }
    const normalizedTerm = asciiLower(entry.term);
    if (normalizedTerms.has(normalizedTerm)) {
      configurationError(`line ${lineNumber}: term duplicates another entry case-insensitively`);
    }
    normalizedTerms.add(normalizedTerm);
    entries.push(Object.freeze({
      schema: entry.schema,
      term: entry.term,
      normalizedTerm,
      category: entry.category,
      preferred: entry.preferred,
      reason: entry.reason
    }));
  }
  if (entries.length === 0) {
    configurationError("glossary must contain at least one entry");
  }
  for (let index = 1; index < entries.length; index += 1) {
    if (compareGlossaryEntries(entries[index - 1], entries[index]) > 0) {
      configurationError(`line ${index + 1}: entries are not sorted by normalized term`);
    }
  }
  return Object.freeze(entries);
}

function isSkillFile(filePath) {
  if (typeof filePath !== "string") {
    return false;
  }
  const normalizedPath = path.resolve(filePath).replaceAll(path.sep, "/");
  return /(?:^|\/)\.agents\/skills\/(?:[^/]+\/)*SKILL\.md$/.test(normalizedPath);
}

function findSkillFrontmatter(source, filePath) {
  if (!isSkillFile(filePath) || !(source.startsWith("---\n") || source.startsWith("---\r\n"))) {
    return null;
  }
  const match = source.match(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/);
  if (!match) {
    configurationError(`技能文書の YAML 前付けに閉じる --- がありません: ${filePath}`);
  }
  return [0, match[0].length];
}

function isInRange(node, range) {
  return Array.isArray(node.range) && node.range.length === 2 && node.range[0] < range[1] && node.range[1] > range[0];
}

function isAsciiWordCharacter(character) {
  return character !== undefined && ASCII_WORD_CHARACTER.test(character);
}

function hasTermBoundary(source, start, end) {
  return !isAsciiWordCharacter(source[start - 1]) && !isAsciiWordCharacter(source[end]);
}

function findTermAt(source, normalizedSource, start, entries) {
  for (const entry of entries) {
    const end = start + entry.term.length;
    if (end > source.length || normalizedSource.slice(start, end) !== entry.normalizedTerm) {
      continue;
    }
    if (hasTermBoundary(source, start, end)) {
      return { entry, end };
    }
  }
  return null;
}

function diagnosticForMatch(match, source) {
  const actual = source.slice(match.start, match.end);
  if (match.entry.category === "replace") {
    return `「${actual}」は「${match.entry.preferred}」に置き換えてください。`;
  }
  if (actual !== match.entry.term) {
    return `「${actual}」は許可表記「${match.entry.term}」に直してください。`;
  }
  return null;
}

function collectDiagnostics(source, entries) {
  const normalizedSource = asciiLower(source);
  const matchedRanges = [];
  const diagnostics = [];
  let cursor = 0;
  while (cursor < source.length) {
    const match = findTermAt(source, normalizedSource, cursor, entries);
    if (!match) {
      cursor += 1;
      continue;
    }
    const matched = { start: cursor, end: match.end, entry: match.entry };
    matchedRanges.push(matched);
    const message = diagnosticForMatch(matched, source);
    if (message !== null) {
      diagnostics.push({
        start: matched.start,
        end: matched.end,
        length: matched.end - matched.start,
        message
      });
    }
    cursor = match.end;
  }

  ENGLISH_WORD.lastIndex = 0;
  let wordMatch;
  while ((wordMatch = ENGLISH_WORD.exec(source)) !== null) {
    const start = wordMatch.index;
    const end = start + wordMatch[0].length;
    const overlapsKnownTerm = matchedRanges.some((range) => start < range.end && end > range.start);
    if (!overlapsKnownTerm) {
      diagnostics.push({
        start,
        end,
        length: end - start,
        message: `未登録の英語「${wordMatch[0]}」です。日本語か定着したカタカナ語へ置き換えてください。識別子ならコード表記にし、例外なら用語集へ理由付きで登録してください。`
      });
    }
  }
  diagnostics.sort((left, right) => left.start - right.start || right.length - left.length || left.end - right.end);
  return diagnostics;
}

function readRulesdirOptions(configBaseDir) {
  const configPath = path.join(configBaseDir, ".textlintrc.json");
  let config;
  try {
    config = JSON.parse(fs.readFileSync(configPath, "utf8"));
  } catch (error) {
    configurationError(`cannot read local textlint configuration: ${configPath}`);
  }
  const configured = config && isPlainObject(config.rules) ? config.rules["japanese-terms"] : undefined;
  if (!isPlainObject(configured)) {
    configurationError(".textlintrc.json must configure japanese-terms with glossaryPath");
  }
  return configured;
}

function japaneseTerms(context, options) {
  if (typeof context.getConfigBaseDir !== "function") {
    configurationError("textlint context does not provide getConfigBaseDir");
  }
  const configuredBaseDir = context.getConfigBaseDir();
  // A rule loaded only through --rulesdir has no config base in textlint 15;
  // run.js fixes cwd to the repository root for this fallback.
  const configBaseDir = typeof configuredBaseDir === "string" && configuredBaseDir.length > 0
    ? configuredBaseDir
    : process.cwd();
  if (options && (typeof options !== "object" || Array.isArray(options))) {
    configurationError("rule options must contain glossaryPath");
  }
  if (!options) {
    options = readRulesdirOptions(configBaseDir);
  } else if (Object.keys(options).length === 0) {
    options = readRulesdirOptions(configBaseDir);
  }
  const optionKeys = Object.keys(options);
  if (optionKeys.length !== 1 || optionKeys[0] !== "glossaryPath") {
    configurationError("rule options must contain only glossaryPath");
  }
  if (typeof options.glossaryPath !== "string" || options.glossaryPath.length === 0 || path.isAbsolute(options.glossaryPath)) {
    configurationError("glossaryPath must be one non-empty relative path");
  }
  const glossaryPath = path.resolve(configBaseDir, options.glossaryPath);
  const entries = loadGlossary(glossaryPath).slice().sort((left, right) => {
    return right.term.length - left.term.length || compareGlossaryEntries(left, right);
  });
  let frontmatterRange = null;
  let documentChecked = false;

  function checkDocument() {
    if (documentChecked) {
      return;
    }
    documentChecked = true;
    if (typeof context.getFilePath !== "function") {
      return;
    }
    const filePath = context.getFilePath();
    if (!isSkillFile(filePath)) {
      return;
    }
    frontmatterRange = findSkillFrontmatter(context.getSource(), filePath);
  }

  const visitors = {
    [context.Syntax.Str](node) {
      checkDocument();
      if (frontmatterRange !== null && isInRange(node, frontmatterRange)) {
        return;
      }
      const source = context.getSource(node);
      for (const diagnostic of collectDiagnostics(source, entries)) {
        context.report(node, new context.RuleError(diagnostic.message, {
          padding: context.locator.range([diagnostic.start, diagnostic.end])
        }));
      }
    }
  };
  if (context.Syntax.Document) {
    visitors[context.Syntax.Document] = checkDocument;
  }
  return visitors;
}

module.exports = japaneseTerms;
module.exports.loadGlossary = loadGlossary;
module.exports.collectDiagnostics = collectDiagnostics;
