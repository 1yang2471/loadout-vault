(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  // Role names are free text: only the five common lanes get a glyph.
  const ROLE_KEYS = [
    ["上单", "top"], ["top", "top"],
    ["打野", "jungle"], ["jungle", "jungle"], ["jg", "jungle"],
    ["中单", "mid"], ["mid", "mid"], ["midlane", "mid"],
    ["adc", "adc"], ["下路", "adc"], ["bot", "adc"], ["bottom", "adc"],
    ["辅助", "support"], ["support", "support"], ["sup", "support"],
  ];
  const ROLE_ASSETS = {
    top: "position-top.svg",
    jungle: "position-jungle.svg",
    mid: "position-middle.svg",
    adc: "position-bottom.svg",
    support: "position-utility.svg",
  };
  const els = {
    installStatus: $("installStatus"),
    installText: $("installText"),
    rescanBtn: $("rescanBtn"),
    newSnapshotBtn: $("newSnapshotBtn"),
    importBtn: $("importBtn"),
    exportBtn: $("exportBtn"),
    snapshotList: $("snapshotList"),
    detailEmpty: $("detailEmpty"),
    emptyCreateBtn: $("emptyCreateBtn"),
    detailContent: $("detailContent"),
    snapshotTitle: $("snapshotTitle"),
    snapshotMeta: $("snapshotMeta"),
    snapshotFeel: $("snapshotFeel"),
    renameBtn: $("renameBtn"),
    dupBtn: $("dupBtn"),
    includeHardware: $("includeHardware"),
    restoreBtn: $("restoreBtn"),
    recoveryNotice: $("recoveryNotice"),
    recoveryText: $("recoveryText"),
    recoveryBtn: $("recoveryBtn"),
    versionNote: $("versionNote"),
    lockText: $("lockText"),
    lockBtn: $("lockBtn"),
    clientHint: $("clientHint"),
    planStatus: $("planStatus"),
    summary: $("summary"),
    sumWrites: $("sumWrites"),
    sumKept: $("sumKept"),
    sumSkipped: $("sumSkipped"),
    diff: $("diff"),
    installPrompt: $("installPrompt"),
    installTitle: $("installTitle"),
    installHint: $("installHint"),
    installChoices: $("installChoices"),
    installPath: $("installPath"),
    installError: $("installError"),
    usePathBtn: $("usePathBtn"),
    lastAction: $("lastAction"),
    updateBtn: $("updateBtn"),
    openDataBtn: $("openDataBtn"),
    appVersion: $("appVersion"),
    modal: $("modal"),
    modalTitle: $("modalTitle"),
    modalBody: $("modalBody"),
    modalNote: $("modalNote"),
    cancelBtn: $("cancelBtn"),
    confirmBtn: $("confirmBtn"),
    nameModal: $("nameModal"),
    nameTitle: $("nameTitle"),
    nameHint: $("nameHint"),
    nameInput: $("nameInput"),
    nameField: $("nameField"),
    ctxFields: $("ctxFields"),
    roleInput: $("roleInput"),
    roleChips: $("roleChips"),
    feelBtn: $("feelBtn"),
    dpiInput: $("dpiInput"),
    mouseInput: $("mouseInput"),
    nameError: $("nameError"),
    nameCancelBtn: $("nameCancelBtn"),
    nameSaveBtn: $("nameSaveBtn"),
  };

  const demoSnapshot = {
    name: "夜战 · 中单",
    account: "叶的事业#33827",
    platform: "HN1",
    platformName: "艾欧尼亚",
    path: "demo",
    createdAt: "2026-12-03 14:22",
    cfgVersion: "16.23.843",
    resolution: "1920x1080",
    fileCount: 3,
    role: "中单",
    dpi: 1600,
  };
  const demoSnapshots = [{ ...demoSnapshot }];
  let demoSeq = 0;

  const demoInstall = {
    root: "D:\\WeGameApps\\英雄联盟（含经典模式）",
    configDir: "D:\\WeGameApps\\英雄联盟（含经典模式）\\Game\\Config",
    region: "TENCENT",
    cfgVersion: "16.23.843",
    locked: false,
  };

  function demoPlan(includeHardware) {
    const keep = (key, current, from) => ({
      file: "game.cfg", section: "General", key, old: current, new: current,
      source: from, action: "keep-hardware", reason: "hardware-bound key",
    });
    const changes = [
      { file: "game.cfg", section: "General", key: "GameMouseSpeed", old: "11", new: "7", source: "7", action: "update", reason: "" },
      { file: "game.cfg", section: "General", key: "CameraZoomOnMouseScroll", old: "0", new: "1", source: "1", action: "update", reason: "" },
      includeHardware
        ? { file: "game.cfg", section: "General", key: "Height", old: "1080", new: "1440", source: "1440", action: "update", reason: "" }
        : keep("Height", "1080", "1440"),
      includeHardware
        ? { file: "game.cfg", section: "General", key: "Width", old: "1920", new: "2560", source: "2560", action: "update", reason: "" }
        : keep("Width", "1920", "2560"),
      includeHardware
        ? { file: "game.cfg", section: "General", key: "WindowMode", old: "2", new: "1", source: "1", action: "update", reason: "" }
        : keep("WindowMode", "2", "1"),
      { file: "game.cfg", section: "Mobile", key: "TFTNewSetModalViewed", old: "", new: "", source: "1", action: "skip-section", reason: "target section is missing" },
      { file: "PersistedSettings.json:Game.cfg", section: "General", key: "GameMouseSpeed", old: "11", new: "7", source: "7", action: "update", reason: "" },
      { file: "PersistedSettings.json:Input.ini", section: "GameEvents", key: "evtUseItem7", old: "", new: "[b]", source: "[b]", action: "add", reason: "" },
    ];
    return {
      changes,
      sourceVersion: "16.23.843",
      targetVersion: "16.23.843",
      additionsAllowed: true,
      snapshot: demoSnapshot,
      install: demoInstall,
    };
  }

  const mockApi = {
    DetectInstall: async () => demoInstall,
    ResetInstall: async () => demoInstall,
    CurrentAccount: async () => ({ id: "4131172136", name: "叶的事业#33827", platform: "HN1", platformName: "艾欧尼亚" }),
    ClientRunning: async () => false,
    UseInstall: async (path) => ({ ...demoInstall, root: path }),
    ListSnapshots: async () => demoSnapshots,
    CreateSnapshot: async (_root, name, meta) => {
      const created = {
        ...demoSnapshot,
        path: "demo-" + (++demoSeq),
        name,
        dpi: meta?.dpi || 0,
        mouse: meta?.mouse || "",
        role: meta?.role || "",
      };
      demoSnapshots.unshift(created);
      return { ...created };
    },
    UpdateSnapshotMeta: async (path, meta) => {
      const target = demoSnapshots.find((item) => item.path === path) || demoSnapshots[0];
      Object.assign(target, {
        dpi: meta.dpi || 0,
        mouse: meta.mouse || "",
        role: meta.role || "",
      });
      return { ...target };
    },
    RenameSnapshot: async (path, name) => {
      const snapshot = demoSnapshots.find((item) => item.path === path);
      if (!snapshot) throw new Error("快照不存在");
      snapshot.name = name;
      return { ...snapshot };
    },
    DuplicateSnapshot: async (path, name) => {
      const source = demoSnapshots.find((item) => item.path === path);
      if (!source) throw new Error("快照不存在");
      const copy = { ...source, path: "demo-" + (++demoSeq), name: name || `${source.name} 副本` };
      demoSnapshots.unshift(copy);
      return copy;
    },
    Plan: async (path, includeHardware) => ({
      ...demoPlan(includeHardware),
      snapshot: demoSnapshots.find((item) => item.path === path) || demoSnapshots[0],
    }),
    SetLocked: async (locked) => {
      demoInstall.locked = locked;
      return demoInstall;
    },
    PendingRecovery: async () => ({ found: false, backupDir: "", startedAt: "", files: [] }),
    RecoverBackup: async () => ({ written: [], clientRunning: false }),
    ListInstalls: async () => [],
    CheckUpdate: async () => ({ available: false, version: "", url: "" }),
    OpenUpdatePage: async () => {},
    Version: async () => "0.1.1",
    OpenDataFolder: async () => {},
    ExportSnapshot: async () => "C:\\Users\\abc\\Desktop\\LoadoutVault-分享快照.lvs",
    ImportSnapshot: async () => {
      const copy = { ...demoSnapshot, path: "demo-import-" + (++demoSeq), name: "导入的快照" };
      demoSnapshots.unshift(copy);
      return copy;
    },
    Restore: async (_path, _includeHardware, _allowRunning) => {
      return {
        written: ["game.cfg", "PersistedSettings.json"],
        backupDir: "C:\\Users\\abc\\AppData\\Roaming\\LoadoutVault\\backups\\20261203-1430",
        locked: demoInstall.locked,
        autoBackup: "",
        warning: "",
        failed: false,
        message: "",
      };
    },
  };

  const hasRuntime = !!(window.go && window.go.main && window.go.main.App);
  const isPreview = new URLSearchParams(location.search).has("preview");
  const api = hasRuntime ? window.go.main.App : (isPreview ? mockApi : null);

  let snapshots = [];
  let selectedPath = null;
  let currentPlan = null;
  let planSeq = 0;
  let restoreTarget = null;
  let recovery = null;
  let recoveryTarget = null;
  let install = null;
  let currentAccount = "";
  let currentPlatformName = "";
  let clientRunning = false;
  let clientStateUnknown = false;
  let busy = false;
  let updateURL = "";
  let nameMode = null;
  let nameTarget = null;
  let nameTrigger = null;

  function message(err) {
    if (!err) return "未知错误";
    if (typeof err === "string") return err;
    return err.message || String(err);
  }

  function displayName(name) {
    return (name || "").replace(/^loadout-/, "");
  }

  function shortVersion(value) {
    if (!value) return "未知";
    const parts = String(value).split(".");
    return parts.length >= 2 ? parts.slice(0, 3).join(".") : String(value);
  }

  // Windows exposes 11 notches for MouseSensitivity 1..20 (1, 2, 4, ... 20).
  function pointerNotch(sensitivity) {
    if (!sensitivity || sensitivity <= 1) return 1;
    return Math.min(11, Math.round(sensitivity / 2) + 1);
  }

  function regionLabel(region) {
    if (region === "TENCENT") return "国服";
    if (region === "RIOT") return "国际服";
    return region || "未知区服";
  }

  function renderLock(locked) {
    els.lockText.textContent = locked
      ? "本机账号设置已锁定，游戏内调整不会保存"
      : "本机账号设置未锁定，游戏内调整会正常保存";
    els.lockBtn.textContent = locked ? "解锁设置" : "锁定设置";
  }

  function updateInstallText() {
    const dot = els.installStatus.querySelector(".dot");
    if (!install) {
      dot.classList.add("is-off");
      els.installText.textContent = "未检测到客户端";
      return;
    }
    dot.classList.remove("is-off");
    const parts = [regionLabel(install.region)];
    if (currentPlatformName) parts.push(currentPlatformName);
    parts.push(shortVersion(install.cfgVersion));
    if (currentAccount) parts.push(currentAccount);
    els.installText.textContent = parts.join(" · ");
  }

  function setInstall(info) {
    if (!info) {
      currentAccount = "";
      updateInstallText();
      return;
    }
    updateInstallText();
    renderLock(info.locked);
  }

  function setLastAction(text) {
    els.lastAction.textContent = text || "";
  }

  function setPlanStatus(text, isError) {
    els.planStatus.textContent = text || "";
    els.planStatus.classList.toggle("is-error", !!isError);
  }

  function showInstallPrompt() {
    els.installPrompt.hidden = false;
    els.detailEmpty.hidden = true;
    els.detailContent.hidden = true;
  }

  function showEmpty() {
    els.installPrompt.hidden = true;
    els.detailEmpty.hidden = false;
    els.detailContent.hidden = true;
  }

  function showDetail() {
    els.installPrompt.hidden = true;
    els.detailEmpty.hidden = true;
    els.detailContent.hidden = false;
  }

  function setBusy(value) {
    busy = value;
    updateControls();
  }

  function updateControls() {
    const canCreate = !!install && !busy;
    els.newSnapshotBtn.disabled = !canCreate;
    els.emptyCreateBtn.disabled = !canCreate;
    els.importBtn.disabled = busy;
    els.exportBtn.disabled = busy || !currentPlan;
    els.restoreBtn.disabled = busy || !currentPlan || !currentPlan.hasWrites;
    els.renameBtn.disabled = busy || !currentPlan;
    els.dupBtn.disabled = busy || !currentPlan;
    els.confirmBtn.disabled = busy;
    els.cancelBtn.disabled = busy;
    els.rescanBtn.disabled = busy;
    els.usePathBtn.disabled = busy;
    els.lockBtn.disabled = busy || !install;
    els.includeHardware.disabled = busy || !selectedPath || !install;
    els.nameSaveBtn.disabled = busy;
    els.nameCancelBtn.disabled = busy;
    els.nameInput.disabled = busy;
  }

  function icon(name) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "icon");
    svg.setAttribute("aria-hidden", "true");
    const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
    use.setAttribute("href", "#i-" + name);
    svg.append(use);
    return svg;
  }

  function roleKey(role) {
    const needle = String(role || "").trim().toLowerCase();
    const hit = ROLE_KEYS.find(([name]) => name === needle);
    return hit ? hit[1] : "";
  }

  function roleIcon(key) {
    const file = ROLE_ASSETS[key];
    if (!file) return null;
    const img = document.createElement("img");
    img.className = "role-mark";
    img.src = "assets/" + file;
    img.alt = "";
    return img;
  }

  function trapFocus(container, event) {
    const focusables = [...container.querySelectorAll('button, a[href], input:not([type="hidden"]), select, textarea, summary, [tabindex]:not([tabindex="-1"])')]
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
  }

  function renderRoleChips() {
    if (!els.roleChips) return;
    els.roleChips.textContent = "";
    for (const role of ["上单", "打野", "中单", "ADC", "辅助"]) {
      const chip = document.createElement("button");
      chip.type = "button";
      chip.className = "role-chip";
      const mark = roleIcon(roleKey(role));
      if (mark) chip.append(mark);
      chip.append(document.createTextNode(role));
      chip.addEventListener("click", () => {
        els.roleInput.value = role;
        els.roleInput.focus();
      });
      els.roleChips.append(chip);
    }
  }

  function renderSnapshots() {
    els.snapshotList.textContent = "";
    for (const snapshot of snapshots) {
      const row = document.createElement("button");
      row.type = "button";
      row.className = "snapshot-row";
      row.dataset.path = snapshot.path;
      row.setAttribute("role", "option");
      row.setAttribute("aria-selected", snapshot.path === selectedPath ? "true" : "false");

      const name = document.createElement("span");
      name.className = "snapshot-name";
      const mark = snapshot.role ? roleIcon(roleKey(snapshot.role)) : null;
      if (mark) name.append(mark, document.createTextNode(displayName(snapshot.name)));
      else name.textContent = displayName(snapshot.name);

      const feelBits = [];
      if (snapshot.role) feelBits.push(snapshot.role);
      if (snapshot.dpi) feelBits.push(`${snapshot.dpi} DPI`);
      let feel = null;
      if (feelBits.length) {
        feel = document.createElement("span");
        feel.className = "snapshot-feel";
        feel.textContent = feelBits.join(" · ");
      }

      const meta = document.createElement("span");
      meta.className = "snapshot-meta";
      const accountOrVersion = snapshot.account && snapshot.account !== snapshot.name
        ? snapshot.account
        : shortVersion(snapshot.cfgVersion);
      meta.textContent = `${snapshot.createdAt} · ${accountOrVersion}`;

      row.append(name);
      if (feel) row.append(feel);
      row.append(meta);
      row.addEventListener("click", () => selectSnapshot(snapshot.path));
      els.snapshotList.append(row);
    }
  }

  async function selectSnapshot(path) {
    if (busy) return;
    selectedPath = path;
    currentPlan = null;
    renderSnapshots();
    const selectedRow = [...els.snapshotList.querySelectorAll(".snapshot-row")].find((row) => row.dataset.path === path);
    if (selectedRow) selectedRow.focus();
    // Do not leave the previous snapshot's diff on screen while this one loads;
    // a failed plan must not look like the new snapshot's contents.
    const selectedSnapshot = snapshots.find((snapshot) => snapshot.path === path);
    els.snapshotTitle.textContent = selectedSnapshot ? displayName(selectedSnapshot.name) : "";
    els.snapshotMeta.textContent = "";
    els.snapshotFeel.hidden = true;
    els.diff.textContent = "";
    els.summary.hidden = true;
    setPlanStatus("");
    showDetail();
    updateControls();
    await loadPlan(path);
  }

  function withCounts(plan) {
    const counts = { updates: 0, adds: 0, kept: 0, skipped: 0 };
    for (const change of plan.changes || []) {
      if (change.action === "update") counts.updates++;
      else if (change.action === "add") counts.adds++;
      else if (change.action === "keep-hardware" || change.action === "keep-version") counts.kept++;
      else if (change.action === "skip-version" || change.action === "skip-section") counts.skipped++;
    }
    return { ...plan, ...counts, hasWrites: counts.updates + counts.adds > 0 };
  }

  function planSignature(plan) {
    return JSON.stringify((plan.changes || []).map((change) => [change.file, change.section, change.key, change.old, change.new, change.action]));
  }

  async function loadPlan(path = selectedPath) {
    if (!path || !install) return;
    const seq = ++planSeq;
    setPlanStatus("读取差异…");
    try {
      const plan = withCounts(await api.Plan(path, els.includeHardware.checked));
      if (seq !== planSeq || path !== selectedPath) return;
      currentPlan = plan;
      renderPlan(plan);
      setPlanStatus("");
    } catch (err) {
      if (seq !== planSeq || path !== selectedPath) return;
      currentPlan = null;
      handleError(err);
    }
    if (seq === planSeq) updateControls();
  }

  function renderPlan(plan) {
    showDetail();
    renderLock(install ? install.locked : plan.install.locked);
    els.snapshotTitle.textContent = "";
    const titleMark = plan.snapshot.role ? roleIcon(roleKey(plan.snapshot.role)) : null;
    if (titleMark) els.snapshotTitle.append(titleMark, document.createTextNode(displayName(plan.snapshot.name)));
    else els.snapshotTitle.textContent = displayName(plan.snapshot.name);
    const meta = [plan.snapshot.createdAt];
    if (plan.snapshot.platformName) meta.push(plan.snapshot.platformName);
    if (plan.snapshot.account && plan.snapshot.account !== plan.snapshot.name) meta.push(plan.snapshot.account);
    meta.push(plan.snapshot.resolution, `版本 ${shortVersion(plan.snapshot.cfgVersion)}`, `${plan.snapshot.fileCount} 个文件`);
    els.snapshotMeta.textContent = meta.filter(Boolean).join(" · ");
    const feel = [];
    if (plan.snapshot.role) feel.push(plan.snapshot.role);
    if (plan.snapshot.dpi) feel.push(`${plan.snapshot.dpi} DPI`);
    if (plan.snapshot.osPointerSpeed) feel.push(`桌面指针 ${pointerNotch(plan.snapshot.osPointerSpeed)}/11`);
    if (plan.snapshot.mouse) feel.push(plan.snapshot.mouse);
    els.snapshotFeel.textContent = feel.join(" · ");
    els.snapshotFeel.hidden = feel.length === 0;

    const source = shortVersion(plan.sourceVersion);
    const target = shortVersion(plan.targetVersion);
    let note = `快照 ${source} / 本机 ${target}`;
    if (plan.sourceVersion && plan.targetVersion && plan.sourceVersion !== plan.targetVersion) {
      note += " · 版本不同，只更新两边都有的键";
    } else if (plan.additionsAllowed) {
      note += " · 同版本，允许新增键";
    }
    els.versionNote.textContent = note;

    els.summary.hidden = false;
    els.sumWrites.textContent = String(plan.updates + plan.adds);
    els.sumKept.textContent = String(plan.kept);
    els.sumSkipped.textContent = String(plan.skipped);

    renderDiff(plan);
    els.restoreBtn.textContent = !plan.hasWrites
      ? "已与快照一致"
      : (clientRunning ? "应用到当前账号" : "还原到本机");
    renderClientHint();
    updateControls();
  }

  function formatFile(file) {
    if (file.startsWith("PersistedSettings.json:")) {
      return "PersistedSettings.json › " + file.slice("PersistedSettings.json:".length);
    }
    return file;
  }

  function actionRank(change) {
    if (change.action === "update" || change.action === "add") return 0;
    if (change.action === "keep-hardware" || change.action === "keep-version") return 1;
    return 2;
  }

  function reasonText(reason) {
    if (!reason) return "";
    if (reason === "target section is missing") return "目标配置缺少该分段";
    if (reason === "schema version stays with the target") return "版本标记保留本机";
    if (reason === "hardware-bound key") return "硬件绑定";
    if (reason.startsWith("CfgVersion differs")) return "版本不同";
    return reason;
  }

  function renderDiff(plan) {
    els.diff.textContent = "";
    const changes = (plan.changes || []).slice().sort((a, b) => actionRank(a) - actionRank(b));
    const groups = new Map();
    for (const change of changes) {
      if (!groups.has(change.file)) groups.set(change.file, []);
      groups.get(change.file).push(change);
    }
    if (!groups.size) {
      const p = document.createElement("p");
      p.className = "hint";
      p.textContent = "快照与本机一致";
      els.diff.append(p);
      return;
    }
    for (const [file, fileChanges] of groups) {
      const group = document.createElement("section");
      group.className = "diff-group";
      const head = document.createElement("h3");
      const name = document.createElement("span");
      name.textContent = formatFile(file);
      const count = document.createElement("span");
      count.className = "count";
      count.textContent = `${fileChanges.length} 项`;
      head.append(name, count);
      group.append(head);
      for (const change of fileChanges) {
        group.append(renderChange(change));
      }
      els.diff.append(group);
    }
  }

  function renderChange(change) {
    const isWrite = change.action === "update" || change.action === "add";
    const isKeep = change.action === "keep-hardware" || change.action === "keep-version";
    const row = document.createElement("div");
    row.className = "row " + (isWrite ? "row-write" : isKeep ? "row-keep" : "row-skip");

    const gutter = document.createElement("span");
    gutter.className = "gutter";
    gutter.append(icon(isWrite ? "tick" : isKeep ? "lock" : "minus"));

    const key = document.createElement("span");
    key.className = "key";
    key.textContent = `${change.section}.${change.key}`;
    key.title = key.textContent;

    row.append(gutter, key);
    if (isWrite) {
      const oldValue = document.createElement("span");
      oldValue.className = "old";
      oldValue.textContent = change.old || "—";
      oldValue.title = change.old || "";
      const arrow = document.createElement("span");
      arrow.className = "arrow";
      arrow.textContent = "→";
      const newValue = document.createElement("span");
      newValue.className = "new";
      newValue.textContent = change.new;
      newValue.title = change.new;
      row.append(oldValue, arrow, newValue);
    } else {
      const note = document.createElement("span");
      note.className = "note";
      if (change.action === "keep-version") {
        note.textContent = `版本 ${shortVersion(change.new)}`;
      } else if (isKeep) {
        note.textContent = change.new === change.source
          ? change.new
          : `${change.new} · 快照 ${change.source}`;
      } else {
        note.textContent = `快照值 ${change.source || "—"} · ${reasonText(change.reason)}`;
      }
      note.title = note.textContent;
      row.append(note);
    }
    return row;
  }

  function handleError(err) {
    setPlanStatus(message(err), true);
    updateControls();
  }

  async function detectInstall(fresh = false) {
    try {
      install = await (fresh ? api.ResetInstall() : api.DetectInstall());
      setInstall(install);
      els.installError.textContent = "";
    } catch (err) {
      install = null;
      setInstall(null);
      els.installError.textContent = message(err);
      showInstallPrompt();
      await renderInstallChoices();
    }
    updateControls();
  }

  // When both the CN and the global client are installed, detection refuses to
  // pick one; offer them instead of asking for a path.
  async function renderInstallChoices() {
    els.installChoices.textContent = "";
    let options = [];
    try {
      options = await api.ListInstalls();
    } catch {
      options = [];
    }
    if (!options || !options.length) {
      els.installChoices.hidden = true;
      return;
    }
    els.installTitle.textContent = "检测到多个客户端";
    els.installHint.textContent = "选择这次要操作的客户端；之后可以在「重新检测」里切换。";
    els.installChoices.hidden = false;
    els.installError.textContent = "";
    for (const option of options) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "btn install-choice";
      const title = document.createElement("span");
      title.className = "install-choice-title";
      title.textContent = `${option.regionName} · ${shortVersion(option.cfgVersion)}`;
      const path = document.createElement("span");
      path.className = "install-choice-path";
      path.textContent = option.configDir;
      button.append(title, path);
      button.addEventListener("click", () => chooseInstall(option));
      els.installChoices.append(button);
    }
  }

  async function chooseInstall(option) {
    if (busy) return;
    setBusy(true);
    try {
      install = await api.UseInstall(option.configDir);
      setInstall(install);
      els.installPrompt.hidden = true;
      els.installError.textContent = "";
      setLastAction(`已选择${option.regionName}客户端`);
      await refreshAccount();
      await refreshClientState();
      await refreshRecovery();
      await refreshSnapshots();
    } catch (err) {
      els.installError.textContent = message(err);
    } finally {
      setBusy(false);
    }
  }

  async function refreshAccount() {
    if (!install) {
      currentAccount = "";
      currentPlatformName = "";
      updateInstallText();
      return;
    }
    try {
      const account = await api.CurrentAccount();
      currentAccount = account?.name || "";
      currentPlatformName = account?.platformName || "";
    } catch {
      currentAccount = "";
      currentPlatformName = "";
    }
    updateInstallText();
  }

  function renderClientHint() {
    if (clientStateUnknown) {
      els.clientHint.hidden = false;
      els.clientHint.textContent = "无法确认客户端状态：写入前会再次检查，请先确认客户端已关闭。";
      return;
    }
    els.clientHint.hidden = !clientRunning;
    if (clientRunning) {
      els.clientHint.textContent = "客户端正在运行：应用后重启客户端生效，之后游戏内调整会正常保存";
    }
  }

  async function refreshClientState() {
    try {
      clientRunning = !!(await api.ClientRunning());
      clientStateUnknown = false;
    } catch {
      clientRunning = false;
      clientStateUnknown = true;
    }
    renderClientHint();
    updateControls();
  }

  async function refreshSnapshots(preferredPath) {
    try {
      snapshots = await api.ListSnapshots();
    } catch (err) {
      snapshots = [];
    }
    if (preferredPath && snapshots.some((snapshot) => snapshot.path === preferredPath)) {
      selectedPath = preferredPath;
    } else if (currentAccount && snapshots.some((snapshot) => snapshot.account === currentAccount)) {
      selectedPath = snapshots.find((snapshot) => snapshot.account === currentAccount).path;
    } else if (!snapshots.some((snapshot) => snapshot.path === selectedPath)) {
      selectedPath = snapshots.length ? snapshots[0].path : null;
    }
    renderSnapshots();
    if (!install) {
      showInstallPrompt();
      updateControls();
      return;
    }
    if (!selectedPath) {
      currentPlan = null;
      showEmpty();
      updateControls();
      return;
    }
    await loadPlan();
  }

  async function refreshInstall() {
    setBusy(true);
    await detectInstall(true);
    await refreshAccount();
    await refreshClientState();
    await refreshRecovery();
    await refreshSnapshots();
    setBusy(false);
  }

  function defaultName() {
    const now = new Date();
    const pad = (n) => String(n).padStart(2, "0");
    const stamp = `${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
    return currentAccount || `配置 ${stamp}`;
  }

  // Optional feel context. Values are recorded, never written to the client.
  function readProfile() {
    const dpiText = els.dpiInput.value.trim();
    const dpi = dpiText ? Number(dpiText) : 0;
    if (dpiText && (!Number.isInteger(dpi) || dpi < 1 || dpi > 32000)) {
      els.nameError.textContent = "DPI 填 1–32000 之间的整数，或留空";
      els.dpiInput.focus();
      return null;
    }
    const role = els.roleInput.value.trim();
    return { dpi, mouse: els.mouseInput.value.trim(), role };
  }

  function openNameModal(mode) {
    if (busy || !install) return;
    if ((mode === "rename" || mode === "duplicate" || mode === "feel") && !currentPlan) return;
    nameMode = mode;
    nameTarget = currentPlan ? currentPlan.snapshot.path : null;
    nameTrigger = document.activeElement;
    els.nameField.hidden = mode === "feel";
    els.ctxFields.hidden = mode === "rename" || mode === "duplicate";
    els.nameError.textContent = "";
    if (mode === "create") {
      els.nameTitle.textContent = "新建快照";
      els.nameInput.value = defaultName();
      els.roleInput.value = "";
      els.dpiInput.value = "";
      els.mouseInput.value = "";
      els.nameHint.textContent = "名字只影响显示。下面的手感档案只做记录，不写入游戏。";
      els.nameSaveBtn.textContent = "创建";
    } else if (mode === "feel") {
      const snap = currentPlan.snapshot;
      els.nameTitle.textContent = "手感档案";
      els.roleInput.value = snap.role || "";
      els.dpiInput.value = snap.dpi ? String(snap.dpi) : "";
      els.mouseInput.value = snap.mouse || "";
      els.nameHint.textContent = "只做记录，不写入游戏。位置可以自己填，例如 中单、打野、辅助。";
      els.nameSaveBtn.textContent = "保存";
    } else if (mode === "rename") {
      els.nameTitle.textContent = "重命名快照";
      els.nameInput.value = currentPlan.snapshot.name;
      els.nameHint.textContent = "名字只影响显示，不会写入游戏配置。";
      els.nameSaveBtn.textContent = "保存";
    } else {
      els.nameTitle.textContent = "复制快照";
      els.nameInput.value = `${currentPlan.snapshot.name} 副本`;
      els.nameHint.textContent = "名字只影响显示，不会写入游戏配置。";
      els.nameSaveBtn.textContent = "复制";
    }
    els.nameModal.hidden = false;
    const first = mode === "feel" ? els.roleInput : els.nameInput;
    first.focus();
    if (typeof first.select === "function") first.select();
  }

  function closeNameModal() {
    if (busy) return;
    els.nameModal.hidden = true;
    nameTarget = null;
    if (nameTrigger && typeof nameTrigger.focus === "function") nameTrigger.focus();
    nameTrigger = null;
  }

  async function submitName() {
    if (busy) return;
    const mode = nameMode;
    const name = els.nameInput.value.trim();
    if (mode !== "feel" && !name) {
      els.nameError.textContent = "名称不能为空";
      els.nameInput.focus();
      return;
    }
    let profile = null;
    if (mode === "create" || mode === "feel") {
      profile = readProfile();
      if (!profile) return;
    }
    setBusy(true);
    try {
      let snapshot;
      if (mode === "create") {
        snapshot = await api.CreateSnapshot("", name, profile);
      } else if (mode === "feel") {
        const cur = currentPlan ? currentPlan.snapshot : {};
        snapshot = await api.UpdateSnapshotMeta(nameTarget, {
          dpi: profile.dpi,
          mouse: profile.mouse,
          role: profile.role,
          osPointerSpeed: cur.osPointerSpeed || 0,
          osAccel: typeof cur.osAccel === "boolean" ? cur.osAccel : null,
        });
      } else if (mode === "rename") {
        snapshot = await api.RenameSnapshot(nameTarget, name);
      } else {
        snapshot = await api.DuplicateSnapshot(nameTarget, name);
      }
      els.nameModal.hidden = true;
      nameTarget = null;
      await refreshSnapshots(snapshot.path);
      if (mode === "create") setLastAction(`已创建 ${snapshot.name}`);
      else if (mode === "feel") setLastAction("已更新手感档案");
      else if (mode === "rename") setLastAction(`已重命名为 ${snapshot.name}`);
      else setLastAction(`已复制为 ${snapshot.name}`);
    } catch (err) {
      els.nameError.textContent = message(err);
    } finally {
      setBusy(false);
      if (els.nameModal.hidden && nameTrigger && typeof nameTrigger.focus === "function") {
        nameTrigger.focus();
        nameTrigger = null;
      }
    }
  }

  async function importSnapshot() {
    if (busy) return;
    setBusy(true);
    try {
      const snapshot = await api.ImportSnapshot();
      if (!snapshot || !snapshot.path) return;
      setLastAction(`已导入 ${snapshot.name || "快照"}`);
      await refreshSnapshots(snapshot.path);
    } catch (err) {
      setPlanStatus(message(err), true);
    } finally {
      setBusy(false);
    }
  }

  async function exportSnapshot() {
    if (!currentPlan || busy) return;
    setBusy(true);
    try {
      const dest = await api.ExportSnapshot(currentPlan.snapshot.path);
      if (dest) setLastAction(`已导出 ${dest}`);
    } catch (err) {
      setPlanStatus(message(err), true);
    } finally {
      setBusy(false);
    }
  }

  async function refreshRecovery() {
    let info = null;
    try {
      info = await api.PendingRecovery();
    } catch {
      info = null;
    }
    recovery = info && info.found ? info : null;
    els.recoveryBtn.hidden = true;
    if (!recovery) {
      els.recoveryNotice.hidden = true;
      return;
    }
    els.recoveryNotice.hidden = false;
    if (recovery.invalid) {
      els.recoveryText.textContent = `发现一份损坏的写入记录（${recovery.error || "内容无法读取"}）。为避免写错，未自动恢复；请打开数据目录手动处理。`;
      return;
    }
    if (!recovery.configDir) {
      els.recoveryText.textContent = "这份备份来自旧版本，没有记录客户端安装；为避免写错，请打开数据目录手动处理。";
      return;
    }
    if (!install) {
      els.recoveryText.textContent = "有一份中断的写入记录；请先在上方选择对应的客户端。";
      return;
    }
    if (String(recovery.configDir).toLowerCase() !== String(install.configDir).toLowerCase()) {
      els.recoveryText.textContent = "上次写入属于另一个客户端安装；请切换回该客户端后再还原。";
      return;
    }
    const count = (recovery.files || []).length;
    els.recoveryText.textContent = `上次向本机的写入没有完成（涉及 ${count} 个文件），当前可能是新旧混合的设置。`;
    els.recoveryBtn.hidden = false;
  }

  function openRecoveryModal() {
    if (!recovery || recovery.invalid || !recovery.configDir || busy) return;
    if (!install || String(recovery.configDir).toLowerCase() !== String(install.configDir).toLowerCase()) return;
    recoveryTarget = recovery;
    els.modalTitle.textContent = "还原应用前的设置？";
    els.modalBody.textContent = `将把上次写入中断的 ${(recovery.files || []).length} 个文件恢复为应用之前的内容。`;
    els.modalNote.textContent = "只会改写备份里存在的文件，其余文件不动。";
    els.modalNote.classList.remove("is-error");
    els.confirmBtn.textContent = "还原";
    els.modal.hidden = false;
    els.cancelBtn.focus();
  }

  async function confirmRecovery() {
    if (!recoveryTarget || busy) return;
    setBusy(true);
    try {
      const result = await api.RecoverBackup(recoveryTarget.backupDir);
      els.modal.hidden = true;
      els.recoveryNotice.hidden = true;
      recovery = null;
      recoveryTarget = null;
      setLastAction(`已还原 ${result.written.length} 个文件`);
      if (result.clientRunning) setPlanStatus("设置已还原，重启客户端后生效。", false);
      await refreshRecovery();
      await refreshSnapshots(selectedPath);
      const selectedRow = els.snapshotList.querySelector('.snapshot-row[aria-selected="true"]');
      if (selectedRow) selectedRow.focus();
      else els.rescanBtn.focus();
    } catch (err) {
      els.modalNote.textContent = message(err);
      els.modalNote.classList.add("is-error");
    } finally {
      setBusy(false);
    }
  }

  async function openRestoreModal() {
    if (!currentPlan || !currentPlan.hasWrites || busy) return;
    const plan = currentPlan;
    await refreshClientState();
    await refreshAccount();
    if (plan.snapshot.path !== selectedPath) return;
    restoreTarget = plan;
    const targetAccount = currentAccount || "未识别到账号";
    let body = `将写入 ${plan.updates + plan.adds} 项，保留本机 ${plan.kept} 项，跳过 ${plan.skipped} 项。`;
    if (clientStateUnknown) {
      body += ` 客户端状态未知（${targetAccount}），写入前会再次检查。`;
    } else if (clientRunning) {
      body += ` 客户端正在运行（${targetAccount}），重启客户端后生效。`;
    } else {
      body += " 客户端已关闭，写入立即生效。";
    }
    if (plan.snapshot.account && currentAccount && plan.snapshot.account !== currentAccount) {
      body += ` 快照属于 ${plan.snapshot.account}，将复制到 ${currentAccount}。`;
      const own = snapshots.some((snapshot) => snapshot.account === currentAccount);
      if (!own) body += " 当前账号还没有快照，应用前会自动保存一份，之后可随时切回。";
    }
    els.modalBody.textContent = body;
    if (clientStateUnknown) {
      els.modalNote.textContent = "写入前会自动备份当前设置。客户端状态无法确认，写入前会再次检查。";
    } else if (clientRunning) {
      els.modalNote.textContent = "写入前会自动备份当前设置。重启客户端后生效；之后游戏内调整会正常保存。";
    } else {
      els.modalNote.textContent = "写入前会自动备份当前设置。";
    }
    els.modalNote.classList.remove("is-error");
    els.modalTitle.textContent = clientRunning ? "应用这份快照？" : "还原这份快照？";
    els.confirmBtn.textContent = clientRunning ? "应用设置" : "写入并备份";
    els.modal.hidden = false;
    els.cancelBtn.focus();
  }

  function closeModal() {
    if (busy) return;
    els.modal.hidden = true;
    const fromRecovery = !!recoveryTarget;
    restoreTarget = null;
    recoveryTarget = null;
    (fromRecovery ? els.recoveryBtn : els.restoreBtn).focus();
  }

  async function confirmRestore() {
    if (recoveryTarget) {
      await confirmRecovery();
      return;
    }
    if (!restoreTarget || busy) return;
    if (restoreTarget.snapshot.path !== selectedPath) {
      els.modalNote.textContent = "当前快照已切换，请重新打开确认框。";
      els.modalNote.classList.add("is-error");
      return;
    }
    setBusy(true);
    try {
      const latest = withCounts(await api.Plan(restoreTarget.snapshot.path, els.includeHardware.checked));
      if (planSignature(latest) !== planSignature(restoreTarget)) {
        els.modalNote.textContent = "设置已变化，请重新预览后再应用。";
        els.modalNote.classList.add("is-error");
        await loadPlan(restoreTarget.snapshot.path);
        return;
      }
      const appliedPath = restoreTarget.snapshot.path;
      // When the client state is unknown, treat it as closed: the write is
      // guarded again on the Go side and fails closed if the client is up.
      const result = await api.Restore(appliedPath, els.includeHardware.checked, !clientStateUnknown && clientRunning);
      if (result.failed) {
        els.modalNote.textContent = result.message
          + (result.backupDir ? ` 备份在 ${result.backupDir}，可用它恢复原设置。` : "");
        els.modalNote.classList.add("is-error");
        return;
      }
      els.modal.hidden = true;
      restoreTarget = null;
      if (install) {
        install.locked = !!result.locked;
        setInstall(install);
      }
      const backupNote = result.autoBackup ? " · 已保存当前账号原设置" : "";
      setLastAction(`已写入 ${result.written.length} 个文件 · 备份 ${result.backupDir}${backupNote}`);
      if (result.warning) setPlanStatus(result.warning, true);
      await refreshSnapshots(appliedPath);
    } catch (err) {
      els.modalNote.textContent = message(err);
      els.modalNote.classList.add("is-error");
    } finally {
      setBusy(false);
    }
  }

  async function useInstallPath() {
    const path = els.installPath.value.trim();
    if (!path) {
      els.installError.textContent = "先填写安装目录";
      return;
    }
    setBusy(true);
    try {
      install = await api.UseInstall(path);
      setInstall(install);
      els.installError.textContent = "";
      setLastAction("已指定客户端目录");
      await refreshAccount();
      await refreshSnapshots();
    } catch (err) {
      els.installError.textContent = message(err);
    } finally {
      setBusy(false);
    }
  }

  async function toggleLock() {
    if (busy || !install) return;
    const target = !install.locked;
    setBusy(true);
    try {
      install = await api.SetLocked(target);
      setInstall(install);
      setLastAction(target ? "已锁定本机账号设置" : "已解锁本机账号设置");
      await loadPlan();
    } catch (err) {
      setPlanStatus(message(err), true);
    } finally {
      setBusy(false);
    }
  }

  function bindEvents() {
    els.newSnapshotBtn.addEventListener("click", () => openNameModal("create"));
    els.importBtn.addEventListener("click", importSnapshot);
    els.exportBtn.addEventListener("click", exportSnapshot);
    els.emptyCreateBtn.addEventListener("click", () => openNameModal("create"));
    els.renameBtn.addEventListener("click", () => openNameModal("rename"));
    els.dupBtn.addEventListener("click", () => openNameModal("duplicate"));
    els.feelBtn.addEventListener("click", () => openNameModal("feel"));
    els.rescanBtn.addEventListener("click", refreshInstall);
    els.restoreBtn.addEventListener("click", openRestoreModal);
    els.recoveryBtn.addEventListener("click", openRecoveryModal);
    els.updateBtn.addEventListener("click", () => {
      if (updateURL) api.OpenUpdatePage(updateURL).catch(() => {});
    });
    els.includeHardware.addEventListener("change", () => loadPlan());
    els.cancelBtn.addEventListener("click", closeModal);
    els.confirmBtn.addEventListener("click", confirmRestore);
    els.nameCancelBtn.addEventListener("click", closeNameModal);
    els.nameSaveBtn.addEventListener("click", submitName);
    els.usePathBtn.addEventListener("click", useInstallPath);
    els.lockBtn.addEventListener("click", toggleLock);
    els.openDataBtn.addEventListener("click", async () => {
      try {
        await api.OpenDataFolder();
      } catch (err) {
        setLastAction(message(err));
      }
    });
    els.installPath.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        useInstallPath();
      }
    });
    els.modal.addEventListener("click", (event) => {
      if (event.target === els.modal) closeModal();
    });
    els.modal.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        closeModal();
        return;
      }
      if (event.key !== "Tab") return;
      trapFocus(els.modal, event);
    });
    els.nameModal.addEventListener("click", (event) => {
      if (event.target === els.nameModal) closeNameModal();
    });
    els.nameModal.addEventListener("keydown", (event) => {
      if (event.key === "Escape") {
        event.preventDefault();
        closeNameModal();
        return;
      }
      if (event.key === "Enter") {
        const active = document.activeElement;
        if (active === els.nameCancelBtn) {
          event.preventDefault();
          closeNameModal();
        } else if (active === els.nameSaveBtn || active === els.nameInput || active === els.roleInput ||
          active === els.dpiInput || active === els.mouseInput) {
          event.preventDefault();
          submitName();
        }
        // A role chip or another button keeps its native Enter activation.
        return;
      }
      if (event.key !== "Tab") return;
      trapFocus(els.nameModal, event);
    });
  }

  async function checkUpdate() {
    let info = null;
    try {
      info = await api.CheckUpdate();
    } catch {
      return;
    }
    if (!info || !info.available) return;
    updateURL = info.url;
    els.updateBtn.textContent = `v${info.version} 可用`;
    els.updateBtn.title = "有新版本，点此打开发布页";
    els.updateBtn.hidden = false;
  }

  async function init() {
    if (!api) {
      $("runtimeError").hidden = false;
      document.querySelector(".app").hidden = true;
      return;
    }
    bindEvents();
    renderRoleChips();
    updateControls();
    try {
      const version = await api.Version();
      if (version) els.appVersion.textContent = "v" + version;
    } catch {}
    await detectInstall();
    await refreshAccount();
    await refreshClientState();
    await refreshRecovery();
    await refreshSnapshots();
    checkUpdate();
  }

  init();
})();
