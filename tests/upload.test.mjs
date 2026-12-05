// Upload hardening tests: hostile INI sections, repeated manifest entries,
// oversized core files, and RFC3339 normalization.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize, parseSettingsFiles } from "../functions/snapshot.js";
import { buildMetadata, onRequestPost, readBodyCapped, snapshotId } from "../functions/api/upload.js";
import { hashRevokeToken } from "../functions/revoke.js";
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

test("an empty game.cfg is rejected before storage", async () => {
  const { files, manifest } = await sample();
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode("   \n"));
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /game\.cfg/);
});

test("a game.cfg without a section is rejected", async () => {
  const { files, manifest } = await sample();
  await replaceEntry(files, manifest, "game.cfg", new TextEncoder().encode("GameMouseSpeed=11\n"));
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /section/);
});

test("PersistedSettings must be a JSON object", async () => {
  const { files, manifest } = await sample();
  await replaceEntry(files, manifest, "PersistedSettings.json", new TextEncoder().encode("[]"));
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /PersistedSettings/);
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

test("upload ids sort newest-first and stay ahead of legacy keys", () => {
  const older = snapshotId(Date.parse("2026-12-05T00:00:00.000Z"));
  const newer = snapshotId(Date.parse("2026-12-05T00:01:00.000Z"));
  const shape = /^0[a-z0-9]{11}-[a-z0-9]{8}$/;
  assert.match(older, shape);
  assert.match(newer, shape);
  assert.ok(newer < older, "ascending key order lists the newer snapshot first");
  assert.ok(`snapshots/${newer}.lvs` < `snapshots/${older}.lvs`);
  assert.ok(`snapshots/${newer}.lvs` < "snapshots/m5k2p1qz-a1b2c3d4.lvs", "legacy m... keys sort last");
  // The download/settings route check must keep accepting the new ids.
  assert.match(newer, /^[a-z0-9-]+$/i);
});

test("a new upload stores the id-shaped key and returns the same id", async () => {
  const stored = [];
  const response = await onRequestPost({
    env: {
      SNAPSHOTS: {
        put: async (key, value, options) => { stored.push({ key, value, options }); },
      },
    },
    request: {
      headers: new Headers(),
      formData: async () => uploadForm(await sampleFile(), ""),
    },
  });
  assert.equal(response.status, 200);
  const data = await response.json();
  assert.match(data.id, /^0[a-z0-9]{11}-[a-z0-9]{8}$/);
  assert.ok(data.id.startsWith("0"));
  assert.equal(stored.length, 1);
  assert.equal(stored[0].key, `snapshots/${data.id}.lvs`);
  assert.ok(stored[0].key.startsWith("snapshots/0"));
  assert.match(data.revokeToken, /^[A-Za-z0-9_-]{20,}$/);
  const metadata = stored[0].options.metadata;
  assert.match(metadata.revokeHash, /^[0-9a-f]{64}$/);
  assert.notEqual(metadata.revokeHash, data.revokeToken);
  assert.equal(metadata.revokeHash, await hashRevokeToken(data.revokeToken));
  assert.ok(!JSON.stringify(metadata).includes(data.revokeToken), "the raw token is not stored");
});

test("a chunked upload without Content-Length is cut off at the cap", async () => {
  const chunk = new Uint8Array(1024 * 1024);
  let pulled = 0;
  let cancelled = false;
  const body = new ReadableStream({
    pull(controller) {
      pulled += 1;
      // Stop on its own after 30MB so a broken cap cannot hang the test.
      if (pulled > 30) controller.close();
      else controller.enqueue(chunk);
    },
    cancel() { cancelled = true; },
  });
  let parsed = false;
  const response = await onRequestPost({
    env: { SNAPSHOTS: { put: async () => {} } },
    request: {
      headers: new Headers({ "Content-Type": "multipart/form-data; boundary=x" }),
      body,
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
  assert.equal(cancelled, true, "the over-cap stream is cancelled, not drained");
  assert.ok(pulled < 30, `stopped after ${pulled} MB`);
});

test("a small chunked upload without Content-Length still parses", async () => {
  const raw = new Uint8Array(await readFile(samplePath("mid-55")));
  const form = new FormData();
  form.set("file", new Blob([raw]), "snap.lvs");
  const built = new Response(form);
  assert.equal(built.headers.get("content-length"), null, "the fixture has no Content-Length");

  const stored = [];
  const response = await onRequestPost({
    env: {
      SNAPSHOTS: {
        put: async (key, value, options) => { stored.push({ key, value, options }); },
      },
    },
    request: {
      headers: new Headers({ "Content-Type": built.headers.get("Content-Type") }),
      body: built.body,
      formData: async () => { throw new Error("formData must not run"); },
    },
  });
  assert.equal(response.status, 200);
  const data = await response.json();
  assert.equal(stored.length, 1);
  assert.equal(stored[0].key, `snapshots/${data.id}.lvs`);
  assert.ok(stored[0].key.startsWith("snapshots/0"));
});

test("readBodyCapped leaves fake requests without a body on formData", async () => {
  let parsed = false;
  const result = await readBodyCapped({
    headers: new Headers(),
    formData: async () => {
      parsed = true;
      return uploadForm(await sampleFile(), "");
    },
  }, 1024);
  assert.equal(parsed, true);
  assert.equal((await result.form.get("file")).name, "snap.lvs");
});

test("readBodyCapped rejects an oversized Content-Length without reading the body", async () => {
  let parsed = false;
  const result = await readBodyCapped({
    headers: new Headers({ "Content-Length": String(25 * 1024 * 1024) }),
    body: new Response(new Uint8Array(1)).body,
    formData: async () => {
      parsed = true;
      throw new Error("formData must not run");
    },
  }, 24 * 1024 * 1024);
  assert.equal(result.tooLarge, true);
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
