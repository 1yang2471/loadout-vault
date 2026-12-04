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
    roleKey,
    roleLabel,
    canonicalRegion,
    regionLabel,
    platformKey,
    platformLabel,
    displayTitle,
    fillSelect,
    roleIconNode,
    card,
    paintHero,
    toProfile,
    applyStatic,
  } = core;

  const PAGE_SIZE = 60;
  const SEARCH_DELAY = 150;
  const state = {
    region: ALL,
    platform: ALL,
    role: ALL,
    resolution: ALL,
    query: "",
    lang: "zh-CN",
    limit: PAGE_SIZE,
  };
  const NO_OP = {
    bind() {},
    open() {},
    close() {},
    isOpen: () => false,
    refresh() {},
    clearStatus() {},
    setStatus() {},
    isBusy: () => false,
    localize() {},
  };
  let Upload = NO_OP;
  let Detail = NO_OP;
  let sampleProfiles = [];
  let uploadedProfiles = [];
  let i18n = null;
  let updatedAt = "";
  let samplesLoaded = false;
  let dataPending = true;
  let uploadsFailed = false;
  let uploadsPromise = null;
  let searchTimer = null;

  function allProfiles() {
    return [...uploadedProfiles, ...sampleProfiles];
  }

  function roleUnclassified(profile) {
    const raw = String(profile.role || "").trim().toLowerCase();
    return !raw || raw === "未分类" || raw === "unclassified";
  }

  function matches(profile) {
    if (state.region !== ALL && canonicalRegion(profile.region) !== state.region) return false;
    if (state.platform !== ALL && platformKey(profile) !== state.platform) return false;
    if (state.role !== ALL) {
      if (state.role === "unclassified") {
        if (!roleUnclassified(profile)) return false;
      } else if (state.role === "other") {
        if (roleUnclassified(profile) || roleKey(profile.role)) return false;
      } else if (roleKey(profile.role) !== state.role) {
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

  function focusedCardId() {
    const active = document.activeElement;
    return active && active.classList.contains("card") && active.dataset.id ? active.dataset.id : "";
  }

  function render() {
    if (dataPending) return;
    const all = allProfiles();
    paintHero(sampleProfiles[0]);
    const list = all.filter(matches);
    const grid = $("grid");
    const keepFocus = focusedCardId();
    grid.textContent = "";
    const visible = list.slice(0, state.limit);
    for (const profile of visible) grid.append(card(profile, (target) => Detail.open(target)));
    const remaining = list.length - visible.length;
    const more = $("loadMore");
    more.hidden = remaining <= 0;
    if (remaining > 0) more.textContent = t("pagination.more", { count: remaining });
    const count = $("count");
    const text = list.length === all.length
      ? t("count.all", { count: all.length })
      : t("count.filtered", { count: list.length, total: all.length });
    if (count.textContent !== text) count.textContent = text;
    const empty = $("empty");
    empty.hidden = list.length > 0;
    if (!list.length) {
      const label = activeFilterLabel();
      $("emptyText").textContent = label ? t("empty.known", { value: label }) : t("empty.text");
      $("clearFilters").hidden = !label;
    }
    if (keepFocus) {
      const next = [...grid.querySelectorAll(".card")].find((node) => node.dataset.id === keepFocus);
      if (next) next.focus();
    }
  }

  // The two modals share one backdrop lock: hide the page from AT and stop it
  // from scrolling or taking focus while a dialog is open.
  function setBackgroundInert(on) {
    for (const node of document.querySelectorAll("body > header, body > main, body > footer, body > .skip-link")) {
      if (on) {
        node.setAttribute("inert", "");
        node.setAttribute("aria-hidden", "true");
      } else {
        node.removeAttribute("inert");
        node.removeAttribute("aria-hidden");
      }
    }
  }

  function lockScroll() {
    document.body.classList.add("modal-open");
    setBackgroundInert(true);
  }

  function unlockScroll() {
    if ($("detail").hidden && $("uploadModal").hidden) {
      document.body.classList.remove("modal-open");
      setBackgroundInert(false);
    }
  }

  function refreshRoleChips() {
    const box = $("role");
    if (!box) return;
    const profiles = allProfiles();
    const hasOther = profiles.some((profile) => !roleUnclassified(profile) && !roleKey(profile.role));
    const hasUnclassified = profiles.some(roleUnclassified);
    const keys = [
      ALL,
      ...ROLE_ORDER,
      ...(hasOther ? ["other"] : []),
      ...(hasUnclassified ? ["unclassified"] : []),
    ];
    if (state.role !== ALL && !keys.includes(state.role)) state.role = ALL;
    const active = document.activeElement;
    const focused = active && active.classList.contains("role-chip") && box.contains(active)
      ? active.dataset.role
      : "";
    box.textContent = "";
    for (const key of keys) {
      const chip = el("button", "role-chip");
      chip.type = "button";
      chip.dataset.role = key;
      const isActive = state.role === key;
      chip.setAttribute("aria-pressed", isActive ? "true" : "false");
      if (key !== ALL) {
        const icon = roleIconNode(key);
        if (icon) chip.append(icon);
      }
      chip.append(document.createTextNode(key === ALL ? t("filters.all") : t(`roles.${key}`)));
      chip.addEventListener("click", () => {
        state.role = key;
        state.limit = PAGE_SIZE;
        refreshRoleChips();
        render();
      });
      box.append(chip);
    }
    if (focused) {
      const next = [...box.querySelectorAll(".role-chip")].find((node) => node.dataset.role === focused);
      if (next) next.focus();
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

  function fetchSignal() {
    return typeof AbortSignal !== "undefined" && AbortSignal.timeout
      ? AbortSignal.timeout(8000)
      : undefined;
  }

  async function loadSamples() {
    try {
      const response = await fetch("data/settings.json", { cache: "no-store", signal: fetchSignal() });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      sampleProfiles = (data.profiles || []).map((profile) => ({ ...profile, source: "sample" }));
      updatedAt = data.updatedAt || "";
      samplesLoaded = true;
    } catch {
      sampleProfiles = [];
    }
  }

  // One list request at a time; a failed load is retried by reopening the
  // upload modal (and is re-read after every successful upload).
  // The API may answer with every snapshot at once or page through KV with
  // nextCursor; both shapes end up in one newest-first array here.
  const MAX_PAGES = 10;
  function loadUploads() {
    if (uploadsPromise) return uploadsPromise;
    uploadsPromise = (async () => {
      try {
        const items = [];
        const seen = new Set();
        let cursor = "";
        for (let page = 0; page < MAX_PAGES; page += 1) {
          const params = new URLSearchParams({ limit: "1000" });
          if (cursor) params.set("cursor", cursor);
          const response = await fetch(`api/snapshots?${params}`, { cache: "no-store", signal: fetchSignal() });
          // A cursor can go stale while a visitor is paging; keep the pages
          // already loaded instead of blanking the gallery.
          if (response.status === 400 && cursor) break;
          if (!response.ok) throw new Error("HTTP " + response.status);
          const data = await response.json();
          items.push(...(data.snapshots || []));
          cursor = data.nextCursor || "";
          if (!cursor || seen.has(cursor)) break;
          seen.add(cursor);
        }
        items.sort((a, b) => String(b.createdAt || "").localeCompare(String(a.createdAt || "")));
        uploadedProfiles = items.map(toProfile);
        uploadsFailed = false;
        Upload.clearStatus("upload.unavailable");
      } catch {
        // A transient list failure must not replace a gallery that is already
        // on screen; keep it and let the next open/upload retry.
        uploadsFailed = true;
        if (!uploadedProfiles.length) Upload.setStatus("upload.unavailable", null, true);
      } finally {
        uploadsPromise = null;
      }
    })();
    return uploadsPromise;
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
      if (!dataPending) {
        if (samplesLoaded || uploadedProfiles.length) render();
        else $("count").textContent = t("count.failed");
      }
      Upload.localize();
      Detail.refresh();
      $("langSelect").value = lang;
    };
    const reduceMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!reduceMotion && document.startViewTransition) document.startViewTransition(apply);
    else apply();
  }

  function bindControls() {
    $("langSelect").addEventListener("change", (event) => setLang(event.target.value));
    $("search").addEventListener("input", (event) => {
      const query = event.target.value.trim().toLowerCase();
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => {
        if (query === state.query) return;
        state.query = query;
        state.limit = PAGE_SIZE;
        render();
      }, SEARCH_DELAY);
    });
    $("region").addEventListener("change", (event) => {
      state.region = event.target.value;
      // A server from the previous region is never valid in the new one.
      state.platform = ALL;
      state.limit = PAGE_SIZE;
      refreshFilters();
      render();
    });
    for (const id of ["platform", "resolution"]) {
      $(id).addEventListener("change", (event) => {
        state[id] = event.target.value;
        state.limit = PAGE_SIZE;
        render();
      });
    }
    $("clearFilters").addEventListener("click", () => {
      clearTimeout(searchTimer);
      state.region = ALL;
      state.platform = ALL;
      state.role = ALL;
      state.resolution = ALL;
      state.query = "";
      state.limit = PAGE_SIZE;
      $("search").value = "";
      refreshFilters();
      render();
      $("search").focus();
    });
    $("loadMore").addEventListener("click", () => {
      const before = $("grid").querySelectorAll(".card").length;
      state.limit += PAGE_SIZE;
      render();
      const cards = $("grid").querySelectorAll(".card");
      if (cards[before]) cards[before].focus();
    });
  }

  function bindModals() {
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
      if (!$("uploadModal").hidden) {
        if (event.key === "Escape" && !Upload.isBusy()) Upload.close();
        else if (event.key === "Tab") trapTab($("uploadModal"), event);
        return;
      }
      if (!Detail.isOpen()) return;
      if (event.key === "Escape") {
        Detail.close();
        return;
      }
      if (event.key !== "Tab") return;
      trapTab($("detail"), event);
    });
  }

  function bindUpload() {
    Upload.bind({
      onOpen() {
        lockScroll();
        // A failed list load disabled nothing: opening the modal retries it.
        if (uploadsFailed) {
          loadUploads().then(() => {
            refreshFilters();
            render();
          });
        }
      },
      onClose: unlockScroll,
      async onUploaded(data) {
        // KV is eventually consistent: the new key may not be in the next
        // list yet. Insert the profile the upload response already contains,
        // then refresh in the background to pick up server-side metadata.
        let local = null;
        if (data && data.profile && data.id) {
          local = toProfile({
            ...data.profile,
            id: data.id,
            downloadUrl: `/api/download/${data.id}`,
          });
          uploadedProfiles = [local, ...uploadedProfiles.filter((item) => item.id !== data.id)];
          uploadsFailed = false;
          refreshFilters();
          render();
        }
        await loadUploads();
        // The refresh replaces the whole list; re-add the upload if KV has
        // not caught up yet.
        if (local && !uploadedProfiles.some((item) => item.id === local.id)) {
          uploadedProfiles = [local, ...uploadedProfiles];
        }
        refreshFilters();
        render();
      },
    });
  }

  async function init() {
    Upload = window.LVUpload || NO_OP;
    Detail = window.LVDetail || NO_OP;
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
    bindControls();
    bindModals();
    bindUpload();
    Detail.bind({ onOpen: lockScroll, onClose: unlockScroll });

    // Render the bundled samples as soon as they arrive. The uploaded list is
    // a separate request that may page 10 times on a slow library; it must not
    // hold the first screen hostage.
    await loadSamples();
    dataPending = false;
    renderUpdated();
    refreshFilters();
    render();
    if (!samplesLoaded && !uploadedProfiles.length) $("count").textContent = t("count.failed");
    loadUploads().then(() => {
      refreshFilters();
      render();
      if (!samplesLoaded && !uploadedProfiles.length) $("count").textContent = t("count.failed");
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init, { once: true });
  } else {
    init();
  }
})();
