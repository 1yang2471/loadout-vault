// GET /api/snapshots?limit=100&cursor=... — list uploaded snapshots for the gallery.
//
// KV lists keys in ascending lexicographic order and has no reverse mode. New
// uploads use a leading "0" plus an inverted timestamp, so they come first in
// newest-first order; legacy `m...` keys follow. Items inside one page are
// sorted newest-first by metadata createdAt, so callers should still accumulate
// pages and sort the result themselves.

const DEFAULT_LIMIT = 100;
const MAX_LIMIT = 200;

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

function text(value) {
  return typeof value === "string" ? value : "";
}

function integer(value) {
  return typeof value === "number" && Number.isInteger(value) ? value : 0;
}

function optionalInteger(value) {
  return typeof value === "number" && Number.isInteger(value) ? value : null;
}

// KV metadata is written by us, but treat it as untrusted: an older or hand
// edited entry must not put arrays/objects into fields the site renders.
function parseSummary(raw) {
  if (typeof raw !== "string") return {};
  try {
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

function normalizeDesktop(raw) {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
  const out = {};
  for (const key of ["width", "height", "refreshHz", "scalePercent"]) {
    const value = optionalInteger(raw[key]);
    if (value !== null) out[key] = value;
  }
  return Object.keys(out).length ? out : null;
}

function readLimit(url) {
  const parsed = Number.parseInt(url.searchParams.get("limit") || "", 10);
  if (!Number.isInteger(parsed)) return DEFAULT_LIMIT;
  return Math.min(Math.max(parsed, 1), MAX_LIMIT);
}

export async function onRequestGet(context) {
  const store = context.env.SNAPSHOTS;
  if (!store) {
    console.error("snapshots: 缺少 KV 绑定 SNAPSHOTS");
    return json({ error: "服务端未配置存储（缺少 KV 绑定 SNAPSHOTS）" }, 500);
  }

  const url = new URL(context.request?.url || "https://local/api/snapshots");
  const limit = readLimit(url);
  const cursor = url.searchParams.get("cursor") || undefined;

  let list;
  try {
    list = await store.list({ prefix: "snapshots/", limit, cursor });
  } catch (err) {
    console.error("snapshots: KV list 失败：", (err && err.message) || err);
    // A stale/invalid cursor is the client's problem; answer 400 so it can
    // drop the cursor and retry instead of treating the gallery as down.
    if (cursor) return json({ error: "分页游标无效，请从第一页重新加载" }, 400);
    return json({ error: "列表暂时不可用，请稍后重试" }, 500);
  }
  if (!list || !Array.isArray(list.keys)) {
    console.error("snapshots: KV list 返回了意外的结果");
    return json({ error: "列表暂时不可用，请稍后重试" }, 500);
  }

  const items = [];
  for (const entry of list.keys) {
    if (!entry || typeof entry.name !== "string" || !entry.name.endsWith(".lvs")) continue;
    const id = entry.name.slice("snapshots/".length, -".lvs".length);
    if (!id) continue;
    const md = entry.metadata && typeof entry.metadata === "object" && !Array.isArray(entry.metadata)
      ? entry.metadata
      : {};
    const desktop = normalizeDesktop(md.desktop);
    const hasSize = !!desktop && Number.isInteger(desktop.width) && Number.isInteger(desktop.height);
    items.push({
      id,
      title: text(md.name),
      region: text(md.region),
      platform: text(md.platform),
      platformName: text(md.platformName),
      role: text(md.role),
      resolution: text(md.resolution),
      cfgVersion: text(md.cfgVersion),
      createdAt: text(md.createdAt),
      summary: parseSummary(md.summary),
      dpi: integer(md.dpi),
      mouse: text(md.mouse),
      osPointerSpeed: integer(md.osPointerSpeed),
      osAccel: typeof md.osAccel === "boolean" ? md.osAccel : null,
      desktop,
      desktopResolution: hasSize ? `${desktop.width}x${desktop.height}` : "",
      desktopRefresh: desktop ? integer(desktop.refreshHz) : 0,
      desktopScale: desktop ? integer(desktop.scalePercent) : 0,
      downloadUrl: `/api/download/${id}`,
    });
  }

  items.sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const nextCursor = list.list_complete ? null : list.cursor || null;
  return json({ snapshots: items, nextCursor });
}
