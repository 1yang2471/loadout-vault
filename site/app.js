(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const state = { region: "全部", platform: "全部", role: "全部", resolution: "全部", query: "" };
  let sampleProfiles = [];
  let uploadedProfiles = [];
  let lastFocus = null;

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  // The download attribute is only a suggestion, but Windows rejects some
  // characters outright; keep the saved name usable.
  function safeFileStem(value) {
    const stem = String(value || "")
      .replace(/[\\/:*?"<>|\u0000-\u001f]/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    return [...stem].slice(0, 40).join("") || "loadout";
  }

  // Windows exposes 11 notches for MouseSensitivity 1..20 (1, 2, 4, ... 20).
  function pointerNotch(sensitivity) {
    if (!sensitivity || sensitivity <= 1) return 1;
    return Math.min(11, Math.round(sensitivity / 2) + 1);
  }

  // Role names are free text: only the five common lanes get a glyph. Anything
  // else keeps its own wording and a neutral mark.
  const ROLE_KEYS = [
    ["上单", "top"], ["top", "top"],
    ["打野", "jungle"], ["jungle", "jungle"], ["jg", "jungle"],
    ["中单", "mid"], ["mid", "mid"], ["midlane", "mid"],
    ["adc", "adc"], ["下路", "adc"], ["bot", "adc"], ["bottom", "adc"],
    ["辅助", "support"], ["support", "support"], ["sup", "support"],
  ];
  const ROLE_ORDER = ["上单", "打野", "中单", "ADC", "辅助"];
  // Riot client lane icons (Community Dragon), bundled locally so the gallery
  // does not depend on a CDN or hotlink.
  const ROLE_ASSETS = {
    top: "position-top.svg",
    jungle: "position-jungle.svg",
    mid: "position-middle.svg",
    adc: "position-bottom.svg",
    support: "position-utility.svg",
  };

  function roleKey(role) {
    const needle = String(role || "").trim().toLowerCase();
    const hit = ROLE_KEYS.find(([name]) => name === needle);
    return hit ? hit[1] : "";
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

  function roleTag(role) {
    const label = role || "未分类";
    const tag = el("span", "tag tag-role");
    const icon = roleIconNode(label);
    if (icon) tag.append(icon);
    tag.append(document.createTextNode(label));
    return tag;
  }

  function platformTag(profile) {
    const text = profile.platformName ? `${profile.region} · ${profile.platformName}` : profile.region;
    return el("span", "tag", text);
  }

  function fillSelect(select, values, label) {
    const current = select.value;
    select.textContent = "";
    const all = el("option", null, "全部");
    all.value = "全部";
    select.append(all);
    for (const value of values) {
      const option = el("option", null, value);
      option.value = value;
      select.append(option);
    }
    const keep = current && [...select.options].some((option) => option.value === current);
    select.value = keep ? current : "全部";
    select.setAttribute("aria-label", label);
  }

  function allProfiles() {
    return [...uploadedProfiles, ...sampleProfiles];
  }

  function matches(profile) {
    if (state.region !== "全部" && profile.region !== state.region) return false;
    if (state.platform !== "全部" && profile.platformName !== state.platform) return false;
    if (state.role !== "全部" && profile.role !== state.role) return false;
    if (state.resolution !== "全部" && profile.resolution !== state.resolution) return false;
    if (!state.query) return true;
    const haystack = [profile.title, profile.region, profile.platformName, profile.role, profile.resolution, profile.cfgVersion].join(" ").toLowerCase();
    return haystack.includes(state.query);
  }

  function card(profile) {
    const button = el("button", "card");
    button.type = "button";
    const summary = profile.summary || {};
    const title = el("span", "card-title", profile.title);
    const tags = el("span", "tags");
    tags.append(platformTag(profile), roleTag(profile.role));
    const community = profile.source === "community";
    tags.append(el("span", "tag tag-source" + (community ? "" : " is-sample"), community ? "玩家分享" : "示例"));
    const metaParts = [
      profile.resolution,
      profile.dpi ? `${profile.dpi} DPI` : "",
      profile.osPointerSpeed ? `桌面指针 ${pointerNotch(profile.osPointerSpeed)}/11` : "",
    ].filter(Boolean);
    const meta = el("span", "card-meta", metaParts.join(" · "));
    const stats = el("span", "card-stats");
    const items = [
      [summary.mouseSpeed, "鼠标速度"],
      [summary.cameraSpeed + "%", "镜头速度"],
      [summary.keyboardCamera + "%", "键盘镜头"],
    ];
    for (const [value, label] of items) {
      const cell = el("span");
      cell.append(el("span", "stat-value", String(value)), el("span", "stat-label", label));
      stats.append(cell);
    }
    button.append(title, tags, meta, stats);
    button.addEventListener("click", () => openDetail(profile));
    return button;
  }

  // The signature detail: mouse speed as a 0-100 scale, not just a number.
  function renderScale(container, speed) {
    const value = Math.max(0, Math.min(100, Math.round(Number(speed) || 0)));
    container.textContent = "";
    const head = el("div", "scale-head");
    head.append(el("span", "scale-value", String(value)), el("span", "scale-unit", "鼠标速度 / 100"));
    const track = el("div", "scale-track");
    const fill = el("span", "scale-fill");
    fill.style.width = `${value}%`;
    track.append(fill);
    const ticks = el("div", "scale-ticks");
    for (const tick of [0, 25, 50, 75, 100]) ticks.append(el("span", null, String(tick)));
    container.append(head, track, ticks);
    container.hidden = false;
  }

  let heroPainted = false;
  function paintHero() {
    const card = $("heroCard");
    if (!card || heroPainted) return;
    const profile = sampleProfiles[0] || allProfiles()[0];
    if (!profile) return;
    heroPainted = true;
    const summary = profile.summary || {};
    card.append(el("h2", "card-title", profile.title));
    const tags = el("div", "tags");
    tags.append(platformTag(profile), roleTag(profile.role));
    const community = profile.source === "community";
    tags.append(el("span", "tag tag-source" + (community ? "" : " is-sample"), community ? "玩家分享" : "示例"));
    card.append(tags);
    const scale = el("div", "hand-scale");
    scale.style.marginTop = "18px";
    renderScale(scale, summary.mouseSpeed);
    card.append(scale);
    const bits = [
      profile.resolution,
      profile.dpi ? `${profile.dpi} DPI` : "",
      profile.osPointerSpeed ? `桌面指针 ${pointerNotch(profile.osPointerSpeed)}/11` : "",
      profile.cfgVersion ? `客户端 ${profile.cfgVersion}` : "",
    ].filter(Boolean);
    card.append(el("p", "hero-card-meta", bits.join(" · ")));
    card.hidden = false;
  }

  function render() {
    paintHero();
    const all = allProfiles();
    const list = all.filter(matches);
    const grid = $("grid");
    grid.textContent = "";
    for (const profile of list) grid.append(card(profile));
    $("empty").hidden = list.length > 0;
    $("count").textContent = list.length === all.length
      ? `共 ${all.length} 份配置`
      : `筛选出 ${list.length} 份 / 共 ${all.length} 份`;
  }

  function summaryCell(value, label) {
    const cell = el("div", "summary-cell");
    cell.append(el("div", "stat-value", String(value)), el("span", "stat-label", label));
    return cell;
  }

  function renderFullSettings(profile) {
    const body = $("settingsBody");
    body.textContent = "";
    const files = profile.settings || {};
    for (const [file, sections] of Object.entries(files)) {
      const wrap = el("section", "settings-file");
      wrap.append(el("h3", null, file));
      for (const [section, entries] of Object.entries(sections || {})) {
        const block = el("div", "settings-section");
        block.append(el("h4", null, section));
        const table = el("table", "settings-table");
        for (const [key, value] of Object.entries(entries || {})) {
          const row = el("tr");
          row.append(el("td", null, key), el("td", null, String(value)));
          table.append(row);
        }
        block.append(table);
        wrap.append(block);
      }
      body.append(wrap);
    }
  }

  function downloadUrl(profile) {
    if (profile.downloadUrl) return profile.downloadUrl;
    if (typeof profile.file === "string" && /^files\/[A-Za-z0-9._-]+\.lvs$/.test(profile.file)) return profile.file;
    return "";
  }

  function openDetail(profile) {
    lastFocus = document.activeElement;
    const kind = profile.source === "community" ? "玩家分享" : "示例";
    $("detailTitle").textContent = profile.title;
    const metaParts = [
      kind,
      profile.region,
      profile.platformName,
      profile.resolution,
      profile.dpi ? `${profile.dpi} DPI` : "",
      profile.osPointerSpeed ? `桌面指针 ${pointerNotch(profile.osPointerSpeed)}/11` : "",
      profile.mouse,
      `客户端 ${profile.cfgVersion}`,
    ].filter(Boolean);
    const detailMeta = $("detailMeta");
    detailMeta.textContent = "";
    detailMeta.append(roleTag(profile.role));
    detailMeta.append(document.createTextNode(` · ${metaParts.join(" · ")}`));
    const summary = profile.summary || {};
    const grid = $("summaryGrid");
    grid.textContent = "";
    grid.append(
      summaryCell(summary.mouseSpeed, "鼠标速度"),
      summaryCell(summary.cameraSpeed + "%", "镜头速度"),
      summaryCell(summary.keyboardCamera + "%", "键盘镜头"),
      summaryCell(summary.attackMove, "攻击移动"),
      summaryCell(profile.resolution, "分辨率"),
    );
    if (profile.dpi) grid.append(summaryCell(profile.dpi + " DPI", "鼠标 DPI"));
    if (profile.osPointerSpeed) {
      grid.append(summaryCell(`${pointerNotch(profile.osPointerSpeed)}/11`, "桌面指针速度"));
    }
    renderFullSettings(profile);
    const details = document.querySelector(".full-settings");
    if (details) details.hidden = !profile.settings || Object.keys(profile.settings).length === 0;
    const download = $("downloadBtn");
    const url = downloadUrl(profile);
    if (url) {
      download.href = url;
      const fileName = profile.file
        ? profile.file.split("/").pop()
        : `loadout-${safeFileStem(profile.title || profile.id)}.lvs`;
      download.setAttribute("download", fileName);
      download.removeAttribute("aria-disabled");
      download.textContent = "下载 .lvs";
    } else {
      download.removeAttribute("href");
      download.setAttribute("aria-disabled", "true");
      download.textContent = "下载不可用";
    }
    $("detail").hidden = false;
    $("closeBtn").focus();
  }

  function closeDetail() {
    $("detail").hidden = true;
    if (lastFocus && typeof lastFocus.focus === "function") lastFocus.focus();
    lastFocus = null;
  }

  function toProfile(snapshot) {
    return {
      id: snapshot.id,
      title: snapshot.title || "未命名",
      region: snapshot.region || "未知区服",
      platform: snapshot.platform || "",
      platformName: snapshot.platformName || "",
      role: snapshot.role || "未分类",
      resolution: snapshot.resolution || "",
      dpi: snapshot.dpi || 0,
      mouse: snapshot.mouse || "",
      osPointerSpeed: snapshot.osPointerSpeed || 0,
      osAccel: typeof snapshot.osAccel === "boolean" ? snapshot.osAccel : null,
      cfgVersion: snapshot.cfgVersion || "",
      summary: snapshot.summary || {},
      settings: {},
      downloadUrl: snapshot.downloadUrl,
      source: "community",
    };
  }

  function refreshRoleChips() {
    const box = $("role");
    if (!box) return;
    const roles = [...new Set(allProfiles().map((profile) => profile.role).filter((role) => role && role !== "全部"))];
    if (state.role !== "全部" && !roles.includes(state.role)) state.role = "全部";
    roles.sort((a, b) => {
      const ia = ROLE_ORDER.indexOf(a);
      const ib = ROLE_ORDER.indexOf(b);
      if (ia !== -1 || ib !== -1) return (ia === -1 ? ROLE_ORDER.length : ia) - (ib === -1 ? ROLE_ORDER.length : ib);
      return a.localeCompare(b, "zh-CN");
    });
    box.textContent = "";
    for (const role of ["全部", ...roles]) {
      const chip = el("button", "role-chip");
      chip.type = "button";
      chip.dataset.role = role;
      const active = state.role === role;
      chip.setAttribute("aria-pressed", active ? "true" : "false");
      if (role !== "全部") {
        const icon = roleIconNode(role);
        if (icon) chip.append(icon);
      }
      chip.append(document.createTextNode(role));
      chip.addEventListener("click", () => {
        state.role = role;
        refreshRoleChips();
        render();
        const activeChip = [...box.querySelectorAll(".role-chip")].find((node) => node.dataset.role === role);
        if (activeChip) activeChip.focus();
      });
      box.append(chip);
    }
  }

  function refreshFilters() {
    const all = allProfiles();
    const unique = (key) => [...new Set(all.map((profile) => profile[key]).filter(Boolean))];
    fillSelect($("region"), unique("region"), "区服");
    fillSelect($("platform"), unique("platformName"), "大区");
    fillSelect($("resolution"), unique("resolution"), "分辨率");
    refreshRoleChips();
  }

  async function loadUploads() {
    try {
      const response = await fetch("api/snapshots", { cache: "no-store" });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      uploadedProfiles = (data.snapshots || []).map(toProfile);
    } catch {
      uploadedProfiles = [];
      setUploadStatus("设置库暂时不可用，先显示示例配置。", true);
    }
  }

  function setUploadStatus(text, isError) {
    const status = $("uploadStatus");
    if (!status) return;
    status.hidden = !text;
    status.textContent = text || "";
    status.classList.toggle("is-error", !!isError);
  }

  async function uploadFile(file, role) {
    const fail = (text) => {
      if (!$("uploadModal").hidden) $("uploadError").textContent = text;
      else setUploadStatus(text, true);
    };
    if (!file.name.toLowerCase().endsWith(".lvs")) {
      fail("只接受 .lvs 快照文件");
      return;
    }
    $("uploadError").textContent = "";
    setUploadStatus(`正在上传 ${file.name}…`, false);
    try {
      const form = new FormData();
      form.append("file", file);
      if (role) form.append("role", role);
      const response = await fetch("api/upload", { method: "POST", body: form });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      uploadedProfiles.unshift(toProfile({ ...data.profile, id: data.id, downloadUrl: `/api/download/${data.id}` }));
      refreshFilters();
      render();
      closeUpload();
      setUploadStatus(`已上传：${data.profile.title}`, false);
    } catch (err) {
      fail(`上传失败：${err && err.message ? err.message : err}`);
    }
  }

  function openUpload() {
    $("uploadError").textContent = "";
    $("uploadModal").hidden = false;
    $("uploadRole").focus();
  }

  function closeUpload() {
    $("uploadModal").hidden = true;
    $("uploadBtn").focus();
  }

  function renderUploadRoleChips() {
    const box = $("uploadRoleChips");
    const input = $("uploadRole");
    if (!box || !input) return;
    box.textContent = "";
    for (const role of ROLE_ORDER) {
      const chip = el("button", "role-chip");
      chip.type = "button";
      const icon = roleIconNode(role);
      if (icon) chip.append(icon);
      chip.append(document.createTextNode(role));
      chip.addEventListener("click", () => {
        input.value = role;
        input.focus();
      });
      box.append(chip);
    }
  }

  function bindUpload() {
    const button = $("uploadBtn");
    if (!button) return;
    renderUploadRoleChips();
    button.addEventListener("click", openUpload);
    $("uploadClose").addEventListener("click", closeUpload);
    $("uploadCancel").addEventListener("click", closeUpload);
    $("uploadModal").addEventListener("click", (event) => {
      if (event.target === $("uploadModal")) closeUpload();
    });
    $("uploadPick").addEventListener("click", () => {
      const input = document.createElement("input");
      input.type = "file";
      input.accept = ".lvs";
      input.onchange = () => {
        if (input.files && input.files[0]) {
          uploadFile(input.files[0], $("uploadRole").value.trim());
        }
      };
      input.click();
    });
  }

  async function init() {
    let samplesLoaded = false;
    try {
      const response = await fetch("data/settings.json", { cache: "no-store" });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      sampleProfiles = (data.profiles || []).map((profile) => ({ ...profile, source: "sample" }));
      $("updated").textContent = data.updatedAt ? `更新于 ${data.updatedAt}` : "";
      samplesLoaded = true;
    } catch {
      $("count").textContent = "示例配置加载失败，请刷新重试。";
    }

    await loadUploads();
    refreshFilters();
    if (samplesLoaded || uploadedProfiles.length) render();

    $("search").addEventListener("input", (event) => {
      state.query = event.target.value.trim().toLowerCase();
      render();
    });
    for (const [id, key] of [["region", "region"], ["platform", "platform"], ["resolution", "resolution"]]) {
      $(id).addEventListener("change", (event) => {
        state[key] = event.target.value;
        render();
      });
    }
    $("closeBtn").addEventListener("click", closeDetail);
    $("detail").addEventListener("click", (event) => {
      if (event.target === $("detail")) closeDetail();
    });
    const trapTab = (container, event) => {
      const focusables = [...container.querySelectorAll('button, a[href], input, summary, [tabindex]:not([tabindex="-1"])')]
        .filter((node) => !node.disabled && node.offsetParent !== null);
      if (!focusables.length) return;
      const index = focusables.indexOf(document.activeElement);
      // -1 means focus is outside the dialog (background or browser chrome):
      // wrap forward Tab to the first control and Shift+Tab to the last.
      if (event.shiftKey && (index <= 0 || index === -1)) {
        event.preventDefault();
        focusables[focusables.length - 1].focus();
      } else if (!event.shiftKey && (index === -1 || index === focusables.length - 1)) {
        event.preventDefault();
        focusables[0].focus();
      }
    };
    document.addEventListener("keydown", (event) => {
      const upload = $("uploadModal");
      if (!upload.hidden) {
        if (event.key === "Escape") closeUpload();
        else if (event.key === "Tab") trapTab(upload, event);
        return;
      }
      if ($("detail").hidden) return;
      if (event.key === "Escape") {
        closeDetail();
        return;
      }
      if (event.key !== "Tab") return;
      trapTab($("detail"), event);
    });
    bindUpload();
  }

  init();
})();