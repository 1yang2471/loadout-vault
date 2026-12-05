// Hardening regressions: ZIP edges, KV failures, Unicode, paging, cache headers.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

import { parseAndSanitize } from "../functions/snapshot.js";
import { onRequestGet as listSnapshots } from "../functions/api/snapshots.js";
import { onRequestGet as readSettings } from "../functions/api/settings/[id].js";
import {
  onRequestGet as downloadSnapshot,
  onRequestHead as headSnapshot,
} from "../functions/api/download/[id].js";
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
  await assert.rejects(() => readZip(zip), /解压后过大|快照过大|文件大小不符/);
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
// --- hardening regressions --------------------------------------------------

test("EOCD signature inside a ZIP comment is not mistaken for the real one", async () => {
  const base = writeZip(new Map([["manifest.json", new TextEncoder().encode("{}")]]));
  const comment = new Uint8Array(44);
  comment.set(new TextEncoder().encode("PK\x05\x06"), 0);
  comment.fill(0x41, 4);
  const withComment = new Uint8Array(base.length + comment.length);
  withComment.set(base, 0);
  withComment.set(comment, base.length);
  // Patch the real EOCD comment length so the buffer is a legal ZIP.
  new DataView(withComment.buffer).setUint16(base.length - 22 + 20, comment.length, true);

  const files = await readZip(withComment);
  assert.equal(new TextDecoder().decode(files.get("manifest.json")), "{}");
});

test("a deflate entry may not expand past its declared size", async () => {
  const zeros = new Uint8Array(10 * 1024 * 1024);
  const stream = new ReadableStream({
    start(controller) {
      controller.enqueue(zeros);
      controller.close();
    },
  });
  const compressed = new Uint8Array(
    await new Response(stream.pipeThrough(new CompressionStream("deflate-raw"))).arrayBuffer(),
  );
  // The directory claims one byte; the stream actually holds 10 MB.
  const zip = deflateZip("liar", 1, compressed);
  await assert.rejects(() => readZip(zip), /文件大小不符|解压后过大|快照过大/);
});

test("corrupt deflate data surfaces a readable error", async () => {
  const zip = deflateZip("broken", 10, new Uint8Array([0xff, 0xff, 0xff, 0xff]));
  await assert.rejects(() => readZip(zip), (err) => {
    assert.ok(err instanceof Error);
    assert.match(err.message, /快照解压失败/);
    return true;
  });
});

test("writeZip writes a valid DOS date and keeps contents intact", async () => {
  const zip = writeZip(new Map([["a.txt", new TextEncoder().encode("hello")]]));
  const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength);
  assert.equal(view.getUint16(10, true), 0, "local mod time");
  const date = view.getUint16(12, true);
  assert.equal(((date >> 9) & 0x7f) + 1980, 1980, "year");
  assert.equal((date >> 5) & 0x0f, 1, "month is 1-based");
  assert.equal(date & 0x1f, 1, "day is 1-based");

  const central = view.getUint32(zip.length - 22 + 16, true);
  assert.equal(view.getUint16(central + 12, true), 0, "central mod time");
  assert.equal(view.getUint16(central + 14, true), date, "central mod date");

  // readZip verifies the CRC, so a timestamp change that damaged the content
  // would fail here.
  const reread = await readZip(zip);
  assert.equal(new TextDecoder().decode(reread.get("a.txt")), "hello");
});

test("feel context only accepts real integers", async () => {
  for (const dpi of [true, "800", [800], 800.5, "0x320"]) {
    const result = await withManifest("mid-55", (manifest) => { manifest.context = { dpi }; });
    assert.equal(result.profile.dpi, 0, JSON.stringify(dpi));
  }
  for (const speed of [true, "12", [12], 12.5]) {
    const result = await withManifest("mid-55", (manifest) => { manifest.context = { osPointerSpeed: speed }; });
    assert.equal(result.profile.osPointerSpeed, 0, JSON.stringify(speed));
  }
  const valid = await withManifest("mid-55", (manifest) => {
    manifest.context = { dpi: 800, osPointerSpeed: 12 };
  });
  assert.equal(valid.profile.dpi, 800);
  assert.equal(valid.profile.osPointerSpeed, 12);
});

