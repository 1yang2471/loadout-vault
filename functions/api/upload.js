// POST /api/upload — validate, sanitize and store an uploaded .lvs snapshot.
//
// The stored copy is the sanitized one: only the three core files, account
// identity stripped. Gallery metadata goes into KV metadata so listing never
// has to unzip anything.

import { parseAndSanitize } from "../snapshot.js";

// KV caps one value at 25 MiB, and the sanitized archive stores files
// uncompressed, so keep a little headroom below that.
const MAX_UPLOAD = 24 * 1024 * 1024;

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" },
  });
}

// Everything the gallery needs to render a card without unzipping the stored
// archive. KV metadata is capped at 1 KB, so only compact fields go here.
export function buildMetadata(profile) {
  const metadata = {
    name: profile.title,
    region: profile.region,
    platform: profile.platform,
    platformName: profile.platformName,
    role: profile.role,
    resolution: profile.resolution,
    cfgVersion: profile.cfgVersion,
    // Gallery order is by upload time; the manifest's own timestamp is
    // preserved inside the file but is not trusted for sorting.
    createdAt: new Date().toISOString(),
    summary: JSON.stringify(profile.summary),
    dpi: profile.dpi,
    mouse: profile.mouse,
    osPointerSpeed: profile.osPointerSpeed,
    osAccel: profile.osAccel,
  };
  if (profile.desktop) metadata.desktop = profile.desktop;
  return metadata;
}

export async function onRequestPost(context) {
  const store = context.env.SNAPSHOTS;
  if (!store) return json({ error: "服务端未配置存储（缺少 KV 绑定 SNAPSHOTS）" }, 500);

  let form;
  try {
    form = await context.request.formData();
  } catch {
    return json({ error: "请求格式不正确" }, 400);
  }
  const file = form.get("file");
  if (!file || typeof file === "string") return json({ error: "请选择 .lvs 快照文件" }, 400);
  if (!file.name.toLowerCase().endsWith(".lvs")) return json({ error: "只接受 .lvs 快照文件" }, 400);
  if (file.size > MAX_UPLOAD) return json({ error: "文件超过 24MB" }, 413);

  const roleField = form.get("role");
  let result;
  try {
    result = await parseAndSanitize(new Uint8Array(await file.arrayBuffer()), {
      role: typeof roleField === "string" ? roleField : "",
    });
  } catch (err) {
    return json({ error: (err && err.message) || String(err) }, 400);
  }
  // The archive is written uncompressed, so the stored size is the sum of the
  // three core files and can exceed the upload size.
  if (result.bytes.length > MAX_UPLOAD) return json({ error: "清洗后的快照超过 24MB" }, 413);

  const id = `${Date.now().toString(36)}-${crypto.randomUUID().slice(0, 8)}`;
  try {
    await store.put(`snapshots/${id}.lvs`, result.bytes, {
      metadata: buildMetadata(result.profile),
    });
  } catch (err) {
    return json({ error: `保存失败：${(err && err.message) || err}` }, 500);
  }

  return json({ ok: true, id, profile: result.profile });
}
