// GET /api/settings/:id — read-only key/value view of a stored snapshot.
//
// The gallery needs this to show keybinds/HUD before a player downloads a
// stranger's .lvs. Only game.cfg and input.ini are exposed; the archive is
// already sanitized on upload (no account identity, three core files only).

import { parseSettingsFiles } from "../../snapshot.js";
import { readZip } from "../../zip.js";

function json(body, status = 200, extraHeaders = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
      ...extraHeaders,
    },
  });
}

async function sha256Hex(bytes) {
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

function etagMatches(header, etag) {
  if (!header) return false;
  return header.split(",").some((tag) => {
    const value = tag.trim();
    return value === "*" || value === etag || value === `W/${etag}`;
  });
}

export async function onRequestGet(context) {
  const id = context.params.id;
  if (!id || !/^[a-z0-9-]+$/i.test(id)) {
    return json({ error: "无效的快照 ID" }, 400);
  }
  const store = context.env.SNAPSHOTS;
  if (!store) {
    console.error("settings: 缺少 KV 绑定 SNAPSHOTS");
    return json({ error: "服务端未配置存储" }, 500);
  }

  let bytes;
  try {
    bytes = await store.get(`snapshots/${id}.lvs`, "arrayBuffer");
  } catch (err) {
    console.error(`settings: 读取 ${id} 失败：`, (err && err.message) || err);
    return json({ error: "快照读取失败，请稍后重试" }, 500);
  }
  if (!bytes) return json({ error: "快照不存在" }, 404);

  // The archive for a given id never changes, so the content hash is a stable
  // ETag. A good chunk of gallery traffic can then skip unzip + INI parsing.
  const etag = `"${await sha256Hex(new Uint8Array(bytes))}"`;
  const cacheHeaders = { ETag: etag, "Cache-Control": "public, max-age=60" };
  if (etagMatches(context.request?.headers.get("If-None-Match"), etag)) {
    return new Response(null, {
      status: 304,
      headers: { ...cacheHeaders, "X-Content-Type-Options": "nosniff" },
    });
  }

  try {
    const files = await readZip(new Uint8Array(bytes));
    return json({ settings: parseSettingsFiles(files) }, 200, cacheHeaders);
  } catch (err) {
    console.error(`settings: 解析 ${id} 失败：`, (err && err.message) || err);
    return json({ error: "快照读取失败" }, 500);
  }
}
