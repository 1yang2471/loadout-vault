// Keycaps and rulers for the gallery: input.ini bindings drawn as the keys
// themselves, and the 0-100 sliders drawn as the in-game slider track.
// Everything reads the snapshot's own values; nothing is invented.
(() => {
  "use strict";

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  // A binding value looks like "[Esc]", "[b]" or "[Shift][A]". Anything that is
  // not bracketed stays plain text: guessing a key from a free-form value would
  // misreport the binding.
  function parseBinding(value) {
    const raw = String(value == null ? "" : value).trim();
    if (!raw) return null;
    const parts = raw.match(/\[[^\]]+\]/g);
    if (!parts || parts.join("") !== raw) return null;
    return parts.map((part) => part.slice(1, -1));
  }

  const WIDE_KEYS = new Set(["Esc", "Tab", "Shift", "Ctrl", "Alt", "Space", "Enter", "CapsLock", "Backspace"]);
  const MOUSE_KEYS = new Set(["LMB", "RMB", "MMB", "Mouse4", "Mouse5"]);

  function keycap(label) {
    const cap = el("span", "keycap", label);
    if (WIDE_KEYS.has(label)) cap.classList.add("is-wide");
    if (MOUSE_KEYS.has(label)) cap.classList.add("is-mouse");
    return cap;
  }

  function bindingNode(value) {
    const keys = parseBinding(value);
    if (!keys) return null;
    const row = el("span", "keycap-row");
    for (const key of keys) row.append(keycap(key));
    return row;
  }

  function clamp(value) {
    const number = Number(value);
    if (!Number.isFinite(number)) return null;
    return Math.max(0, Math.min(100, Math.round(number)));
  }

  // One track, one cursor. Used by the hero card and the detail rulers.
  function gauge(label, value, cached) {
    const wrap = el("div", "ruler");
    const head = el("div", "ruler-head");
    head.append(el("span", "ruler-name", label));
    const shown = clamp(value);
    const figure = el("span", "ruler-value" + (shown === null ? " is-empty" : ""), shown === null ? "—" : String(shown));
    if (cached) figure.textContent += " *";
    head.append(figure);
    wrap.append(head);

    const track = el("div", "ruler-track");
    const fill = el("span", "ruler-fill");
    // A missing value draws an empty track instead of a cursor at zero, so an
    // absent key never reads as "set to 0".
    fill.style.width = `${shown === null ? 0 : shown}%`;
    track.append(fill);
    if (shown !== null) {
      const mark = el("span", "ruler-mark");
      mark.style.left = `${shown}%`;
      track.append(mark);
    }
    wrap.append(track);

    const ticks = el("div", "ruler-ticks");
    for (const tick of [0, 50, 100]) ticks.append(el("span", null, String(tick)));
    wrap.append(ticks);
    return wrap;
  }

  // Summary values are already 0-100 (the server computes them), so they plot
  // directly. No value means the game.cfg key and its cache were both absent.
  function renderRulers(container, summary, t, mark) {
    const values = summary || {};
    const cache = (key) => (mark ? mark(key) : "");
    container.textContent = "";
    container.append(
      gauge(t("ruler.mouse"), values.mouseSpeed, cache("mouseSpeed")),
      gauge(t("ruler.camera"), values.cameraSpeed, cache("cameraSpeed")),
      gauge(t("ruler.keyboard"), values.keyboardCamera, cache("keyboardCamera")),
    );
  }

  // Full-settings tables show raw values; a bracketed one is a key binding.
  function decorateValue(cell) {
    const node = bindingNode(cell.textContent);
    if (!node) return false;
    const title = cell.textContent;
    cell.textContent = "";
    cell.classList.add("is-cap");
    cell.append(node);
    cell.title = title;
    return true;
  }

  window.LVKeys = { parseBinding, keycap, bindingNode, gauge, renderRulers, decorateValue };
})();