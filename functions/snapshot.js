// Snapshot validation and share-safe sanitization for uploads.
//
// This is the JS/Workers port of the desktop app's checks:
//   - LoadSnapshot: manifest format, checksums, sizes, core files
//   - sanitizeForShare: keep only the three core files, strip account identity
// The output is what gets stored in Workers KV and offered for download.

import { readZip, writeZip } from "./zip.js";

const CORE_FILES = ["game.cfg", "input.ini", "PersistedSettings.json"];
const MAX_MANIFEST_BYTES = 256 * 1024;
const MAX_CORE_FILE_BYTES = 1024 * 1024;
const MAX_NAME_RUNES = 40;
const MAX_ROLE_RUNES = 12;
const MAX_CFG_VERSION_RUNES = 32;
const MAX_RESOLUTION_RUNES = 20;
const MAX_CREATED_AT_RUNES = 40;

function cleanText(value, max) {
  return [...stripControl(String(value ?? "").normalize("NFC"))].slice(0, max).join("").trim();
}

function percentValue(value) {
  // Same decimal-only rule as parseMouseSpeed: hex and exponent notation are
  // not values the game writes.
  if (!/^\d+(?:\.\d+)?$/.test(value)) return null;
  const number = Number(value);
  // The game stores these as 0..1; anything outside that is not a percentage
  // we can trust, so leave it empty instead of clamping it to 0/100.
  if (number < 0 || number > 1) return null;
  return Math.round(number * 100);
}

async function sha256Hex(data) {
  const digest = await crypto.subtle.digest("SHA-256", data);
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

function parseINI(text) {
  const entries = [];
  let section = "";
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith(";") || line.startsWith("#")) continue;
    if (line.startsWith("[") && line.endsWith("]")) {
      section = line.slice(1, -1).trim();
      continue;
    }
    const eq = line.indexOf("=");
    if (eq < 0) continue;
    entries.push({ section, key: line.slice(0, eq).trim(), value: line.slice(eq + 1).trim() });
  }
  return entries;
}

function iniValue(entries, section, key) {
  for (const entry of entries) {
    if (entry.section === section && entry.key === key) return entry.value;
  }
  return "";
}

// The summary prefers game.cfg (the file the game itself writes). When a key
// is absent there, the PersistedSettings cache usually still holds the last
// synced value; callers mark those values with "*".
function readPersistedDoc(files) {
  const raw = files.get("PersistedSettings.json");
  // A real cache is tens of KB; do not parse a 32 MB upload just for a summary.
  if (!raw || raw.length > 1024 * 1024) return null;
  try {
    return JSON.parse(new TextDecoder().decode(raw));
  } catch {
    return null; // a broken cache must not hide the rest of the profile
  }
}

function persistedSetting(doc, section, key) {
  if (!doc || !Array.isArray(doc.files)) return "";
  for (const file of doc.files) {
    if (!file || file.name !== "Game.cfg" || !Array.isArray(file.sections)) continue;
    for (const group of file.sections) {
      if (!group || group.name !== section || !Array.isArray(group.settings)) continue;
      for (const setting of group.settings) {
        if (!setting || setting.name !== key) continue;
        const value = setting.value;
        if (typeof value === "boolean") return value ? "true" : "false";
        if (typeof value === "number" && Number.isFinite(value)) return String(value);
        if (typeof value === "string") return value.trim();
        return ""; // arrays and objects are not settings values
      }
    }
  }
  return "";
}

function summaryParsed(doc, iniEntries, section, key, parse) {
  const fromFile = parse(iniValue(iniEntries, section, key));
  if (fromFile !== null) return { value: fromFile, cached: false };
  // An unparsable game.cfg value is as unusable as a missing one; the cache
  // is the fallback for both.
  const fromCache = parse(persistedSetting(doc, section, key));
  return fromCache !== null ? { value: fromCache, cached: true } : { value: null, cached: false };
}

