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