test("unicode format characters are stripped and text is NFC-normalized", async () => {
  const result = await withManifest("mid-55", (manifest) => {
    manifest.role = "e\u0301";
    manifest.context = { mouse: "GP\u200b\u200d \u202eX\u2066Y\ufeff\u2028Z" };
  });
  assert.equal(result.profile.role, "\u00e9", "decomposed text is normalized");
  assert.equal(result.profile.mouse, "GP XYZ", "zero-width, bidi and separators are removed");

  const bidi = await withManifest("mid-55", (manifest) => {
    manifest.role = "\u202e中\u200b单\u2029";
  });
  assert.equal(bidi.profile.role, "中单");
});

test("snapshot list paginates and refuses malformed metadata fields", async () => {
  const calls = [];
  const store = {
    list: async (options) => {
      calls.push(options);
      return {
        keys: [
          {
            name: "snapshots/bad.lvs",
            metadata: {
              name: 123, region: null, platform: {}, platformName: ["x"], role: 7,
              resolution: false, cfgVersion: 1, createdAt: 12345, summary: 42,
              dpi: "800", mouse: 3, osPointerSpeed: 12.5, osAccel: "yes", desktop: [1, 2],
            },
          },
          {
            name: "snapshots/good.lvs",
            metadata: {
              name: "好",
              region: "TENCENT",
              platform: "HN1",
              platformName: "艾欧尼亚",
              role: "中单",
              resolution: "1920x1080",
              cfgVersion: "1",
              createdAt: "2026-12-01T00:00:00.000Z",
              summary: JSON.stringify({ mouseSpeed: 50 }),
              dpi: 800,
              mouse: "m",
              osPointerSpeed: 12,
              osAccel: false,
              desktop: { width: 2560, height: 1440, refreshHz: "165", scalePercent: 125 },
            },
          },
          { name: "snapshots/not-a-zip.txt", metadata: {} },
        ],
        list_complete: false,
        cursor: "next-page",
      };
    },
  };
  const cursorEnvelope = (kvCursor) =>
    "v1." + Buffer.from(JSON.stringify({ c: kvCursor, p: "snapshots/" }), "utf8").toString("base64url");
  const response = await listSnapshots({
    env: { SNAPSHOTS: store },
    request: { url: `https://example.test/api/snapshots?limit=2&cursor=${cursorEnvelope("abc")}` },
  });
  assert.equal(response.status, 200);
  assert.equal(response.headers.get("x-content-type-options"), "nosniff");
  const data = await response.json();
  assert.deepEqual(calls[0], { prefix: "snapshots/", limit: 2, cursor: "abc" });
  assert.equal(data.nextCursor, cursorEnvelope("next-page"));
  assert.equal(data.snapshots.length, 2, "non-.lvs keys are skipped");

  const bad = data.snapshots.find((item) => item.id === "bad");
  assert.equal(bad.title, "");
  assert.equal(bad.region, "");
  assert.equal(bad.createdAt, "");
  assert.deepEqual(bad.summary, {}, "only a JSON string is parsed");
  assert.equal(bad.dpi, 0);
  assert.equal(bad.osPointerSpeed, 0);
  assert.equal(bad.mouse, "");
  assert.equal(bad.osAccel, null);
  assert.equal(bad.desktop, null, "an array is not a desktop object");

  const good = data.snapshots.find((item) => item.id === "good");
  assert.equal(good.desktopResolution, "2560x1440");
  assert.equal(good.desktopRefresh, 0, "a string refreshHz is ignored");
  assert.equal(good.desktopScale, 125);
  assert.deepEqual(good.summary, { mouseSpeed: 50 });
});

