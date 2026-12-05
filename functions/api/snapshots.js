// GET /api/snapshots?limit=100&cursor=... — list uploaded snapshots for the gallery.
//
// KV lists keys in ascending lexicographic order and has no reverse mode. New
// uploads use a leading "0" plus an inverted timestamp, so they come first in
// newest-first order; legacy `m...` keys follow. Items inside one page are
// sorted newest-first by metadata createdAt, so callers should still accumulate
// pages and sort the result themselves.

const DEFAULT_LIMIT = 100;
// Cloudflare KV list returns at most 1000 keys per call.
const MAX_LIMIT = 1000;
const PREFIX = "snapshots/";
const CURSOR_VERSION = "v1.";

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

// Workers has no Buffer, so base64url is built on btoa/atob. The UTF-8 step
// keeps the envelope correct even if KV ever returns a non-ASCII cursor.
function base64urlEncode(value) {
  const bytes = new TextEncoder().encode(value);
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function base64urlDecode(value) {
  const base64 = value.replace(/-/g, "+").replace(/_/g, "/");
  const binary = atob(base64 + "=".repeat((4 - (base64.length % 4)) % 4));
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}

// nextCursor is an opaque envelope: "v1." followed by base64url(JSON
// { c: kvCursor, p: prefix }). Legacy bare KV cursors (pre-v1) no longer
// decode and are rejected with 400; callers must replay the nextCursor the
// server issued.
function encodeCursor(kvCursor) {
  return CURSOR_VERSION + base64urlEncode(JSON.stringify({ c: kvCursor, p: PREFIX }));
}

// Returns the raw KV cursor, or null when the token is not a v1 envelope for
// this prefix. This is a shape check, not a signature.
function decodeCursor(token) {
  if (typeof token !== "string" || !token.startsWith(CURSOR_VERSION)) return null;
  const body = token.slice(CURSOR_VERSION.length);
  if (!/^[A-Za-z0-9_-]+$/.test(body)) return null;
  let parsed;
  try {
    parsed = JSON.parse(base64urlDecode(body));
  } catch {
    return null;
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return null;
  if (typeof parsed.c !== "string" || !parsed.c) return null;
  if (parsed.p !== PREFIX) return null;
  return parsed.c;
}

export async function onRequestGet(context) {
  const store = context.env.SNAPSHOTS;
  if (!store) {
    console.error("snapshots: 缺少 KV 绑定 SNAPSHOTS");
    return json({ error: "服务端未配置存储（缺少 KV 绑定 SNAPSHOTS）" }, 500);
  }

  const url = new URL(context.request?.url || "https://local/api/snapshots");
  const limit = readLimit(url);
  const token = url.searchParams.get("cursor") || undefined;

  // Validate the opaque cursor locally before touching KV: a token we did not
  // issue is a client error and must be answered 400 without a KV call.
  let cursor;
  if (token !== undefined) {
    cursor = decodeCursor(token);
    if (cursor === null) {
      return json({ error: "分页游标无效，请从第一页重新加载" }, 400);
    }
  }

  let list;
  try {
    list = await store.list({ prefix: PREFIX, limit, cursor });
  } catch (err) {
    console.error("snapshots: KV list 失败：", (err && err.message) || err);
    // The cursor (if any) already passed local validation, so this is a
    // transient KV failure rather than a stale cursor: answer 500 so the
    // client retries instead of treating the gallery as down.
    return json({ error: "列表暂时不可用，请稍后重试" }, 500);
  }
  if (!list || !Array.isArray(list.keys)) {
    console.error("snapshots: KV list 返回了意外的结果");
    return json({ error: "列表暂时不可用，请稍后重试" }, 500);
  }

  const items = [];
  for (const entry of list.keys) {
    if (!entry || typeof entry.name !== "string" || !entry.name.endsWith(".lvs")) continue;
    const id = entry.name.slice(PREFIX.length, -".lvs".length);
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
  const nextCursor = list.list_complete ? null : list.cursor ? encodeCursor(list.cursor) : null;
  return json({ snapshots: items, nextCursor });
}
