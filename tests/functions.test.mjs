// Cloud Functions tests. Run with: node --test tests/
// The fixtures are the sample snapshots committed under site/files/ — the same
// files the Go tests read, so both implementations are checked against one set.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize } from "../functions/snapshot.js";
import { readZip, writeZip } from "../functions/zip.js";

const here = dirname(fileURLToPath(import.meta.url));
const samplePath = (name) => join(here, "..", "site", "files", `${name}.lvs`);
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