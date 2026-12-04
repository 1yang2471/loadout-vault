// GET /api/snapshots — list uploaded snapshots for the gallery.

function json(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" },
  });
}

export async function onRequestGet(context) {
  const store = context.env.SNAPSHOTS;
  if (!store) return json({ error: "服务端未配置存储（缺少 KV 绑定 SNAPSHOTS）" }, 500);

  const items = [];
  let cursor;
  do {
    const list = await store.list({ prefix: "snapshots/", cursor, limit: 100 });
    for (const entry of list.keys) {
      if (!entry.name.endsWith(".lvs")) continue;
      const id = entry.name.slice("snapshots/".length, -".lvs".length);
      const md = entry.metadata || {};
      let summary = {};
      try {
        summary = JSON.parse(md.summary || "{}");
      } catch {
        summary = {};
      }
      const desktop = md.desktop && typeof md.desktop === "object" ? md.desktop : null;
      const hasSize = !!desktop && Number.isInteger(desktop.width) && Number.isInteger(desktop.height);
      items.push({
        id,
        title: md.name || "",
        region: md.region || "",
        platform: md.platform || "",
        platformName: md.platformName || "",
        role: md.role || "",
        resolution: md.resolution || "",
        cfgVersion: md.cfgVersion || "",
        createdAt: md.createdAt || "",
        summary,
        dpi: md.dpi || 0,
        mouse: md.mouse || "",
        osPointerSpeed: md.osPointerSpeed || 0,
        osAccel: typeof md.osAccel === "boolean" ? md.osAccel : null,
        desktop,
        desktopResolution: hasSize ? `${desktop.width}x${desktop.height}` : "",
        desktopRefresh: desktop && Number.isInteger(desktop.refreshHz) ? desktop.refreshHz : 0,
        desktopScale: desktop && Number.isInteger(desktop.scalePercent) ? desktop.scalePercent : 0,
        downloadUrl: `/api/download/${id}`,
      });
    }
    cursor = list.list_complete ? undefined : list.cursor;
  } while (cursor);

  items.sort((a, b) => String(b.createdAt).localeCompare(String(a.createdAt)));
  return json({ snapshots: items });
}