function parseMouseSpeed(value) {
  // game.cfg only writes plain decimal steps. Number() alone would also accept
  // hex ("0x10"), exponents ("1e1") and booleans, silently turning malformed
  // values into a plausible speed.
  if (!/^\d+$/.test(value)) return null;
  const steps = Number(value);
  return steps >= 0 && steps <= 20 ? steps * 5 : null;
}

function parseAttackMove(value) {
  if (value === "1" || value === "true") return "左键";
  if (value === "0" || value === "false") return "右键";
  return null;
}

function groupINI(text) {
  // Null-prototype maps: a section named "__proto__" must stay a plain key
  // instead of writing through to Object.prototype for every later request.
  const grouped = Object.create(null);
  for (const entry of parseINI(text)) {
    if (!grouped[entry.section]) grouped[entry.section] = Object.create(null);
    grouped[entry.section][entry.key] = entry.value;
  }
  return grouped;
}

// A real game.cfg/input.ini has roughly 200 keys each. The cap keeps a
// malicious 1MB file from turning into hundreds of thousands of DOM nodes in
// every visitor's browser; values are also clipped to a displayable length.
const MAX_SETTINGS_SECTIONS = 80;
const MAX_SETTINGS_KEYS = 1200;
const MAX_SETTING_VALUE = 300;

// Settings shown to the gallery for an uploaded snapshot. game.cfg and
// input.ini are the files a player can inspect before downloading; the
// PersistedSettings cache only mirrors them.
export function parseSettingsFiles(files) {
  const out = {};
  for (const name of ["game.cfg", "input.ini"]) {
    const data = files.get(name);
    if (!data || data.length > MAX_CORE_FILE_BYTES) continue;
    const grouped = Object.create(null);
    let sections = 0;
    let keys = 0;
    for (const entry of parseINI(new TextDecoder().decode(data))) {
      if (keys >= MAX_SETTINGS_KEYS) break;
      if (!grouped[entry.section]) {
        if (sections >= MAX_SETTINGS_SECTIONS) continue;
        grouped[entry.section] = Object.create(null);
        sections += 1;
      }
      grouped[entry.section][entry.key] = entry.value.slice(0, MAX_SETTING_VALUE);
      keys += 1;
    }
    out[name] = grouped;
  }
  return out;
}

// C0 controls plus Unicode format characters: zero-width spaces/joiners, bidi
// overrides/isolates, the BOM and line/paragraph separators can make display
// text render differently from its bytes.
const UNSAFE_TEXT = /[\u0000-\u001f\u007f\u2028\u2029\p{Cf}]/gu;

function stripControl(text) {
  return String(text).replace(UNSAFE_TEXT, "");
}

// Same policy as the desktop app's sanitizeForShare + cleanName.
export function sanitizeName(name, accountName, accountId) {
  let out = String(name || "").trim();
  const account = String(accountName || "").trim();
  if (account) {
    if (out === account) {
      out = "分享快照";
    } else if ([...account].length >= 4) {
      out = out.split(account).join("");
    } else {
      out = "分享快照";
    }
  }
  if (accountId) out = out.split(String(accountId)).join("");
  out = stripControl(out).trim();
  if (!out || out === account) out = "分享快照";
  const runes = [...out];
  if (runes.length > MAX_NAME_RUNES) out = runes.slice(0, MAX_NAME_RUNES).join("");
  return out || "分享快照";
}

