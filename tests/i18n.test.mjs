// Translation completeness tests for the gallery and the desktop frontend.
// Both dictionaries use the same shape, so a key added on one side without the
// other fails here instead of showing a raw key in the UI.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const here = dirname(fileURLToPath(import.meta.url));

function flatten(object, prefix = "") {
  return Object.entries(object).flatMap(([key, value]) => (
    value && typeof value === "object"
      ? flatten(value, `${prefix}${key}.`)
      : [`${prefix}${key}`]
  ));
}

function flattenMap(object, prefix = "") {
  return Object.entries(object).reduce((map, [key, value]) => {
    if (value && typeof value === "object") Object.assign(map, flattenMap(value, `${prefix}${key}.`));
    else map[`${prefix}${key}`] = value;
    return map;
  }, {});
}

function placeholders(value) {
  return [...String(value).matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort();
}

function read(dictionaryPath) {
  return require(join(here, "..", dictionaryPath));
}

function assertDictionaries(messages) {
  const languages = Object.keys(messages);
  assert.ok(languages.includes("zh-CN"), "zh-CN dictionary is missing");
  assert.ok(languages.includes("en"), "en dictionary is missing");
  const base = flattenMap(messages["zh-CN"]);
  for (const language of languages) {
    const map = flattenMap(messages[language]);
    for (const key of Object.keys(base)) {
      assert.ok(key in map, `${language}: missing ${key}`);
      assert.deepEqual(placeholders(map[key]), placeholders(base[key]), `${language}: placeholders differ for ${key}`);
    }
    for (const key of Object.keys(map)) assert.ok(key in base, `${language}: extra ${key}`);
  }
}

function assertHtmlKeys(messages, htmlPath) {
  const html = readFileSync(join(here, "..", htmlPath), "utf8");
  const keys = [...html.matchAll(/data-i18n(?:-placeholder|-aria-label)?="([^"]+)"/g)].map((match) => match[1]);
  for (const language of Object.keys(messages)) {
    const keyset = new Set(flatten(messages[language]));
    for (const key of keys) assert.ok(keyset.has(key), `${language}: ${htmlPath} uses missing ${key}`);
  }
}

function assertScriptKeys(messages, scriptPath) {
  const script = readFileSync(join(here, "..", scriptPath), "utf8");
  const keys = [...script.matchAll(/\bt\("([^"]+)"/g)].map((match) => match[1]);
  for (const language of Object.keys(messages)) {
    const keyset = new Set(flatten(messages[language]));
    for (const key of keys) assert.ok(keyset.has(key), `${language}: ${scriptPath} uses missing ${key}`);
  }
}

function assertSampleCoverage(messages, settingsPath) {
  const data = JSON.parse(readFileSync(join(here, "..", settingsPath), "utf8"));
  for (const profile of data.profiles) {
    for (const language of Object.keys(messages)) {
      assert.ok(messages[language].samples[profile.id], `${language}: sample ${profile.id} has no title`);
      assert.ok(messages[language].platforms[profile.platform], `${language}: platform ${profile.platform} has no name`);
    }
  }
}

test("site dictionary covers both languages and every HTML/script key", () => {
  const messages = read("site/i18n.js");
  assertDictionaries(messages);
  assertHtmlKeys(messages, "site/index.html");
  assertScriptKeys(messages, "site/app.js");
  assertScriptKeys(messages, "site/core.js");
  assertScriptKeys(messages, "site/upload.js");
  assertScriptKeys(messages, "site/detail.js");
  assertSampleCoverage(messages, "site/data/settings.json");
});

test("desktop dictionary covers both languages and every HTML/script key", () => {
  const messages = read("frontend/dist/i18n.js");
  assertDictionaries(messages);
  assertHtmlKeys(messages, "frontend/dist/index.html");
  assertScriptKeys(messages, "frontend/dist/app.js");
});
