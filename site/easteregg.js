// The B easter egg: a letter that surfaces now and then, never on top of a
// control the user is about to click. Placement and timing are pure functions
// so they can be tested without a browser; the DOM half only runs in a page.
(function (root, factory) {
  const api = factory();
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  if (root) root.LVEgg = api;
})(typeof globalThis !== "undefined" ? globalThis : this, function () {
  "use strict";

  const EGG_SIZE = { width: 40, height: 44 };
  const EDGE = 32;
  const GAP = 12;
  const ATTEMPTS = 12;
  const FIRST_MIN = 8000;
  const FIRST_MAX = 15000;
  const NEXT_MIN = 90000;
  const NEXT_MAX = 180000;
  const HOLD_MS = 2000;
  const HOLD_MOBILE_MS = 2500;
  const MOBILE_MAX = 640;
  const FADE_MS = 400;
  const IMAGE = "assets/blg.jpg";

  function intersects(a, b) {
    return a.x < b.x + b.width
      && a.x + a.width > b.x
      && a.y < b.y + b.height
      && a.y + a.height > b.y;
  }

  // An obstacle is inflated by the clearance the egg keeps from any control.
  function inflate(rect, gap) {
    return { x: rect.x - gap, y: rect.y - gap, width: rect.width + gap * 2, height: rect.height + gap * 2 };
  }

  // A spot is a rect that does not touch any inflated obstacle. When every
  // candidate is covered, returns null: the egg skips this round instead of
  // landing on a button.
  function pickSpot(random, viewport, obstacles, size, gap, edge, attempts) {
    const box = size || EGG_SIZE;
    const clearance = gap === undefined ? GAP : gap;
    const margin = edge === undefined ? EDGE : edge;
    const tries = attempts || ATTEMPTS;
    const maxX = Math.max(0, viewport.width - box.width - margin * 2);
    const maxY = Math.max(0, viewport.height - box.height - margin * 2);
    for (let i = 0; i < tries; i++) {
      const rect = {
        x: Math.round(margin + random() * maxX),
        y: Math.round(margin + random() * maxY),
        width: box.width,
        height: box.height,
      };
      const blocked = (obstacles || []).some((obstacle) => intersects(inflate(obstacle, clearance), rect));
      if (!blocked) return rect;
    }
    return null;
  }

  // Milliseconds until the next appearance, rounded so both ends of the range
  // are reachable for a random source that never returns exactly 1.
  function nextDelay(random, min, max) {
    return Math.round(min + random() * (max - min));
  }

  // ---- browser half ----------------------------------------------------

  const CONTROL_SELECTOR = [
    "button",
    "a[href]",
    "input",
    "select",
    "textarea",
    "summary",
    '[role="button"]',
    '[tabindex]:not([tabindex="-1"])',
  ].join(",");

  function interactiveRects(document) {
    const rects = [];
    for (const node of document.querySelectorAll(CONTROL_SELECTOR)) {
      if (node.disabled || node.hidden) continue;
      if (node.closest("[hidden]")) continue;
      const rect = node.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        rects.push({ x: rect.left, y: rect.top, width: rect.width, height: rect.height });
      }
    }
    return rects;
  }

  // A modal owns the screen, the tab is in the background, or a write is in
  // flight: the egg waits for the next checkpoint instead of interrupting.
  function canShow(win) {
    const document = win.document;
    if (document.visibilityState && document.visibilityState !== "visible") return false;
    if (document.querySelector(".modal:not([hidden])")) return false;
    if (document.body && document.body.dataset && document.body.dataset.lvBusy) return false;
    return true;
  }

  function closeLabel(win) {
    const messages = win.LV_I18N || {};
    const lang = win.document.documentElement.lang || "zh-CN";
    const dict = messages[lang] || messages["zh-CN"] || {};
    return (dict.egg && dict.egg.close) || "关闭";
  }

  function removeLetter(letter) {
    if (!letter) return;
    if (letter.__eggObserver) {
      letter.__eggObserver.disconnect();
      letter.__eggObserver = null;
    }
    if (letter.parentNode) letter.parentNode.removeChild(letter);
  }

  // A dialog that opens while the letter is floating would otherwise sit under
  // it; the observer removes the letter the moment a modal becomes visible.
  function watchModals(document, letter) {
    if (typeof win_MutationObserver() === "undefined") return null;
    const Observer = win_MutationObserver();
    const observer = new Observer(() => {
      if (document.querySelector(".modal:not([hidden])")) removeLetter(letter);
    });
    observer.observe(document.body, { attributes: true, attributeFilter: ["hidden"], subtree: true });
    letter.__eggObserver = observer;
    return observer;
  }

  // Kept behind a call so the Node half never touches a browser global.
  function win_MutationObserver() {
    return typeof MutationObserver === "undefined" ? undefined : MutationObserver;
  }

  // Phones get a slightly longer hold, because a 2 s letter in a pocket-sized
// viewport is easier to miss.
  function holdMs(win) {
    return win.matchMedia && win.matchMedia(`(max-width: ${MOBILE_MAX}px)`).matches
      ? HOLD_MOBILE_MS
      : HOLD_MS;
  }

  function spawn(win) {
    const document = win.document;
    if (!document || !document.body) return false;
    if (document.querySelector(".egg-overlay")) return false;
    if (!canShow(win)) return false;
    const viewport = { width: win.innerWidth, height: win.innerHeight };
    const spot = pickSpot(Math.random, viewport, interactiveRects(document));
    if (!spot) return false;

    const letter = document.createElement("span");
    letter.className = "egg-b";
    letter.textContent = "B";
    letter.setAttribute("aria-hidden", "true");
    letter.style.left = `${spot.x}px`;
    letter.style.top = `${spot.y}px`;
    const hold = holdMs(win);
    letter.style.setProperty("--egg-hold", `${hold}ms`);
    document.body.append(letter);
    watchModals(document, letter);

    // Two frames so the fade-in transition has a start value to animate from.
    win.requestAnimationFrame(() => win.requestAnimationFrame(() => letter.classList.add("is-in")));
    const outTimer = win.setTimeout(() => letter.classList.add("is-out"), hold - FADE_MS);
    const removeTimer = win.setTimeout(() => {
      win.clearTimeout(outTimer);
      removeLetter(letter);
    }, hold + 60);

    letter.addEventListener("click", (event) => {
      event.stopPropagation();
      win.clearTimeout(outTimer);
      win.clearTimeout(removeTimer);
      removeLetter(letter);
      // A modal that opened under the letter wins; the egg does not stack.
      if (!canShow(win)) return;
      open(win);
    });
    return true;
  }

  let overlay = null;
  let previousFocus = null;
  let keyHandler = null;

  function open(win) {
    const document = win.document;
    if (overlay || !document.body) return;
    previousFocus = document.activeElement;

    overlay = document.createElement("div");
    overlay.className = "egg-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");
    overlay.setAttribute("aria-label", "B");

    const close = document.createElement("button");
    close.type = "button";
    close.className = "egg-close";
    close.textContent = "×";
    close.setAttribute("aria-label", closeLabel(win));

    const image = document.createElement("img");
    image.className = "egg-image";
    image.alt = "";
    image.src = IMAGE;

    overlay.append(close, image);
    document.body.append(overlay);
    document.body.classList.add("egg-open");

    close.addEventListener("click", () => closeOverlay(win));
    overlay.addEventListener("click", (event) => {
      if (event.target === overlay) closeOverlay(win);
    });
    keyHandler = (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        closeOverlay(win);
      } else if (event.key === "Tab") {
        // Only one control exists in the dialog; keep focus on it.
        event.preventDefault();
        if (close) close.focus();
      }
    };
    document.addEventListener("keydown", keyHandler, true);
    close.focus();
  }

  function closeOverlay(win) {
    if (!overlay) return;
    const document = win.document;
    if (keyHandler) document.removeEventListener("keydown", keyHandler, true);
    keyHandler = null;
    if (overlay.parentNode) overlay.parentNode.removeChild(overlay);
    overlay = null;
    if (document.body) document.body.classList.remove("egg-open");
    if (previousFocus && typeof previousFocus.focus === "function" && previousFocus.isConnected) {
      previousFocus.focus();
    }
    previousFocus = null;
  }

  let started = false;
  let shownOnce = false;

  function schedule(win) {
    const delay = nextDelay(Math.random, shownOnce ? NEXT_MIN : FIRST_MIN, shownOnce ? NEXT_MAX : FIRST_MAX);
    win.setTimeout(() => {
      if (spawn(win)) shownOnce = true;
      schedule(win);
    }, delay);
  }

  function start(win) {
    if (started) return;
    started = true;
    schedule(win);
  }

  const api = {
    pickSpot,
    nextDelay,
    spawn: () => (typeof window === "undefined" ? false : spawn(window)),
    open: () => {
      if (typeof window !== "undefined") open(window);
    },
    close: () => {
      if (typeof window !== "undefined") closeOverlay(window);
    },
    isOpen: () => !!overlay,
    start,
  };

  if (typeof window !== "undefined" && window.document) {
    if (window.document.readyState === "loading") {
      window.document.addEventListener("DOMContentLoaded", () => start(window), { once: true });
    } else {
      start(window);
    }
  }

  return api;
});