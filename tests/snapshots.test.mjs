// Snapshot key ordering and id-shape tests. Kept separate from
// functions.test.mjs so each test file stays under the 20KB commit hook.
import test from "node:test";
import assert from "node:assert/strict";

import { snapshotId } from "../functions/api/upload.js";
import { onRequestGet as listSnapshots } from "../functions/api/snapshots.js";
import { onRequestGet as readSettings } from "../functions/api/settings/[id].js";
import { onRequestGet as downloadSnapshot } from "../functions/api/download/[id].js";

// Mirrors the v1 cursor envelope issued by snapshots.js (base64url, no padding).
function envelopeCursor(kvCursor, prefix = "snapshots/") {
  const json = JSON.stringify({ c: kvCursor, p: prefix });
  return "v1." + Buffer.from(json, "utf8").toString("base64url");
}

test("new snapshot keys page newest-first and legacy keys stay listed", async () => {
  const newer = snapshotId(Date.parse("2026-12-05T00:00:00.000Z"));
  const older = snapshotId(Date.parse("2026-12-01T00:00:00.000Z"));
  const entries = [
    { name: "snapshots/m5k2p1qz-a1b2c3d4.lvs", metadata: { name: "旧快照", createdAt: "2026-11-01T00:00:00.000Z" } },
    { name: `snapshots/${newer}.lvs`, metadata: { name: "新快照", createdAt: "2026-12-05T00:00:00.000Z" } },
    { name: `snapshots/${older}.lvs`, metadata: { name: "中间", createdAt: "2026-12-01T00:00:00.000Z" } },
  ];
  // KV lists keys in ascending lexicographic order; page with real cursors.
  const sorted = [...entries].sort((a, b) => (a.name < b.name ? -1 : 1));
  const store = {
    list: async ({ prefix = "", limit = 1000, cursor } = {}) => {
      const matching = sorted.filter((entry) => entry.name.startsWith(prefix));
      const start = cursor ? matching.findIndex((entry) => entry.name === cursor) + 1 : 0;
      const page = matching.slice(start, start + limit);
      const complete = start + limit >= matching.length;
      return {
        keys: page.map((entry) => ({ name: entry.name, metadata: entry.metadata })),
        list_complete: complete,
        cursor: complete ? undefined : page[page.length - 1].name,
      };
    },
  };

  const ids = [];
  let cursor = "";
  for (let page = 0; page < 5; page += 1) {
    const url = new URL("https://example.test/api/snapshots");
    url.searchParams.set("limit", "1");
    if (cursor) url.searchParams.set("cursor", cursor);
    const response = await listSnapshots({ env: { SNAPSHOTS: store }, request: { url: url.toString() } });
    assert.equal(response.status, 200);
    const data = await response.json();
    assert.ok(Array.isArray(data.snapshots), "the {snapshots, nextCursor} shape is kept");
    ids.push(...data.snapshots.map((item) => item.id));
    cursor = data.nextCursor || "";
    if (!cursor) break;
  }
  assert.equal(ids[0], newer, "the first KV page holds the newest upload");
  assert.ok(ids.includes(older));
  assert.ok(ids.includes("m5k2p1qz-a1b2c3d4"), "legacy keys are still listed");
});

test("bare or malformed cursors are rejected with 400 before store.list", async () => {
  const calls = [];
  const store = {
    list: async () => {
      calls.push("list");
      return { keys: [], list_complete: true };
    },
  };
  const badTokens = [
    "snapshots/m5k2p1qz-a1b2c3d4.lvs", // legacy bare KV cursor
    "v1.not$base64", // invalid base64url alphabet
    "v1." + Buffer.from("not json", "utf8").toString("base64url"), // invalid JSON
    envelopeCursor(undefined), // JSON without the required c field
  ];
  for (const cursor of badTokens) {
    const url = new URL("https://example.test/api/snapshots");
    url.searchParams.set("cursor", cursor);
    const response = await listSnapshots({ env: { SNAPSHOTS: store }, request: { url: url.toString() } });
    assert.equal(response.status, 400, `rejected ${cursor}`);
    assert.deepEqual(await response.json(), { error: "分页游标无效，请从第一页重新加载" });
  }
  assert.deepEqual(calls, [], "store.list is never called for an undecodable cursor");
});

test("an envelope for another prefix is rejected with 400 before store.list", async () => {
  const calls = [];
  const store = {
    list: async () => {
      calls.push("list");
      return { keys: [], list_complete: true };
    },
  };
  const url = new URL("https://example.test/api/snapshots");
  url.searchParams.set("cursor", envelopeCursor("snapshots/m5k2p1qz-a1b2c3d4.lvs", "other/"));
  const response = await listSnapshots({ env: { SNAPSHOTS: store }, request: { url: url.toString() } });
  assert.equal(response.status, 400);
  assert.deepEqual(await response.json(), { error: "分页游标无效，请从第一页重新加载" });
  assert.deepEqual(calls, []);
});

test("a valid envelope plus a KV failure returns 500, not 400", async () => {
  let received;
  const store = {
    list: async ({ cursor } = {}) => {
      received = cursor;
      throw new Error("KV unavailable");
    },
  };
  const url = new URL("https://example.test/api/snapshots");
  url.searchParams.set("cursor", envelopeCursor("snapshots/m5k2p1qz-a1b2c3d4.lvs"));
  const response = await listSnapshots({ env: { SNAPSHOTS: store }, request: { url: url.toString() } });
  assert.equal(received, "snapshots/m5k2p1qz-a1b2c3d4.lvs", "the envelope decodes to the raw KV cursor");
  assert.equal(response.status, 500);
  assert.deepEqual(await response.json(), { error: "列表暂时不可用，请稍后重试" });
});

test("an envelope round-trips a non-ASCII KV cursor", async () => {
  let raw = "";
  const store = {
    list: async ({ cursor } = {}) => {
      if (cursor) raw = cursor;
      return { keys: [], list_complete: false, cursor: "游标-中文/42" };
    },
  };
  const first = await listSnapshots({
    env: { SNAPSHOTS: store },
    request: { url: "https://example.test/api/snapshots" },
  });
  assert.equal(first.status, 200);
  const encoded = (await first.json()).nextCursor;
  assert.ok(encoded.startsWith("v1."), "the next cursor is an envelope");
  const url = new URL("https://example.test/api/snapshots");
  url.searchParams.set("cursor", encoded);
  const second = await listSnapshots({ env: { SNAPSHOTS: store }, request: { url: url.toString() } });
  assert.equal(second.status, 200);
  assert.equal(raw, "游标-中文/42", "the envelope decodes back to the exact KV cursor");
  await second.json();
});

test("download and settings accept both new and legacy id shapes", async () => {
  const store = { get: async () => null };
  for (const id of [snapshotId(), "m5k2p1qz-a1b2c3d4"]) {
    const download = await downloadSnapshot({ env: { SNAPSHOTS: store }, params: { id } });
    assert.equal(download.status, 404, `download accepted ${id}`);
    await download.text();
    const settings = await readSettings({ env: { SNAPSHOTS: store }, params: { id } });
    assert.equal(settings.status, 404, `settings accepted ${id}`);
    await settings.json();
  }
});
