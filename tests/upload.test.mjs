// Upload hardening tests: hostile INI sections, repeated manifest entries,
// oversized core files, and RFC3339 normalization.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize, parseSettingsFiles } from "../functions/snapshot.js";
import { buildMetadata, onRequestPost } from "../functions/api/upload.js";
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

function uploadForm(file, role) {
  return { get: (key) => (key === "file" ? file : key === "role" ? role : null) };
}

async function sampleFile() {
  const raw = new Uint8Array(await readFile(samplePath("mid-55")));
  return {
    name: "snap.lvs",
    size: raw.length,
    arrayBuffer: async () => raw.buffer.slice(raw.byteOffset, raw.byteOffset + raw.byteLength),
  };
}

test("upload rejects an oversized Content-Length before parsing the form", async () => {
  let parsed = false;
  const response = await onRequestPost({
    env: { SNAPSHOTS: { put: async () => {} } },
    request: {
      headers: new Headers({ "Content-Length": String(25 * 1024 * 1024) }),
      formData: async () => {
        parsed = true;
        throw new Error("formData must not run");
      },
    },
  });
  assert.equal(response.status, 413);
  assert.equal(response.headers.get("x-content-type-options"), "nosniff");
  assert.match((await response.json()).error, /24MB/);
  assert.equal(parsed, false);
});

test("a cross-site form post is rejected before the body is parsed", async () => {
  let parsed = false;
  const response = await onRequestPost({
    env: { SNAPSHOTS: { put: async () => {} } },
    request: {
      headers: new Headers({ "Sec-Fetch-Site": "cross-site" }),
      formData: async () => {
        parsed = true;
        throw new Error("formData must not run");
      },
    },
  });
  assert.equal(response.status, 403);
  assert.equal(parsed, false);
  assert.match((await response.json()).error, /跨站/);
});

test("an overlong upload role is dropped and the file role wins", async () => {
  const stored = [];
  const response = await onRequestPost({
    env: {
      SNAPSHOTS: {
        put: async (key, value, options) => { stored.push({ key, value, options }); },
      },
    },
    request: {
      headers: new Headers(),
      formData: async () => uploadForm(await sampleFile(), "x".repeat(65)),
    },
  });
  assert.equal(response.status, 200);
  const data = await response.json();
  assert.equal(data.profile.role, "中单");
  assert.equal(stored.length, 1);
  assert.equal(stored[0].options.metadata.role, "中单");
});

test("a KV put failure returns a readable error and is logged", async () => {
  const logs = [];
  const original = console.error;
  console.error = (...args) => { logs.push(args.join(" ")); };
  try {
    const response = await onRequestPost({
      env: { SNAPSHOTS: { put: async () => { throw new Error("quota"); } } },
      request: {
        headers: new Headers(),
        formData: async () => uploadForm(await sampleFile(), ""),
      },
    });
    assert.equal(response.status, 500);
    assert.equal(response.headers.get("x-content-type-options"), "nosniff");
    assert.equal((await response.json()).error, "保存失败，请稍后重试");
  } finally {
    console.error = original;
  }
  assert.equal(logs.length, 1);
});

test("metadata trimming drops the summary whole, never the sources alone", () => {
  const metadata = buildMetadata({
    title: "名字",
    region: "国服",
    platform: "HN1",
    platformName: "艾欧尼亚",
    role: "中单",
    resolution: "1920x1080",
    cfgVersion: "1.0",
    dpi: 800,
    mouse: "m",
    osPointerSpeed: 12,
    osAccel: false,
    // Force the summary itself over the KV limit: optional fields cannot save it.
    summary: { mouseSpeed: 55, attackMove: "x".repeat(5000), sources: { mouseSpeed: "cache" } },
  });
  const bytes = new TextEncoder().encode(JSON.stringify(metadata)).length;
  assert.ok(bytes <= 1024, `metadata is ${bytes} bytes`);
  assert.equal(metadata.summary, "{}", "cached values are not kept without their sources");
  assert.deepEqual(JSON.parse(metadata.summary), {});
  assert.equal(metadata.sources, undefined);
});
