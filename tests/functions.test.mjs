// Cloud Functions tests. Run with: node --test tests/*.test.mjs
// The fixtures are the sample snapshots committed under site/files/ — the same
// files the Go tests read, so both implementations are checked against one set.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize } from "../functions/snapshot.js";
import { buildMetadata } from "../functions/api/upload.js";
import { onRequestGet as listSnapshots } from "../functions/api/snapshots.js";
import { onRequestGet as readSettings } from "../functions/api/settings/[id].js";
import { readZip, writeZip } from "../functions/zip.js";

const here = dirname(fileURLToPath(import.meta.url));
const samplePath = (name) => join(here, "..", "site", "files", `${name}.lvs`);

async function withManifest(name, mutate) {
  const files = await readZip(new Uint8Array(await readFile(samplePath(name))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  mutate(manifest);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  return parseAndSanitize(writeZip(files));
}

const SAMPLES = [
  { name: "mid-55", mouse: 55, camera: 50, keyboard: 0, region: "国服", platformName: "艾欧尼亚", role: "中单" },
  { name: "adc-45", mouse: 45, camera: 50, keyboard: 10, region: "国际服", platformName: "韩服", role: "ADC" },
  { name: "jg-40", mouse: 40, camera: 50, keyboard: 0, region: "国际服", platformName: "台服", role: "打野" },
  { name: "top-45", mouse: 45, camera: 45, keyboard: 10, region: "国服", platformName: "黑色玫瑰", role: "上单" },
  { name: "sup-40", mouse: 40, camera: 50, keyboard: 5, region: "国服", platformName: "峡谷之巅", role: "辅助" },
];

test("sample snapshots load, sanitize and round-trip", async () => {
  for (const { name, mouse, camera, keyboard, region, platformName, role } of SAMPLES) {
    const raw = new Uint8Array(await readFile(samplePath(name)));
    const result = await parseAndSanitize(raw);
    assert.deepEqual(
      [...result.files.keys()].sort(),
      ["PersistedSettings.json", "game.cfg", "input.ini", "manifest.json"],
      `${name}: only the three core files plus the manifest`,
    );
    const reread = await readZip(result.bytes);
    assert.ok(reread.has("manifest.json"), `${name}: re-read has a manifest`);
    const manifest = JSON.parse(new TextDecoder().decode(reread.get("manifest.json")));
    assert.equal(manifest.formatVersion, 1);
    assert.equal(manifest.accountId, undefined, `${name}: accountId stripped`);
    assert.equal(manifest.accountName, undefined, `${name}: accountName stripped`);
    assert.equal(result.profile.region, region, `${name}: region`);
    assert.equal(result.profile.platformName, platformName, `${name}: platform name`);
    assert.equal(result.profile.role, role, `${name}: role`);
    assert.equal(result.profile.summary.mouseSpeed, mouse, `${name}: mouse speed ${mouse}`);
    assert.equal(result.profile.summary.cameraSpeed, camera, `${name}: camera speed`);
    assert.equal(result.profile.summary.keyboardCamera, keyboard, `${name}: keyboard camera`);
    assert.ok(result.profile.title.length > 0);
  }
});

test("display fields from an untrusted manifest are normalized", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.region = "X".repeat(80);
  manifest.cfgVersion = "v".repeat(80);
  manifest.resolution = "r".repeat(80);
  manifest.createdAt = "not-a-date";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const out = await parseAndSanitize(writeZip(files));
  assert.equal(out.profile.region, "未知区服");
  assert.equal(out.profile.cfgVersion.length, 32, "cfgVersion is capped");
  assert.equal(out.profile.resolution.length, 20, "resolution is capped");
  assert.match(out.manifest.createdAt, /^\d{4}-\d{2}-\d{2}T/, "createdAt falls back to a real timestamp");
});

test("corrupted snapshot is rejected", async () => {
  const raw = new Uint8Array(await readFile(samplePath("mid-55")));
  const broken = raw.slice();
  broken[Math.floor(broken.length / 2)] ^= 0xff;
  await assert.rejects(() => parseAndSanitize(broken), /校验失败|不是有效/);
});

test("non-zip input is rejected", async () => {
  await assert.rejects(() => parseAndSanitize(new TextEncoder().encode("not a zip")), /不是有效的 ZIP/);
});

test("snapshot missing a core file is rejected", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  files.delete("game.cfg");
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.files = manifest.files.filter((meta) => meta.name !== "game.cfg");
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /缺少核心文件/);
});

