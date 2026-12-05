// Shared constants, label helpers and DOM builders for the gallery.
// Loaded after i18n.js and before app.js; app.js owns state and events.
(() => {
  "use strict";

  const ALL = "all";
  const CN_PLATFORMS = [
    "HN1", "HN2", "HN3", "HN4", "HN5", "HN6", "HN7", "HN8", "HN9", "HN10",
    "HN11", "HN12", "HN13", "HN14", "HN15", "HN16", "HN17", "HN18", "HN19",
    "WT1", "WT2", "WT3", "WT4", "WT5", "WT6", "WT7",
    "EDU1", "BGP1", "BGP2", "NJ100", "GZ100", "CQ100", "TJ100", "TJ101",
  ];
  const GLOBAL_PLATFORMS = ["KR", "TW2"];
  const KNOWN_PLATFORMS = [...CN_PLATFORMS, ...GLOBAL_PLATFORMS];
  const KNOWN_RESOLUTIONS = [
    "1280x720", "1366x768", "1600x900", "1680x1050", "1920x1080", "1920x1200",
    "2560x1080", "2560x1440", "2560x1600", "3440x1440", "3840x1080", "3840x2160", "5120x1440",
  ];

  // Role names are free text: the five common lanes get a glyph and a filter
  // key; anything else stays as the author wrote it.
  const ROLE_KEYS = [
    ["上单", "top"], ["top", "top"], ["top lane", "top"],
    ["打野", "jungle"], ["jungle", "jungle"], ["jg", "jungle"],
    ["中单", "mid"], ["mid", "mid"], ["midlane", "mid"], ["mid lane", "mid"],
    ["adc", "adc"], ["下路", "adc"], ["bot", "adc"], ["bottom", "adc"], ["bot lane", "adc"],
    ["辅助", "support"], ["support", "support"], ["sup", "support"],
  ];
  const ROLE_ORDER = ["top", "jungle", "mid", "adc", "support"];
  const ROLE_ASSETS = {
    top: "position-top.svg",
    jungle: "position-jungle.svg",
    mid: "position-middle.svg",
    adc: "position-bottom.svg",
    support: "position-utility.svg",
  };

  const core = {
    ALL,
    CN_PLATFORMS,
    GLOBAL_PLATFORMS,
    KNOWN_PLATFORMS,
    KNOWN_RESOLUTIONS,
    ROLE_KEYS,
    ROLE_ORDER,
    ROLE_ASSETS,
    lang: "zh-CN",
  };

  function t(key, vars) {
    const messages = window.LV_I18N || {};
    const dict = messages[core.lang] || messages["zh-CN"] || {};
    const raw = key.split(".").reduce((node, part) => (node == null ? undefined : node[part]), dict);
    let text = typeof raw === "string" ? raw : key;
    if (vars) {
      for (const [name, value] of Object.entries(vars)) {
        text = text.split(`{${name}}`).join(String(value));
      }
    }
    return text;
  }

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function safeFileStem(value) {
    const stem = String(value || "")
      .replace(/[\\/:*?"<>|\u0000-\u001f]/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    return [...stem].slice(0, 40).join("") || "loadout";
  }

  // Clipboard with a textarea fallback for older WebViews / non-secure dev
  // origins. The gallery only copies URLs and revoke codes it generated.
  async function copyText(value) {
    const text = String(value || "");
    if (!text) return false;
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
        return true;
      }
    } catch {
      // fall through to the selection-based copy
    }
    try {
      const area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.append(area);
      area.select();
      const ok = document.execCommand("copy");
      area.remove();
      return ok;
    } catch {
      return false;
    }
  }

  function pointerNotch(sensitivity) {
    if (!sensitivity || sensitivity <= 1) return 1;
    return Math.min(11, Math.round(sensitivity / 2) + 1);
  }

  function roleKey(role) {
    const needle = String(role || "").trim().toLowerCase();
    const hit = ROLE_KEYS.find(([name]) => name === needle);
    return hit ? hit[1] : "";
  }

  function roleLabel(role) {
    const raw = String(role || "").trim();
    const lower = raw.toLowerCase();
    if (!raw || lower === "未分类" || lower === "unclassified") return t("roles.unclassified");
    if (lower === "其他" || lower === "other") return t("roles.other");
    const key = roleKey(raw);
    return key ? t(`roles.${key}`) : raw;
  }

  function attackLabel(value) {
    const raw = String(value || "").trim();
    const lower = raw.toLowerCase();
    if (raw === "左键" || lower === "left" || lower === "left click") return t("attack.left");
    if (raw === "右键" || lower === "right" || lower === "right click") return t("attack.right");
    return raw;
  }

  function roleIconNode(role) {
    const file = ROLE_ASSETS[roleKey(role)];
    if (!file) return null;
    const img = document.createElement("img");
    img.className = "role-icon";
    img.src = "assets/" + file;
    img.alt = "";
    img.width = 12;
    img.height = 12;
    return img;
  }

  function roleSeal(role, small) {
    const seal = el("span", "role-seal" + (small ? " role-seal-sm" : ""));
    const icon = roleIconNode(role);
    if (icon) seal.append(icon);
    return seal;
  }

  function roleTag(role) {
    const tag = el("span", "tag tag-role");
    const icon = roleIconNode(role);
    if (icon) tag.append(icon);
    tag.append(document.createTextNode(roleLabel(role)));
    return tag;
  }

  function canonicalRegion(value) {
    const raw = String(value || "").trim();
    const upper = raw.toUpperCase();
    if (upper === "TENCENT" || raw === "国服") return "TENCENT";
    if (upper === "RIOT" || raw === "国际服") return "RIOT";
    return "";
  }

  function regionLabel(value) {
    const region = canonicalRegion(value);
    return region ? t(`regions.${region}`) : t("regions.UNKNOWN");
  }

  function platformKey(profile) {
    return profile.platform || "unknown";
  }

  function platformLabel(value, fallback) {
    const id = String(value || "");
    if (!id) return fallback || t("filters.unknown");
    if (id === "unknown") return t("filters.unknown");
    const messages = window.LV_I18N || {};
    const dict = (messages[core.lang] && messages[core.lang].platforms) || {};
    return dict[id] || fallback || id;
  }

  function platformTag(profile) {
    const region = canonicalRegion(profile.region);
    const platform = platformKey(profile) === "unknown" ? "" : platformLabel(platformKey(profile), profile.platformName);
    return el("span", "tag", platform ? `${regionLabel(region)} · ${platform}` : regionLabel(region));
  }

  function displayTitle(profile) {
    if (profile.source === "sample" && profile.id) {
      const messages = window.LV_I18N || {};
      const dict = (messages[core.lang] && messages[core.lang].samples) || {};
      if (dict[profile.id]) return t(`samples.${profile.id}`);
    }
    return profile.title || t("detail.unknown");
  }

  function desktopParts(profile) {
    const desktop = profile.desktop || {};
    const resolution = profile.desktopResolution
      || (desktop.width && desktop.height ? `${desktop.width}x${desktop.height}` : "");
    const refresh = Number(profile.desktopRefresh || desktop.refreshHz || 0);
    const scale = Number(profile.desktopScale || desktop.scalePercent || 0);
    const parts = [];
    if (resolution) parts.push(resolution);
    if (refresh) parts.push(`${refresh}Hz`);
    if (scale) parts.push(`${scale}%`);
    if (!parts.length) return "";
    return t("card.desktop", { parts: parts.join(" · ") });
  }

  function fillSelect(select, groups, selected) {
    const current = selected !== undefined ? selected : select.value;
    select.textContent = "";
    const all = el("option", null, t("filters.all"));
    all.value = ALL;
    select.append(all);
    for (const group of groups) {
      const options = group.options || [];
      if (!options.length) continue;
      const target = group.label ? document.createElement("optgroup") : select;
      if (group.label) target.label = group.label;
      for (const option of options) {
        const node = el("option", null, option.label);
        node.value = option.value;
        target.append(node);
      }
      if (group.label) select.append(target);
    }
    const keep = [...select.options].some((option) => option.value === current);
    select.value = keep ? current : ALL;
  }

  function applyStatic() {
    for (const node of document.querySelectorAll("[data-i18n]")) {
      const text = t(node.dataset.i18n);
      if (text !== node.dataset.i18n) node.textContent = text;
    }
    for (const node of document.querySelectorAll("[data-i18n-placeholder]")) {
      const text = t(node.dataset.i18nPlaceholder);
      if (text !== node.dataset.i18nPlaceholder) node.placeholder = text;
    }
    for (const node of document.querySelectorAll("[data-i18n-aria-label]")) {
      const text = t(node.dataset.i18nAriaLabel);
      if (text !== node.dataset.i18nAriaLabel) node.setAttribute("aria-label", text);
    }
  }

  function card(profile, onOpen) {
    const button = el("button", "card");
    button.type = "button";
    if (profile.id) button.dataset.id = profile.id;
    const summary = profile.summary || {};
    const head = el("span", "card-head");
    const headText = el("span", "card-head-text");
    headText.append(el("span", "card-title", displayTitle(profile)));
    head.append(roleSeal(profile.role, true), headText);
    const tags = el("span", "tags");
    tags.append(platformTag(profile), el("span", "tag", roleLabel(profile.role)));
    const community = profile.source === "community";
    tags.append(el("span", "tag tag-source" + (community ? "" : " is-sample"), community ? t("card.community") : t("card.sample")));
    const metaParts = [
      profile.resolution,
      profile.dpi ? `${profile.dpi} DPI` : "",
      profile.osPointerSpeed ? t("card.pointer", { notch: pointerNotch(profile.osPointerSpeed) }) : "",
    ].filter(Boolean);
    const meta = el("span", "card-meta", metaParts.join(" · "));
    const stats = el("span", "card-stats");
    const items = [
      [Number.isFinite(summary.mouseSpeed) ? summary.mouseSpeed + cacheMark(summary, "mouseSpeed") : "—", t("card.mouse")],
      [Number.isFinite(summary.cameraSpeed) ? summary.cameraSpeed + "%" + cacheMark(summary, "cameraSpeed") : "—", t("card.camera")],
      [Number.isFinite(summary.keyboardCamera) ? summary.keyboardCamera + "%" + cacheMark(summary, "keyboardCamera") : "—", t("card.keyboard")],
    ];
    for (const [value, label] of items) {
      const cell = el("span");
      cell.append(el("span", "stat-value", String(value)), el("span", "stat-label", label));
      stats.append(cell);
    }
    button.append(head, tags, meta, stats);
    button.addEventListener("click", () => onOpen(profile));
    return button;
  }

  let heroPainted = false;

  function paintHero(profile, force = false) {
    const card = document.getElementById("heroCard");
    if (!card) return;
    if (heroPainted && !force) return;
    card.textContent = "";
    if (!profile) {
      card.hidden = true;
      return;
    }
    heroPainted = true;
    const summary = profile.summary || {};
    const head = el("div", "hero-head");
    const headText = el("div", "hero-head-text");
    headText.append(el("p", "hero-kicker", t("hero.kicker")));
    headText.append(el("h2", "card-title", displayTitle(profile)));
    head.append(roleSeal(profile.role), headText);
    card.append(head);
    const tags = el("div", "tags");
    tags.append(platformTag(profile), el("span", "tag", roleLabel(profile.role)));
    const community = profile.source === "community";
    tags.append(el("span", "tag tag-source" + (community ? "" : " is-sample"), community ? t("card.community") : t("card.sample")));
    card.append(tags);
    const rulers = el("div", "rulers");
    window.LVKeys.renderRulers(rulers, summary, t, (key) => cacheMark(summary, key));
    card.append(rulers);
    if (summary.attackMove) {
      const binding = el("div", "binding");
      binding.append(el("span", "binding-label", t("detail.attack")));
      const bindingKeys = el("span", "keycap-row");
      bindingKeys.append(window.LVKeys.keycap(attackLabel(summary.attackMove)));
      binding.append(bindingKeys);
      card.append(binding);
    }
    const bits = [
      profile.resolution,
      profile.dpi ? `${profile.dpi} DPI` : "",
      profile.osPointerSpeed ? t("card.pointer", { notch: pointerNotch(profile.osPointerSpeed) }) : "",
      profile.cfgVersion ? t("card.client", { version: profile.cfgVersion }) : "",
    ].filter(Boolean);
    card.append(el("p", "hero-card-meta", bits.join(" · ")));
    card.hidden = false;
  }

  // A "*" marks a summary value read from the PersistedSettings cache because
  // game.cfg did not contain the key.
  function cacheSources(summary) {
    const sources = summary && summary.sources;
    return sources && typeof sources === "object" && !Array.isArray(sources) && Object.keys(sources).length
      ? sources
      : null;
  }

  function cacheMark(summary, key) {
    const sources = cacheSources(summary);
    return sources && sources[key] === "cache" ? "*" : "";
  }

  function summaryCell(value, label) {
    const cell = el("div", "summary-cell");
    cell.append(el("div", "stat-value", String(value)), el("span", "stat-label", label));
    return cell;
  }

  function renderFullSettings(profile) {
    const body = document.getElementById("settingsBody");
    body.textContent = "";
    const files = profile.settings || {};
    const entries = Object.entries(files);
    if (!entries.length) return;
    body.append(el("p", "settings-note", t("detail.fileValues")));
    for (const [file, sections] of entries) {
      const wrap = el("section", "settings-file");
      wrap.append(el("h3", null, file));
      for (const [section, values] of Object.entries(sections || {})) {
        const block = el("div", "settings-section");
        block.append(el("h4", null, section));
        const table = el("table", "settings-table");
        for (const [key, value] of Object.entries(values || {})) {
          const row = el("tr");
          const valueCell = el("td", null, String(value));
          row.append(el("td", null, key), valueCell);
          table.append(row);
          // input.ini values are key bindings; draw them as keycaps.
          window.LVKeys.decorateValue(valueCell);
        }
        block.append(table);
        wrap.append(block);
      }
      body.append(wrap);
    }
  }

  // `createdAt` is only used to order the list before mapping and `osAccel`
  // is not shown anywhere, so neither is carried into the rendered profile.
  function toProfile(snapshot) {
    return {
      id: snapshot.id,
      title: snapshot.title || "",
      region: snapshot.region || "",
      platform: snapshot.platform || "",
      platformName: snapshot.platformName || "",
      role: snapshot.role || "",
      resolution: snapshot.resolution || "",
      dpi: snapshot.dpi || 0,
      mouse: snapshot.mouse || "",
      osPointerSpeed: snapshot.osPointerSpeed || 0,
      desktop: snapshot.desktop || null,
      desktopResolution: snapshot.desktopResolution || "",
      desktopRefresh: snapshot.desktopRefresh || 0,
      desktopScale: snapshot.desktopScale || 0,
      cfgVersion: snapshot.cfgVersion || "",
      summary: snapshot.summary || {},
      settings: {},
      downloadUrl: snapshot.downloadUrl,
      source: "community",
    };
  }

  function downloadUrl(profile) {
    if (profile.downloadUrl) return profile.downloadUrl;
    if (typeof profile.file === "string" && /^files\/[A-Za-z0-9._-]+\.lvs$/.test(profile.file)) return profile.file;
    return "";
  }

  async function loadProfileSettings(profile) {
    const match = String(profile.downloadUrl || "").match(/\/api\/download\/([a-z0-9-]+)/i);
    if (!match) return null;
    const response = await fetch(`api/settings/${match[1]}`, {
      cache: "default",
      signal: typeof AbortSignal !== "undefined" && AbortSignal.timeout ? AbortSignal.timeout(8000) : undefined,
    });
    if (!response.ok) throw new Error("HTTP " + response.status);
    const data = await response.json();
    return data.settings || null;
  }

  const UPLOAD_ERROR_MAP = [
    ["只接受 .lvs 快照文件", "Only .lvs snapshots are accepted"],
    ["请选择 .lvs 快照文件", "Choose a .lvs snapshot file"],
    ["不允许跨站上传", "Cross-site uploads are not allowed"],
    ["文件超过 24MB", "File exceeds 24MB"],
    ["清洗后的快照超过 24MB", "Sanitized snapshot exceeds 24MB"],
    ["不是有效的 ZIP 文件", "Not a valid ZIP file"],
    ["ZIP 目录损坏", "ZIP directory is corrupted"],
    ["ZIP 文件头损坏", "ZIP header is corrupted"],
    ["ZIP 文件被截断", "ZIP file is truncated"],
    ["不支持的压缩方式", "Unsupported compression method"],
    ["快照文件过多", "Too many files in the snapshot"],
    ["快照内含不安全的路径", "Snapshot contains an unsafe path"],
    ["快照内重复 manifest.json", "Duplicate manifest.json in the snapshot"],
    ["快照内重复文件", "Duplicate file in the snapshot"],
    ["快照过大", "Snapshot is too large"],
    ["快照解压失败", "Could not decompress the snapshot"],
    ["解压后过大", "Snapshot is too large after decompression"],
    ["快照缺少 manifest.json", "Snapshot is missing manifest.json"],
    ["manifest 过大", "manifest is too large"],
    ["manifest 不是合法 JSON", "manifest is not valid JSON"],
    ["manifest 不是 JSON 对象", "manifest is not a JSON object"],
    ["不支持的快照格式", "Unsupported snapshot format"],
    ["manifest 没有列出任何文件", "manifest lists no files"],
    ["manifest 文件条目不合法", "manifest file entry is malformed"],
    ["manifest 重复列出文件", "manifest lists a duplicate file"],
    ["manifest 中列出的文件缺失", "A file listed in the manifest is missing"],
    ["文件超过 1MB", "File exceeds 1MB"],
    ["文件校验失败", "Checksum failed"],
    ["文件大小不符", "File size mismatch"],
    ["快照含未登记文件", "Snapshot contains an unlisted file"],
    ["快照包含不支持的文件", "Snapshot contains an unsupported file"],
    ["快照缺少核心文件", "Snapshot is missing a core file"],
    ["核心文件 game.cfg 不含任何 [section] 行", "game.cfg contains no [section] lines"],
    ["核心文件 PersistedSettings.json 不是合法 JSON 对象", "PersistedSettings.json is not a valid JSON object"],
    ["核心文件 PersistedSettings.json 不是 JSON 对象", "PersistedSettings.json is not a JSON object"],
    ["核心文件 input.ini 为空", "input.ini is empty"],
    ["请求格式不正确", "Malformed request"],
    ["服务端未配置存储（缺少 KV 绑定 SNAPSHOTS）", "Server storage is not configured (missing KV binding SNAPSHOTS)"],
    ["保存失败，请稍后重试", "Save failed. Please try again later"],
  ];

  function localizeUploadError(text) {
    if (core.lang !== "en") return text;
    const normalize = (tail) => tail.replace(/：/g, ": ").replace(/（/g, " (").replace(/）/g, ")");
    for (const [zh, en] of UPLOAD_ERROR_MAP) {
      if (text.startsWith(zh)) return en + normalize(text.slice(zh.length));
    }
    return text;
  }

  Object.assign(core, {
    t,
    el,
    safeFileStem,
    copyText,
    pointerNotch,
    roleKey,
    roleLabel,
    attackLabel,
    roleIconNode,
    roleSeal,
    roleTag,
    canonicalRegion,
    regionLabel,
    platformKey,
    platformLabel,
    displayTitle,
    desktopParts,
    fillSelect,
    card,
    paintHero,
    cacheSources,
    cacheMark,
    summaryCell,
    renderFullSettings,
    downloadUrl,
    toProfile,
    loadProfileSettings,
    localizeUploadError,
    applyStatic,
  });
  window.LVCore = core;
})();
