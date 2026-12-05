// Loadout details for the desktop detail pane: keycaps for input.ini bindings,
// two-cursor rulers for the 0-100 sliders, and the client state lamp.
// Everything here reads values the plan already carries; nothing is invented.
(() => {
  "use strict";

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  // A binding value looks like "[Esc]", "[b]" or "[Shift][A]". Anything that
  // is not bracketed stays plain text: guessing a key from a free-form value
  // would misreport the binding.
  function parseBinding(value) {
    const raw = String(value == null ? "" : value).trim();
    if (!raw) return null;
    const parts = raw.match(/\[[^\]]+\]/g);
    if (!parts || parts.join("") !== raw) return null;
    return parts.map((part) => part.slice(1, -1));
  }

  const MOUSE_KEYS = new Set(["LMB", "RMB", "MMB", "Mouse4", "Mouse5"]);
  const MOUSE_LABEL = { LMB: "左键", RMB: "右键", MMB: "中键", Mouse4: "侧键4", Mouse5: "侧键5" };
  const WIDE_KEYS = new Set(["Esc", "Tab", "Shift", "Ctrl", "Alt", "Space", "Enter", "CapsLock", "Backspace"]);

  function keycap(label) {
    const cap = el("span", "keycap", MOUSE_LABEL[label] || label);
    if (WIDE_KEYS.has(label)) cap.classList.add("is-wide");
    if (MOUSE_KEYS.has(label)) cap.classList.add("is-mouse");
    return cap;
  }

  // Returns a node for the value, or null when it is not a key binding.
  function bindingNode(value, className) {
    const keys = parseBinding(value);
    if (!keys) return null;
    const row = el("span", className || "keycap-row");
    for (const key of keys) row.append(keycap(key));
    return row;
  }

  // The sliders the game shows as 0-100. game.cfg stores GameMouseSpeed as a
  // 0-20 step (x5) and the two scroll speeds as 0..1 (x100).
  const RULERS = [
    { key: "GameMouseSpeed", labelKey: "ruler.mouse", scale: (raw) => stepValue(raw, 5) },
    { key: "DynamicCameraSpeed", labelKey: "ruler.camera", scale: (raw) => unitValue(raw) },
    { key: "KeyboardScrollSpeed", labelKey: "ruler.keyboard", scale: (raw) => unitValue(raw) },
  ];
  // The same keys also live in the PersistedSettings mirror; a snapshot whose
  // game.cfg lacks one still carries it there.
  const RULER_FILES = ["game.cfg", "PersistedSettings.json:Game.cfg"];

  function stepValue(raw, factor) {
    const text = String(raw == null ? "" : raw).trim();
    if (!/^\d+$/.test(text)) return null;
    const steps = Number(text);
    return steps >= 0 && steps <= 20 ? steps * factor : null;
  }

  function unitValue(raw) {
    const text = String(raw == null ? "" : raw).trim();
    if (!/^\d+(?:\.\d+)?$/.test(text)) return null;
    const number = Number(text);
    // Outside 0..1 this is not a percentage the game would show, so it stays
    // unplotted instead of being clamped into a plausible position.
    if (number < 0 || number > 1) return null;
    return Math.round(number * 100);
  }

  // Only keys that will actually be written get a ruler: a kept or skipped key
  // must not look like a pending change.
  function findWrite(changes, key) {
    for (const file of RULER_FILES) {
      const hit = (changes || []).find((change) => (
        change.file === file && change.key === key
        && (change.action === "update" || change.action === "add")
      ));
      if (hit) return hit;
    }
    return null;
  }

  function rulerNode(spec, change, t) {
    const local = spec.scale(change.old);
    const snapshot = spec.scale(change.new);
    if (local === null && snapshot === null) return null;

    const wrap = el("div", "ruler");
    const head = el("div", "ruler-head");
    head.append(el("span", "ruler-name", t(spec.labelKey)));
    const value = el("span", "ruler-value");
    if (snapshot === null) {
      value.classList.add("is-empty");
      value.textContent = "—";
    } else {
      value.textContent = String(snapshot);
    }
    head.append(value);
    wrap.append(head);

    const track = el("div", "ruler-track");
    const fill = el("span", "ruler-fill");
    fill.style.width = `${local === null ? 0 : local}%`;
    track.append(fill);
    if (snapshot !== null) {
      const mark = el("span", "ruler-mark");
      mark.style.left = `${snapshot}%`;
      track.append(mark);
    }
    wrap.append(track);

    const ticks = el("div", "ruler-ticks");
    for (const tick of [0, 50, 100]) ticks.append(el("span", null, String(tick)));
    wrap.append(ticks);

    if (local === null) wrap.append(el("p", "ruler-note", t("ruler.noLocal")));
    else if (snapshot !== null && local !== snapshot) {
      wrap.append(el("p", "ruler-note", t("ruler.fromTo", { from: local, to: snapshot })));
    }
    return wrap;
  }

  // Renders a ruler per slider the plan will write. Returns false when none
  // does, so the caller can hide the whole block.
  function renderRulers(container, changes, t) {
    container.textContent = "";
    let painted = 0;
    for (const spec of RULERS) {
      const change = findWrite(changes, spec.key);
      const node = change ? rulerNode(spec, change, t) : null;
      if (node) {
        container.append(node);
        painted += 1;
      }
    }
    return painted > 0;
  }

  // input.ini values are bindings; render them as keycaps inside a diff row.
  // The PersistedSettings mirror carries the same bindings under its own file
  // name, so both spellings get the keycap treatment.
  function decorateRow(row, change) {
    if (!change) return;
    const file = String(change.file || "");
    if (file !== "input.ini" && !file.endsWith(":Input.ini")) return;
    for (const selector of [".old", ".new"]) {
      const cell = row.querySelector(selector);
      if (!cell) continue;
      const node = bindingNode(cell.textContent);
      if (!node) continue;
      const title = cell.textContent;
      cell.textContent = "";
      cell.classList.add("is-cap");
      cell.append(node);
      cell.title = title;
    }
  }

  const LAMP_STATES = ["is-none", "is-running", "is-stopped", "is-unknown"];

  function setLamp(lamp, text, state) {
    if (!lamp) return;
    for (const name of LAMP_STATES) lamp.classList.remove(name);
    lamp.classList.add(`is-${state}`);
    lamp.textContent = text;
  }

  window.LVKeys = {
    parseBinding,
    bindingNode,
    keycap,
    renderRulers,
    decorateRow,
    setLamp,
  };
})();
