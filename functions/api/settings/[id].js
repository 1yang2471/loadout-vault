// GET /api/settings/:id — read-only key/value view of a stored snapshot.
//
// The gallery needs this to show keybinds/HUD before a player downloads a
// stranger's .lvs. Only game.cfg and input.ini are exposed; the archive is
// already sanitized on upload (no account identity, three core files only).

import { parseSettingsFiles } from "../../snapshot.js";
import { readZip } from "../../zip.js";

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" },
  });
}

export async function onRequestGet(context) {
  const id = context.params.id;
  if (!id || !/^[a-z0-9-]+$/i.test(id)) {
    return json({ error: "无效的快照 ID" }, 400);
  }
  const store = context.env.SNAPSHOTS;
  if (!store) return json({ error: "服务端未配置存储" }, 500);

  const bytes = await store.get(`snapshots/${id}.lvs`, "arrayBuffer");
  if (!bytes) return json({ error: "快照不存在" }, 404);

  try {
    const files = await readZip(new Uint8Array(bytes));
    return json({ settings: parseSettingsFiles(files) });
  } catch {
    return json({ error: "快照读取失败" }, 500);
  }
}
