(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const state = { region: "全部", role: "全部", resolution: "全部", query: "" };
  let profiles = [];
  let lastFocus = null;

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function fillSelect(select, values, label) {
    select.textContent = "";
    const all = el("option", null, "全部");
    all.value = "全部";
    select.append(all);
    for (const value of values) {
      const option = el("option", null, value);
      option.value = value;
      select.append(option);
    }
    select.value = "全部";
    select.setAttribute("aria-label", label);
  }

  function matches(profile) {
    if (state.region !== "全部" && profile.region !== state.region) return false;
    if (state.role !== "全部" && profile.role !== state.role) return false;
    if (state.resolution !== "全部" && profile.resolution !== state.resolution) return false;
    if (!state.query) return true;
    const haystack = [profile.title, profile.region, profile.role, profile.resolution, profile.cfgVersion].join(" ").toLowerCase();
    return haystack.includes(state.query);
  }

  function card(profile) {
    const button = el("button", "card");
    button.type = "button";
    const summary = profile.summary || {};
    const title = el("span", "card-title", profile.title);
    const tags = el("span", "tags");
    for (const text of [profile.region, profile.role, "客户端 " + profile.cfgVersion]) tags.append(el("span", "tag", text));
    const meta = el("span", "card-meta", `${profile.resolution} · ${profile.screenSize} · ${profile.dpi} DPI`);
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

  function render() {
    const list = profiles.filter(matches);
    const grid = $("grid");
    grid.textContent = "";
    for (const profile of list) grid.append(card(profile));
    $("empty").hidden = list.length > 0;
    $("count").textContent = list.length === profiles.length
      ? `共 ${profiles.length} 份配置`
      : `筛选出 ${list.length} 份 / 共 ${profiles.length} 份`;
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

  function openDetail(profile) {
    lastFocus = document.activeElement;
    $("detailTitle").textContent = profile.title;
    $("detailMeta").textContent = `${profile.region} · ${profile.role} · ${profile.resolution} · ${profile.screenSize} · ${profile.dpi} DPI · 客户端 ${profile.cfgVersion}`;
    const summary = profile.summary || {};
    const grid = $("summaryGrid");
    grid.textContent = "";
    grid.append(
      summaryCell(summary.mouseSpeed, "鼠标速度"),
      summaryCell(summary.cameraSpeed + "%", "镜头速度"),
      summaryCell(summary.keyboardCamera + "%", "键盘镜头"),
      summaryCell(summary.attackMove, "攻击移动"),
      summaryCell(profile.resolution, "分辨率"),
      summaryCell(profile.dpi + " DPI", "鼠标 DPI"),
    );
    renderFullSettings(profile);
    const download = $("downloadBtn");
    const file = typeof profile.file === "string" && /^files\/[A-Za-z0-9._-]+\.lvs$/.test(profile.file) ? profile.file : "";
    if (file) {
      download.href = file;
      download.setAttribute("download", file.split("/").pop());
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

  async function init() {
    try {
      const response = await fetch("data/settings.json", { cache: "no-store" });
      if (!response.ok) throw new Error("HTTP " + response.status);
      const data = await response.json();
      profiles = data.profiles || [];
      const unique = (key) => [...new Set(profiles.map((profile) => profile[key]))];
      fillSelect($("region"), unique("region"), "区服");
      fillSelect($("role"), unique("role"), "位置");
      fillSelect($("resolution"), unique("resolution"), "分辨率");
      $("updated").textContent = data.updatedAt ? `更新于 ${data.updatedAt}` : "";
      render();
    } catch (err) {
      $("count").textContent = "配置加载失败，请刷新重试。";
      return;
    }

    $("search").addEventListener("input", (event) => {
      state.query = event.target.value.trim().toLowerCase();
      render();
    });
    for (const [id, key] of [["region", "region"], ["role", "role"], ["resolution", "resolution"]]) {
      $(id).addEventListener("change", (event) => {
        state[key] = event.target.value;
        render();
      });
    }
    $("closeBtn").addEventListener("click", closeDetail);
    $("detail").addEventListener("click", (event) => {
      if (event.target === $("detail")) closeDetail();
    });
    document.addEventListener("keydown", (event) => {
      if ($("detail").hidden) return;
      if (event.key === "Escape") {
        closeDetail();
        return;
      }
      if (event.key !== "Tab") return;
      const focusables = [...$("detail").querySelectorAll('button, a[href], summary, [tabindex]:not([tabindex="-1"])')].filter((node) => !node.disabled);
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
    });
  }

  init();
})();
