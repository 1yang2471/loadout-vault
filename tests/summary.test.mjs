// Gallery summary tests: game.cfg wins, the PersistedSettings cache is the
// fallback, and a key missing from both stays empty (never 0 or right-click).
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize } from "../functions/snapshot.js";
import { readZip, writeZip } from "../functions/zip.js";

const here = dirname(fileURLToPath(import.meta.url));
const samplePath = (name) => join(here, "..", "site", "files", `${name}.lvs`);

async function replaceEntry(files, manifest, name, data) {
  files.set(name, data);
  const meta = manifest.files.find((entry) => entry.name === name);
  const digest = await crypto.subtle.digest("SHA-256", data);
  meta.sha256 = [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
  meta.size = data.length;
}

async function summaryWith(gameText, persistedDoc) {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode(gameText));
  await replaceEntry(files, manifest, "PersistedSettings.json", new TextEncoder().encode(JSON.stringify(persistedDoc)));
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  return (await parseAndSanitize(writeZip(files))).profile.summary;
}

test("game.cfg missing summary keys fall back to the persisted cache", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode("[General]\n"));
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const result = await parseAndSanitize(writeZip(files));
  assert.equal(result.profile.summary.mouseSpeed, 55);
  assert.equal(result.profile.summary.cameraSpeed, 50);
  assert.equal(result.profile.summary.keyboardCamera, 0);
  assert.equal(result.profile.summary.attackMove, "左键");
  assert.deepEqual(result.profile.summary.sources, {
    mouseSpeed: "cache",
    cameraSpeed: "cache",
    keyboardCamera: "cache",
    attackMove: "cache",
  });
});

test("summary keys stay empty when neither game.cfg nor the cache has them", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode("[General]\n"));
  const persisted = new TextEncoder().encode(JSON.stringify({
    files: [
      { name: "Game.cfg", sections: [{ name: "General", settings: [] }, { name: "HUD", settings: [] }] },
    ],
  }));
  await replaceEntry(files, manifest, "PersistedSettings.json", persisted);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const result = await parseAndSanitize(writeZip(files));
  assert.equal(result.profile.summary.mouseSpeed, null);
  assert.equal(result.profile.summary.cameraSpeed, null);
  assert.equal(result.profile.summary.keyboardCamera, null);
  assert.equal(result.profile.summary.attackMove, "");
  assert.equal(result.profile.summary.sources, undefined);
});

test("malformed cache entries do not hide later valid values", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode("[General]\n"));
  const persisted = new TextEncoder().encode(JSON.stringify({
    files: [
      null,
      {
        name: "Game.cfg",
        sections: [
          null,
          { name: "General", settings: [null, { name: "GameMouseSpeed", value: 13 }] },
        ],
      },
    ],
  }));
  await replaceEntry(files, manifest, "PersistedSettings.json", persisted);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const result = await parseAndSanitize(writeZip(files));
  assert.equal(result.profile.summary.mouseSpeed, 65);
  assert.deepEqual(result.profile.summary.sources, { mouseSpeed: "cache" });
});

test("game.cfg wins when both sides have a value", async () => {
  const summary = await summaryWith("[General]\nGameMouseSpeed=7\n", {
    files: [{
      name: "Game.cfg",
      sections: [{ name: "General", settings: [{ name: "GameMouseSpeed", value: 11 }] }],
    }],
  });
  assert.equal(summary.mouseSpeed, 35);
  assert.equal(summary.sources, undefined);
});

test("only scalar cache values become a setting", async () => {
  for (const [value, expected, cached] of [
    [true, "左键", true],
    [false, "右键", true],
    [[7], "", false],
    [{ evil: 1 }, "", false],
    ["yes", "", false],
  ]) {
    const summary = await summaryWith("[General]\n", {
      files: [{
        name: "Game.cfg",
        sections: [{ name: "General", settings: [{ name: "EnableLeftMouseButtonAttackMove", value }] }],
      }],
    });
    assert.equal(summary.attackMove, expected, JSON.stringify(value));
    assert.equal(summary.sources?.attackMove === "cache", cached, JSON.stringify(value));
  }
});

test("out-of-range cache values are ignored instead of clamped", async () => {
  const summary = await summaryWith("[General]\n", {
    files: [{
      name: "Game.cfg",
      sections: [{
        name: "General",
        settings: [
          { name: "DynamicCameraSpeed", value: 5 },
          { name: "GameMouseSpeed", value: 11.5 },
        ],
      }],
    }],
  });
  assert.equal(summary.cameraSpeed, null);
  assert.equal(summary.mouseSpeed, null);
  assert.equal(summary.sources, undefined);
});

test("an empty game.cfg value falls back to the cache", async () => {
  const summary = await summaryWith("[General]\nGameMouseSpeed=\n", {
    files: [{
      name: "Game.cfg",
      sections: [{ name: "General", settings: [{ name: "GameMouseSpeed", value: 11 }] }],
    }],
  });
  assert.equal(summary.mouseSpeed, 55);
  assert.equal(summary.sources?.mouseSpeed, "cache");
});

test("an unparsable game.cfg value falls back to the cache", async () => {
  const summary = await summaryWith("[General]\nDynamicCameraSpeed=abc\n", {
    files: [{
      name: "Game.cfg",
      sections: [{ name: "General", settings: [{ name: "DynamicCameraSpeed", value: 0.5 }] }],
    }],
  });
  assert.equal(summary.cameraSpeed, 50);
  assert.equal(summary.sources?.cameraSpeed, "cache");
});

test("an unknown cached attack-move value stays empty", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode("[General]\n"));
  const persisted = new TextEncoder().encode(JSON.stringify({
    files: [
      {
        name: "Game.cfg",
        sections: [{ name: "General", settings: [{ name: "EnableLeftMouseButtonAttackMove", value: "yes" }] }],
      },
    ],
  }));
  await replaceEntry(files, manifest, "PersistedSettings.json", persisted);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const result = await parseAndSanitize(writeZip(files));
  assert.equal(result.profile.summary.attackMove, "");
  assert.equal(result.profile.summary.sources, undefined);
});

test("game.cfg numeric keys reject hex, exponent, boolean and fractional text", async () => {
  const cases = [
    ["GameMouseSpeed", "0x10", 11, "mouseSpeed", 55],
    ["GameMouseSpeed", "1e1", 11, "mouseSpeed", 55],
    ["GameMouseSpeed", "true", 11, "mouseSpeed", 55],
    ["GameMouseSpeed", "11.5", 11, "mouseSpeed", 55],
    ["DynamicCameraSpeed", "5e-1", 0.8, "cameraSpeed", 80],
    ["DynamicCameraSpeed", "0x1p-1", 0.8, "cameraSpeed", 80],
  ];
  for (const [key, raw, cached, field, expected] of cases) {
    const summary = await summaryWith(`[General]\n${key}=${raw}\n`, {
      files: [{
        name: "Game.cfg",
        sections: [{ name: "General", settings: [{ name: key, value: cached }] }],
      }],
    });
    assert.equal(summary[field], expected, `${key}=${raw} falls back to the cache`);
    assert.equal(summary.sources?.[field], "cache", `${key}=${raw} is marked as cached`);
  }
});

test("a cached numeric setting rejects arrays", async () => {
  const summary = await summaryWith("[General]\n", {
    files: [{
      name: "Game.cfg",
      sections: [{ name: "General", settings: [{ name: "GameMouseSpeed", value: [7] }] }],
    }],
  });
  assert.equal(summary.mouseSpeed, null);
  assert.equal(summary.sources, undefined);
});
