// The B easter egg: an angular monogram that surfaces now and then, only in
// blank page space. It must never sit on text, a control, or an image, and any
// interaction that changes the screen takes it away before the new UI settles.
// Placement and timing are pure functions so they can be tested without a DOM.
(function (root, factory) {
  const api = factory();
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  if (root) root.LVEgg = api;
})(typeof globalThis !== "undefined" ? globalThis : this, function () {
  "use strict";

  const EGG_SIZE = { width: 44, height: 44 };
  const EDGE = 24;
  const GAP = 18;
  const ATTEMPTS = 16;
  const FIRST_MIN = 8000;
  const FIRST_MAX = 15000;
  const NEXT_MIN = 90000;
  const NEXT_MAX = 180000;
  const HOLD_MS = 2400;
  const HOLD_MOBILE_MS = 3000;
  const MOBILE_MAX = 640;
  const FADE_IN_MS = 220;
  const FADE_OUT_MS = 500;
  const IMAGE = "assets/blg.jpg";
  const SVG_NS = "http://www.w3.org/2000/svg";

  function intersects(a, b) {
    return a.x < b.x + b.width
      && a.x + a.width > b.x
      && a.y < b.y + b.height
      && a.y + a.height > b.y;
  }

  // An obstacle is inflated by the clearance the egg keeps from any content.
  function inflate(rect, gap) {
    return { x: rect.x - gap, y: rect.y - gap, width: rect.width + gap * 2, height: rect.height + gap * 2 };
  }

  // A spot is a rect that touches no inflated obstacle. When every candidate is
  // covered, returns null: the egg skips this round rather than crowd content.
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

  // ---- page measurements ------------------------------------------------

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

  function boxOf(rect) {
    return { x: rect.left, y: rect.top, width: rect.width, height: rect.height };
  }

  function visible(rect) {
    return rect.width > 0 && rect.height > 0;
  }

  function controlRects(document) {
    const rects = [];
    for (const node of document.querySelectorAll(CONTROL_SELECTOR)) {
      if (node.hidden || node.disabled) continue;
      if (node.closest("[hidden]")) continue;
      const rect = boxOf(node.getBoundingClientRect());
      if (visible(rect)) rects.push(rect);
    }
    return rects;
  }

  // Text is measured per text node, not per block: a paragraph is not one solid
  // rect, and the gaps between lines are still usable blank space.
  function textRects(document) {
    const rects = [];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    let node;
    while ((node = walker.nextNode())) {
      if (!node.nodeValue || !node.nodeValue.trim()) continue;
      const parent = node.parentElement;
      if (!parent || parent.closest("[hidden]")) continue;
      const style = getComputedStyle(parent);
      if (style.visibility === "hidden" || style.display === "none") continue;
      const range = document.createRange();
      range.selectNodeContents(node);
      for (const rect of range.getClientRects()) {
        if (visible(rect)) rects.push(boxOf(rect));
      }
    }
    return rects;
  }

  function mediaRects(document) {
    const rects = [];
    for (const node of document.querySelectorAll("img, svg, canvas, video")) {
      if (node.closest("[hidden]") || node.closest(".egg-b")) continue;
      const rect = boxOf(node.getBoundingClientRect());
      if (visible(rect)) rects.push(rect);
    }
    return rects;
  }

  function obstacles(document) {
    return [...controlRects(document), ...textRects(document), ...mediaRects(document)];
  }

  // ---- behaviour --------------------------------------------------------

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

  // The monogram: a rounded B in BLG blue over a white rim — the club's two
  // colors. Smooth cubic bowls joined to a straight stem, 2.3px strokes with
  // round joins; no gradient and no glow.
  function monogram(document) {
    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("viewBox", "0 0 30 34");
    svg.setAttribute("width", "28");
    svg.setAttribute("height", "32");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("focusable", "false");
    const bowls = "M9 5.5H14.7C18.6 5.5 20.7 8.3 20.7 10.8C20.7 13.3 18.6 16.1 14.7 16.1H9"
      + "M9 16.1H15.6C19.5 16.1 21.7 18.9 21.7 21.5C21.7 24.1 19.5 26.9 15.6 26.9H9";
    const path = `M9 5.5V26.9${bowls}`;
    const rim = document.createElementNS(SVG_NS, "path");
    rim.setAttribute("d", path);
    rim.setAttribute("fill", "none");
    rim.setAttribute("stroke", "#F2FAFF");
    rim.setAttribute("stroke-opacity", "0.78");
    rim.setAttribute("stroke-width", "3.4");
    rim.setAttribute("stroke-linejoin", "round");
    rim.setAttribute("stroke-linecap", "round");
    const stem = document.createElementNS(SVG_NS, "path");
    stem.setAttribute("d", path);
    stem.setAttribute("fill", "none");
    stem.setAttribute("stroke", "currentColor");
    stem.setAttribute("stroke-width", "2.3");
    stem.setAttribute("stroke-linejoin", "round");
    stem.setAttribute("stroke-linecap", "round");
    svg.append(rim, stem);
    return svg;
  }

  function removeLetter(letter) {
    if (!letter) return;
    if (letter.__eggObserver) {
      letter.__eggObserver.disconnect();
      letter.__eggObserver = null;
    }
    if (letter.__eggGuards) {
      for (const [target, type, handler, capture] of letter.__eggGuards) {
        target.removeEventListener(type, handler, capture);
      }
      letter.__eggGuards = null;
    }
    if (letter.parentNode) letter.parentNode.removeChild(letter);
  }

  // Any interaction that can replace the screen dismisses the letter first, so
  // it never floats over a view the user has just opened.
  function guardLetter(win, letter) {
    const guards = [];
    const away = (event) => {
      const target = event.target;
      // `resize` targets the window, which is not a Node: contains() would
      // throw and skip the removal.
      if (target === letter) return;
      if (target && target.nodeType && letter.contains(target)) return;
      removeLetter(letter);
    };
    const pairs = [
      [win.document, "click", away, true],
      [win.document, "keydown", away, true],
      [win.document, "touchstart", away, true],
      [win.document, "wheel", away, true],
      [win.document, "scroll", away, true],
      [win, "resize", away, true],
    ];
    for (const [target, type, handler, capture] of pairs) {
      const options = type === "scroll" || type === "touchstart" || type === "wheel"
        ? { capture, passive: true }
        : capture;
      target.addEventListener(type, handler, options);
      guards.push([target, type, handler, options]);
    }
    letter.__eggGuards = guards;
  }

  function watchModals(document, letter) {
    const Observer = typeof MutationObserver === "undefined" ? undefined : MutationObserver;
    if (!Observer) return;
    const observer = new Observer(() => {
      if (document.querySelector(".modal:not([hidden])")) removeLetter(letter);
    });
    observer.observe(document.body, { attributes: true, attributeFilter: ["hidden"], subtree: true });
    letter.__eggObserver = observer;
  }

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
    const spot = pickSpot(Math.random, viewport, obstacles(document));
    if (!spot) return false;

    const letter = document.createElement("span");
    letter.className = "egg-b";
    letter.setAttribute("aria-hidden", "true");
    letter.append(monogram(document));
    letter.style.left = `${spot.x}px`;
    letter.style.top = `${spot.y}px`;
    const hold = holdMs(win);
    letter.style.setProperty("--egg-hold", `${hold}ms`);
    letter.style.setProperty("--egg-out-delay", `${FADE_IN_MS + hold}ms`);
    document.body.append(letter);
    watchModals(document, letter);
    guardLetter(win, letter);

    // Two frames so the fade-in animation has a start value to animate from.
    win.requestAnimationFrame(() => win.requestAnimationFrame(() => letter.classList.add("is-in")));
    const removeTimer = win.setTimeout(() => removeLetter(letter), FADE_IN_MS + hold + FADE_OUT_MS + 60);

    letter.addEventListener("click", (event) => {
      event.stopPropagation();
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
        event.preventDefault();
        close.focus();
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