// Chinese server ids, kept in sync with internal/riotclient/platforms.go.
// Unknown ids are shown as-is: a raw code beats a wrong name.
const CN_PLATFORMS = {
  HN1: "艾欧尼亚", HN2: "祖安", HN3: "诺克萨斯", HN4: "班德尔城", HN5: "皮尔特沃夫",
  HN6: "战争学院", HN7: "巨神峰", HN8: "雷瑟守备", HN9: "裁决之地", HN10: "黑色玫瑰",
  HN11: "暗影岛", HN12: "钢铁烈阳", HN13: "水晶之痕", HN14: "均衡教派", HN15: "影流",
  HN16: "守望之海", HN17: "征服之海", HN18: "卡拉曼达", HN19: "皮城警备",
  WT1: "比尔吉沃特", WT2: "德玛西亚", WT3: "弗雷尔卓德", WT4: "无畏先锋", WT5: "恕瑞玛",
  WT6: "扭曲丛林", WT7: "巨龙之巢", EDU1: "教育网", BGP1: "男爵领域", BGP2: "峡谷之巅",
  NJ100: "联盟一区", GZ100: "联盟二区", CQ100: "联盟三区", TJ100: "联盟四区", TJ101: "联盟五区",
  // 国际服只收录确认过的，其余原样显示。
  KR: "韩服", TW2: "台服",
};

function platformName(id) {
  return CN_PLATFORMS[id] || id;
}

function sanitizePlatform(raw) {
  if (typeof raw !== "string") return "";
  const id = raw.trim().toUpperCase();
  return /^[A-Z0-9_]{1,12}$/.test(id) ? id : "";
}

/**
 * The optional feel context is metadata only: it never takes part in a restore.
 * Anything out of range is dropped rather than rejected — an unknown DPI is
 * better than refusing an otherwise valid snapshot.
 */
function sanitizeDesktop(raw) {
  if (!raw || typeof raw !== "object") return null;
  const out = {};
  const width = raw.width;
  const height = raw.height;
  if (typeof width === "number" && typeof height === "number"
    && Number.isInteger(width) && Number.isInteger(height)
    && width >= 640 && width <= 10000 && height >= 480 && height <= 10000) {
    out.width = width;
    out.height = height;
  }
  const refresh = raw.refreshHz;
  if (typeof refresh === "number" && Number.isInteger(refresh) && refresh >= 20 && refresh <= 1000) out.refreshHz = refresh;
  const scale = raw.scalePercent;
  if (typeof scale === "number" && Number.isInteger(scale) && scale >= 50 && scale <= 500) out.scalePercent = scale;
  return Object.keys(out).length ? out : null;
}

function sanitizeContext(raw) {
  if (!raw || typeof raw !== "object") return null;
  const out = {};
  // Numbers only: Number(true) is 1 and Number("800") is 800, so coercing here
  // would accept booleans and numeric strings as DPI/pointer speed.
  if (typeof raw.dpi === "number" && Number.isInteger(raw.dpi) && raw.dpi >= 1 && raw.dpi <= 32000) {
    out.dpi = raw.dpi;
  }
  if (typeof raw.mouse === "string") {
    const mouse = stripControl(raw.mouse).trim();
    if (mouse) out.mouse = [...mouse].slice(0, MAX_NAME_RUNES).join("");
  }
  if (typeof raw.osPointerSpeed === "number"
    && Number.isInteger(raw.osPointerSpeed) && raw.osPointerSpeed >= 1 && raw.osPointerSpeed <= 20) {
    out.osPointerSpeed = raw.osPointerSpeed;
  }
  if (typeof raw.osAccel === "boolean") out.osAccel = raw.osAccel;
  const desktop = sanitizeDesktop(raw.desktop);
  if (desktop) out.desktop = desktop;
  return Object.keys(out).length ? out : null;
}

/**
 * Position is free text on purpose: players use their own vocabulary, so the
 * only rules are "no control characters" and a length cap.
 */
function sanitizeRole(raw) {
  if (typeof raw !== "string") return "";
  return cleanText(raw, MAX_ROLE_RUNES);
}