test("account identity is stripped and the name sanitized", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.accountId = "4131172136";
  manifest.accountName = "叶的事业#33827";
  manifest.name = "叶的事业#33827 副本";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const result = await parseAndSanitize(writeZip(files));
  const out = JSON.parse(new TextDecoder().decode(result.files.get("manifest.json")));
  assert.equal(out.accountId, undefined);
  assert.equal(out.accountName, undefined);
  assert.equal(out.name, "副本");
});

test("feel context survives sanitization", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.context = { dpi: 800, mouse: "G Pro X Superlight", osPointerSpeed: 12, osAccel: false };
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const result = await parseAndSanitize(writeZip(files));
  const out = JSON.parse(new TextDecoder().decode(result.files.get("manifest.json")));
  assert.deepEqual(out.context, { dpi: 800, mouse: "G Pro X Superlight", osPointerSpeed: 12, osAccel: false });
  assert.equal(result.profile.dpi, 800);
  assert.equal(result.profile.mouse, "G Pro X Superlight");
  assert.equal(result.profile.osPointerSpeed, 12);
  assert.equal(result.profile.osAccel, false);
});

test("desktop reference survives sanitization", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.context = { desktop: { width: 2560, height: 1440, refreshHz: 165, scalePercent: 125 } };
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const result = await parseAndSanitize(writeZip(files));
  const out = JSON.parse(new TextDecoder().decode(result.files.get("manifest.json")));
  assert.deepEqual(out.context.desktop, { width: 2560, height: 1440, refreshHz: 165, scalePercent: 125 });
  assert.equal(result.profile.desktopResolution, "2560x1440");
  assert.equal(result.profile.desktopRefresh, 165);
  assert.equal(result.profile.desktopScale, 125);
});

test("out-of-range desktop reference is dropped", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.context = { desktop: { width: 10, height: 10, refreshHz: 5, scalePercent: 1000 } };
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const result = await parseAndSanitize(writeZip(files));
  const out = JSON.parse(new TextDecoder().decode(result.files.get("manifest.json")));
  assert.equal(out.context, undefined);
  assert.equal(result.profile.desktopResolution, "");
});

test("partial desktop reference never fabricates a resolution", async () => {
  const cases = [
    [{ refreshHz: 165 }, "", 165, 0],
    [{ scalePercent: 125 }, "", 0, 125],
    [{ width: 2560 }, "", 0, 0],
    [{ width: 2560, height: 1440 }, "2560x1440", 0, 0],
  ];
  for (const [desktop, resolution, refresh, scale] of cases) {
    const result = await withManifest("mid-55", (manifest) => { manifest.context = { desktop }; });
    assert.equal(result.profile.desktopResolution, resolution, JSON.stringify(desktop));
    assert.equal(result.profile.desktopRefresh, refresh);
    assert.equal(result.profile.desktopScale, scale);
  }
});

test("desktop reference ranges accept real display modes", async () => {
  for (const desktop of [
    { width: 640, height: 480, refreshHz: 20, scalePercent: 50 },
    { width: 10000, height: 10000, refreshHz: 1000, scalePercent: 500 },
    { width: 3840, height: 2160, refreshHz: 24, scalePercent: 100 },
    { width: 2560, height: 1440, refreshHz: 540, scalePercent: 150 },
  ]) {
    const result = await withManifest("mid-55", (manifest) => { manifest.context = { desktop }; });
    assert.deepEqual(result.profile.desktop, desktop);
  }
  for (const desktop of [
    { width: 639, height: 480 },
    { width: 10001, height: 2160 },
    { width: 1920, height: 479 },
    { width: 1920, height: 10001 },
    { refreshHz: 19 },
    { refreshHz: 1001 },
    { scalePercent: 49 },
    { scalePercent: 501 },
    { width: "2560", height: 1440 },
    { refreshHz: "165" },
    { scalePercent: 125.5 },
    { width: [2560], height: [1440] },
  ]) {
    const result = await withManifest("mid-55", (manifest) => { manifest.context = { desktop }; });
    assert.equal(result.profile.desktop, null, JSON.stringify(desktop));
    assert.equal(result.profile.desktopResolution, "");
  }
});

