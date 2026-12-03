// POST /api/upload — validate, sanitize and store an uploaded .lvs snapshot.
//
// The stored copy is the sanitized one: only the three core files, account
// identity stripped. Gallery metadata goes into R2 custom metadata so listing
// never has to unzip anything.

import { parseAndSanitize } from "../snapshot.js";

const MAX_UPLOAD = 32 * 1024 * 1024;

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" },
  });
}

export async function onRequestPost(context) {
  const bucket = context.env.SNAPSHOTS;
  if (!bucket) return json({ error: "服务端未配置存储（缺少 R2 绑定 SNAPSHOTS）" }, 500);

  let form;
  try {
    form = await context.request.formData();
  } catch {
    return json({ error: "请求格式不正确" }, 400);
  }
  const file = form.get("file");
  if (!file || typeof file === "string") return json({ error: "请选择 .lvs 快照文件" }, 400);
  if (!file.name.toLowerCase().endsWith(".lvs")) return json({ error: "只接受 .lvs 快照文件" }, 400);
  if (file.size > MAX_UPLOAD) return json({ error: "文件超过 32MB" }, 413);

  let result;
  try {
    result = await parseAndSanitize(new Uint8Array(await file.arrayBuffer()));
  } catch (err) {
    return json({ error: (err && err.message) || String(err) }, 400);
  }

  const id = `${Date.now().toString(36)}-${crypto.randomUUID().slice(0, 8)}`;
  try {
    await bucket.put(`snapshots/${id}.lvs`, result.bytes, {
      customMetadata: {
        name: result.profile.title,
        region: result.profile.region,
        role: result.profile.role,
        resolution: result.profile.resolution,
        cfgVersion: result.profile.cfgVersion,
        createdAt: result.manifest.createdAt,
        summary: JSON.stringify(result.profile.summary),
      },
    });
  } catch (err) {
    return json({ error: `保存失败：${(err && err.message) || err}` }, 500);
  }

  return json({ ok: true, id, profile: result.profile });
}