// A structurally empty/broken core file would store a gallery entry the
// desktop app then refuses to import (go/lolcfg validates the same rules).
// Keep both sides in sync so a shared snapshot is always importable.
function validateCoreContent(files) {
  const game = new TextDecoder()
    .decode(files.get("game.cfg"))
    .replace(new RegExp("^" + String.fromCharCode(0xFEFF)), "");
  const hasSection = game.split(String.fromCharCode(10)).some((raw) => {
    const line = raw.trim();
    return line.startsWith("[") && line.indexOf("]") > 1;
  });
  if (!hasSection) throw new Error("核心文件 game.cfg 不含任何 [section] 行");
  const persistedText = new TextDecoder().decode(files.get("PersistedSettings.json"));
  let persisted;
  try {
    persisted = JSON.parse(persistedText);
  } catch {
    throw new Error("核心文件 PersistedSettings.json 不是合法 JSON 对象");
  }
  if (!persisted || typeof persisted !== "object" || Array.isArray(persisted)) {
    throw new Error("核心文件 PersistedSettings.json 不是 JSON 对象");
  }
  if (files.has("input.ini") && files.get("input.ini").length === 0) {
    throw new Error("核心文件 input.ini 为空");
  }
}

/**
 * Validate an uploaded .lvs and return the sanitized snapshot plus gallery data.
 * Throws an Error with a user-facing message when the file is not acceptable.
 */