test("upload metadata keeps the desktop reference under the KV limit", async () => {
  const result = await withManifest("mid-55", (manifest) => {
    manifest.name = "长".repeat(40);
    manifest.role = "中".repeat(12);
    manifest.cfgVersion = "v".repeat(32);
    manifest.context = {
      dpi: 800,
      mouse: "x".repeat(40),
      osPointerSpeed: 12,
      osAccel: false,
      desktop: { width: 2560, height: 1440, refreshHz: 165, scalePercent: 125 },
    };
  });
  const metadata = buildMetadata(result.profile);
  assert.deepEqual(metadata.desktop, { width: 2560, height: 1440, refreshHz: 165, scalePercent: 125 });
  const bytes = new TextEncoder().encode(JSON.stringify(metadata)).length;
  assert.ok(bytes < 1024, `metadata is ${bytes} bytes`);
});

test("metadata stays under 1 KB even with four-byte names and cache markers", async () => {
  const metadata = buildMetadata({
    title: "😀".repeat(40),
    region: "国服",
    platform: "HN1",
    platformName: "艾欧尼亚",
    role: "😀".repeat(12),
    resolution: "3840x2160",
    cfgVersion: "v".repeat(32),
    dpi: 32000,
    mouse: "x".repeat(40),
    osPointerSpeed: 20,
    osAccel: false,
    desktop: { width: 3840, height: 2160, refreshHz: 540, scalePercent: 200 },
    summary: {
      mouseSpeed: 100,
      cameraSpeed: 100,
      keyboardCamera: 100,
      attackMove: "左键",
      sources: { mouseSpeed: "cache", cameraSpeed: "cache", keyboardCamera: "cache", attackMove: "cache" },
    },
  });
  const bytes = new TextEncoder().encode(JSON.stringify(metadata)).length;
  assert.ok(bytes <= 1024, `metadata is ${bytes} bytes`);
  assert.equal(metadata.name, "😀".repeat(40), "the display name is never dropped");
  const summary = JSON.parse(metadata.summary);
  assert.equal(summary.sources?.attackMove, "cache", "cache markers are never dropped alone");
});

test("snapshot list returns the stored desktop reference", async () => {
  const result = await withManifest("mid-55", (manifest) => {
    manifest.context = { desktop: { width: 2560, height: 1440, refreshHz: 165, scalePercent: 125 } };
  });
  const metadata = buildMetadata(result.profile);
  const store = {
    list: async () => ({ keys: [{ name: "snapshots/test.lvs", metadata }], list_complete: true }),
  };
  const response = await listSnapshots({ env: { SNAPSHOTS: store } });
  const data = await response.json();
  assert.equal(data.snapshots.length, 1);
  assert.deepEqual(data.snapshots[0].desktop, metadata.desktop);
  assert.equal(data.snapshots[0].desktopResolution, "2560x1440");
  assert.equal(data.snapshots[0].desktopRefresh, 165);
  assert.equal(data.snapshots[0].desktopScale, 125);
});

test("settings endpoint exposes the inspectable files only", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const bytes = writeZip(files);
  const arrayBuffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength);
  const store = { get: async () => arrayBuffer };
  const response = await readSettings({ env: { SNAPSHOTS: store }, params: { id: "test-id" } });
  assert.equal(response.status, 200);
  const data = await response.json();
  assert.equal(data.settings["game.cfg"].General.GameMouseSpeed, "11");
  assert.equal(data.settings["input.ini"].GameEvents.evtSysMenu, "[Esc]");
  assert.equal(data.settings["PersistedSettings.json"], undefined);
});

test("settings endpoint rejects bad ids and missing snapshots", async () => {
  const store = { get: async () => null };
  const bad = await readSettings({ env: { SNAPSHOTS: store }, params: { id: "../x" } });
  assert.equal(bad.status, 400);
  const missing = await readSettings({ env: { SNAPSHOTS: store }, params: { id: "missing" } });
  assert.equal(missing.status, 404);
});

test("a listed extra entry is rejected instead of silently dropped", async () => {
  const extra = new TextEncoder().encode("not part of a snapshot");
  const digest = await crypto.subtle.digest("SHA-256", extra);
  const sha256 = [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.files.push({ name: "extra.txt", sha256, size: extra.length });
  files.set("extra.txt", extra);
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  await assert.rejects(() => parseAndSanitize(writeZip(files)), /不支持的文件/);
});

test("out-of-range feel context is dropped, not fatal", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.context = { dpi: 99999, mouse: "", osPointerSpeed: 99, osAccel: "yes" };
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const result = await parseAndSanitize(writeZip(files));
  const out = JSON.parse(new TextDecoder().decode(result.files.get("manifest.json")));
  assert.equal(out.context, undefined, "nothing valid was left");
  assert.equal(result.profile.dpi, 0);

  // A long mouse name is truncated rather than rejected.
  manifest.context = { mouse: "x".repeat(60) };
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const truncated = await parseAndSanitize(writeZip(files));
  assert.equal(truncated.profile.mouse.length, 40);
});

