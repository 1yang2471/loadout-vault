// Detail modal: one snapshot, its summary grid, lazy settings and download
// link. app.js owns the page and passes its scroll-lock callbacks to bind().
(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const core = window.LVCore;
  const {
    t,
    el,
    safeFileStem,
    pointerNotch,
    attackLabel,
    regionLabel,
    platformKey,
    platformLabel,
    displayTitle,
    desktopParts,
    roleTag,
    summaryCell,
    cacheSources,
    cacheMark,
    renderFullSettings,
    downloadUrl,
    loadProfileSettings,
  } = core;

  let handlers = {};
  let activeProfile = null;
  let lastFocus = null;

  function open(profile, focus = true, remember = focus) {
    if (remember) lastFocus = document.activeElement;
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
    if (focus) $("closeBtn").focus();
    if (handlers.onOpen) handlers.onOpen();
  }

  function close() {
    $("detail").hidden = true;
    activeProfile = null;
    if (handlers.onClose) handlers.onClose();
    // The opener card can be gone after a language switch rebuilt the grid.
    // Fall back to the first card, then to search, so focus never lands on body.
    let target = lastFocus && lastFocus.isConnected && typeof lastFocus.focus === "function"
      ? lastFocus
      : document.querySelector(".card");
    if (!target) target = document.getElementById("search");
    if (target && typeof target.focus === "function") target.focus();
    lastFocus = null;
  }

  function requestClose() {
    if (handlers.onRequestClose) handlers.onRequestClose();
    else close();
  }

  function bind(options) {
    handlers = options || {};
    $("closeBtn").addEventListener("click", requestClose);
    $("detail").addEventListener("click", (event) => {
      if (event.target === $("detail")) requestClose();
    });
  }

  window.LVDetail = {
    bind,
    open,
    close,
    isOpen: () => !$("detail").hidden,
    refresh() {
      if (activeProfile) open(activeProfile, false);
    },
  };
})();