export async function parseAndSanitize(input, options = {}) {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
  const files = await readZip(bytes);

  if (!files.has("manifest.json")) throw new Error("快照缺少 manifest.json");
  const manifestBytes = files.get("manifest.json");
  if (manifestBytes.length > MAX_MANIFEST_BYTES) throw new Error("manifest 过大");
  let manifest;
  try {
    manifest = JSON.parse(new TextDecoder().decode(manifestBytes));
  } catch {
    throw new Error("manifest 不是合法 JSON");
  }
  if (!manifest || typeof manifest !== "object" || Array.isArray(manifest)) {
    throw new Error("manifest 不是 JSON 对象");
  }
  if (manifest.formatVersion !== 1) {
    throw new Error(`不支持的快照格式：${manifest.formatVersion}`);
  }
  const listed = Array.isArray(manifest.files) ? manifest.files : [];
  if (listed.length === 0) throw new Error("manifest 没有列出任何文件");

  const seen = new Set();
  for (const meta of listed) {
    if (!meta || typeof meta.name !== "string") throw new Error("manifest 文件条目不合法");
    if (!CORE_FILES.includes(meta.name)) throw new Error(`快照包含不支持的文件：${meta.name}`);
    if (seen.has(meta.name)) throw new Error(`manifest 重复列出文件：${meta.name}`);
    seen.add(meta.name);
    const data = files.get(meta.name);
    if (!data) throw new Error(`manifest 中列出的文件缺失：${meta.name}`);
    if (data.length > MAX_CORE_FILE_BYTES) throw new Error(`文件超过 1MB：${meta.name}`);
    const sum = await sha256Hex(data);
    if (sum !== meta.sha256) throw new Error(`文件校验失败：${meta.name}`);
    if (data.length !== meta.size) throw new Error(`文件大小不符：${meta.name}`);
  }
  for (const name of files.keys()) {
    if (name === "manifest.json") continue;
    if (!listed.some((meta) => meta.name === name)) {
      throw new Error(`快照含未登记文件：${name}`);
    }
    if (!CORE_FILES.includes(name)) {
      throw new Error(`快照包含不支持的文件：${name}`);
    }
  }
  for (const core of ["game.cfg", "PersistedSettings.json"]) {
    if (!files.has(core)) throw new Error(`快照缺少核心文件：${core}`);
  }
  validateCoreContent(files);

  // Rebuild with only the core files and identity stripped.
  const outFiles = new Map();
  for (const name of CORE_FILES) {
    if (files.has(name)) outFiles.set(name, files.get(name));
  }
  const context = sanitizeContext(manifest.context);
  const platform = sanitizePlatform(manifest.platform);
  // The uploader may describe the position; the file's own value is the fallback.
  const role = sanitizeRole(options.role) || sanitizeRole(manifest.role);
  const rawRegion = cleanText(manifest.region, 20).toUpperCase();
  const regionCode = rawRegion === "TENCENT" || rawRegion === "RIOT" ? rawRegion : "";
  const rawCreatedAt = cleanText(manifest.createdAt, MAX_CREATED_AT_RUNES);
  const parsedCreatedAt = Date.parse(rawCreatedAt);
  // Go's time.Time only accepts RFC3339; normalize instead of echoing the
  // uploader's format, or the downloaded .lvs cannot be imported.
  const createdAt = Number.isFinite(parsedCreatedAt) ? new Date(parsedCreatedAt).toISOString() : new Date().toISOString();
  const cfgVersion = cleanText(manifest.cfgVersion, MAX_CFG_VERSION_RUNES);
  const resolution = cleanText(manifest.resolution, MAX_RESOLUTION_RUNES);
  const outManifest = {
    formatVersion: 1,
    name: sanitizeName(manifest.name, manifest.accountName, manifest.accountId),
    createdAt,
    region: regionCode,
    ...(platform ? { platform } : {}),
    ...(role ? { role } : {}),
    cfgVersion,
    resolution,
    ...(context ? { context } : {}),
    files: [],
  };
  for (const name of [...outFiles.keys()].sort()) {
    const data = outFiles.get(name);
    outManifest.files.push({ name, sha256: await sha256Hex(data), size: data.length });
  }
  outFiles.set("manifest.json", new TextEncoder().encode(JSON.stringify(outManifest, null, 4) + "\n"));

  const iniEntries = parseINI(new TextDecoder().decode(outFiles.get("game.cfg")));
  const persistedDoc = readPersistedDoc(outFiles);
  const mouse = summaryParsed(persistedDoc, iniEntries, "General", "GameMouseSpeed", parseMouseSpeed);
  const mouseSpeed = mouse.value;
  const camera = summaryParsed(persistedDoc, iniEntries, "General", "DynamicCameraSpeed", percentValue);
  const cameraSpeed = camera.value;
  const keyboard = summaryParsed(persistedDoc, iniEntries, "HUD", "KeyboardScrollSpeed", percentValue);
  const keyboardCamera = keyboard.value;
  const attack = summaryParsed(persistedDoc, iniEntries, "General", "EnableLeftMouseButtonAttackMove", parseAttackMove);
  const attackMove = attack.value || "";
  const sources = {};
  if (mouse.cached && mouseSpeed !== null) sources.mouseSpeed = "cache";
  if (camera.cached && cameraSpeed !== null) sources.cameraSpeed = "cache";
  if (keyboard.cached && keyboardCamera !== null) sources.keyboardCamera = "cache";
  if (attack.cached && attack.value !== null) sources.attackMove = "cache";

  const region = regionCode === "TENCENT"
    ? "国服"
    : regionCode === "RIOT"
      ? "国际服"
      : "未知区服";
  const profile = {
    title: outManifest.name,
    region,
    platform,
    platformName: platformName(platform),
    role: role || "未分类",
    resolution,
    dpi: context?.dpi || 0,
    mouse: context?.mouse || "",
    osPointerSpeed: context?.osPointerSpeed || 0,
    osAccel: typeof context?.osAccel === "boolean" ? context.osAccel : null,
    desktop: context?.desktop || null,
    desktopResolution: context?.desktop && Number.isInteger(context.desktop.width) && Number.isInteger(context.desktop.height)
      ? `${context.desktop.width}x${context.desktop.height}`
      : "",
    desktopRefresh: context?.desktop?.refreshHz || 0,
    desktopScale: context?.desktop?.scalePercent || 0,
    cfgVersion,
    summary: {
      mouseSpeed,
      cameraSpeed,
      keyboardCamera,
      attackMove,
      ...(Object.keys(sources).length ? { sources } : {}),
    },
    settings: {},
  };

  return {
    files: outFiles,
    manifest: outManifest,
    profile,
    bytes: writeZip(outFiles),
  };
}