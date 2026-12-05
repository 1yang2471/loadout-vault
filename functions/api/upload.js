// POST /api/upload — validate, sanitize and store an uploaded .lvs snapshot.
//
// The stored copy is the sanitized one: only the three core files, account
// identity stripped. Gallery metadata goes into KV metadata so listing never
// has to unzip anything.

import { parseAndSanitize } from "../snapshot.js";
import { issueRevokeToken } from "../revoke.js";

// KV caps one value at 25 MiB, and the sanitized archive stores files
// uncompressed, so keep a little headroom below that.
const MAX_UPLOAD = 24 * 1024 * 1024;
// Multipart framing (boundary, field headers) rides along with the file.
const MAX_FORM_OVERHEAD = 64 * 1024;
const MAX_BODY = MAX_UPLOAD + MAX_FORM_OVERHEAD;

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

const MAX_METADATA_BYTES = 1024;

function metadataBytes(metadata) {
  return new TextEncoder().encode(JSON.stringify(metadata)).length;
}

// Everything the gallery needs to render a card without unzipping the stored
// archive. KV metadata is capped at 1 KB, so optional fields are dropped in
// priority order if a long name plus the cache markers would overflow it.
export function buildMetadata(profile, revokeHash) {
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
    // The raw token was returned once to the uploader; only its hash lives
    // here. The list endpoint picks named fields and never exposes this.
    revokeHash,
  };
  if (profile.desktop) metadata.desktop = profile.desktop;
  // Trim optional fields first. Only if the summary itself keeps the metadata
  // over the limit do we drop it wholesale: deleting just `sources` would leave
  // cache-derived values looking like values read from game.cfg.
  for (const key of ["desktop", "dpi", "mouse", "osPointerSpeed", "osAccel", "cfgVersion", "resolution"]) {
    if (metadataBytes(metadata) <= MAX_METADATA_BYTES) break;
    delete metadata[key];
  }
  if (metadataBytes(metadata) > MAX_METADATA_BYTES) metadata.summary = "{}";
  return metadata;
}

// Read and parse a multipart body with a hard byte cap. Never trust the
// Content-Length alone: a small/absent header with a chunked body must still
// be counted. The counter sits in a TransformStream, so the body is parsed in
// one pass instead of being copied into chunks + a second buffer first.
export async function readBodyCapped(request, limit) {
  const header = request.headers.get("Content-Length");
  if (header !== null && /^\d+$/.test(header) && Number(header) > limit) {
    return { tooLarge: true };
  }
  // Test fakes and bodyless requests have no stream to read.
  if (!request.body) return { form: await request.formData() };

  let total = 0;
  const counter = new TransformStream({
    transform(chunk, controller) {
      total += chunk.byteLength;
      if (total > limit) {
        controller.error(new Error("BODY_TOO_LARGE"));
        return;
      }
      controller.enqueue(chunk);
    },
  });
  const contentType = request.headers.get("Content-Type") || "";
  try {
    const form = await new Response(request.body.pipeThrough(counter), {
      headers: { "Content-Type": contentType },
    }).formData();
    return { form };
  } catch (err) {
    if (err && String(err.message || err).includes("BODY_TOO_LARGE")) {
      return { tooLarge: true };
    }
    throw err;
  }
}

// KV lists keys in ascending order, so the key itself must sort newest-first.
// `MAX_SAFE_INTEGER - now` grows as the timestamp shrinks; base36 at a fixed
// 11-character width keeps that order stable. The leading "0" puts new keys
// ahead of the legacy `m...` (plain Date.now) keys, which stay readable.
const TIMESTAMP_WIDTH = 11;

export function snapshotId(now = Date.now()) {
  const inverted = (Number.MAX_SAFE_INTEGER - now).toString(36).padStart(TIMESTAMP_WIDTH, "0");
  return `0${inverted}-${crypto.randomUUID().slice(0, 8)}`;
}

export async function onRequestPost(context) {
  const store = context.env.SNAPSHOTS;
  if (!store) {
    console.error("upload: 缺少 KV 绑定 SNAPSHOTS");
    return json({ error: "服务端未配置存储（缺少 KV 绑定 SNAPSHOTS）" }, 500);
  }

  // A third-party page can submit a multipart form cross-origin without a
  // preflight. Browsers label that Sec-Fetch-Site: cross-site; direct API use
  // (curl, tests) sends no header and stays allowed.
  const site = context.request.headers.get("Sec-Fetch-Site");
  if (site && site !== "same-origin" && site !== "none") {
    return json({ error: "不允许跨站上传" }, 403);
  }

  // Reject an oversized body before formData() buffers all of it, including
  // chunked requests that carry no Content-Length; the file size check below
  // only runs after the multipart parser has already run.
  let parsed;
  try {
    parsed = await readBodyCapped(context.request, MAX_BODY);
  } catch (err) {
    console.error("upload: multipart 解析失败：", (err && err.message) || err);
    return json({ error: "请求格式不正确" }, 400);
  }
  if (parsed.tooLarge) return json({ error: "文件超过 24MB" }, 413);

  const form = parsed.form;
  const file = form.get("file");
  if (!file || typeof file === "string") return json({ error: "请选择 .lvs 快照文件" }, 400);
  if (!file.name.toLowerCase().endsWith(".lvs")) return json({ error: "只接受 .lvs 快照文件" }, 400);
  if (file.size > MAX_UPLOAD) return json({ error: "文件超过 24MB" }, 413);

  const roleField = form.get("role");
  const role = typeof roleField === "string" && roleField.length <= 64 ? roleField : "";
  let result;
  try {
    result = await parseAndSanitize(new Uint8Array(await file.arrayBuffer()), { role });
  } catch (err) {
    console.error("upload: 快照校验失败：", (err && err.message) || err);
    return json({ error: (err && err.message) || String(err) }, 400);
  }
  // The archive is written uncompressed, so the stored size is the sum of the
  // three core files and can exceed the upload size.
  if (result.bytes.length > MAX_UPLOAD) return json({ error: "清洗后的快照超过 24MB" }, 413);

  const id = snapshotId();
  const revoke = await issueRevokeToken();
  try {
    await store.put(`snapshots/${id}.lvs`, result.bytes, {
      metadata: buildMetadata(result.profile, revoke.hash),
    });
  } catch (err) {
    console.error(`upload: 保存 ${id} 失败：`, (err && err.message) || err);
    return json({ error: "保存失败，请稍后重试" }, 500);
  }

  return json({ ok: true, id, profile: result.profile, revokeToken: revoke.token });
}
