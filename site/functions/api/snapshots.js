// GET /api/snapshots — list uploaded snapshots for the gallery.

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" },
  });
}

export async function onRequestGet(context) {
  const bucket = context.env.SNAPSHOTS;
  if (!bucket) return json({ error: "服务端未配置存储（缺少 R2 绑定 SNAPSHOTS）" }, 500);

  const items = [];
  let cursor;
  do {
    const list = await bucket.list({ prefix: "snapshots/", cursor, limit: 100 });
    for (const obj of list.objects) {
      if (!obj.key.endsWith(".lvs")) continue;
      const id = obj.key.slice("snapshots/".length, -".lvs".length);
      const md = obj.customMetadata || {};
      let summary = {};
      try {
        summary = JSON.parse(md.summary || "{}");
      } catch {
        summary = {};
      }
      items.push({
        id,
        title: md.name || "",
        region: md.region || "",
        role: md.role || "",
        resolution: md.resolution || "",
        cfgVersion: md.cfgVersion || "",
        createdAt: md.createdAt || "",
        summary,
        downloadUrl: `/api/download/${id}`,
      });
    }
    cursor = list.truncated ? list.cursor : undefined;
  } while (cursor);

  items.sort((a, b) => String(b.createdAt).localeCompare(String(a.createdAt)));
  return json({ snapshots: items });
}