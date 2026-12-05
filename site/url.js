// URL <-> state sync and History for the gallery and the detail modal.
// app.js owns state, filtering and rendering; this module keeps reloads,
// shared filter links and the browser Back button working.
(() => {
  "use strict";

  const DEFAULT_LIMIT = 60;
  const MIN_LIMIT = 60;
  const MAX_LIMIT = 6000;
  const SNAP = "snap";
  const ROLES = ["top", "jungle", "mid", "adc", "support", "other", "unclassified"];

  let state = null;
  let handlers = {};
  let pending = "";
  // Bumped on every history/open action so an async deep-link lookup that
  // resolves late cannot reopen a dialog the user already left.
  let request = 0;

  function clampLimit(raw) {
    const value = Number(raw);
    if (raw === null || raw === "" || !Number.isFinite(value) || value <= 0) return DEFAULT_LIMIT;
    return Math.min(MAX_LIMIT, Math.max(MIN_LIMIT, Math.floor(value)));
  }

  function read() {
    const params = new URLSearchParams(window.location.search);
    const region = params.get("region") || "";
    const role = params.get("role") || "";
    return {
      query: (params.get("q") || "").trim(),
      region: region === "TENCENT" || region === "RIOT" ? region : "",
      platform: (params.get("platform") || "").trim(),
      role: ROLES.includes(role) ? role : window.LVCore.roleKey(role),
      resolution: (params.get("resolution") || "").trim(),
      limit: clampLimit(params.get("limit")),
      snap: (params.get(SNAP) || "").trim(),
    };
  }

  function snap() {
    return (new URLSearchParams(window.location.search).get(SNAP) || "").trim();
  }

  // Keep a filter value from the URL selectable when it is not a known option.
  function keepFilter(select, value, label) {
    if (!value || value === "all") return;
    if ([...select.options].some((option) => option.value === value)) return;
    select.append(new Option(label || value, value));
    select.value = value;
  }

  // Write the URL filters into the app state. Kept separate from apply so a
  // popstate can replay the target entry without touching the pending snap.
  function applyFilters(target) {
    const input = read();
    target.query = input.query.toLowerCase();
    target.region = input.region || "all";
    target.platform = input.platform || "all";
    target.role = input.role || "all";
    target.resolution = input.resolution || "all";
    target.limit = input.limit;
    const search = document.getElementById("search");
    if (search) search.value = input.query;
    return input;
  }

  function apply(target) {
    pending = applyFilters(target).snap;
  }

  // Keep unrelated query parameters and the #grid anchor intact; only the
  // gallery's own parameters are rewritten.
  function address(nextSnap) {
    const params = new URLSearchParams(window.location.search);
    const put = (name, value) => {
      if (value) params.set(name, value);
      else params.delete(name);
    };
    put("q", state.query);
    put("region", state.region === "all" ? "" : state.region);
    put("platform", state.platform === "all" ? "" : state.platform);
    put("role", state.role === "all" ? "" : state.role);
    put("resolution", state.resolution === "all" ? "" : state.resolution);
    put("limit", state.limit === DEFAULT_LIMIT ? "" : String(state.limit));
    put(SNAP, nextSnap === undefined ? snap() : nextSnap);
    const search = params.toString();
    return window.location.pathname + (search ? `?${search}` : "") + window.location.hash;
  }

  function sync(nextSnap) {
    if (!state) return;
    const next = address(nextSnap);
    const here = window.location.pathname + window.location.search + window.location.hash;
    if (next !== here) window.history.replaceState(window.history.state, "", next);
  }

  // The marker tells a pushed detail entry apart from a directly opened
  // ?snap=... link, so closing only calls history.back() for the former.
  function pushed(id) {
    const entry = window.history.state;
    return !!(id && entry && entry.lvSnap === id);
  }

  function closeDetail() {
    const detail = handlers.detail ? handlers.detail() : null;
    if (!detail || !detail.isOpen()) return;
    request += 1;
    const id = snap();
    detail.close();
    if (pushed(id)) window.history.back();
    else if (id) sync("");
  }

  // A detail must not stack on the upload dialog. Close the upload when it is
  // idle; when it is busy, keep it and drop the detail parameter instead.
  function readyForDetail(id) {
    if (!handlers.uploadOpen || !handlers.uploadOpen()) return true;
    if (handlers.closeUpload && handlers.closeUpload()) return true;
    if (snap() === id) sync("");
    return false;
  }

  // Rewrite the direct ?snap= entry to the gallery and push a marked detail
  // entry, so Back closes the dialog instead of leaving the site.
  function pushDeepLink(id) {
    if (snap() !== id) return false;
    window.history.replaceState(window.history.state, "", address(""));
    window.history.pushState({ lvSnap: id }, "", address(id));
    return true;
  }

  function openDetail(id, fromStart = false) {
    const detail = handlers.detail ? handlers.detail() : null;
    if (!detail || !id || !readyForDetail(id)) return;
    const token = ++request;
    const open = (profile) => {
      if (fromStart && !pushDeepLink(id)) return;
      detail.open(profile, true, false);
    };
    const profile = handlers.find ? handlers.find(id) : null;
    if (profile) {
      open(profile);
      return;
    }
    // Uploads load after the samples; wait for both before declaring the id
    // missing. A partial or failed list must keep the link usable.
    const wait = handlers.ensureData ? Promise.resolve().then(() => handlers.ensureData()) : Promise.resolve();
    Promise.resolve(wait).then((status) => {
      if (token !== request) return;
      const late = handlers.find ? handlers.find(id) : null;
      if (late) {
        // The upload dialog can open while the list is still loading.
        if (readyForDetail(id)) open(late);
      } else if (status && status.samples && status.uploads && snap() === id) sync("");
    }).catch(() => {});
  }

  function onPopState() {
    request += 1;
    if (handlers.replay) handlers.replay();
    const id = snap();
    const detail = handlers.detail ? handlers.detail() : null;
    if (!id) {
      if (detail && detail.isOpen()) detail.close();
      return;
    }
    openDetail(id);
  }

  function show(profile) {
    const detail = handlers.detail ? handlers.detail() : null;
    if (!detail) return;
    // Apply a typed-but-not-yet-debounced search before the entry is pushed,
    // so the timer cannot rewrite the pushed detail entry afterwards.
    if (handlers.flushSearch) handlers.flushSearch();
    if (profile.id) {
      request += 1;
      window.history.pushState({ lvSnap: profile.id }, "", address(profile.id));
    }
    detail.open(profile);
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
    if (document.getElementById("detail").hidden && document.getElementById("uploadModal").hidden) {
      document.body.classList.remove("modal-open");
      setBackgroundInert(false);
    }
  }

  function start() {
    if (pending && snap() === pending) openDetail(pending, true);
  }

  function bind(options) {
    state = options.state;
    handlers = options;
    window.addEventListener("popstate", onPopState);
  }

  window.LVUrl = {
    MAX_LIMIT,
    apply,
    applyFilters,
    bind,
    closeDetail,
    keepFilter,
    lockScroll,
    show,
    start,
    sync,
    unlockScroll,
  };
})();