test("snapshot list defaults to limit 100 and clamps oversized limits to 1000", async () => {
  const seen = [];
  const store = {
    list: async (options) => {
      seen.push(options);
      return { keys: [], list_complete: true };
    },
  };
  const first = await listSnapshots({ env: { SNAPSHOTS: store } });
  assert.equal((await first.json()).nextCursor, null);
  assert.equal(seen[0].limit, 100);
  assert.equal(seen[0].cursor, undefined);

  await listSnapshots({
    env: { SNAPSHOTS: store },
    request: { url: "https://example.test/api/snapshots?limit=9999" },
  });
  assert.equal(seen[1].limit, 1000);
});

test("download HEAD matches GET length and carries nosniff", async () => {
  const bytes = writeZip(new Map([["a.txt", new TextEncoder().encode("hello")]]));
  const arrayBuffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength);
  const store = { get: async () => arrayBuffer };

  const head = await headSnapshot({ env: { SNAPSHOTS: store }, params: { id: "test-id" } });
  assert.equal(head.status, 200);
  assert.equal(head.headers.get("content-length"), String(bytes.length));
  assert.equal(head.headers.get("x-content-type-options"), "nosniff");
  assert.equal(head.body, null);

  const get = await downloadSnapshot({ env: { SNAPSHOTS: store }, params: { id: "test-id" } });
  assert.equal(get.status, 200);
  assert.equal(get.headers.get("content-length"), String(bytes.length));
  assert.deepEqual(new Uint8Array(await get.arrayBuffer()), bytes);

  const bad = await headSnapshot({ env: { SNAPSHOTS: store }, params: { id: "../x" } });
  assert.equal(bad.status, 400);
  assert.equal(bad.body, null);
  assert.equal(bad.headers.get("x-content-type-options"), "nosniff");
});

test("settings responses are cacheable and honor If-None-Match", async () => {
  const bytes = writeZip(new Map([
    ["game.cfg", new TextEncoder().encode("[General]\nGameMouseSpeed=11\n")],
  ]));
  const arrayBuffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength);
  const store = { get: async () => arrayBuffer };

  const first = await readSettings({ env: { SNAPSHOTS: store }, params: { id: "test-id" } });
  assert.equal(first.status, 200);
  assert.equal(first.headers.get("cache-control"), "public, max-age=60");
  assert.equal(first.headers.get("x-content-type-options"), "nosniff");
  const etag = first.headers.get("etag");
  assert.ok(etag);
  await first.json();

  const second = await readSettings({
    env: { SNAPSHOTS: store },
    params: { id: "test-id" },
    request: { headers: new Headers({ "If-None-Match": etag }) },
  });
  assert.equal(second.status, 304);
  assert.equal(second.body, null);
  assert.equal(second.headers.get("etag"), etag);
  assert.equal(second.headers.get("cache-control"), "public, max-age=60");
});

test("KV failures return readable 500s and are logged", async () => {
  const logs = [];
  const original = console.error;
  console.error = (...args) => { logs.push(args.join(" ")); };
  try {
    const list = await listSnapshots({
      env: { SNAPSHOTS: { list: async () => { throw new Error("kv down"); } } },
      request: { url: "https://example.test/api/snapshots" },
    });
    assert.equal(list.status, 500);
    assert.equal(list.headers.get("x-content-type-options"), "nosniff");
    assert.match((await list.json()).error, /列表暂时不可用/);

    const get = await downloadSnapshot({
      env: { SNAPSHOTS: { get: async () => { throw new Error("kv down"); } } },
      params: { id: "abc" },
    });
    assert.equal(get.status, 500);
    assert.equal(get.headers.get("x-content-type-options"), "nosniff");
    assert.match(await get.text(), /读取失败/);

    const settings = await readSettings({
      env: { SNAPSHOTS: { get: async () => { throw new Error("kv down"); } } },
      params: { id: "abc" },
    });
    assert.equal(settings.status, 500);
    assert.equal(settings.headers.get("x-content-type-options"), "nosniff");
    assert.match((await settings.json()).error, /读取失败/);
  } finally {
    console.error = original;
  }
  assert.equal(logs.length, 3, "each failure is logged once");
});
