// DELETE /api/snapshots/:id — remove a public snapshot with its revoke token.
//
// The token is shown once at upload. KV stores only its SHA-256, so a leaked
// list/metadata cannot be used to delete someone else's upload.

import { hashRevokeToken } from "../../revoke.js";

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
    },
  });
}

export async function onRequestDelete(context) {
  const id = context.params.id;
  if (!id || !/^[a-z0-9-]+$/i.test(id)) {
    return json({ error: "无效的快照 ID" }, 400);
  }
  const store = context.env.SNAPSHOTS;
  if (!store) {
    console.error("revoke: 缺少 KV 绑定 SNAPSHOTS");
    return json({ error: "服务端未配置存储" }, 500);
  }
  const token = (context.request.headers.get("X-Revoke-Token") || "").trim();
  if (!token || token.length > 128) {
    return json({ error: "缺少撤回码" }, 401);
  }
  const key = `snapshots/${id}.lvs`;
  let record;
  try {
    // The value is not needed; ask for a stream so the Worker does not buffer
    // the whole archive just to read its metadata.
    record = await store.getWithMetadata(key, "stream");
  } catch (err) {
    console.error(`revoke: 读取 ${id} 失败：`, (err && err.message) || err);
    return json({ error: "快照读取失败，请稍后重试" }, 500);
  }
  if (!record || record.value == null) {
    return json({ error: "快照不存在" }, 404);
  }
  const expected = record.metadata && record.metadata.revokeHash;
  if (typeof expected !== "string" || !expected) {
    return json({ error: "这份上传没有撤回码（旧版本上传）" }, 403);
  }
  const got = await hashRevokeToken(token);
  if (got !== expected) {
    return json({ error: "撤回码不正确" }, 403);
  }
  try {
    await store.delete(key);
  } catch (err) {
    console.error(`revoke: 删除 ${id} 失败：`, (err && err.message) || err);
    return json({ error: "撤回失败，请稍后重试" }, 500);
  }
  return json({ ok: true });
}