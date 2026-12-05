(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const keys = window.LVKeys || null;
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
    langSelect: $("langSelect"),
    installStatus: $("installStatus"),
    installText: $("installText"),
    clientLamp: $("clientLamp"),
    rescanBtn: $("rescanBtn"),
    newSnapshotBtn: $("newSnapshotBtn"),
    importBtn: $("importBtn"),
    linkImportBtn: $("linkImportBtn"),
    exportBtn: $("exportBtn"),
    shareBtn: $("shareBtn"),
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
    rulers: $("rulers"),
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
    actionNotice: $("actionNotice"),
    usePathBtn: $("usePathBtn"),
    browsePathBtn: $("browsePathBtn"),
    lastAction: $("lastAction"),
    updateBtn: $("updateBtn"),
    openDataBtn: $("openDataBtn"),
    guideBtn: $("guideBtn"),
    schemaBtn: $("schemaBtn"),
    schemaModal: $("schemaModal"),
    schemaClose: $("schemaClose"),
    schemaDone: $("schemaDone"),
    schemaAccept: $("schemaAccept"),
    schemaSummary: $("schemaSummary"),
    schemaBaseline: $("schemaBaseline"),
    schemaBaselineError: $("schemaBaselineError"),
    schemaNotice: $("schemaNotice"),
    schemaError: $("schemaError"),
    schemaNoDrift: $("schemaNoDrift"),
    schemaDrift: $("schemaDrift"),
    schemaDriftCounts: $("schemaDriftCounts"),
    schemaDriftList: $("schemaDriftList"),
    schemaSnapshot: $("schemaSnapshot"),
    schemaSnapshotCounts: $("schemaSnapshotCounts"),
    schemaSnapshotList: $("schemaSnapshotList"),
    appVersion: $("appVersion"),
    guideModal: $("guideModal"),
    guideDots: $("guideDots"),
    guideStepLabel: $("guideStepLabel"),
    guideSkipBtn: $("guideSkipBtn"),
    guidePrevBtn: $("guidePrevBtn"),
    guideNextBtn: $("guideNextBtn"),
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
    deleteBtn: $("deleteBtn"),
    dpiInput: $("dpiInput"),
    mouseInput: $("mouseInput"),
    nameError: $("nameError"),
    nameCancelBtn: $("nameCancelBtn"),
    nameSaveBtn: $("nameSaveBtn"),
  };

  // The preview mock tracks the shipped desktop version. Keep it in one place
  // instead of letting a stale literal drift from main.go.
  const PREVIEW_APP_VERSION = "0.4.1";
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
    desktop: { width: 2560, height: 1440, refreshHz: 165, scalePercent: 125 },
  };
  const demoSnapshots = [
    { ...demoSnapshot, lastApplied: true },
    {
      ...demoSnapshot,
      name: "应用前 12-03 14:10",
      path: "demo-pre-apply",
      kind: "pre-apply",
      createdAt: "2026-12-03 14:10",
    },
  ];
  // A preview-only switch for the "account unknown, do not guess" state.
  const noAccountPreview = new URLSearchParams(location.search).has("no-account");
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

  const DEMO_SCHEMA_VERSION = "16.24.901";
  let demoSchemaAccepted = false;
  const demoBaseline = {
    version: "16.23.843",
    hash: "0f4c1a9e2b77",
    acceptedAt: "2026-11-28 09:14",
  };

  // Preview data mirrors the shape Go returns: keys and types only, no values.
  function demoSchemaCurrent() {
    return {
      version: DEMO_SCHEMA_VERSION,
      files: [
        {
          name: "game.cfg",
          sections: [
            {
              name: "General",
              keys: [
                { name: "GameMouseSpeed", type: "string" },
                { name: "CameraZoomOnMouseScroll", type: "string" },
                { name: "WindowMode", type: "string" },
              ],
            },
            {
              name: "Performance",
              keys: [
                { name: "FrameCapType", type: "string" },
                { name: "WaitForVerticalSync", type: "string" },
              ],
            },
          ],
        },
        {
          name: "input.ini",
          sections: [
            {
              name: "GameEvents",
              keys: [
                { name: "evtUseItem7", type: "string" },
                { name: "evtCastSpell1", type: "string" },
              ],
            },
          ],
        },
        {
          name: "PersistedSettings.json",
          sections: [
            {
              group: "Game.cfg",
              name: "General",
              keys: [
                { name: "GameMouseSpeed", type: "number" },
                { name: "CameraZoomOnMouseScroll", type: "number" },
              ],
            },
          ],
        },
        {
          name: "SettingsToPersist.json",
          sections: [
            {
              group: "Game.cfg",
              name: "General",
              keys: [{ name: "GameMouseSpeed", type: "bool" }],
            },
          ],
        },
      ],
      hash: "8f2c1d4e9a7b",
    };
  }

  function demoSchemaDrift() {
    return {
      oldVersion: demoBaseline.version,
      newVersion: DEMO_SCHEMA_VERSION,
      added: [
        { file: "game.cfg", section: "General", key: "CameraLockMode", newType: "string" },
        { file: "input.ini", section: "GameEvents", key: "evtUseItem8", newType: "string" },
      ],
      removed: [
        { file: "game.cfg", section: "Performance", key: "LegacyFrameCap" },
      ],
      typeChanged: [
        {
          file: "PersistedSettings.json", group: "Game.cfg", section: "General",
          key: "GameMouseSpeed", oldType: "number", newType: "string",
        },
      ],
      addedFiles: ["SettingsToPersist.json"],
      removedFiles: ["LegacySettings.json"],
    };
  }

  function demoSchemaSnapshotDiff(snapshot) {
    return {
      oldVersion: (snapshot && snapshot.cfgVersion) || demoBaseline.version,
      newVersion: DEMO_SCHEMA_VERSION,
      added: [{ file: "game.cfg", section: "General", key: "CameraLockMode", newType: "string" }],
      removed: [],
      typeChanged: [],
      addedFiles: [],
      removedFiles: [],
    };
  }

  function demoSchemaReport(snapshotPath) {
    const report = {
      current: demoSchemaCurrent(),
      baseline: { ...demoBaseline },
      baselineCreated: false,
    };
    if (!demoSchemaAccepted) report.drift = demoSchemaDrift();
    if (snapshotPath) {
      const snapshot = demoSnapshots.find((item) => item.path === snapshotPath) || demoSnapshot;
      report.snapshot = {
        path: snapshotPath,
        name: snapshot.name,
        diff: demoSchemaSnapshotDiff(snapshot),
      };
    }
    return report;
  }

  const mockApi = {
    DetectInstall: async () => demoInstall,
    ResetInstall: async () => demoInstall,
    CurrentAccount: async () => (noAccountPreview
      ? {}
      : { id: "4131172136", name: "叶的事业#33827", platform: "HN1", platformName: "艾欧尼亚" }),
    ClientRunning: async () => false,
    UseInstall: async (path) => ({ ...demoInstall, root: path }),
    ListSnapshots: async () => (noAccountPreview
      ? demoSnapshots.map(({ lastApplied, ...snapshot }) => snapshot)
      : demoSnapshots),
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
    PendingRecovery: async () => (new URLSearchParams(location.search).has("newer-broken")
      ? {
        found: true,
        backupDir: "C:\\Users\\abc\\AppData\\Roaming\\LoadoutVault\\backups\\restore-20261206-010000-demo",
        startedAt: "2026-12-06T01:00:00Z",
        configDir: demoInstall.configDir,
        files: ["game.cfg"],
        newerInvalid: true,
        newerInvalidDir: "C:\\Users\\abc\\AppData\\Roaming\\LoadoutVault\\backups\\restore-20261206-020000-broken",
        newerInvalidError: "读取写入记录失败",
      }
      : { found: false, backupDir: "", startedAt: "", files: [] }),
    RecoverBackup: async () => ({ written: [], clientRunning: false }),
    ListInstalls: async () => [],
    CheckUpdate: async () => ({ available: false, version: "", url: "" }),
    OpenUpdatePage: async () => {},
    Version: async () => PREVIEW_APP_VERSION,
    SchemaReport: async (path) => demoSchemaReport(path || ""),
    AcceptSchemaBaseline: async () => {
      demoSchemaAccepted = true;
      const current = demoSchemaCurrent();
      demoBaseline.version = current.version;
      demoBaseline.hash = current.hash;
      const now = new Date();
      const pad = (n) => String(n).padStart(2, "0");
      demoBaseline.acceptedAt = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ` +
        `${pad(now.getHours())}:${pad(now.getMinutes())}`;
      return demoSchemaReport("");
    },
    OpenDataFolder: async () => {},
    ExportSnapshot: async () => "C:\\Users\\abc\\Desktop\\LoadoutVault-分享快照.lvs",
    ImportSnapshot: async () => {
      const copy = { ...demoSnapshot, path: "demo-import-" + (++demoSeq), name: "导入的快照" };
      demoSnapshots.unshift(copy);
      return copy;
    },
    ShareSnapshot: async (path) => {
      const target = demoSnapshots.find((snapshot) => snapshot.path === path);
      const url = "https://loadout-vault.pages.dev/?snap=demo-share";
      if (target) {
        target.shared = true;
        target.shareUrl = url;
      }
      return {
        failed: false,
        message: "",
        warning: "",
        id: "demo-share",
        url,
        revokeToken: "demo-revoke-token",
        title: target ? target.name : demoSnapshot.name,
      };
    },
    ImportFromLink: async () => {
      const copy = { ...demoSnapshot, path: "demo-link-" + (++demoSeq), name: "从链接导入的快照" };
      demoSnapshots.unshift(copy);
      return copy;
    },
    RevokeSnapshotShare: async (path) => {
      const target = demoSnapshots.find((snapshot) => snapshot.path === path);
      if (target) {
        target.shared = false;
        target.shareUrl = "";
      }
    },
    LocalState: async () => (new URLSearchParams(location.search).has("corrupt-shares")
      ? {
        sharesCorrupt: true,
        sharesBackup: "C:\\Users\\abc\\AppData\\Roaming\\LoadoutVault\\shares.json.corrupt",
      }
      : { sharesCorrupt: false, sharesBackup: "" }),
    DeleteSnapshot: async (path) => {
      const index = demoSnapshots.findIndex((snapshot) => snapshot.path === path);
      if (index < 0) throw new Error("快照不存在");
      demoSnapshots.splice(index, 1);
    },
    ChooseInstallDir: async () => demoInstall.root,
    Restore: async (_path, _includeHardware, _allowRunning, _planToken, _preApplyName) => {
      return {
        written: ["game.cfg", "PersistedSettings.json"],
        backupDir: "C:\\Users\\abc\\AppData\\Roaming\\LoadoutVault\\backups\\20261203-1430",
        locked: demoInstall.locked,
        preApply: "demo-pre-apply",
        autoBackup: "demo-pre-apply",
        warning: "",
        failed: false,
        message: "",
      };
    },
  };

  const hasRuntime = !!(window.go && window.go.main && window.go.main.App);
  const isPreview = new URLSearchParams(location.search).has("preview");
  const api = hasRuntime ? window.go.main.App : (isPreview ? mockApi : null);

  const GUIDE_STEPS = 4;
  const GUIDE_SEEN_KEY = "lv.guideSeen";
  const GUIDE_AUTO_DELAY = 600;

  let snapshots = [];
  let selectedPath = null;
  let currentPlan = null;
  let planSeq = 0;
  let restoreTarget = null;
  let deleteTarget = null;
  let recovery = null;
  let recoveryTarget = null;
  let install = null;
  let installConfigDir = "";
  let currentAccount = "";
  let currentPlatform = "";
  let currentPlatformName = "";
  let clientRunning = false;
  let clientStateUnknown = false;
  let busy = false;
  let updateURL = "";
  let updateVersion = "";
  let nameMode = null;
  let nameTarget = null;
  let nameTrigger = null;
  let lastActionRender = null;
  let planStatusRender = null;
  let actionNoticeRender = null;
  let actionNoticeIsError = false;
  let installErrorRender = null;
  let nameErrorRender = null;
  let installOptions = [];
  let i18n = null;
  let lang = "zh-CN";
  let guideStep = 0;
  let guideTrigger = null;
  let schemaReport = null;
  let schemaDriftDetected = false;
  let schemaError = null;
  let schemaNoticeKey = "";
  let schemaLoading = false;
  let schemaAccepting = false;
  let schemaSeq = 0;
  // Gallery actions: shareTarget/linkTarget are generic-modal modes; shareInfo
  // is the one-time revoke code from the last upload (never stored in the list).
  let shareTarget = null;
  let linkTarget = false;
  let shareInfo = null;
  let linkInput = null;
  let sharePanel = null;
  let shareRevokePath = "";
  let rollbackBanner = null;
  let rollbackPath = "";
  let rollbackConfigDir = "";
  let localState = null;
  let stateBanner = null;

  const SCHEMA_DIFF_KEYS = ["added", "removed", "typeChanged", "addedFiles", "removedFiles"];
  const SCHEMA_LIST_LIMIT = 40;

  function t(key, vars) {
    const dict = (i18n && (i18n[lang] || i18n["zh-CN"])) || {};
    const raw = key.split(".").reduce((node, part) => (node == null ? undefined : node[part]), dict);
    let text = typeof raw === "string" ? raw : key;
    if (vars) {
      for (const [name, value] of Object.entries(vars)) {
        text = text.split(`{${name}}`).join(String(value));
      }
    }
    return text;
  }

  function countKey(base, count) {
    return count === 1 ? `${base}One` : base;
  }

  function applyStatic() {
    for (const node of document.querySelectorAll("[data-i18n]")) {
      const text = t(node.dataset.i18n);
      if (text !== node.dataset.i18n) node.textContent = text;
    }
    for (const node of document.querySelectorAll("[data-i18n-placeholder]")) {
      const text = t(node.dataset.i18nPlaceholder);
      if (text !== node.dataset.i18nPlaceholder) node.placeholder = text;
    }
    for (const node of document.querySelectorAll("[data-i18n-aria-label]")) {
      const text = t(node.dataset.i18nAriaLabel);
      if (text !== node.dataset.i18nAriaLabel) node.setAttribute("aria-label", text);
    }
  }

  const ERROR_MAP = [
    ["没有需要写入的项", "Nothing to write"],
    ["缺少计划标识", "Missing plan token; preview the plan again"],
    ["设置文件或快照在预览后发生了变化", "Settings or snapshot changed after the preview; preview again"],
    ["另一个 LoadoutVault 进程正在读写设置", "Another LoadoutVault process is using the settings; try again later"],
    ["无法定位进程锁文件", "Could not locate the process lock file"],
    ["获取进程锁失败", "Could not acquire the process lock"],
    ["快照路径不在应用目录内", "Snapshot path is outside the app data folder"],
    ["备份路径不在应用目录内", "Backup path is outside the app data folder"],
    ["不是快照文件", "Not a snapshot file"],
    ["不是有效的英雄联盟配置目录", "Not a valid League config folder"],
    ["写入记录缺少客户端安装目录", "The apply record has no client install folder"],
    ["写入记录中的安装目录无效", "The apply record's install folder is invalid"],
    ["这份备份属于另一个客户端安装", "This backup belongs to another client install"],
    ["读取 game.cfg 失败", "Could not read game.cfg"],
    ["读取 input.ini 失败", "Could not read input.ini"],
    ["读取 PersistedSettings.json 失败", "Could not read PersistedSettings.json"],
    ["快照不存在", "Snapshot not found"],
    ["Riot Client 未返回当前账号", "Riot Client did not return the current account"],
    ["lockfile 格式无效", "Invalid lockfile format"],
    ["lockfile 端口无效", "Invalid lockfile port"],
    ["未找到英雄联盟客户端", "No League client install found"],
    ["备份当前账号设置失败", "Could not back up the current account's settings"],
    ["无法确认客户端状态", "Could not confirm the client state"],
    ["GameMouseSpeed 超出 0–20 范围", "GameMouseSpeed is outside the 0–20 range"],
    ["游戏客户端正在运行", "The game client is running"],
    ["客户端正在运行", "The client is running"],
    ["回滚点不能上传：请先复制成一份普通快照", "Rollback points cannot be uploaded: duplicate it as a normal snapshot first"],
    ["请先复制成一份普通快照", "duplicate it as a normal snapshot first"],
    ["回滚点不能上传", "Rollback points cannot be uploaded"],
    ["这份快照已经分享过", "This snapshot is already shared"],
    ["请粘贴设置库链接", "Paste a gallery link"],
    ["只接受设置库链接（?snap=... 或 .lvs 下载链接）", "Only gallery links (?snap=... or a .lvs download link) are accepted"],
    ["只接受设置库域名", "Only gallery links are accepted"],
    ["链接里没有有效的快照 ID", "The gallery link has no valid snapshot ID"],
    ["下载链接里的快照 ID 无效", "Invalid snapshot ID in the download link"],
    ["示例快照文件名无效", "Invalid sample file name"],
    ["只接受设置库链接", "Only gallery links are accepted"],
    ["设置库跳转到了其他地址", "The gallery redirected to another host"],
    ["设置库返回的分享信息不完整", "The gallery returned an incomplete share"],
    ["设置库返回了无法解析的结果", "The gallery returned an unreadable response"],
    ["设置库地址无效", "Invalid gallery address"],
    ["设置库必须使用 HTTPS", "The gallery must use HTTPS"],
    ["上传成功，但撤回记录没有保存；请立即保存撤回码", "The upload succeeded, but the revoke record was not saved; save the revoke code now"],
    ["上传失败", "Upload failed"],
    ["下载失败", "Download failed"],
    ["撤回失败，请稍后重试", "Delete failed; try again later"],
    ["撤回失败", "Delete failed"],
    ["保存失败，请稍后重试", "the gallery could not save it; try again later"],
    ["快照读取失败，请稍后重试", "the snapshot could not be read; try again later"],
    ["快照读取失败", "the snapshot could not be read; try again later"],
    ["撤回失败，请稍后重试", "delete failed; try again later"],
    ["缺少撤回码", "the revoke code is missing"],
    ["撤回码不正确", "the revoke code is incorrect"],
    ["这份上传没有撤回码（旧版本上传）", "this upload has no revoke code (uploaded by an older version)"],
    ["清洗后的快照超过 24MB", "the sanitized snapshot exceeds 24MB"],
    ["设置库没有删除端点，本地记录已保留", "the gallery has no delete endpoint; the local record was kept"],
    ["设置库已无这份上传，但本地记录没有清除", "the gallery no longer has this upload, but the local record was not removed"],
    ["这份快照没有上传记录", "This snapshot has no upload record"],
    ["这份快照已分享到设置库，请先撤回再删除", "This snapshot is shared; revoke it before deleting"],
    ["这份快照已分享到设置库", "This snapshot is shared; revoke it before deleting"],
    ["保存回滚点失败", "Could not save the rollback point"],
    ["保存本地状态失败", "Could not save local state"],
    ["快照超过 24MB，已拒绝", "Snapshot exceeds 24MB; refused"],
    ["快照超过 24MB", "Snapshot exceeds 24MB"],
    ["设置已写入，但无法记录上次应用", "Settings were written, but the last apply could not be remembered"],
    ["无法记录上次应用", "Could not remember the last apply"],
  ];

  function localizeError(text) {
    if (lang !== "en") return String(text || "");
    return translateError(String(text || ""), 0);
  }

  // Messages often wrap a cause ("上传失败：<server error>" or "快照超过
  // 24MB，已拒绝"). Translate the prefix, then translate the cause after a
  // colon or inside parentheses so English does not keep Chinese fragments.
  function translateError(text, depth) {
    if (depth > 3 || !text) return text;
    const normalize = (tail) => tail.replace(/：/g, ": ").replace(/（/g, " (").replace(/）/g, ")");
    const multiple = text.match(/^检测到 (\d+) 个客户端安装/);
    if (multiple) return `Detected ${multiple[1]} client installs; choose one manually`;
    const running = text.match(/^(.+) 正在运行，请先关闭客户端$/);
    if (running) return `${running[1]} is running; close it first`;
    const host = text.match(/^只接受设置库域名（(.+)）的链接$/);
    if (host) return `Only links on the gallery host (${host[1]}) are accepted`;
    for (const [zh, en] of ERROR_MAP) {
      if (!text.startsWith(zh)) continue;
      const rest = text.slice(zh.length);
      if (!rest) return en;
      if (/^[：:]/.test(rest)) {
        return `${en}: ${translateError(rest.replace(/^[：:]\s*/, ""), depth + 1)}`;
      }
      if (rest.startsWith("（")) {
        const match = rest.match(/^（([^）]*)）(.*)$/s);
        if (match) {
          const inner = translateError(match[1], depth + 1);
          const after = match[2] ? translateError(match[2], depth + 1) : "";
          return `${en} (${inner})${after}`;
        }
      }
      return en + normalize(rest);
    }
    return text;
  }

  function message(err) {
    if (!err) return t("common.unknownError");
    const text = typeof err === "string" ? err : (err.message || String(err));
    return localizeError(text);
  }

  function displayName(name) {
    return (name || "").replace(/^loadout-/, "");
  }

  function isInvalidSnapshot(snapshot) {
    return !!snapshot && (!!snapshot.invalid || !!snapshot.loadError);
  }

  // A damaged .lvs may not carry a readable name; fall back to its file name so
  // the list still has something to select and delete.
  function snapshotName(snapshot) {
    if (!snapshot) return "";
    const named = displayName(snapshot.name);
    if (named) return named;
    const file = String(snapshot.path || "").split(/[\\/]/).pop() || "";
    return file || t("snapshot.unnamed");
  }

  // Display versions exactly as reported: trimming to three segments made a
  // four-segment source and target look identical while the comparison below
  // still treated them as different.
  function formatVersion(value) {
    if (!value) return t("common.unknown");
    return String(value);
  }

  // Windows exposes 11 notches for MouseSensitivity 1..20 (1, 2, 4, ... 20).
  function pointerNotch(sensitivity) {
    if (!sensitivity || sensitivity <= 1) return 1;
    return Math.min(11, Math.round(sensitivity / 2) + 1);
  }

  function regionLabel(region, fallback) {
    if (region === "TENCENT") return t("region.TENCENT");
    if (region === "RIOT") return t("region.RIOT");
    return fallback || region || t("region.unknown");
  }

  function platformLabel(id, fallback) {
    if (!id) return fallback || t("region.unknown");
    const dict = (i18n && i18n[lang] && i18n[lang].platforms) || {};
    return dict[id] || fallback || id;
  }

  // locked can be true, false or null (the lock state could not be read).
  // null must stay "unknown" instead of being coerced into "unlocked".
  function renderLock(locked) {
    const known = locked === true || locked === false;
    if (!known) {
      els.lockText.textContent = t("status.lockUnknown");
      els.lockBtn.textContent = t("detail.lock");
      return;
    }
    els.lockText.textContent = locked ? t("status.locked") : t("status.unlocked");
    els.lockBtn.textContent = locked ? t("detail.unlock") : t("detail.lock");
  }

  function updateInstallText() {
    if (!install) {
      els.installText.textContent = t("status.noClient");
      renderClientLamp();
      return;
    }
    const parts = [regionLabel(install.region)];
    const platform = platformLabel(currentPlatform, currentPlatformName);
    if (platform) parts.push(platform);
    parts.push(formatVersion(install.cfgVersion));
    if (currentAccount) parts.push(currentAccount);
    els.installText.textContent = parts.join(" · ");
    els.installText.title = els.installText.textContent;
    renderClientLamp();
  }

  // The lamp says the one thing the version line cannot: whether the client is
  // running while a restore is staged. Unknown must never read as "closed".
  function renderClientLamp() {
    if (!keys || !els.clientLamp) return;
    let state = "none";
    let text = t("lamp.none");
    if (install) {
      if (clientStateUnknown) {
        state = "unknown";
        text = t("lamp.unknown");
      } else if (clientRunning) {
        state = "running";
        text = t("lamp.running");
      } else {
        state = "stopped";
        text = t("lamp.stopped");
      }
    }
    keys.setLamp(els.clientLamp, text, state);
  }

  function setInstall(info) {
    // A rollback banner belongs to the apply that produced it. Switching to
    // another install must not leave a one-click button that would write that
    // snapshot into the newly selected client.
    const nextConfigDir = info && info.configDir ? String(info.configDir).toLowerCase() : "";
    if (nextConfigDir !== installConfigDir) {
      installConfigDir = nextConfigDir;
      hideRollbackBanner();
    }
    if (!info) {
      currentAccount = "";
      currentPlatform = "";
      currentPlatformName = "";
      updateInstallText();
      return;
    }
    updateInstallText();
    renderLock(info.locked);
  }

  // Status messages accept either a ready string or a renderer so a language
  // switch can re-run them instead of leaving the previous language behind.
  function setLastAction(value) {
    lastActionRender = typeof value === "function" ? value : null;
    els.lastAction.textContent = typeof value === "function" ? value() : (value || "");
  }

  function setPlanStatus(value, isError) {
    planStatusRender = typeof value === "function" ? value : null;
    els.planStatus.textContent = typeof value === "function" ? value() : (value || "");
    els.planStatus.classList.toggle("is-error", !!isError);
  }

  // Apply/save notices live outside planStatus: loadPlan rewrites planStatus
  // with "reading diff" and would otherwise erase "restart the client" and
  // write warnings right after they appear.
  function setActionNotice(value, isError) {
    actionNoticeRender = typeof value === "function" ? value : null;
    actionNoticeIsError = !!isError;
    els.actionNotice.textContent = actionNoticeRender ? actionNoticeRender() : (value || "");
    els.actionNotice.hidden = !els.actionNotice.textContent;
    els.actionNotice.classList.toggle("is-error", actionNoticeIsError && !!els.actionNotice.textContent);
  }

  function setInstallError(value) {
    installErrorRender = typeof value === "function" ? value : null;
    els.installError.textContent = installErrorRender ? installErrorRender() : (value || "");
  }

  function setNameError(value) {
    nameErrorRender = typeof value === "function" ? value : null;
    els.nameError.textContent = nameErrorRender ? nameErrorRender() : (value || "");
  }

  function showInstallPrompt() {
    els.installPrompt.hidden = false;
    els.detailEmpty.hidden = true;
    els.detailContent.hidden = true;
  }

  function showEmpty(selecting) {
    els.installPrompt.hidden = true;
    els.detailEmpty.hidden = false;
    els.detailContent.hidden = true;
    const title = els.detailEmpty.querySelector("h2");
    const body = els.detailEmpty.querySelector("p");
    const steps = els.detailEmpty.querySelector(".empty-steps");
    const titleKey = selecting ? "empty.selectTitle" : "empty.title";
    const bodyKey = selecting ? "empty.selectBody" : "empty.body";
    if (title) {
      title.dataset.i18n = titleKey;
      title.textContent = t(titleKey);
    }
    if (body) {
      body.dataset.i18n = bodyKey;
      body.textContent = t(bodyKey);
    }
    if (steps) steps.hidden = !!selecting;
    if (els.emptyCreateBtn) els.emptyCreateBtn.hidden = !!selecting;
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

  function selectedSnapshot() {
    return snapshots.find((snapshot) => snapshot.path === selectedPath) || null;
  }

  async function copyText(value) {
    const text = String(value || "");
    if (!text) return false;
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
        return true;
      }
    } catch {}
    try {
      const area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.append(area);
      area.select();
      const ok = document.execCommand("copy");
      area.remove();
      return ok;
    } catch {
      return false;
    }
  }

  // The share panel shows the link (always) and the one-time revoke code
  // (only immediately after an upload). It lives in the detail pane, so
  // selecting another snapshot cannot leave another snapshot's code on screen.
  function ensureSharePanel() {
    if (sharePanel) return sharePanel;
    sharePanel = document.createElement("div");
    sharePanel.className = "share-panel";
    sharePanel.id = "sharePanel";
    sharePanel.hidden = true;
    const title = document.createElement("p");
    title.className = "share-title";
    const makeRow = (labelKey, inputId) => {
      const row = document.createElement("div");
      row.className = "share-row";
      const label = document.createElement("span");
      label.className = "share-label";
      label.textContent = t(labelKey);
      const input = document.createElement("input");
      input.type = "text";
      input.id = inputId;
      input.readOnly = true;
      input.spellcheck = false;
      input.autocomplete = "off";
      const button = document.createElement("button");
      button.type = "button";
      button.className = "btn btn-quiet";
      button.textContent = t("share.copy");
      button.addEventListener("click", async () => {
        const ok = await copyText(input.value);
        const old = button.textContent;
        button.textContent = ok ? t("share.copied") : t("share.copyFailed");
        setTimeout(() => {
          if (button.textContent !== old) button.textContent = old;
        }, 1500);
      });
      row.append(label, input, button);
      return row;
    };
    const linkRow = makeRow("share.link", "shareLink");
    const tokenRow = makeRow("share.token", "shareToken");
    tokenRow.id = "shareTokenRow";
    const note = document.createElement("p");
    note.className = "share-note";
    const actions = document.createElement("div");
    actions.className = "share-actions";
    const revoke = document.createElement("button");
    revoke.type = "button";
    revoke.id = "shareRevoke";
    revoke.className = "btn btn-quiet is-danger";
    revoke.textContent = t("share.revoke");
    revoke.addEventListener("click", revokeShare);
    const close = document.createElement("button");
    close.type = "button";
    close.className = "btn btn-quiet";
    close.textContent = t("share.close");
    close.addEventListener("click", hideSharePanel);
    actions.append(revoke, close);
    sharePanel.append(title, linkRow, tokenRow, note, actions);
    els.actionNotice.after(sharePanel);
    return sharePanel;
  }

  function paintSharePanel() {
    if (!sharePanel || !shareInfo) return;
    const labels = sharePanel.querySelectorAll(".share-row .share-label");
    if (labels[0]) labels[0].textContent = t("share.link");
    if (labels[1]) labels[1].textContent = t("share.token");
    for (const button of sharePanel.querySelectorAll(".share-row button")) button.textContent = t("share.copy");
    const title = sharePanel.querySelector(".share-title");
    const link = sharePanel.querySelector("#shareLink");
    const tokenRow = sharePanel.querySelector("#shareTokenRow");
    const token = sharePanel.querySelector("#shareToken");
    const note = sharePanel.querySelector(".share-note");
    const revoke = sharePanel.querySelector("#shareRevoke");
    const actions = sharePanel.querySelectorAll(".share-actions button");
    if (actions[0]) actions[0].textContent = t("share.revoke");
    if (actions[1]) actions[1].textContent = t("share.close");
    title.textContent = shareInfo.token
      ? t("share.uploaded", { title: shareInfo.title || t("common.unknown") })
      : t("share.shared");
    link.value = shareInfo.url || "";
    token.value = shareInfo.token || "";
    tokenRow.hidden = !shareInfo.token;
    note.textContent = shareInfo.token ? t("share.tokenNote") : t("share.sharedNote");
    revoke.hidden = !shareRevokePath;
  }

  function showSharePanel(info) {
    ensureSharePanel();
    shareInfo = {
      url: info.url || "",
      token: info.token || "",
      title: info.title || "",
      path: info.path || selectedPath || "",
    };
    shareRevokePath = shareInfo.path || "";
    paintSharePanel();
    sharePanel.hidden = false;
  }

  function renderShareState(snapshot) {
    if (!snapshot) {
      hideSharePanel();
      return;
    }
    // A fresh upload has a one-time token; do not replace it with the
    // token-less state when refreshSnapshots re-renders the plan.
    if (shareInfo && shareInfo.path === snapshot.path && shareInfo.token) {
      sharePanel.hidden = false;
      return;
    }
    if (snapshot.shared && snapshot.shareUrl) {
      showSharePanel({ url: snapshot.shareUrl, path: snapshot.path, title: snapshotName(snapshot) });
    } else {
      hideSharePanel();
    }
  }

  function hideSharePanel() {
    if (sharePanel) sharePanel.hidden = true;
    shareInfo = null;
    shareRevokePath = "";
  }

  async function revokeShare() {
    if (!shareRevokePath || busy) return;
    setBusy(true);
    try {
      await api.RevokeSnapshotShare(shareRevokePath);
      hideSharePanel();
      setLastAction(() => t("action.shareRevoked"));
      await refreshSnapshots(selectedPath);
    } catch (err) {
      setActionNotice(() => message(err), true);
    } finally {
      setBusy(false);
    }
  }

  function openShareModal() {
    if (busy) return;
    const selected = selectedSnapshot();
    if (!selected || isInvalidSnapshot(selected) || selected.kind === "pre-apply") return;
    if (selected.shared) {
      renderShareState(selected);
      if (els.shareBtn) els.shareBtn.focus();
      return;
    }
    shareTarget = selected.path;
    linkTarget = false;
    els.modalTitle.textContent = t("modal.shareTitle");
    els.modalBody.textContent = t("modal.shareBody");
    els.modalNote.textContent = t("modal.shareNote");
    els.modalNote.classList.remove("is-error");
    els.confirmBtn.textContent = t("modal.shareConfirm");
    els.modal.hidden = false;
    els.cancelBtn.focus();
  }

  async function confirmShare() {
    if (!shareTarget || busy) return;
    const path = shareTarget;
    setBusy(true);
    try {
      let info = null;
      try {
        info = await api.ShareSnapshot(path);
      } catch (err) {
        els.modalNote.textContent = message(err);
        els.modalNote.classList.add("is-error");
        return;
      }
      if (!info || info.failed) {
        els.modalNote.textContent = localizeError(info?.message || t("common.unknownError"));
        els.modalNote.classList.add("is-error");
        return;
      }
      els.modal.hidden = true;
      shareTarget = null;
      await refreshSnapshots(path);
      showSharePanel({
        url: info.url,
        token: info.revokeToken,
        title: info.title,
        path,
      });
      setLastAction(() => t("action.shareUploaded", { title: info.title || t("common.unknown") }));
      if (info.warning) setActionNotice(() => localizeError(info.warning), true);
    } finally {
      setBusy(false);
    }
  }

  function openLinkImport() {
    if (busy) return;
    linkTarget = true;
    shareTarget = null;
    els.modalTitle.textContent = t("modal.linkTitle");
    els.modalBody.textContent = t("modal.linkBody");
    if (!linkInput) {
      linkInput = document.createElement("input");
      linkInput.type = "text";
      linkInput.id = "linkInput";
      linkInput.className = "link-input";
      linkInput.autocomplete = "off";
      linkInput.spellcheck = false;
    }
    linkInput.placeholder = t("modal.linkPlaceholder");
    els.modalBody.append(linkInput);
    linkInput.value = "";
    els.modalNote.textContent = t("modal.linkNote");
    els.modalNote.classList.remove("is-error");
    els.confirmBtn.textContent = t("modal.linkConfirm");
    els.modal.hidden = false;
    linkInput.focus();
  }

  async function confirmLinkImport() {
    if (!linkTarget || busy) return;
    const raw = linkInput ? linkInput.value.trim() : "";
    if (!raw) {
      els.modalNote.textContent = t("modal.linkEmpty");
      els.modalNote.classList.add("is-error");
      if (linkInput) linkInput.focus();
      return;
    }
    setBusy(true);
    try {
      const snapshot = await api.ImportFromLink(raw);
      els.modal.hidden = true;
      linkTarget = false;
      if (linkInput) linkInput.remove();
      setLastAction(() => t("action.imported", { name: snapshot.name || t("sidebar.title") }));
      await refreshSnapshots(snapshot.path);
      const row = els.snapshotList.querySelector('.snapshot-row[aria-current="true"]');
      if (row) row.focus();
    } catch (err) {
      els.modalNote.textContent = message(err);
      els.modalNote.classList.add("is-error");
    } finally {
      setBusy(false);
    }
  }

  function ensureRollbackBanner() {
    if (rollbackBanner) return rollbackBanner;
    rollbackBanner = document.createElement("div");
    rollbackBanner.className = "rollback-banner";
    rollbackBanner.hidden = true;
    const text = document.createElement("span");
    text.className = "rollback-text";
    const button = document.createElement("button");
    button.type = "button";
    button.className = "btn btn-quiet";
    button.addEventListener("click", startRollback);
    rollbackBanner.append(text, button);
    els.actionNotice.after(rollbackBanner);
    return rollbackBanner;
  }

  function paintRollbackBanner() {
    if (!rollbackBanner) return;
    const text = rollbackBanner.querySelector(".rollback-text");
    const button = rollbackBanner.querySelector("button");
    text.textContent = t("rollback.saved");
    button.textContent = t("rollback.action");
  }

  function showRollbackBanner(result) {
    if (!result || !result.preApply) return;
    rollbackPath = result.preApply;
    rollbackConfigDir = install && install.configDir ? String(install.configDir).toLowerCase() : "";
    ensureRollbackBanner();
    paintRollbackBanner();
    rollbackBanner.hidden = false;
  }

  function hideRollbackBanner() {
    if (rollbackBanner) rollbackBanner.hidden = true;
    rollbackPath = "";
    rollbackConfigDir = "";
  }

  // A corrupt shares file is preserved on disk, but the app no longer knows
  // which snapshots are public. The warning is persistent so a delete cannot
  // silently orphan an upload whose revoke code now only exists in the backup.
  function ensureStateBanner() {
    if (stateBanner) return stateBanner;
    stateBanner = document.createElement("div");
    stateBanner.className = "state-banner";
    stateBanner.hidden = true;
    const text = document.createElement("span");
    text.className = "state-text";
    const button = document.createElement("button");
    button.type = "button";
    button.className = "btn btn-quiet";
    button.addEventListener("click", () => {
      api.OpenDataFolder().catch(() => {});
    });
    stateBanner.append(text, button);
    els.actionNotice.after(stateBanner);
    return stateBanner;
  }

  function paintStateBanner() {
    if (!stateBanner || !localState) return;
    const text = stateBanner.querySelector(".state-text");
    const button = stateBanner.querySelector("button");
    text.textContent = t("state.sharesCorrupt", { path: localState.sharesBackup || "" });
    button.textContent = t("state.openData");
  }

  function showStateBanner(info) {
    localState = info;
    ensureStateBanner();
    paintStateBanner();
    stateBanner.hidden = false;
  }

  function hideStateBanner() {
    localState = null;
    if (stateBanner) stateBanner.hidden = true;
  }

  async function refreshLocalState() {
    let info = null;
    try {
      info = await api.LocalState();
    } catch {
      info = null;
    }
    if (info && info.sharesCorrupt) showStateBanner(info);
    else hideStateBanner();
  }

  async function startRollback() {
    if (!rollbackPath || busy) return;
    const currentConfigDir = install && install.configDir ? String(install.configDir).toLowerCase() : "";
    if (!rollbackConfigDir || currentConfigDir !== rollbackConfigDir) {
      hideRollbackBanner();
      setActionNotice(() => t("rollback.installChanged"), true);
      return;
    }
    const path = rollbackPath;
    hideRollbackBanner();
    await selectSnapshot(path);
    if (currentPlan) await openRestoreModal();
  }

  function updateControls() {
    // One DOM signal for the easter egg: a write in flight must not be
    // interrupted by a letter landing on the restore button.
    if (document.body) document.body.dataset.lvBusy = busy ? "1" : "";
    const canCreate = !!install && !busy;
    const selected = selectedSnapshot();
    const canManage = !!selected;
    const canOperate = canManage && !isInvalidSnapshot(selected);
    if (els.langSelect) els.langSelect.disabled = busy;
    els.newSnapshotBtn.disabled = !canCreate;
    els.emptyCreateBtn.disabled = !canCreate;
    els.importBtn.disabled = busy;
    if (els.linkImportBtn) els.linkImportBtn.disabled = busy;
    els.exportBtn.disabled = busy || !canOperate;
    if (els.shareBtn) {
      els.shareBtn.disabled = busy || !canOperate || selected.kind === "pre-apply";
    }
    els.restoreBtn.disabled = busy || !canOperate || !currentPlan || !currentPlan.hasWrites;
    els.renameBtn.disabled = busy || !canOperate;
    els.dupBtn.disabled = busy || !canOperate;
    els.feelBtn.disabled = busy || !canOperate;
    els.deleteBtn.disabled = busy || !canManage;
    els.confirmBtn.disabled = busy;
    els.cancelBtn.disabled = busy;
    els.rescanBtn.disabled = busy;
    els.installPath.disabled = busy;
    els.usePathBtn.disabled = busy;
    els.browsePathBtn.disabled = busy;
    els.lockBtn.disabled = busy || !install;
    els.includeHardware.disabled = busy || !selectedPath || !install || !canOperate;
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

  function desktopParts(snapshot) {
    const desktop = snapshot.desktop || {};
    const resolution = desktop.width && desktop.height ? `${desktop.width}x${desktop.height}` : "";
    const refresh = desktop.refreshHz || 0;
    const scale = desktop.scalePercent || 0;
    const parts = [];
    if (resolution) parts.push(resolution);
    if (refresh) parts.push(`${refresh}Hz`);
    if (scale) parts.push(`${scale}%`);
    if (!parts.length) return "";
    return t("plan.desktop", { parts: parts.join(" · ") });
  }

  function roleLabel(role) {
    const key = roleKey(role);
    return key ? t(`role.${key}`) : (role || "");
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

  // First-run guide. The marker is written only when the guide is actually
  // closed (finish, skip or dismiss), so a launch that never shows it retries.
  function markGuideSeen() {
    try { localStorage.setItem(GUIDE_SEEN_KEY, "1"); } catch {}
  }

  function renderGuideDots() {
    if (!els.guideDots) return;
    els.guideDots.textContent = "";
    for (let index = 0; index < GUIDE_STEPS; index++) {
      const dot = document.createElement("span");
      dot.className = "guide-dot";
      els.guideDots.append(dot);
    }
  }

  function renderGuide() {
    const steps = els.guideModal.querySelectorAll("[data-guide-step]");
    steps.forEach((node, index) => { node.hidden = index !== guideStep; });
    const body = els.guideModal.querySelector(".guide-body");
    if (body) body.scrollTop = 0;
    const dots = [...els.guideDots.children];
    dots.forEach((dot, index) => {
      dot.classList.toggle("is-active", index === guideStep);
      dot.classList.toggle("is-done", index < guideStep);
    });
    els.guideStepLabel.textContent = t("guide.progress", { current: guideStep + 1, total: GUIDE_STEPS });
    els.guidePrevBtn.disabled = guideStep === 0;
    els.guideNextBtn.textContent = guideStep === GUIDE_STEPS - 1 ? t("guide.finish") : t("guide.next");
  }

  function openGuide() {
    if (!els.guideModal.hidden) return;
    const active = document.activeElement;
    guideTrigger = active && active !== document.body ? active : null;
    guideStep = 0;
    els.guideModal.hidden = false;
    renderGuide();
    els.guideNextBtn.focus();
  }

  function closeGuide() {
    if (els.guideModal.hidden) return;
    els.guideModal.hidden = true;
    markGuideSeen();
    const trigger = guideTrigger;
    guideTrigger = null;
    if (trigger && document.contains(trigger) && !trigger.disabled) trigger.focus();
    else if (els.guideBtn) els.guideBtn.focus();
  }

  function guidePrev() {
    if (guideStep <= 0) return;
    guideStep--;
    renderGuide();
    if (els.guidePrevBtn.disabled) els.guideNextBtn.focus();
  }

  function guideNext() {
    if (guideStep >= GUIDE_STEPS - 1) {
      closeGuide();
      return;
    }
    guideStep++;
    renderGuide();
  }

  function scheduleGuide() {
    let seen = false;
    try { seen = !!localStorage.getItem(GUIDE_SEEN_KEY); } catch {}
    if (seen) return;
    if (new URLSearchParams(location.search).get("noguide") === "1") return;
    setTimeout(() => {
      let seenNow = false;
      try { seenNow = !!localStorage.getItem(GUIDE_SEEN_KEY); } catch {}
      if (seenNow) return;
      if (!els.guideModal.hidden) return;
      // Never stack the guide over a confirmation that opened during startup,
      // and never steal focus from someone already typing in a field.
      if (!els.modal.hidden || !els.nameModal.hidden) return;
      const active = document.activeElement;
      if (active && /^(INPUT|SELECT|TEXTAREA)$/.test(active.tagName)) return;
      openGuide();
    }, GUIDE_AUTO_DELAY);
  }

  // Settings structure check. Read-only: it shows key names and types, never
  // values. The badge is refreshed once at startup and whenever the panel
  // reloads; switching snapshots alone does not trigger a request.
  function hasSchemaDrift(diff) {
    return !!diff && (
      diff.oldVersion !== diff.newVersion
      || SCHEMA_DIFF_KEYS.some((key) => Array.isArray(diff[key]) && diff[key].length > 0)
    );
  }

  function renderSchemaButton() {
    if (!els.schemaBtn) return;
    els.schemaBtn.textContent = schemaDriftDetected ? t("schema.driftShort") : t("footer.schema");
    els.schemaBtn.classList.toggle("is-warning", schemaDriftDetected);
  }

  async function refreshSchemaBadge() {
    if (!api || !install || typeof api.SchemaReport !== "function") return;
    try {
      const report = await api.SchemaReport("");
      schemaDriftDetected = hasSchemaDrift(report && report.drift);
    } catch {
      schemaDriftDetected = false;
    }
    renderSchemaButton();
  }

  function schemaTotals(current) {
    const files = (current && current.files) || [];
    let sections = 0;
    let keys = 0;
    for (const file of files) {
      const fileSections = file.sections || [];
      sections += fileSections.length;
      for (const section of fileSections) keys += (section.keys || []).length;
    }
    return { files: files.length, sections, keys };
  }

  function schemaChangeCode(change) {
    return [change.file, change.group, change.section, change.key].filter(Boolean).join(" · ");
  }

  function renderSchemaCounts(target, diff) {
    target.textContent = "";
    if (diff.oldVersion !== diff.newVersion) {
      const item = document.createElement("span");
      item.className = "schema-count";
      const version = document.createElement("strong");
      version.textContent = `${diff.oldVersion || "—"} → ${diff.newVersion || "—"}`;
      const label = document.createElement("span");
      label.textContent = t("schema.versionLabel");
      item.append(version, label);
      target.append(item);
    }
    const groups = [
      ["schema.added", diff.added],
      ["schema.removed", diff.removed],
      ["schema.typeChanged", diff.typeChanged],
      ["schema.addedFiles", diff.addedFiles],
      ["schema.removedFiles", diff.removedFiles],
    ];
    for (const [key, list] of groups) {
      const item = document.createElement("span");
      item.className = "schema-count";
      const count = document.createElement("strong");
      count.textContent = String((list || []).length);
      const label = document.createElement("span");
      label.textContent = t(key);
      item.append(count, label);
      target.append(item);
    }
  }

  function appendSchemaChangeList(target, titleKey, entries, mode) {
    if (!entries.length) return;
    const group = document.createElement("div");
    group.className = "schema-group";
    const head = document.createElement("h4");
    head.textContent = `${t(titleKey)} (${entries.length})`;
    const list = document.createElement("ul");
    list.className = "schema-list";
    for (const entry of entries.slice(0, SCHEMA_LIST_LIMIT)) {
      const item = document.createElement("li");
      item.className = "schema-change";
      const code = document.createElement("code");
      code.textContent = mode === "file" ? String(entry) : schemaChangeCode(entry);
      item.append(code);
      const type = mode === "added"
        ? entry.newType || ""
        : mode === "typeChanged"
          ? `${entry.oldType || "—"} → ${entry.newType || "—"}`
          : "";
      if (type) {
        const typeCode = document.createElement("code");
        typeCode.className = "schema-type";
        typeCode.textContent = type;
        item.append(typeCode);
      }
      list.append(item);
    }
    group.append(head, list);
    if (entries.length > SCHEMA_LIST_LIMIT) {
      const more = document.createElement("p");
      more.className = "schema-more";
      more.textContent = t("schema.more", { count: entries.length - SCHEMA_LIST_LIMIT });
      group.append(more);
    }
    target.append(group);
  }

  function renderSchemaLists(target, diff) {
    target.textContent = "";
    appendSchemaChangeList(target, "schema.added", diff.added || [], "added");
    appendSchemaChangeList(target, "schema.removed", diff.removed || [], "removed");
    appendSchemaChangeList(target, "schema.typeChanged", diff.typeChanged || [], "typeChanged");
    appendSchemaChangeList(target, "schema.addedFiles", diff.addedFiles || [], "file");
    appendSchemaChangeList(target, "schema.removedFiles", diff.removedFiles || [], "file");
  }

  function renderSchemaPanel(report) {
    const current = report && report.current;
    els.schemaSummary.textContent = schemaLoading ? t("plan.reading") : "";
    els.schemaBaseline.textContent = "";
    els.schemaBaselineError.hidden = true;
    els.schemaError.hidden = !schemaError;
    if (schemaError) els.schemaError.textContent = t("schema.error", { error: message(schemaError) });
    els.schemaNotice.hidden = !schemaNoticeKey;
    if (schemaNoticeKey) els.schemaNotice.textContent = t(schemaNoticeKey);
    els.schemaDrift.hidden = true;
    els.schemaSnapshot.hidden = true;
    els.schemaNoDrift.hidden = true;
    els.schemaAccept.hidden = true;
    if (!current) return;

    const totals = schemaTotals(current);
    els.schemaSummary.textContent = [
      t("schema.current"),
      t("schema.version", { version: formatVersion(current.version) }),
      t("schema.files", { count: totals.files }),
      t("schema.sections", { count: totals.sections }),
      t("schema.keys", { count: totals.keys }),
    ].join(" · ");

    if (report.baselineCreated) {
      els.schemaBaseline.textContent = t("schema.baselineCreated");
    } else if (report.baseline) {
      els.schemaBaseline.textContent = [
        t("schema.baseline"),
        t("schema.version", { version: formatVersion(report.baseline.version) }),
        report.baseline.acceptedAt || "",
      ].filter(Boolean).join(" · ");
    } else {
      els.schemaBaseline.textContent = t("schema.noBaseline");
    }

    if (report.baselineError) {
      els.schemaBaselineError.textContent = localizeError(String(report.baselineError));
      els.schemaBaselineError.hidden = false;
    }

    if (hasSchemaDrift(report.drift)) {
      els.schemaDrift.hidden = false;
      renderSchemaCounts(els.schemaDriftCounts, report.drift);
      renderSchemaLists(els.schemaDriftList, report.drift);
    } else if (!report.baselineError) {
      els.schemaNoDrift.hidden = false;
    }

    if (report.snapshot && report.snapshot.diff) {
      els.schemaSnapshot.hidden = false;
      renderSchemaCounts(els.schemaSnapshotCounts, report.snapshot.diff);
      renderSchemaLists(els.schemaSnapshotList, report.snapshot.diff);
    }

    els.schemaAccept.hidden = !(hasSchemaDrift(report.drift) || !!report.baselineError);
  }

  async function loadSchemaReport() {
    if (!api || typeof api.SchemaReport !== "function") return;
    const seq = ++schemaSeq;
    schemaLoading = true;
    renderSchemaPanel(null);
    try {
      const selected = selectedSnapshot();
      const path = selectedPath && !isInvalidSnapshot(selected) ? selectedPath : "";
      const report = await api.SchemaReport(path);
      if (seq !== schemaSeq) return;
      schemaLoading = false;
      schemaError = null;
      schemaReport = report;
      schemaDriftDetected = hasSchemaDrift(report && report.drift);
      renderSchemaButton();
      renderSchemaPanel(report);
    } catch (err) {
      if (seq !== schemaSeq) return;
      schemaLoading = false;
      schemaReport = null;
      schemaError = err;
      renderSchemaPanel(null);
    }
  }

  function openSchemaModal() {
    if (busy || !api || typeof api.SchemaReport !== "function") return;
    if (!els.schemaModal.hidden) return;
    schemaReport = null;
    schemaError = null;
    schemaNoticeKey = "";
    els.schemaModal.hidden = false;
    els.schemaClose.focus();
    loadSchemaReport();
  }

  function closeSchemaModal() {
    if (els.schemaModal.hidden) return;
    els.schemaModal.hidden = true;
    schemaSeq++;
    schemaLoading = false;
    els.schemaBtn.focus();
  }

  async function acceptSchemaBaseline() {
    if (schemaAccepting || !api || typeof api.AcceptSchemaBaseline !== "function") return;
    schemaAccepting = true;
    els.schemaAccept.disabled = true;
    schemaError = null;
    try {
      await api.AcceptSchemaBaseline();
      schemaDriftDetected = false;
      schemaNoticeKey = "schema.accepted";
      renderSchemaButton();
      // Fetch once more so the panel keeps the selected-snapshot comparison
      // (AcceptSchemaBaseline only describes the new baseline).
      await loadSchemaReport();
    } catch (err) {
      schemaError = err;
      renderSchemaPanel(schemaReport);
    } finally {
      schemaAccepting = false;
      els.schemaAccept.disabled = false;
    }
  }


  function renderRoleChips() {
    if (!els.roleChips) return;
    els.roleChips.textContent = "";
    for (const key of ["top", "jungle", "mid", "adc", "support"]) {
      const label = t(`role.${key}`);
      const chip = document.createElement("button");
      chip.type = "button";
      chip.className = "role-chip";
      const mark = roleIcon(key);
      if (mark) chip.append(mark);
      chip.append(document.createTextNode(label));
      chip.addEventListener("click", () => {
        els.roleInput.value = label;
        els.roleInput.focus();
      });
      els.roleChips.append(chip);
    }
  }

  function renderSnapshots() {
    // Re-rendering (language switch, refresh after an action) must not drop the
    // keyboard focus that was on a list row.
    const active = document.activeElement;
    const focusedPath = active && els.snapshotList.contains(active)
      ? active.getAttribute("data-path")
      : null;
    els.snapshotList.textContent = "";
    for (const snapshot of snapshots) {
      const invalid = isInvalidSnapshot(snapshot);
      const row = document.createElement("button");
      row.type = "button";
      row.className = "snapshot-row" + (invalid ? " is-invalid" : "");
      row.dataset.path = snapshot.path;
      row.setAttribute("aria-current", snapshot.path === selectedPath ? "true" : "false");

      const name = document.createElement("span");
      name.className = "snapshot-name";
      const mark = snapshot.role ? roleIcon(roleKey(snapshot.role)) : null;
      const label = snapshotName(snapshot);
      if (mark) name.append(mark, document.createTextNode(label));
      else name.textContent = label;
      name.title = label;

      const feelBits = [];
      if (snapshot.role) feelBits.push(roleLabel(snapshot.role));
      if (snapshot.dpi) feelBits.push(`${snapshot.dpi} DPI`);
      let feel = null;
      if (feelBits.length) {
        feel = document.createElement("span");
        feel.className = "snapshot-feel";
        feel.textContent = feelBits.join(" · ");
      }

      const meta = document.createElement("span");
      meta.className = "snapshot-meta";
      if (invalid) {
        meta.textContent = snapshot.loadError
          ? `${t("snapshot.invalid")} · ${localizeError(snapshot.loadError)}`
          : t("snapshot.invalid");
      } else {
        const accountOrVersion = snapshot.account && snapshot.account !== snapshot.name
          ? snapshot.account
          : formatVersion(snapshot.cfgVersion);
        meta.textContent = `${snapshot.createdAt} · ${accountOrVersion}`;
      }
      meta.title = meta.textContent;

      row.append(name);
      if (snapshot.kind === "pre-apply" || snapshot.lastApplied || snapshot.shared) {
        const badges = document.createElement("span");
        badges.className = "snapshot-badges";
        if (snapshot.kind === "pre-apply") {
          const badge = document.createElement("span");
          badge.className = "snapshot-badge is-rollback";
          badge.textContent = t("snapshot.rollback");
          badges.append(badge);
        }
        if (snapshot.lastApplied) {
          const badge = document.createElement("span");
          badge.className = "snapshot-badge is-last";
          badge.textContent = t("snapshot.lastApplied");
          badges.append(badge);
        }
        if (snapshot.shared) {
          const badge = document.createElement("span");
          badge.className = "snapshot-badge is-shared";
          badge.textContent = t("snapshot.shared");
          badges.append(badge);
        }
        row.append(badges);
      }
      if (feel) row.append(feel);
      row.append(meta);
      row.addEventListener("click", () => selectSnapshot(snapshot.path));
      els.snapshotList.append(row);
    }
    if (focusedPath) {
      const next = [...els.snapshotList.querySelectorAll(".snapshot-row")]
        .find((row) => row.dataset.path === focusedPath);
      if (next) next.focus();
    }
  }

  async function selectSnapshot(path) {
    if (busy) return;
    const changed = path !== selectedPath;
    selectedPath = path;
    currentPlan = null;
    // A restart/write notice belongs to the snapshot that produced it.
    if (changed) {
      setActionNotice("");
      hideSharePanel();
      hideRollbackBanner();
    }
    renderSnapshots();
    const selectedRow = [...els.snapshotList.querySelectorAll(".snapshot-row")].find((row) => row.dataset.path === path);
    if (selectedRow) selectedRow.focus();
    // Do not leave the previous snapshot's diff on screen while this one loads;
    // a failed plan must not look like the new snapshot's contents.
    const selected = snapshots.find((snapshot) => snapshot.path === path);
    els.snapshotTitle.textContent = selected ? snapshotName(selected) : "";
    els.snapshotMeta.textContent = "";
    els.snapshotFeel.hidden = true;
    els.versionNote.textContent = "";
    els.diff.textContent = "";
    els.rulers.hidden = true;
    els.summary.hidden = true;
    setPlanStatus("");
    updateControls();
    if (!install) return; // keep the install prompt; file management still works
    showDetail();
    if (isInvalidSnapshot(selected)) {
      renderInvalidDetail(selected);
      return;
    }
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
    if (isInvalidSnapshot(snapshots.find((snapshot) => snapshot.path === path))) return;
    const seq = ++planSeq;
    setPlanStatus(() => t("plan.reading"));
    try {
      const plan = withCounts(await api.Plan(path, els.includeHardware.checked));
      if (seq !== planSeq || path !== selectedPath) return;
      currentPlan = plan;
      renderPlan(plan);
      setPlanStatus("");
    } catch (err) {
      if (seq !== planSeq || path !== selectedPath) return;
      currentPlan = null;
      // Never leave the previous snapshot's diff/summary on screen as if it
      // described the snapshot that just failed to load.
      els.diff.textContent = "";
      els.rulers.hidden = true;
      els.summary.hidden = true;
      handleError(err);
    }
    if (seq === planSeq) updateControls();
  }

  // A damaged snapshot stays visible and deletable, but has no plan and cannot
  // be applied. currentPlan is cleared so the restore button cannot act on a
  // stale plan from the previously selected snapshot.
  function renderInvalidDetail(snapshot) {
    currentPlan = null;
    showDetail();
    renderLock(install ? install.locked : null);
    els.snapshotTitle.textContent = snapshotName(snapshot);
    els.snapshotMeta.textContent = t("snapshot.invalid");
    els.snapshotFeel.hidden = true;
    els.versionNote.textContent = "";
    els.summary.hidden = true;
    els.diff.textContent = "";
    els.rulers.hidden = true;
    els.restoreBtn.textContent = t("detail.restore");
    setPlanStatus(() => (snapshot.loadError
      ? t("snapshot.invalidDetail", { error: localizeError(snapshot.loadError) })
      : t("snapshot.invalidDetailNoError")), true);
    hideSharePanel();
    renderClientHint();
    updateControls();
  }

  function renderPlan(plan) {
    showDetail();
    renderLock(install ? install.locked : plan.install.locked);
    els.snapshotTitle.textContent = "";
    const titleMark = plan.snapshot.role ? roleIcon(roleKey(plan.snapshot.role)) : null;
    if (titleMark) els.snapshotTitle.append(titleMark, document.createTextNode(snapshotName(plan.snapshot)));
    else els.snapshotTitle.textContent = snapshotName(plan.snapshot);
    const meta = [plan.snapshot.createdAt];
    if (plan.snapshot.platformName) meta.push(platformLabel(plan.snapshot.platform, plan.snapshot.platformName));
    if (plan.snapshot.account && plan.snapshot.account !== plan.snapshot.name) meta.push(plan.snapshot.account);
    const versionTail = `${t("plan.version", { version: formatVersion(plan.snapshot.cfgVersion) })} · ${t(countKey("plan.files", plan.snapshot.fileCount), { count: plan.snapshot.fileCount })}`
      .replace(/ /g, "\u00a0");
    meta.push(plan.snapshot.resolution, versionTail);
    els.snapshotMeta.textContent = meta.filter(Boolean).join(" · ");
    const feel = [];
    if (plan.snapshot.role) feel.push(roleLabel(plan.snapshot.role));
    if (plan.snapshot.dpi) feel.push(`${plan.snapshot.dpi} DPI`);
    if (plan.snapshot.osPointerSpeed) feel.push(t("plan.pointer", { notch: pointerNotch(plan.snapshot.osPointerSpeed) }));
    if (plan.snapshot.mouse) feel.push(plan.snapshot.mouse);
    const desktop = desktopParts(plan.snapshot);
    if (desktop) feel.push(desktop);
    els.snapshotFeel.textContent = feel.join(" · ");
    els.snapshotFeel.hidden = feel.length === 0;
    renderShareState(plan.snapshot);

    const source = formatVersion(plan.sourceVersion);
    const target = formatVersion(plan.targetVersion);
    let note = t("plan.snapshotSource", { source, target });
    if (plan.sourceVersion && plan.targetVersion && plan.sourceVersion !== plan.targetVersion) {
      note += t("plan.versionDiff");
    } else if (plan.additionsAllowed) {
      note += t("plan.sameVersion");
    }
    els.versionNote.textContent = note;

    els.summary.hidden = false;
    els.sumWrites.textContent = String(plan.updates + plan.adds);
    els.sumKept.textContent = String(plan.kept);
    els.sumSkipped.textContent = String(plan.skipped);

    renderDiff(plan);
    // Same rule as the diff: a kept or skipped slider must not show a pending
    // move, so the ruler block is built from write-only changes and hidden
    // when none of the three sliders will be written.
    const hasRulers = keys ? keys.renderRulers(els.rulers, plan.changes, t) : false;
    els.rulers.hidden = !hasRulers;
    els.restoreBtn.textContent = plan.snapshot.kind === "pre-apply"
      ? t("plan.rollback")
      : (!plan.hasWrites ? t("plan.same") : t("plan.restoreLocal"));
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
    if (reason === "target section is missing") return t("plan.reason.missingSection");
    if (reason === "schema version stays with the target") return t("plan.reason.schema");
    if (reason === "hardware-bound key") return t("plan.reason.hardware");
    if (reason === "target file is missing") return t("plan.reason.missingTargetFile");
    if (reason === "source file is missing") return t("plan.reason.missingSourceFile");
    if (reason === "key missing") return t("plan.reason.missingKey");
    if (reason === "target value type is incompatible") return t("plan.reason.incompatibleType");
    if (reason.startsWith("CfgVersion differs")) return t("plan.reason.version");
    return reason;
  }

  function renderDiff(plan) {
    els.diff.textContent = "";
    const note = document.createElement("p");
    note.className = "hint";
    note.textContent = t("plan.diffNote");
    els.diff.append(note);
    const changes = (plan.changes || []).slice().sort((a, b) => actionRank(a) - actionRank(b));
    const groups = new Map();
    for (const change of changes) {
      if (!groups.has(change.file)) groups.set(change.file, []);
      groups.get(change.file).push(change);
    }
    if (!groups.size) {
      const p = document.createElement("p");
      p.className = "hint";
      p.textContent = t("plan.sameAsLocal");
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
      count.textContent = fileChanges.length === 1
        ? t("plan.itemOne")
        : t("plan.items", { count: fileChanges.length });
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
    const keyLabel = change.section && change.key
      ? `${change.section}.${change.key}`
      : change.section || change.key || t("plan.fileLevel");
    key.textContent = keyLabel;
    key.title = keyLabel;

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
        note.textContent = t("plan.version", { version: formatVersion(change.new) });
      } else if (isKeep) {
        note.textContent = change.new === change.source
          ? change.new
          : `${change.new} · ${t("plan.snapshotTag", { value: change.source })}`;
      } else {
        note.textContent = `${t("plan.snapshotValue", { value: change.source || "—" })} · ${reasonText(change.reason)}`;
      }
      note.title = note.textContent;
      row.append(note);
    }
    if (keys) keys.decorateRow(row, change);
    return row;
  }

  function handleError(err) {
    setPlanStatus(() => message(err), true);
    updateControls();
  }

  async function detectInstall(fresh = false) {
    try {
      install = await (fresh ? api.ResetInstall() : api.DetectInstall());
      setInstall(install);
      setInstallError("");
    } catch (err) {
      install = null;
      setInstall(null);
      setInstallError(() => message(err));
      showInstallPrompt();
      await renderInstallChoices();
    }
    updateControls();
  }

  // When both the CN and the global client are installed, detection refuses to
  // pick one; offer them instead of asking for a path.
  async function renderInstallChoices() {
    try {
      installOptions = (await api.ListInstalls()) || [];
    } catch {
      installOptions = [];
    }
    if (installOptions.length) setInstallError("");
    renderInstallChoiceList();
  }

  // Rebuilt on language switches too, so the region labels and versions in the
  // candidate buttons do not stay in the previous language.
  function renderInstallChoiceList() {
    els.installChoices.textContent = "";
    if (!installOptions.length) {
      els.installChoices.hidden = true;
      els.installTitle.textContent = t("install.title");
      els.installHint.textContent = t("install.hint");
      return;
    }
    els.installTitle.textContent = t("install.multipleTitle");
    els.installHint.textContent = t("install.multipleHint");
    els.installChoices.hidden = false;
    for (const option of installOptions) {
      const failed = !!option.error;
      const button = document.createElement("button");
      button.type = "button";
      button.className = "btn install-choice" + (failed ? " is-error" : "");
      const title = document.createElement("span");
      title.className = "install-choice-title";
      const region = regionLabel(option.region, option.regionName);
      // A detected install whose details cannot be read stays visible, with the
      // read error rendered here, but cannot be selected.
      title.textContent = failed
        ? `${region} · ${t("install.cannotRead")}`
        : `${region} · ${formatVersion(option.cfgVersion)}`;
      const path = document.createElement("span");
      path.className = "install-choice-path";
      path.textContent = option.configDir;
      button.append(title, path);
      if (failed) {
        button.disabled = true;
        button.title = localizeError(option.error);
        const error = document.createElement("span");
        error.className = "install-choice-error";
        error.textContent = localizeError(option.error);
        button.append(error);
      } else {
        button.addEventListener("click", () => chooseInstall(option));
      }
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
      setInstallError("");
      setLastAction(() => t("action.installSelected", { region: regionLabel(option.region, option.regionName) }));
      await refreshAccount();
      await refreshClientState();
      await refreshRecovery();
      await refreshSnapshots();
      const selectedRow = els.snapshotList.querySelector('.snapshot-row[aria-current="true"]');
      if (selectedRow) selectedRow.focus();
      else els.newSnapshotBtn.focus();
    } catch (err) {
      setInstallError(() => message(err));
    } finally {
      setBusy(false);
    }
  }

  async function refreshAccount() {
    if (!install) {
      currentAccount = "";
      currentPlatform = "";
      currentPlatformName = "";
      updateInstallText();
      return;
    }
    try {
      const account = await api.CurrentAccount();
      currentAccount = account?.name || "";
      currentPlatform = account?.platform || "";
      currentPlatformName = account?.platformName || "";
    } catch {
      currentAccount = "";
      currentPlatform = "";
      currentPlatformName = "";
    }
    updateInstallText();
  }

  function renderClientHint() {
    if (clientStateUnknown) {
      els.clientHint.hidden = false;
      els.clientHint.textContent = t("client.unknownState");
      return;
    }
    els.clientHint.hidden = !clientRunning;
    if (clientRunning) {
      els.clientHint.textContent = t("client.running");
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
    renderClientLamp();
    updateControls();
  }

  async function refreshSnapshots(preferredPath) {
    try {
      const list = await api.ListSnapshots();
      snapshots = Array.isArray(list) ? list : [];
    } catch (err) {
      // Keep the last good list on screen; a transient read failure must not
      // turn into "还没有快照" and strand the user.
      if (!Array.isArray(snapshots)) snapshots = [];
      setLastAction(() => message(err));
      if (install) setActionNotice(() => message(err), true);
    }
    const valid = snapshots.filter((snapshot) => !isInvalidSnapshot(snapshot));
    const rollbackPoint = (snapshot) => snapshot.kind === "pre-apply";
    // Never auto-select a damaged snapshot; it stays listed so the player can
    // delete it. A rollback point may be the remembered last apply (that is the
    // current state after a rollback), but it is never a fallback candidate.
    const previousSelected = selectedPath;
    const lastApplied = valid.find((snapshot) => snapshot.lastApplied);
    if (preferredPath && snapshots.some((snapshot) => snapshot.path === preferredPath)) {
      selectedPath = preferredPath;
    } else if (lastApplied) {
      selectedPath = lastApplied.path;
    } else if (currentAccount) {
      const accountMatch = valid.find((snapshot) => snapshot.account === currentAccount && !rollbackPoint(snapshot));
      selectedPath = accountMatch
        ? accountMatch.path
        : (valid.find((snapshot) => !rollbackPoint(snapshot))?.path || null);
    } else {
      // No account and no remembered apply: do not guess a snapshot. The list
      // is still there; the player picks one.
      selectedPath = null;
    }
    if (selectedPath !== previousSelected) {
      setActionNotice("");
      hideSharePanel();
      hideRollbackBanner();
    }
    renderSnapshots();
    if (!install) {
      currentPlan = null;
      showInstallPrompt();
      updateControls();
      return;
    }
    if (!selectedPath) {
      currentPlan = null;
      showEmpty(snapshots.length > 0);
      updateControls();
      return;
    }
    const selected = selectedSnapshot();
    if (isInvalidSnapshot(selected)) {
      renderInvalidDetail(selected);
      return;
    }
    await loadPlan();
  }

  async function refreshInstall() {
    setBusy(true);
    try {
      await detectInstall(true);
      await refreshAccount();
      await refreshClientState();
      await refreshRecovery();
      await refreshSnapshots();
      await refreshLocalState();
      await refreshSchemaBadge();
    } finally {
      setBusy(false);
    }
  }

  function nameStamp() {
    const now = new Date();
    const pad = (n) => String(n).padStart(2, "0");
    return `${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
  }

  function defaultName() {
    // A neutral name survives share/upload sanitization; an account-named
    // snapshot would be renamed to "分享快照" and become indistinguishable.
    return t("name.defaultName", { stamp: nameStamp() });
  }

  function preApplyName() {
    return t("name.preApply", { stamp: nameStamp() });
  }

  // Optional feel context. Values are recorded, never written to the client.
  function readProfile() {
    const dpiText = els.dpiInput.value.trim();
    const dpi = dpiText ? Number(dpiText) : 0;
    if (dpiText && (!Number.isInteger(dpi) || dpi < 1 || dpi > 32000)) {
      setNameError(() => t("name.dpiError"));
      els.dpiInput.focus();
      return null;
    }
    const role = els.roleInput.value.trim();
    return { dpi, mouse: els.mouseInput.value.trim(), role };
  }

  function renderNameModalLabels(mode) {
    if (mode === "create") {
      els.nameTitle.textContent = t("name.createTitle");
      els.nameHint.textContent = t("name.createHint");
      els.nameSaveBtn.textContent = t("name.createAction");
    } else if (mode === "feel") {
      els.nameTitle.textContent = t("name.feelTitle");
      els.nameHint.textContent = t("name.feelHint");
      els.nameSaveBtn.textContent = t("name.saveAction");
    } else if (mode === "rename") {
      els.nameTitle.textContent = t("name.renameTitle");
      els.nameHint.textContent = t("name.renameHint");
      els.nameSaveBtn.textContent = t("name.saveAction");
    } else {
      els.nameTitle.textContent = t("name.duplicateTitle");
      els.nameHint.textContent = t("name.duplicateHint");
      els.nameSaveBtn.textContent = t("name.duplicateAction");
    }
  }

  function openNameModal(mode) {
    if (busy) return;
    const selected = selectedSnapshot();
    if (mode === "create" ? !install : (!selected || isInvalidSnapshot(selected))) return;
    nameMode = mode;
    nameTarget = mode === "create" ? null : selected.path;
    nameTrigger = document.activeElement;
    els.nameField.hidden = mode === "feel";
    els.ctxFields.hidden = mode === "rename" || mode === "duplicate";
    setNameError("");
    if (mode === "create") {
      els.nameInput.value = defaultName();
      els.roleInput.value = "";
      els.dpiInput.value = "";
      els.mouseInput.value = "";
    } else if (mode === "feel") {
      const snap = selected;
      els.roleInput.value = snap.role || "";
      els.dpiInput.value = snap.dpi ? String(snap.dpi) : "";
      els.mouseInput.value = snap.mouse || "";
    } else if (mode === "rename") {
      els.nameInput.value = selected.name;
    } else {
      els.nameInput.value = `${selected.name} ${t("name.copySuffix")}`;
    }
    renderNameModalLabels(mode);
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
      setNameError(() => t("name.emptyError"));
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
        const cur = (currentPlan && currentPlan.snapshot) || selectedSnapshot() || {};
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
      if (mode === "create") setLastAction(() => t("action.created", { name: snapshot.name }));
      else if (mode === "feel") setLastAction(() => t("action.feelUpdated"));
      else if (mode === "rename") setLastAction(() => t("action.renamed", { name: snapshot.name }));
      else setLastAction(() => t("action.duplicated", { name: snapshot.name }));
    } catch (err) {
      setNameError(() => message(err));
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
      setLastAction(() => t("action.imported", { name: snapshot.name || t("sidebar.title") }));
      await refreshSnapshots(snapshot.path);
    } catch (err) {
      // Without an install the detail pane (and planStatus) is hidden behind
      // the install prompt; the error has to land where the user can see it.
      if (install) setPlanStatus(() => message(err), true);
      else setInstallError(() => message(err));
    } finally {
      setBusy(false);
    }
  }

  async function exportSnapshot() {
    const selected = selectedSnapshot();
    if (!selected || busy || isInvalidSnapshot(selected)) return;
    setBusy(true);
    try {
      const dest = await api.ExportSnapshot(selected.path);
      if (dest) setLastAction(() => t("action.exported", { path: dest }));
    } catch (err) {
      setPlanStatus(() => message(err), true);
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
      els.recoveryText.textContent = t("recovery.invalid", { error: localizeError(recovery.error || t("common.unknown")) });
      return;
    }
    const noteNewer = () => {
      if (recovery.newerInvalid) {
        els.recoveryText.textContent += " " + t("recovery.newerBroken", {
          path: recovery.newerInvalidDir || "",
        });
      }
    };
    if (!recovery.configDir) {
      els.recoveryText.textContent = t("recovery.old");
      noteNewer();
      return;
    }
    if (!install) {
      els.recoveryText.textContent = t("recovery.needInstall");
      noteNewer();
      return;
    }
    if (String(recovery.configDir).toLowerCase() !== String(install.configDir).toLowerCase()) {
      els.recoveryText.textContent = t("recovery.otherInstall");
      noteNewer();
      return;
    }
    const count = (recovery.files || []).length;
    els.recoveryText.textContent = t(countKey("recovery.pending", count), { count });
    noteNewer();
    els.recoveryBtn.hidden = false;
  }

  function renderRecoveryModal(info) {
    els.modalTitle.textContent = t("modal.restoreRecoveryTitle");
    const count = (info.files || []).length;
    els.modalBody.textContent = t(countKey("modal.restoreRecoveryBody", count), { count });
    els.modalNote.textContent = t("modal.restoreRecoveryNote");
    els.modalNote.classList.remove("is-error");
    els.confirmBtn.textContent = t("modal.restoreRecoveryAction");
  }

  function renderDeleteModal(snapshot) {
    els.modalTitle.textContent = t("modal.deleteTitle");
    els.modalBody.textContent = t("modal.deleteBody", { name: snapshotName(snapshot) });
    let note = t("modal.deleteNote");
    if (localState) note += " " + t("modal.sharesCorruptWarn");
    els.modalNote.textContent = note;
    els.modalNote.classList.remove("is-error");
    els.confirmBtn.textContent = t("modal.deleteAction");
  }

  function openDeleteModal() {
    const selected = selectedSnapshot();
    if (!selected || busy) return;
    deleteTarget = selected;
    renderDeleteModal(deleteTarget);
    els.modal.hidden = false;
    els.cancelBtn.focus();
  }

  function openRecoveryModal() {
    if (!recovery || recovery.invalid || !recovery.configDir || busy) return;
    if (!install || String(recovery.configDir).toLowerCase() !== String(install.configDir).toLowerCase()) return;
    recoveryTarget = recovery;
    renderRecoveryModal(recovery);
    els.modal.hidden = false;
    els.cancelBtn.focus();
  }

  async function confirmRecovery() {
    if (!recoveryTarget || busy) return;
    setBusy(true);
    setActionNotice("");
    try {
      const result = await api.RecoverBackup(recoveryTarget.backupDir);
      els.modal.hidden = true;
      els.recoveryNotice.hidden = true;
      recovery = null;
      recoveryTarget = null;
      const recovered = result.written || [];
      setLastAction(() => t(countKey("action.recoveredFiles", recovered.length), { count: recovered.length }));
      // Kept outside planStatus: refreshSnapshots below triggers loadPlan,
      // which overwrites planStatus within the same task.
      if (result.clientRunning) setActionNotice(() => t("status.recoveredRestart"));
      await refreshRecovery();
      await refreshSnapshots(selectedPath);
      const selectedRow = els.snapshotList.querySelector('.snapshot-row[aria-current="true"]');
      if (selectedRow) selectedRow.focus();
      else els.rescanBtn.focus();
    } catch (err) {
      els.modalNote.textContent = message(err);
      els.modalNote.classList.add("is-error");
    } finally {
      setBusy(false);
    }
  }

  function renderRestoreModal(plan) {
    const rollback = plan.snapshot.kind === "pre-apply";
    const targetAccount = currentAccount || t("common.unknown");
    const writes = plan.updates + plan.adds;
    let body = t(countKey("modal.body", writes), { writes, kept: plan.kept, skipped: plan.skipped });
    if (clientStateUnknown) {
      body += " " + t("modal.statusUnknown", { account: targetAccount });
    } else if (clientRunning) {
      body += " " + t("modal.statusRunning", { account: targetAccount });
    } else {
      body += " " + t("modal.statusClosed");
    }
    if (!currentAccount) body += " " + t("modal.accountUnknown");
    if (plan.snapshot.account && currentAccount && plan.snapshot.account !== currentAccount) {
      body += " " + t("modal.crossAccount", { source: plan.snapshot.account, target: currentAccount });
    }
    els.modalBody.textContent = body;
    if (clientStateUnknown) {
      els.modalNote.textContent = t("modal.noteUnknown");
    } else if (clientRunning) {
      els.modalNote.textContent = t("modal.noteRunning");
    } else {
      els.modalNote.textContent = t("modal.noteClosed");
    }
    els.modalNote.classList.remove("is-error");
    els.modalTitle.textContent = rollback
      ? t("modal.rollbackTitle")
      : (clientRunning ? t("modal.applyTitle") : t("modal.restoreTitle"));
    els.confirmBtn.textContent = rollback
      ? t("modal.rollbackConfirm")
      : (clientRunning ? t("modal.confirmApply") : t("modal.confirmWrite"));
  }

  async function openRestoreModal() {
    if (!currentPlan || !currentPlan.hasWrites || busy) return;
    const plan = currentPlan;
    setBusy(true);
    try {
      await refreshClientState();
      await refreshAccount();
      if (plan.snapshot.path !== selectedPath) {
        setActionNotice(() => t("modal.switched"), true);
        return;
      }
      restoreTarget = plan;
      renderRestoreModal(plan);
      els.modal.hidden = false;
      els.cancelBtn.focus();
    } finally {
      setBusy(false);
    }
  }

  function closeModal() {
    if (busy) return;
    els.modal.hidden = true;
    const fromRecovery = !!recoveryTarget;
    const fromDelete = !!deleteTarget;
    const fromShare = !!shareTarget;
    const fromLink = linkTarget;
    restoreTarget = null;
    recoveryTarget = null;
    deleteTarget = null;
    shareTarget = null;
    linkTarget = false;
    if (linkInput) linkInput.remove();
    (fromDelete ? els.deleteBtn : fromRecovery ? els.recoveryBtn : fromShare ? els.shareBtn
      : fromLink ? els.linkImportBtn : els.restoreBtn).focus();
  }

  async function confirmDelete() {
    if (!deleteTarget || busy) return;
    const name = snapshotName(deleteTarget);
    const path = deleteTarget.path;
    setBusy(true);
    try {
      await api.DeleteSnapshot(path);
      els.modal.hidden = true;
      deleteTarget = null;
      selectedPath = null;
      currentPlan = null;
      if (rollbackPath === path) hideRollbackBanner();
      if (shareInfo && shareInfo.path === path) hideSharePanel();
      setLastAction(() => t("action.deleted", { name }));
      await refreshSnapshots();
      const selectedRow = els.snapshotList.querySelector('.snapshot-row[aria-current="true"]');
      if (selectedRow) selectedRow.focus();
      else els.newSnapshotBtn.focus();
    } catch (err) {
      els.modalNote.textContent = message(err);
      els.modalNote.classList.add("is-error");
    } finally {
      setBusy(false);
    }
  }

  async function confirmRestore() {
    if (shareTarget) {
      await confirmShare();
      return;
    }
    if (linkTarget) {
      await confirmLinkImport();
      return;
    }
    if (deleteTarget) {
      await confirmDelete();
      return;
    }
    if (recoveryTarget) {
      await confirmRecovery();
      return;
    }
    if (!restoreTarget || busy) return;
    if (restoreTarget.snapshot.path !== selectedPath) {
      els.modalNote.textContent = t("modal.switched");
      els.modalNote.classList.add("is-error");
      return;
    }
    setBusy(true);
    setActionNotice("");
    try {
      const appliedPath = restoreTarget.snapshot.path;
      const latest = withCounts(await api.Plan(appliedPath, els.includeHardware.checked));
      if (planSignature(latest) !== planSignature(restoreTarget)) {
        // Adopt the fresh plan so the next confirm compares against what is
        // now on screen instead of the stale plan that triggered this dialog.
        restoreTarget = latest;
        renderRestoreModal(latest);
        els.modalNote.textContent = t("modal.changed");
        els.modalNote.classList.add("is-error");
        await loadPlan(appliedPath);
        return;
      }
      // When the client state is unknown, treat it as closed: the write is
      // guarded again on the Go side and fails closed if the client is up.
      const result = await api.Restore(appliedPath, els.includeHardware.checked, !clientStateUnknown && clientRunning, latest.token, preApplyName());
      if (result.failed) {
        els.modalNote.textContent = t("modal.writeFailed", { error: localizeError(result.message || t("common.unknownError")) })
          + (result.backupDir ? ` ${result.backupDir}` : "");
        els.modalNote.classList.add("is-error");
        // A failed write may also have failed to roll back, leaving a journal
        // and a half-written config. Surface the recovery banner immediately,
        // then rebuild the plan so a retry never reuses the old values.
        restoreTarget = null;
        await refreshRecovery();
        showRollbackBanner(result);
        try {
          restoreTarget = withCounts(await api.Plan(appliedPath, els.includeHardware.checked));
          renderRestoreModal(restoreTarget);
        } catch {
          // The dialog keeps the error; Cancel reopens a fresh plan.
        }
        return;
      }
      els.modal.hidden = true;
      restoreTarget = null;
      // RestoreInfo.Locked is still a plain bool: when reading the lock failed,
      // Go reports false plus a warning. Prefer a fresh InstallInfo (whose
      // *bool can be null) over treating that false as "unlocked".
      if (install) {
        let refreshed = false;
        if (result.warning || result.locked === null || typeof result.locked !== "boolean") {
          try {
            const info = await api.DetectInstall();
            if (info) {
              install = info;
              refreshed = true;
            }
          } catch {}
        }
        if (!refreshed) {
          if (result.locked === null || result.warning) install.locked = null;
          else if (typeof result.locked === "boolean") install.locked = result.locked;
        }
        setInstall(install);
      }
      setLastAction(() => {
        const preApply = result.preApply || result.autoBackup;
        const backupNote = preApply ? ` · ${t("action.rollbackSaved")}` : "";
        const applied = result.written || [];
        return t(countKey("action.appliedFiles", applied.length), { count: applied.length, path: result.backupDir }) + backupNote;
      });
      const wasRunning = clientRunning && !clientStateUnknown;
      if (result.warning || wasRunning) {
        setActionNotice(() => {
          const bits = [];
          if (result.warning) bits.push(localizeError(result.warning));
          if (wasRunning) bits.push(t("status.appliedRestart"));
          return bits.join(" ");
        }, !!result.warning);
      }
      await refreshSnapshots(appliedPath);
      showRollbackBanner(result);
      const selectedRow = els.snapshotList.querySelector('.snapshot-row[aria-current="true"]');
      if (selectedRow) selectedRow.focus();
      else els.restoreBtn.focus();
    } catch (err) {
      els.modalNote.textContent = message(err);
      els.modalNote.classList.add("is-error");
      await refreshRecovery();
    } finally {
      setBusy(false);
    }
  }

  async function useInstallPath() {
    if (busy) return;
    const path = els.installPath.value.trim();
    if (!path) {
      setInstallError(() => t("install.enterPath"));
      els.installPath.focus();
      return;
    }
    setBusy(true);
    try {
      install = await api.UseInstall(path);
      setInstall(install);
      setInstallError("");
      setLastAction(() => t("action.installSelected", { region: regionLabel(install.region) }));
      await refreshAccount();
      await refreshClientState();
      await refreshRecovery();
      await refreshSnapshots();
      const selectedRow = els.snapshotList.querySelector('.snapshot-row[aria-current="true"]');
      if (selectedRow) selectedRow.focus();
      else els.newSnapshotBtn.focus();
    } catch (err) {
      setInstallError(() => message(err));
    } finally {
      setBusy(false);
    }
  }

  async function toggleLock() {
    if (busy || !install) return;
    // A null lock state means "could not read"; the safe explicit action is to
    // lock, not to treat it as already unlocked.
    const target = install.locked === true ? false : true;
    setBusy(true);
    try {
      install = await api.SetLocked(target);
      setInstall(install);
      setLastAction(() => (target ? t("action.locked") : t("action.unlocked")));
      await loadPlan();
    } catch (err) {
      setPlanStatus(() => message(err), true);
    } finally {
      setBusy(false);
    }
  }

  function bindEvents() {
    els.newSnapshotBtn.addEventListener("click", () => openNameModal("create"));
    els.importBtn.addEventListener("click", importSnapshot);
    els.linkImportBtn.addEventListener("click", openLinkImport);
    els.exportBtn.addEventListener("click", exportSnapshot);
    els.shareBtn.addEventListener("click", openShareModal);
    els.emptyCreateBtn.addEventListener("click", () => openNameModal("create"));
    els.renameBtn.addEventListener("click", () => openNameModal("rename"));
    els.dupBtn.addEventListener("click", () => openNameModal("duplicate"));
    els.feelBtn.addEventListener("click", () => openNameModal("feel"));
    els.deleteBtn.addEventListener("click", openDeleteModal);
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
    els.browsePathBtn.addEventListener("click", async () => {
      if (busy) return;
      try {
        const dir = await api.ChooseInstallDir();
        if (!dir) return;
        els.installPath.value = dir;
        els.installPath.focus();
      } catch (err) {
        setInstallError(() => message(err));
      }
    });
    els.lockBtn.addEventListener("click", toggleLock);
    els.guideBtn.addEventListener("click", openGuide);
    els.schemaBtn.addEventListener("click", openSchemaModal);
    els.schemaClose.addEventListener("click", closeSchemaModal);
    els.schemaDone.addEventListener("click", closeSchemaModal);
    els.schemaAccept.addEventListener("click", acceptSchemaBaseline);
    els.schemaModal.addEventListener("click", (event) => {
      if (event.target === els.schemaModal) closeSchemaModal();
    });
    document.addEventListener("keydown", (event) => {
      if (els.schemaModal.hidden) return;
      if (event.key === "Escape") {
        event.preventDefault();
        closeSchemaModal();
        return;
      }
      if (event.key !== "Tab") return;
      trapFocus(els.schemaModal, event);
    });
    els.guideSkipBtn.addEventListener("click", closeGuide);
    els.guidePrevBtn.addEventListener("click", guidePrev);
    els.guideNextBtn.addEventListener("click", guideNext);
    els.openDataBtn.addEventListener("click", async () => {
      try {
        await api.OpenDataFolder();
      } catch (err) {
        setLastAction(() => message(err));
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
      if (event.key === "Enter" && linkInput && document.activeElement === linkInput) {
        event.preventDefault();
        confirmLinkImport();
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
    els.guideModal.addEventListener("click", (event) => {
      if (event.target === els.guideModal) closeGuide();
    });
    // The guide can lose activeElement when the user clicks its body text.
    // A document-level handler keeps Esc/Tab working there; the other modals
    // keep their own handlers because they are always focused on open.
    document.addEventListener("keydown", (event) => {
      if (els.guideModal.hidden) return;
      if (event.key === "Escape") {
        event.preventDefault();
        closeGuide();
        return;
      }
      if (event.key !== "Tab") return;
      trapFocus(els.guideModal, event);
    });
  }

  function renderUpdate() {
    if (!updateURL) return;
    els.updateBtn.textContent = t("update.available", { version: updateVersion });
    els.updateBtn.title = t("update.title");
    els.updateBtn.hidden = false;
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
    updateVersion = info.version;
    renderUpdate();
  }

  function setLang(next) {
    if (busy || !i18n || !i18n[next] || next === lang) return;
    lang = next;
    try { localStorage.setItem("lv.lang", lang); } catch {}
    document.documentElement.lang = lang;
    if (els.langSelect) els.langSelect.value = lang;
    applyStatic();
    renderSchemaButton();
    renderRoleChips();
    updateInstallText();
    if (install) renderLock(install.locked);
    renderClientHint();
    renderSnapshots();
    if (!els.installPrompt.hidden && !els.installChoices.hidden) {
      renderInstallChoiceList();
    }
    if (currentPlan) renderPlan(currentPlan);
    else if (selectedPath && install) {
      const selected = selectedSnapshot();
      if (isInvalidSnapshot(selected)) renderInvalidDetail(selected);
      else loadPlan();
    }
    if (sharePanel && !sharePanel.hidden) paintSharePanel();
    if (rollbackBanner && !rollbackBanner.hidden) paintRollbackBanner();
    if (stateBanner && !stateBanner.hidden) paintStateBanner();
    if (!els.nameModal.hidden && nameMode) renderNameModalLabels(nameMode);
    if (!els.modal.hidden) {
      if (deleteTarget) renderDeleteModal(deleteTarget);
      else if (restoreTarget) renderRestoreModal(restoreTarget);
      else if (recoveryTarget) renderRecoveryModal(recoveryTarget);
      else if (shareTarget) {
        els.modalTitle.textContent = t("modal.shareTitle");
        els.modalBody.textContent = t("modal.shareBody");
        els.modalNote.textContent = t("modal.shareNote");
        els.confirmBtn.textContent = t("modal.shareConfirm");
      } else if (linkTarget) {
        els.modalTitle.textContent = t("modal.linkTitle");
        els.modalBody.textContent = t("modal.linkBody");
        if (linkInput) {
          linkInput.placeholder = t("modal.linkPlaceholder");
          els.modalBody.append(linkInput);
        }
        els.modalNote.textContent = t("modal.linkNote");
        els.confirmBtn.textContent = t("modal.linkConfirm");
      }
    }
    if (!els.guideModal.hidden) renderGuide();
    if (!els.schemaModal.hidden) renderSchemaPanel(schemaReport);
    refreshRecovery();
    renderUpdate();
    if (lastActionRender) els.lastAction.textContent = lastActionRender();
    if (planStatusRender) els.planStatus.textContent = planStatusRender();
    if (actionNoticeRender) setActionNotice(actionNoticeRender, actionNoticeIsError);
    if (installErrorRender) els.installError.textContent = installErrorRender();
    if (nameErrorRender) els.nameError.textContent = nameErrorRender();
  }

  async function init() {
    i18n = window.LV_I18N || { "zh-CN": {} };
    const saved = (() => { try { return localStorage.getItem("lv.lang"); } catch { return ""; } })();
    const nav = (navigator.language || "zh-CN").toLowerCase();
    lang = saved && i18n[saved] ? saved : (nav.startsWith("zh") ? "zh-CN" : "en");
    if (!i18n[lang]) lang = "zh-CN";
    if (els.langSelect) els.langSelect.value = lang;
    document.documentElement.lang = lang;
    applyStatic();
    if (!api) {
      $("runtimeError").hidden = false;
      document.querySelector(".app").hidden = true;
      return;
    }
    bindEvents();
    if (els.langSelect) els.langSelect.addEventListener("change", (event) => setLang(event.target.value));
    renderRoleChips();
    renderGuideDots();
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
    await refreshLocalState();
    await refreshSchemaBadge();
    scheduleGuide();
    checkUpdate();
  }

  init();
})();