test("server platform survives sanitization with a Chinese name", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.platform = "HN10";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const result = await parseAndSanitize(writeZip(files));
  const out = JSON.parse(new TextDecoder().decode(result.files.get("manifest.json")));
  assert.equal(out.platform, "HN10");
  assert.equal(result.profile.platformName, "黑色玫瑰");

  // An unknown id is kept as a code rather than guessed.
  manifest.platform = "NA1";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  assert.equal((await parseAndSanitize(writeZip(files))).profile.platformName, "NA1");

  // Anything that is not a plain platform code is dropped.
  manifest.platform = "HN1<script>";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));
  const dropped = await parseAndSanitize(writeZip(files));
  const out2 = JSON.parse(new TextDecoder().decode(dropped.files.get("manifest.json")));
  assert.equal(out2.platform, undefined);
});

test("upload role overrides the file and is capped", async () => {
  const files = await readZip(new Uint8Array(await readFile(samplePath("mid-55"))));
  const manifest = JSON.parse(new TextDecoder().decode(files.get("manifest.json")));
  manifest.role = "旧值";
  files.set("manifest.json", new TextEncoder().encode(JSON.stringify(manifest)));

  const withRole = await parseAndSanitize(writeZip(files), { role: "打野" });
  assert.equal(withRole.profile.role, "打野");
  const out = JSON.parse(new TextDecoder().decode(withRole.files.get("manifest.json")));
  assert.equal(out.role, "打野", "sanitized file carries the chosen role");

  // No override: the file's own role is kept.
  const fromFile = await parseAndSanitize(writeZip(files), {});
  assert.equal(fromFile.profile.role, "旧值");

  // Free text is capped instead of rejected.
  const long = await parseAndSanitize(writeZip(files), { role: "很".repeat(30) });
  assert.equal(long.profile.role.length, 12);

  // Neither source: the gallery falls back to 未分类.
  const empty = await parseAndSanitize(writeZip(files), { role: "   " });
  assert.equal(empty.profile.role, "旧值");
});

test("a decompression bomb is refused before it fills memory", async () => {
  // 34MB of zeros compresses to a few KB but would expand past the 32MB cap.
  const size = 34 * 1024 * 1024;
  const zeros = new Uint8Array(size);
  const stream = new ReadableStream({
    start(controller) {
      controller.enqueue(zeros);
      controller.close();
    },
  });
  const compressed = new Uint8Array(
    await new Response(stream.pipeThrough(new CompressionStream("deflate-raw"))).arrayBuffer(),
  );
  const zip = deflateZip("bomb", size, compressed);
  await assert.rejects(() => readZip(zip), /解压后过大/);
});

// Build a zip with one deflate-compressed entry (writeZip only supports store).
function deflateZip(name, uncompressedSize, compressed) {
  const nameBytes = new TextEncoder().encode(name);
  const local = new Uint8Array(30 + nameBytes.length);
  const lv = new DataView(local.buffer);
  lv.setUint32(0, 0x04034b50, true);
  lv.setUint16(4, 20, true);
  lv.setUint16(8, 8, true);
  lv.setUint32(14, 0, true);
  lv.setUint32(18, compressed.length, true);
  lv.setUint32(22, uncompressedSize, true);
  lv.setUint16(26, nameBytes.length, true);
  local.set(nameBytes, 30);

  const cd = new Uint8Array(46 + nameBytes.length);
  const cv = new DataView(cd.buffer);
  cv.setUint32(0, 0x02014b50, true);
  cv.setUint16(4, 20, true);
  cv.setUint16(6, 20, true);
  cv.setUint16(10, 8, true);
  cv.setUint32(20, compressed.length, true);
  cv.setUint32(24, uncompressedSize, true);
  cv.setUint16(28, nameBytes.length, true);
  cv.setUint32(42, 0, true);
  cd.set(nameBytes, 46);

  const eocd = new Uint8Array(22);
  const ev = new DataView(eocd.buffer);
  ev.setUint32(0, 0x06054b50, true);
  ev.setUint16(8, 1, true);
  ev.setUint16(10, 1, true);
  ev.setUint32(12, cd.length, true);
  ev.setUint32(16, local.length + compressed.length, true);

  const parts = [local, compressed, cd, eocd];
  const out = new Uint8Array(parts.reduce((n, part) => n + part.length, 0));
  let pos = 0;
  for (const part of parts) {
    out.set(part, pos);
    pos += part.length;
  }
  return out;
}