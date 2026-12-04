// Snapshot validation and share-safe sanitization for uploads.
//
// This is the browser-side port of the desktop app's checks:
//   - LoadSnapshot: manifest format, checksums, sizes, core files
//   - sanitizeForShare: keep only the three core files, strip account identity
// The output is what gets stored in R2 and offered for download.

import { readZip, writeZip } from "./zip.js";

const CORE_FILES = ["game.cfg", "input.ini", "PersistedSettings.json"];
const MAX_MANIFEST_BYTES = 256 * 1024;
const MAX_NAME_RUNES = 40;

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

function stripControl(text) {
  return [...text].filter((ch) => {
    const code = ch.codePointAt(0);
    return code >= 0x20 && code !== 0x7f;
  }).join("");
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

/**
 * The optional feel context is metadata only: it never takes part in a restore.
 * Anything out of range is dropped rather than rejected — an unknown DPI is
 * better than refusing an otherwise valid snapshot.
 */
function sanitizeContext(raw) {
  if (!raw || typeof raw !== "object") return null;
  const out = {};
  const dpi = Number(raw.dpi);
  if (Number.isInteger(dpi) && dpi >= 1 && dpi <= 32000) out.dpi = dpi;
  if (typeof raw.mouse === "string") {
    const mouse = stripControl(raw.mouse).trim();
    if (mouse) out.mouse = [...mouse].slice(0, MAX_NAME_RUNES).join("");
  }
  const speed = Number(raw.osPointerSpeed);
  if (Number.isInteger(speed) && speed >= 1 && speed <= 20) out.osPointerSpeed = speed;
  if (typeof raw.osAccel === "boolean") out.osAccel = raw.osAccel;
  return Object.keys(out).length ? out : null;
}

/**
 * Validate an uploaded .lvs and return the sanitized snapshot plus gallery data.
 * Throws an Error with a user-facing message when the file is not acceptable.
 */
export async function parseAndSanitize(input) {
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
  if (manifest.formatVersion !== 1) {
    throw new Error(`不支持的快照格式：${manifest.formatVersion}`);
  }
  const listed = Array.isArray(manifest.files) ? manifest.files : [];
  if (listed.length === 0) throw new Error("manifest 没有列出任何文件");

  for (const meta of listed) {
    const data = files.get(meta.name);
    if (!data) throw new Error(`manifest 中列出的文件缺失：${meta.name}`);
    const sum = await sha256Hex(data);
    if (sum !== meta.sha256) throw new Error(`文件校验失败：${meta.name}`);
    if (data.length !== meta.size) throw new Error(`文件大小不符：${meta.name}`);
  }
  for (const name of files.keys()) {
    if (name === "manifest.json") continue;
    if (!listed.some((meta) => meta.name === name)) {
      throw new Error(`快照含未登记文件：${name}`);
    }
  }
  for (const core of ["game.cfg", "PersistedSettings.json"]) {
    if (!files.has(core)) throw new Error(`快照缺少核心文件：${core}`);
  }

  // Rebuild with only the core files and identity stripped.
  const outFiles = new Map();
  for (const name of CORE_FILES) {
    if (files.has(name)) outFiles.set(name, files.get(name));
  }
  const context = sanitizeContext(manifest.context);
  const outManifest = {
    formatVersion: 1,
    name: sanitizeName(manifest.name, manifest.accountName, manifest.accountId),
    createdAt: manifest.createdAt || new Date().toISOString(),
    region: manifest.region || "",
    cfgVersion: manifest.cfgVersion || "",
    resolution: manifest.resolution || "",
    ...(context ? { context } : {}),
    files: [],
  };
  for (const name of [...outFiles.keys()].sort()) {
    const data = outFiles.get(name);
    outManifest.files.push({ name, sha256: await sha256Hex(data), size: data.length });
  }
  outFiles.set("manifest.json", new TextEncoder().encode(JSON.stringify(outManifest, null, 4) + "\n"));

  const iniEntries = parseINI(new TextDecoder().decode(outFiles.get("game.cfg")));
  const mouseRaw = iniValue(iniEntries, "General", "GameMouseSpeed");
  const mouseSpeed = mouseRaw ? Number(mouseRaw) * 5 : 0;
  const attackMove = iniValue(iniEntries, "General", "EnableLeftMouseButtonAttackMove") === "1" ? "左键" : "右键";

  const region = outManifest.region === "TENCENT"
    ? "国服"
    : outManifest.region === "RIOT"
      ? "国际服"
      : (outManifest.region || "未知区服");
  const profile = {
    title: outManifest.name,
    region,
    role: "未分类",
    resolution: outManifest.resolution || "",
    screenSize: "",
    dpi: context?.dpi || 0,
    mouse: context?.mouse || "",
    osPointerSpeed: context?.osPointerSpeed || 0,
    osAccel: typeof context?.osAccel === "boolean" ? context.osAccel : null,
    cfgVersion: outManifest.cfgVersion || "",
    summary: {
      mouseSpeed: Number.isFinite(mouseSpeed) ? mouseSpeed : 0,
      cameraSpeed: 50,
      keyboardCamera: 0,
      attackMove,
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