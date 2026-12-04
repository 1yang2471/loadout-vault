(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const core = window.LVCore;
  const {
    ALL,
    CN_PLATFORMS,
    GLOBAL_PLATFORMS,
    KNOWN_PLATFORMS,
    KNOWN_RESOLUTIONS,
    ROLE_ORDER,
    t,
    el,
    safeFileStem,
    pointerNotch,
    roleKey,
    roleLabel,
    attackLabel,
    canonicalRegion,
    regionLabel,
    platformKey,
    platformLabel,
    displayTitle,
    desktopParts,
    fillSelect,
    roleTag,
    roleIconNode,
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
  } = core;

  const state = { region: ALL, platform: ALL, role: ALL, resolution: ALL, query: "", lang: "zh-CN" };
  let sampleProfiles = [];
  let uploadedProfiles = [];
  let lastFocus = null;
  let activeProfile = null;
  let i18n = null;
  let updatedAt = "";
  let uploadStatus = null;
  let samplesLoaded = false;
  let uploadsAvailable = true;

  function allProfiles() {
    return [...uploadedProfiles, ...sampleProfiles];
  }

  function matches(profile) {
    if (state.region !== ALL && canonicalRegion(profile.region) !== state.region) return false;
    if (state.platform !== ALL && platformKey(profile) !== state.platform) return false;
    if (state.role !== ALL) {
      const key = roleKey(profile.role);
      if (state.role === "other") {
        if (key) return false;
      } else if (key !== state.role) {
        return false;
      }
    }
    if (state.resolution !== ALL && profile.resolution !== state.resolution) return false;
    if (!state.query) return true;
    const haystack = [
      displayTitle(profile),
      profile.title,
      profile.region,
      profile.platform,
      profile.platformName,
      profile.role,
      regionLabel(profile.region),
      platformLabel(platformKey(profile), profile.platformName),
      roleLabel(profile.role),
      profile.resolution,
      profile.cfgVersion,
    ].join(" ").toLowerCase();
    return haystack.includes(state.query);
  }

  function activeFilterLabel() {
    const parts = [];
    if (state.region !== ALL) parts.push(regionLabel(state.region));
    if (state.platform !== ALL) parts.push(platformLabel(state.platform));
    if (state.resolution !== ALL) parts.push(state.resolution);
    if (state.role !== ALL) parts.push(t(`roles.${state.role}`));
    if (state.query) parts.push(state.query);
    return parts.join(" + ");
  }

  function render() {
    const all = allProfiles();
    paintHero(sampleProfiles[0]);
    const list = all.filter(matches);
    const grid = $("grid");
    grid.textContent = "";
    for (const profile of list) grid.append(card(profile, openDetail));
    $("count").textContent = list.length === all.length
      ? t("count.all", { count: all.length })
      : t("count.filtered", { count: list.length, total: all.length });
    const empty = $("empty");
    empty.hidden = list.length > 0;
    if (!list.length) {
      const label = activeFilterLabel();
      $("emptyText").textContent = label ? t("empty.known", { value: label }) : t("empty.text");
      $("clearFilters").hidden = !(label);
    }
  }

  function lockScroll() {
    document.body.classList.add("modal-open");
  }

  function unlockScroll() {
    if ($("detail").hidden && $("uploadModal").hidden) document.body.classList.remove("modal-open");
  }

  function openDetail(profile, focus = true) {
    if (focus) lastFocus = document.activeElement;
    activeProfile = profile;
    const kind = profile.source === "community" ? t("detail.community") : t("detail.sample");
    $("detailTitle").textContent = displayTitle(profile);
    const metaParts = [
      kind,
      regionLabel(profile.region),
      platformLabel(platformKey(profile), profile.platformName),
      profile.resolution,
      profile.dpi ? `${profile.dpi} DPI` : "",
      profile.osPointerSpeed ? t("card.pointer", { notch: pointerNotch(profile.osPointerSpeed) }) : "",
      profile.mouse,
      profile.cfgVersion ? t("detail.client", { version: profile.cfgVersion }) : "",
    ].filter(Boolean);
    const detailMeta = $("detailMeta");
    detailMeta.textContent = "";
    detailMeta.append(roleTag(profile.role));
    detailMeta.append(document.createTextNode(` · ${metaParts.join(" · ")}`));
    const summary = profile.summary || {};
    const grid = $("summaryGrid");
    grid.textContent = "";
    const stat = (value, suffix = "") => (Number.isFinite(value) ? value + suffix : "—");
    grid.append(
      summaryCell(stat(summary.mouseSpeed) + cacheMark(summary, "mouseSpeed"), t("detail.mouse")),
      summaryCell(stat(summary.cameraSpeed, "%") + cacheMark(summary, "cameraSpeed"), t("detail.camera")),
      summaryCell(stat(summary.keyboardCamera, "%") + cacheMark(summary, "keyboardCamera"), t("detail.keyboard")),
      summaryCell((attackLabel(summary.attackMove) || "—") + cacheMark(summary, "attackMove"), t("detail.attack")),
      summaryCell(profile.resolution || "—", t("detail.resolution")),
    );
    const cacheNote = $("cacheNote");
    if (cacheNote) cacheNote.hidden = !cacheSources(summary);
    if (profile.dpi) grid.append(summaryCell(profile.dpi + " DPI", t("detail.dpi")));
    const pointer = profile.osPointerSpeed
      ? `${t("detail.pointer")} ${pointerNotch(profile.osPointerSpeed)}/11`
      : "";
    const desktop = desktopParts(profile);
    if (desktop) {
      const cell = summaryCell([desktop, pointer].filter(Boolean).join(" · "), t("detail.reference"));
      cell.classList.add("summary-cell-wide");
      grid.append(cell);
    } else if (pointer) {
      const cell = summaryCell(`${pointerNotch(profile.osPointerSpeed)}/11`, t("detail.pointer"));
      cell.classList.add("summary-cell-wide");
      grid.append(cell);
    }
    renderFullSettings(profile);
    const details = document.querySelector(".full-settings");
    if (details) details.hidden = false;
    const hasSettings = profile.settings && Object.keys(profile.settings).length > 0;
    if (!hasSettings && profile.source === "community") {
      $("settingsBody").textContent = "";
      $("settingsBody").append(el("p", "settings-note", t("detail.settingsLoading")));
      loadProfileSettings(profile).then((settings) => {
        if (activeProfile !== profile) return;
        if (settings && Object.keys(settings).length) {
          profile.settings = settings;
          renderFullSettings(profile);
        } else {
          $("settingsBody").textContent = "";
          $("settingsBody").append(el("p", "settings-note", t("detail.uploadOnly")));
        }
      }).catch(() => {
        if (activeProfile !== profile) return;
        $("settingsBody").textContent = "";
        $("settingsBody").append(el("p", "settings-note", t("detail.uploadFailed")));
      });
    } else if (!hasSettings) {
      $("settingsBody").textContent = "";
      $("settingsBody").append(el("p", "settings-note", t("detail.uploadOnly")));
    }
    const download = $("downloadBtn");
    const url = downloadUrl(profile);
    if (url) {
      download.href = url;
      const fileName = profile.file
        ? profile.file.split("/").pop()
        : `loadout-${safeFileStem(displayTitle(profile) || profile.id)}.lvs`;
      download.setAttribute("download", fileName);
      download.removeAttribute("aria-disabled");
      download.textContent = t("detail.download");
    } else {
      download.removeAttribute("href");
      download.setAttribute("aria-disabled", "true");
      download.textContent = t("detail.unavailable");
    }
    $("detail").hidden = false;
    lockScroll();
    if (focus) $("closeBtn").focus();
  }

  function closeDetail() {
    $("detail").hidden = true;
    unlockScroll();
    activeProfile = null;
    if (lastFocus && typeof lastFocus.focus === "function") lastFocus.focus();
    lastFocus = null;
  }

  function refreshRoleChips() {
    const box = $("role");
    if (!box) return;
    const hasOther = allProfiles().some((profile) => !roleKey(profile.role));
    const keys = [ALL, ...ROLE_ORDER, ...(hasOther ? ["other"] : [])];
    if (state.role !== ALL && !keys.includes(state.role)) state.role = ALL;
    box.textContent = "";
    for (const key of keys) {
      const chip = el("button", "role-chip");
      chip.type = "button";
      chip.dataset.role = key;
      const active = state.role === key;
      chip.setAttribute("aria-pressed", active ? "true" : "false");
      if (key !== ALL) {
        const icon = roleIconNode(key);
        if (icon) chip.append(icon);
      }
      chip.append(document.createTextNode(key === ALL ? t("filters.all") : t(`roles.${key}`)));
      chip.addEventListener("click", () => {
        state.role = key;
        refreshRoleChips();
        render();
        const activeChip = [...box.querySelectorAll(".role-chip")].find((node) => node.dataset.role === key);
        if (activeChip) activeChip.focus();
      });
      box.append(chip);
    }
  }

  function refreshFilters() {
    const all = allProfiles();
    fillSelect($("region"), [
      {
        options: [
          { value: "TENCENT", label: t("regions.TENCENT") },
          { value: "RIOT", label: t("regions.RIOT") },
        ],
      },
    ], state.region);
    const presentPlatforms = new Set(all.map(platformKey));
    const groups = [];
    if (state.region !== "RIOT") {
      groups.push({ label: t("regions.TENCENT"), options: CN_PLATFORMS.map((id) => ({ value: id, label: platformLabel(id, id) })) });
    }
    if (state.region !== "TENCENT") {
      groups.push({ label: t("regions.RIOT"), options: GLOBAL_PLATFORMS.map((id) => ({ value: id, label: platformLabel(id, id) })) });
    }
    const extra = [...presentPlatforms].filter((id) => id !== "unknown" && !KNOWN_PLATFORMS.includes(id));
    if (extra.length) {
      groups.push({ label: t("filters.other"), options: extra.map((id) => ({ value: id, label: platformLabel(id, id) })) });
    }
    if (presentPlatforms.has("unknown")) {
      groups.push({ options: [{ value: "unknown", label: t("filters.unknown") }] });
    }
    fillSelect($("platform"), groups, state.platform);
    const presentResolutions = [...new Set(all.map((profile) => profile.resolution).filter(Boolean))];
    const resolutions = [...new Set([...KNOWN_RESOLUTIONS, ...presentResolutions])].sort();
    fillSelect($("resolution"), [{ options: resolutions.map((value) => ({ value, label: value })) }], state.resolution);
    refreshRoleChips();
  }

  async function loadUploads() {
    try {
      const response = await fetch("api/snapshots", {
        cache: "no-store",
        signal: typeof AbortSignal !== "undefined" && AbortSignal.timeout ? AbortSignal.timeout(8000) : undefined,
      });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      uploadedProfiles = (data.snapshots || []).map(toProfile);
      setUploadAvailability(true);
    } catch {
      uploadedProfiles = [];
      setUploadAvailability(false);
      setUploadStatus("upload.unavailable", null, true);
    }
  }

  function setUploadAvailability(available) {
    uploadsAvailable = available;
    const button = $("uploadBtn");
    if (!button) return;
    button.disabled = !available;
    if (available) button.removeAttribute("aria-disabled");
    else button.setAttribute("aria-disabled", "true");
  }

  function paintUploadStatus() {
    const status = $("uploadStatus");
    if (!status) return;
    if (!uploadStatus) {
      status.hidden = true;
      status.textContent = "";
      status.classList.remove("is-error");
      return;
    }
    status.hidden = false;
    status.textContent = t(uploadStatus.key, uploadStatus.vars);
    status.classList.toggle("is-error", !!uploadStatus.isError);
  }

  function setUploadStatus(key, vars, isError) {
    uploadStatus = key ? { key, vars, isError } : null;
    paintUploadStatus();
  }

  async function uploadFile(file, role) {
    if (!uploadsAvailable) return;
    const fail = (key, vars) => {
      if (!$("uploadModal").hidden) $("uploadError").textContent = t(key, vars);
      else setUploadStatus(key, vars, true);
    };
    if (!file.name.toLowerCase().endsWith(".lvs")) {
      fail("upload.invalid");
      return;
    }
    $("uploadError").textContent = "";
    setUploadStatus("upload.uploading", { name: file.name }, false);
    try {
      const form = new FormData();
      form.append("file", file);
      if (role) form.append("role", role);
      const response = await fetch("api/upload", { method: "POST", body: form });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      const profile = toProfile({ ...data.profile, id: data.id, downloadUrl: `/api/download/${data.id}` });
      uploadedProfiles.unshift(profile);
      refreshFilters();
      render();
      closeUpload();
      setUploadStatus("upload.success", { title: displayTitle(profile) }, false);
    } catch (err) {
      const text = err && err.message ? err.message : String(err);
      fail("upload.failed", { error: localizeUploadError(text) });
    }
  }

  function openUpload() {
    if (!uploadsAvailable) return;
    $("uploadError").textContent = "";
    $("uploadModal").hidden = false;
    lockScroll();
    $("uploadRole").focus();
  }

  function closeUpload() {
    $("uploadModal").hidden = true;
    unlockScroll();
    $("uploadBtn").focus();
  }

  function renderUploadRoleChips() {
    const box = $("uploadRoleChips");
    const input = $("uploadRole");
    if (!box || !input) return;
    box.textContent = "";
    for (const key of ROLE_ORDER) {
      const chip = el("button", "role-chip");
      chip.type = "button";
      const icon = roleIconNode(key);
      if (icon) chip.append(icon);
      chip.append(document.createTextNode(t(`roles.${key}`)));
      chip.addEventListener("click", () => {
        input.value = t(`roles.${key}`);
        input.focus();
      });
      box.append(chip);
    }
  }

  function renderUpdated() {
    $("updated").textContent = updatedAt ? t("footer.updated", { date: updatedAt }) : "";
  }

  function setMeta() {
    const meta = i18n[state.lang] || i18n["zh-CN"];
    document.title = meta.meta.title;
    document.documentElement.lang = state.lang;
    const set = (selector, value) => {
      const node = document.querySelector(selector);
      if (node) node.setAttribute("content", value);
    };
    set('meta[name="description"]', meta.meta.description);
    set('meta[property="og:title"]', meta.meta.ogTitle);
    set('meta[property="og:description"]', meta.meta.ogDescription);
    set('meta[property="og:site_name"]', meta.meta.siteName);
    set('meta[property="og:image:alt"]', meta.meta.ogAlt);
    set('meta[property="og:locale"]', state.lang === "en" ? "en_US" : "zh_CN");
  }

  function setLang(lang) {
    if (!i18n || !i18n[lang] || lang === state.lang) return;
    state.lang = lang;
    core.lang = lang;
    try { localStorage.setItem("lv.lang", lang); } catch {}
    const apply = () => {
      applyStatic();
      setMeta();
      renderUpdated();
      refreshFilters();
      paintHero(sampleProfiles[0], true);
      if (samplesLoaded || uploadedProfiles.length) render();
      else $("count").textContent = t("count.failed");
      paintUploadStatus();
      renderUploadRoleChips();
      if (activeProfile && !$("detail").hidden) openDetail(activeProfile, false);
      $("langSelect").value = lang;
    };
    const reduceMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!reduceMotion && document.startViewTransition) document.startViewTransition(apply);
    else apply();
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
    i18n = window.LV_I18N || { "zh-CN": {} };
    const saved = (() => { try { return localStorage.getItem("lv.lang"); } catch { return ""; } })();
    const nav = (navigator.language || "zh-CN").toLowerCase();
    state.lang = saved && i18n[saved] ? saved : (nav.startsWith("zh") ? "zh-CN" : "en");
    if (!i18n[state.lang]) state.lang = "zh-CN";
    core.lang = state.lang;
    $("langSelect").value = state.lang;
    document.documentElement.lang = state.lang;
    applyStatic();
    setMeta();

    try {
      const response = await fetch("data/settings.json", {
        cache: "no-store",
        signal: typeof AbortSignal !== "undefined" && AbortSignal.timeout ? AbortSignal.timeout(8000) : undefined,
      });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      sampleProfiles = (data.profiles || []).map((profile) => ({ ...profile, source: "sample" }));
      updatedAt = data.updatedAt || "";
      renderUpdated();
      samplesLoaded = true;
    } catch {
      $("count").textContent = t("count.failed");
    }

    await loadUploads();
    refreshFilters();
    if (samplesLoaded || uploadedProfiles.length) render();

    $("langSelect").addEventListener("change", (event) => setLang(event.target.value));
    $("search").addEventListener("input", (event) => {
      state.query = event.target.value.trim().toLowerCase();
      render();
    });
    $("region").addEventListener("change", (event) => {
      state.region = event.target.value;
      // A server from the previous region is never valid in the new one.
      state.platform = ALL;
      refreshFilters();
      render();
    });
    for (const id of ["platform", "resolution"]) {
      $(id).addEventListener("change", (event) => {
        state[id] = event.target.value;
        render();
      });
    }
    $("clearFilters").addEventListener("click", () => {
      state.region = ALL;
      state.platform = ALL;
      state.role = ALL;
      state.resolution = ALL;
      state.query = "";
      $("search").value = "";
      refreshFilters();
      render();
      $("search").focus();
    });
    $("closeBtn").addEventListener("click", closeDetail);
    $("detail").addEventListener("click", (event) => {
      if (event.target === $("detail")) closeDetail();
    });
    const trapTab = (container, event) => {
      const focusables = [...container.querySelectorAll('button, a[href], input, summary, [tabindex]:not([tabindex="-1"])')]
        .filter((node) => !node.disabled && node.offsetParent !== null);
      if (!focusables.length) return;
      const index = focusables.indexOf(document.activeElement);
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
