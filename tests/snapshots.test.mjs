// Snapshot key ordering and id-shape tests. Kept separate from
// functions.test.mjs so each test file stays under the 20KB commit hook.
import test from "node:test";
import assert from "node:assert/strict";

import { snapshotId } from "../functions/api/upload.js";
import { onRequestGet as listSnapshots } from "../functions/api/snapshots.js";
import { onRequestGet as readSettings } from "../functions/api/settings/[id].js";
import { onRequestGet as downloadSnapshot } from "../functions/api/download/[id].js";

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
