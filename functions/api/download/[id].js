// GET /api/download/:id — stream a stored .lvs snapshot.

export async function onRequestGet(context) {
  const id = context.params.id;
  if (!id || !/^[a-z0-9-]+$/i.test(id)) {
    return new Response("无效的快照 ID", { status: 400 });
  }
  const store = context.env.SNAPSHOTS;
  if (!store) return new Response("服务端未配置存储", { status: 500 });

  const bytes = await store.get(`snapshots/${id}.lvs`, "arrayBuffer");
  if (!bytes) return new Response("快照不存在", { status: 404 });

  const headers = new Headers();
  headers.set("Content-Type", "application/zip");
  headers.set("Content-Length", String(bytes.byteLength));
  headers.set("Content-Disposition", `attachment; filename="loadout-${id}.lvs"`);
  headers.set("Cache-Control", "public, max-age=3600");
  headers.set("X-Content-Type-Options", "nosniff");
  return new Response(new Uint8Array(bytes), { headers });
}
