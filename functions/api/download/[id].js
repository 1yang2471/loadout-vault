// GET/HEAD /api/download/:id — stream a stored .lvs snapshot.

function error(message, status, includeBody) {
  return new Response(includeBody ? message : null, {
    status,
    headers: {
      "Content-Type": "text/plain; charset=utf-8",
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
    },
  });
}

async function respond(context, includeBody) {
  const id = context.params.id;
  if (!id || !/^[a-z0-9-]+$/i.test(id)) {
    return error("无效的快照 ID", 400, includeBody);
  }
  const store = context.env.SNAPSHOTS;
  if (!store) {
    console.error("download: 缺少 KV 绑定 SNAPSHOTS");
    return error("服务端未配置存储", 500, includeBody);
  }

  let bytes;
  try {
    bytes = await store.get(`snapshots/${id}.lvs`, "arrayBuffer");
  } catch (err) {
    console.error(`download: 读取 ${id} 失败：`, (err && err.message) || err);
    return error("快照读取失败，请稍后重试", 500, includeBody);
  }
  if (!bytes) return error("快照不存在", 404, includeBody);

  const headers = new Headers();
  headers.set("Content-Type", "application/zip");
  // HEAD must advertise the same length as GET; the runtime body is empty but
  // the header is what clients inspect before downloading.
  headers.set("Content-Length", String(bytes.byteLength));
  headers.set("Content-Disposition", `attachment; filename="loadout-${id}.lvs"`);
  headers.set("Cache-Control", "public, max-age=3600");
  headers.set("X-Content-Type-Options", "nosniff");
  return new Response(includeBody ? new Uint8Array(bytes) : null, { headers });
}

export function onRequestGet(context) {
  return respond(context, true);
}

export function onRequestHead(context) {
  return respond(context, false);
}
