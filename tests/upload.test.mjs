// Upload hardening tests: hostile INI sections, repeated manifest entries,
// oversized core files, and RFC3339 normalization.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize, parseSettingsFiles } from "../functions/snapshot.js";
import { readZip, writeZip } from "../functions/zip.js";

const here = dirname(fileURLToPath(import.meta.url));
const samplePath = (name) => join(here, "..", "site", "files", `${name}.lvs`);

async function sample() {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  return { files, manifest };
}

async function replaceEntry(files, manifest, name, data) {
  files.set(name, data);
  const meta = manifest.files.find((entry) => entry.name === name);
  const digest = await crypto.subtle.digest("SHA-256", data);
  meta.sha256 = [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
  meta.size = data.length;
}

test("a __proto__ INI section cannot pollute Object.prototype", async () => {
  const { files, manifest } = await sample();
  const game = new TextEncoder().encode("[__proto__]\npollutedByIni=yes\n[General]\nGameMouseSpeed=11\n");
  await replaceEntry(files, manifest, "game.cfg", game);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const result = await parseAndSanitize(writeZip(files));
  assert.equal({}.pollutedByIni, undefined, "Object.prototype was polluted");
  const settings = parseSettingsFiles(result.files);
  assert.equal(settings["game.cfg"].General.GameMouseSpeed, "11");
  assert.equal(settings["game.cfg"]["__proto__"].pollutedByIni, "yes");
});

test("repeated manifest entries are rejected before hashing", async () => {
  const { files, manifest } = await sample();
  const real = manifest.files.find((entry) => entry.name === "game.cfg");
  manifest.files = [real, ...Array.from({ length: 1999 }, () => ({ ...real }))];
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /重复列出/);
});

test("a core file over 1MB is rejected", async () => {
  const { files, manifest } = await sample();
  const big = new TextEncoder().encode("[General]\n" + "x".repeat(1024 * 1024));
  await replaceEntry(files, manifest, "game.cfg", big);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /超过 1MB/);
});

test("createdAt is normalized to RFC3339 for Go imports", async () => {
  const { files, manifest } = await sample();
  manifest.createdAt = "2026-12-04";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const result = await parseAndSanitize(writeZip(files));
  assert.equal(result.manifest.createdAt, new Date("2026-12-04").toISOString());
});

test("an oversized role is capped by the sanitizer", async () => {
  const result = await parseAndSanitize(
    new Uint8Array(await readFile(samplePath("mid-55"))),
    { role: "x".repeat(10000) },
  );
  assert.ok([...result.manifest.role].length <= 12);
});
