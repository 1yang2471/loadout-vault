# LoadoutVault

Windows 小工具：英雄联盟（国服优先）设置快照、分类迁移与手动配置档。非官方项目；不注入进程、不读游戏内存、不操作对局，只做客户端配置文件的读写（建议先完全退出客户端再还原；运行中写入可能被退出时的缓存回写覆盖）。

## 测试约定

- `go test ./...`（提交前必须全绿；工作区提交测试门自动探测 `go.mod`）
- **提交前钩子**：`.githooks/pre-commit` 拒绝新增/修改大于 20KB 的文本文件（`core.hooksPath` 已指向 `.githooks`）。被拒就按报错拆文件，不要往 `size-allowlist.txt` 里加。
- `node --test tests/*.test.mjs`（云函数、摘要回退与双语词典；没有自动门，提交前手动跑，零依赖）
- 云函数与 Go 的核心逻辑是两份实现，`site/files/*.lvs` 是双方共用的黄金样例；改 `.lvs` 格式必须两边测试都过，规范见 `docs/snapshot-format.md`
- 用本机真实配置做只读验证：`go run ./cmd/lvault detect`；**禁止**把任何用户配置样本提交进仓库
- 核心逻辑在 `internal/lolcfg`，纯 Go、无 UI 依赖；Wails UI 只做薄层

## 特有坑（别踩）

- 设置分两层：**服务端按账号**（`PersistedSettings.json` 是缓存，`SettingsToPersist.json` 定义上云范围）+ **本地硬件项**（`game.cfg` 的 `Height/Width/WindowMode/WaitForVerticalSync/FrameCapType`，不上云）。实测本地文件在重启/换号后优先，跨账号无锁还原已通过（见下）。
- `GameMouseSpeed` 存的是 **0–20 档位**，游戏内滑块是 0–100、步进 5（文件值 ×5 = 界面值；默认 10 = 50）。别把它当百分比直接写，30 这种越界值会出问题。
- **键帽与刻度尺只画真实值**：`input.ini` 的值只在完整匹配 `[...]` 序列时画键帽（`frontend/dist/keycaps.js` 与 `site/keycaps.js` 两份实现，解析规则要一致）；三个滑块键（`GameMouseSpeed` ×5、`DynamicCameraSpeed`/`KeyboardScrollSpeed` ×100）的刻度尺只画 `update`/`add` 的键，保留或跳过的键不能显示成待写；缺值画空轨 +「—」，不要落成 0。`keycaps.css` 必须排在 `theme.css` 之后加载。
- **彩蛋 B 不得抢点击**：`frontend/dist/easteregg.js` 与 `site/easteregg.js` 必须逐字节一致；落点用 `pickSpot` 与**控件、文字（按文本节点逐行）、图片**三类 rect 做外扩 18px 的矩形避让，无空位就不出现；弹层打开、页面不可见或客户端 `body[data-lv-busy]` 时不出；任何点击/按键/滚动/滚轮/触摸/窗口变化都先收起字母（`contains` 只对 Node 调用，`resize` 的 target 是 window）；覆盖层只留一个关闭按钮，Tab/Esc 不得逃逸；视觉是 44×44 触控区内的 28×32 镂空 B，不要退回字体字符。
- 游戏退出会重写 `PersistedSettings.json`：写前自动备份、原子写、恢复原只读状态。运行中还原的值可能被客户端退出时的内存缓存回写覆盖，界面和使用说明已提示先完全退出。
- 国服路径：`<root>/Game/Config/{game.cfg,input.ini,PersistedSettings.json}`；客户端另有 `<root>/LeagueClient/Config/LeagueClientSettings.yaml`（含 accountId，**禁止**纳入快照）。
- **布局与区服的判断只有一处**：`internal/lolcfg/detect.go` 的 `layouts` / `RegionOf` / `ResolveConfigDir` / `InstallForConfigDir`。国服 `<root>/Game/Config`、国际服 `<root>/Config` 都由它识别；app.go 和 CLI 不要再写一份路径拼接或 `"TENCENT"` 字面量。
- 只读锁不是必需：2026-12-03 实测国服（客户端运行中写入鼠标速度 9=界面 45%，不锁，重启后 UI 仍为 45%，客户端重写文件也保留该值）。跨账号也实测通过（艾欧尼亚快照应用到战争学院账号，训练模式全部生效）。默认不加锁，游戏内调整可正常保存；锁只作为“全机共用一份设置”的可选开关，切换要求客户端关闭。
- 应用到别的账号前会自动给当前账号存一份快照（该账号已有快照则跳过），避免覆盖后无法回退；UI 按当前账号自动选中同名快照。
- 快照存在 `%APPDATA%\LoadoutVault\snapshots`；显示名在 manifest 的 `name` 字段（为空回退文件名）。App 绑定只接受该目录内的 `.lvs`，防止路径穿越。
- 账号识别走 `internal/riotclient`：只读 Riot Client 本地 API（`Riot Client Data/User Data/Config/lockfile` + `/player-account/aliases/v1/active`）。国服 League lockfile 可能为空，不要依赖它；绝不写 LCU、不碰对局。
- manifest 的 `accountId`/`accountName` 是本地身份信息；导出分享走 `sanitizeForShare` 已剥离（名称若等于账号名也替换为“分享快照”），其它上传路径同样必须剥离。
- 还原只写文件，不改锁；`SetLocked` 是独立开关。默认未锁，登录/重启后本地文件优先，游戏内调整照常保存。
- 客户端运行时仍允许应用（`allowRunning`），但不要把它描述成“重启后一定生效”：`PersistedSettings.json` 可能在客户端退出时被内存缓存回写。界面、使用说明与 README 必须提示先完全退出；仍允许用户继续。
- **写路径互斥**：GUI 与 CLI 对同一安装共用 `<ConfigDir>/.loadoutvault.lock`（Windows 隐藏属性，锁文件不删除）；获取顺序固定为 `writeMu` → 安装锁，且必须先解析安装再取锁。锁在游戏配置目录内，同一安装的不同 Windows 用户也互斥。
- **计划/还原契约**：`Plan` 返回 token（源三文件 + 目标三文件原始字节 + `includeHardware`）；`Restore` 必须携带匹配的 token，预览后文件或快照变化会拒绝写入。GUI 不能省略或复用过期 token；CLI 的 `restore --yes` 会重新 build plan，不应用 dry-run 的旧值。
- **游戏更新后的结构检查**：`SchemaReport`/`AcceptSchemaBaseline` 只输出 key 名和类型，绝不输出值；基线按 `ConfigDir` 哈希分文件存 `%APPDATA%\LoadoutVault\schema-baseline-*.json`，损坏时只报错、不覆盖。`lvault schema`/`lvault diff` 用同一引擎。通用 diff 不依赖游戏版本，所以“检测到变化”不需要发客户端；只有改名、类型变化、新核心文件、路径/编码/取值范围变化才需要改代码。更新后先跑 `lvault schema --dir ...` 和 `lvault diff <旧快照>`，再决定是否补兼容映射；不要在还原路径里做自动迁移。
- 快照 `Save` 是临时文件 + rename 的原子写；改名/复制会覆盖/新建同一个容器格式。
- 硬件绑定项默认保留目标机；键级合并只写目标已有 section/键，目标缺失的 section 会跳过并在差异里标注。
- Riot 政策：非商业、不暗示官方；产品名不使用 Riot 商标；README 必须含 "Riot Games does not endorse or sponsor this project."。
- 不碰 TP/ACE：不做 LCU 写入（v2 再评估）、不注入、不读内存。
- Wails 构建必须带 `-tags “desktop,production”`，否则进程立刻退出（实测）；GUI 产物用 `-ldflags “-H windowsgui”`。
- Wails 窗口图标从资源 ID **3** 读取；`go-winres make` 配 `build/windows/winres.json` 把图标放 `#3`。`simply` 默认写 ID 1，只改文件图标，标题栏仍是默认图标。
- GUI 里 `exec.Command(“tasklist”)` 必须设 `SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW}`，否则每次进程检测都会闪一下控制台窗口。
- 前端只有显式 `?preview=1` 才启用 mock；生产构建缺少 `window.go` 会显示”桌面运行时未加载”而不是假成功。浏览器预览：`python -m http.server --directory frontend/dist` 后打开 `?preview=1`。
- **Wails 在绑定方法返回 error 时会丢弃整个结果**（`internal/frontend/dispatcher/calls.go`：err 非空时只设 `Err`、不设 `Result`）。需要把失败信息带给前端时，不要靠 `(T, error)` 的 error 返回——改返回类型携带失败标志（如 `RestoreInfo.Failed`），前端据此显示。
- **PersistedSettings.json 重新编码必须关 HTML 转义**：`json.MarshalIndent` 会把 `<` 写成 `\u003c`，与游戏客户端输出不一致（实测 5 行改变）。用 `json.NewEncoder` + `SetEscapeHTML(false)` + `SetIndent`，真实文件去尾换行后逐字节相同。
- **客户端状态无法确认时必须按”未知”处理，不能默认”未运行”**：`winproc.RunningErr()` 返回错误，`ClientRunning()` 返回 `(bool, error)`，前端区分「状态未知」并按 fail-closed 传给 `Restore`（`allowRunning=false`，写入前再查一次）。
- `sanitizeForShare` 移除账号名：名字等于账号名 →「分享快照」；账号名足够长（≥4 字符，真实账号名必然是”游戏名#标签”）→ 全局移除；账号名过短无法可靠识别 → 整体替换。不要无条件 `ReplaceAll` 成「分享快照」，短账号名会把普通文字破坏成多个「分享快照」拼接。
- `CreateSnapshot` 读 `PersistedSettings.json` 后必须校验是合法 JSON：客户端正在写入时可能读到半截文件，不校验会把坏快照存进库。
- `LoadSnapshot` 拒绝重复 `manifest.json` 条目、要求 `game.cfg` + `PersistedSettings.json` 核心文件齐备，只接受三个核心文件、manifest 上限 256KB；避免静默加载出空计划或夹带额外文件的坏快照。
- `ApplyPlan` 在任何写入前检查备份目录已有同名文件，整体拒绝，不覆盖旧备份。
- **中断写入靠备份目录里的 `.applying.json` 标记识别**：写入前落下，全部成功或回滚成功才删除；崩溃时它留着。启动时 `PendingRecovery` 扫 `backups/`（按 `restore-<时间戳>-*` 目录名取最新）并让 UI 提示；可恢复项优先，更新的损坏项用 `newerInvalid*` 一并提示。`RecoverBackup` 只还原备份里存在的文件，并按记录里的 perm 复原只读属性。**不要**把标记的删除改成无条件执行，否则崩溃状态就再也无法识别。
- **恢复必须认准客户端安装**：journal 记录 `configDir`，`RestoreBackup` 校验当前配置目录与记录一致，不一致直接拒绝；双客户端下把 CN 的旧文件写进国际服是数据丢失。损坏的 journal 要在横幅里显示，不能静默 `continue`。切换/重新检测安装后要刷新恢复横幅。
- 崩溃恢复实测在 `internal/lolcfg/recovery_test.go`：四种"写到第几个文件"的状态都用真实写入原语重建，恢复后必须与原文件逐字节一致。
- Riot Client API 客户端：不跟随重定向（`CheckRedirect` 返回 `http.ErrUseLastResponse`），共享一个 `http.Client` 避免连接泄漏，调用后 `CloseIdleConnections()`。
- `tasklist` CSV 输出被截断（引号未闭合）时返回错误，不静默判定为”未运行”。
- Go 版本升级到 1.27.4（govulncheck 零漏洞）；改 `go.mod` 的 `go` 指令后用 `GOTOOLCHAIN` 自动拉取对应工具链。
- **多个客户端时不能替用户猜**：`DetectInstall` 在检测到 >1 个安装时返回错误，`ListInstalls` 给出候选，前端渲染选择器；用户选定后走 `UseInstall`（会写入 installOverride）。「重新检测」走 `ResetInstall` 清掉 override 再检测，否则永远看不到另一个客户端；`resolveInstall(root)` 只解析一次，**不要**改全局 override。测试通过 `App.installProvider` 注入候选，不要去造真实磁盘结构。
- **位置（role）是自由文本，不做枚举**：玩家用自己的说法；桌面端 `cleanRole` 与云函数 `sanitizeRole` 都只剔控制字符、截断 12 字符。不要把它改成固定下拉白名单，也不要据此推断分路。
- **分路图标用 Riot 客户端同源素材**：`site/assets/position-*.svg` 与 `frontend/dist/assets/position-*.svg` 来自 Community Dragon（社区维护的 Riot 客户端资源镜像），已去掉半透明棕色阴影层以便在 15–18px 下显示；不要换回自绘图标，也不要改成热链 CDN。
- **系统指针速度不影响游戏内（2026-12-04 实测）**：改游戏内鼠标速度、以及整个对局期间，注册表 `MouseSensitivity` 始终 12、`MouseSpeed` 始终 0，游戏只写 `game.cfg`（11→6→11）。所以 `osPointerSpeed` 是桌面环境信息，**不要**再写成"手感的分母"或暗示它影响游戏内瞄准；DPI 才是那个分母。
- **`region` 与 `platform` 是两件事**：`region` 是客户端家族（TENCENT/RIOT），`platform` 才是服务器（HN1=艾欧尼亚）。大区名映射表有两份（`internal/riotclient/platforms.go` 与 `functions/snapshot.js` 的 `CN_PLATFORMS`），改一处必须同步另一处；未知 ID 原样显示，不要猜名字。
- **手感档案 `context` 只做记录，永不参与还原**：它在 manifest 里（`dpi`/`mouse`/`osPointerSpeed`/`osAccel`），还原计划只看三个设置文件。上传时服务端按范围清洗（超范围丢弃、型号截断 40 字符），网站不能直接信任客户端。
- **Windows 指针速度是 `MouseSensitivity` 1–20，界面 11 档**（1,2,4,…,20）；`MouseSpeed=1` 才是"提高指针精确度"开启。读取在 `internal/osinput`。
- **网站上传不可信任客户端**：`functions/snapshot.js` 服务端重新校验 ZIP 结构、SHA-256、核心文件，并再次脱敏；不要依赖前端提交时的校验。上传只保留三个核心文件、剥离 `accountId`/`accountName`。画廊摘要必须从 `game.cfg` 实算 `DynamicCameraSpeed`/`KeyboardScrollSpeed`，**不要**再硬编码 50/0；`game.cfg` 缺键或值为空时回退 `PersistedSettings.json` 的 `Game.cfg` 缓存值并在前端标 `*`（详情脚注说明来源），两边都缺才显示「—」，不要猜 0/右键；`region` 只允许 TENCENT/RIOT，`cfgVersion`/`resolution`/`createdAt` 限长或回退服务端时间。
- **Cloudflare Functions 没有 Node 内置模块**（无 `fs`/`Buffer`/`zlib`）：ZIP 读写用 `functions/zip.js` 自己实现；解压用 Web API `DecompressionStream("deflate-raw")`，摘要用 `crypto.subtle.digest`。
- **INI 的 section/key 是上传者可控的**：`functions/snapshot.js` 的 `groupINI` 必须用 `Object.create(null)` 建映射，否则 `[__proto__]` 会写穿 `Object.prototype`，污染同一个 Worker isolate 里的后续请求。manifest 条目必须走 `CORE_FILES` 白名单、按 name 去重、每个核心文件 ≤1MB；不要每个 manifest 条目都重复哈希同一文件（重复条目会放大 CPU）。
- **上传入口先看 `Content-Length` 再 `formData()`**：大 body 会在解析 multipart 时先吃内存，24MB 的文件大小检查来不及；`role` 文本字段限 64 字符。`createdAt` 必须规范化为 RFC3339（`new Date(x).toISOString()`），Go 的 `time.Time` 不接受 `2026-12-04` 这类格式，否则网站生成的 `.lvs` 桌面端无法导入。
- **解压必须边读边限流**：小体积 deflate 可展开到 GB 级，先完整解压再检查大小会把 Worker 内存打爆；`inflateRaw` 读到 32MB 就中止。
- **公开上传当前没有防刷/审核（2026-12-04 用户明确接受）**：不要默认它已有 Turnstile 或限流；要加时按 `docs/站点部署.md` 的说明接入。名称只做账号信息剥离，不审核内容。
- **自动更新只做"检查 + 打开发布页"，不做静默下载安装**：`internal/update` 调 GitHub `releases/latest`，比较 `x.y.z`；请求失败（离线、限流）一律返回空结果，不能弹错误。未认证 API 每小时 60 次，每台机器启动查一次够用。
- **打开发布页的 URL 必须校验前缀**（`https://github.com/sunrise2471/loadout-vault/releases/`）：URL 来自前端，不校验等于给了一个任意链接打开器。GitHub 用户名改过（1yang2471 → sunrise2471），旧地址只靠 GitHub 重定向；代码里的前缀必须跟当前用户名一致，改用户名时同步 `internal/update`、`app.go`、站点下载链接。
- **国内直连 `github.com` 会被重置（2026-12-04 实测 ERR_CONNECTION_RESET），而 `api.github.com` 可能正常**：更新检查能成功、点开链接打不开，是网络环境问题，不要改代码去"修"它。同日复核：`pages.dev` 3/3 可达，`github.com` 3/3 超时；站点「下载客户端」已改走 `site/dl/`，不再需要打开 GitHub。
- **站点下载的客户端包不入库**：`site/dl/` 被 `.gitignore` 忽略（只留 `.gitkeep`），部署前从 `dist/` 复制成固定名 `LoadoutVault-Setup.exe` / `LoadoutVault-win64.zip`，并重写固定名 `SHA256SUMS.txt`；固定名会被覆盖，所以 `site/_headers` 对 `/dl/*` 设 `no-cache`。复制后先核对哈希与 `dist/`（即 Release 附件）一致。Pages 单文件上限 25MB。
- **KV metadata 上限 1KB、单值 25MB**：上传时把画廊需要的字段（名称/区服/分辨率/摘要）放进 KV 的 `metadata`，列表直接读 metadata，不解压文件；因为 sanitize 后的归档按 store 方式写入（不压缩），上传限制取 24MB。
- **存储选 KV 不选 R2**：R2 免费额度更大，但开通必须给账户绑定银行卡；KV 免费且不需要付款方式，代价是每天 1000 次写入、单值 25MB。2026-12-04 用户无卡，据此选型。
- **KV 的 API 与 R2 不同**：`list()` 返回 `keys` + `list_complete`（不是 `objects`/`truncated`），`get(key, "arrayBuffer")` 取二进制，`put(key, bytes, { metadata })`（不是 `customMetadata`）。
- **国内直连 Cloudflare 不稳定**：这是部署选型的已知取舍，已在 README/CHANGELOG 记录；不要声称国内外都快。
- **版本资源在 `build/windows/winres.json`**：`main.go`/`.iss` 改了版本还要同步 `file_version`/`product_version` 并 `go generate ./...` 重建 `rsrc_windows_*.syso`，否则 exe 属性仍显示旧版本。
- **应用前快照（回滚点）**：每次 `Restore` 都先存一份 `kind: "pre-apply"` 快照，失败就中止写入；`RestoreInfo.preApply` 返回路径，前端显示一键回滚。回滚点不作为自动选中的回退候选（账号匹配/最新快照），仅在它是 lastApplied（例如刚回滚过）时被选中；不允许 `ShareSnapshot`。`kind` 只在本机有意义，导出/上传/导入都清空。
- **自动选中**：`state.json` 记录 lastApplied；`ListSnapshots` 标 `lastApplied`。启动优先它，其次当前账号的非回滚点；账号未知不猜。`Restore` 成功后写 lastApplied。`state.json`/`shares.json` 用 `writeJSONAtomic`，损坏不阻断列表；`shares.json` 损坏改名 `.corrupt` 并由 `LocalState` 提示，别让重写抹掉撤回码。
- **客户端设置库**：`gallery.go` 的 `ShareSnapshot` 只发 `sanitizeForShare` 副本；`ImportFromLink` 只接受配置的 gallery scheme/host（跨 host 重定向直接拒绝）、限 24MB、走 `LoadSnapshot`/`importSnapshotFile`；不做通用 URL 下载器。上传返回撤回码，`shares.json` 只存原始 token；服务端只在 KV metadata 存 SHA-256，列表端点不读该字段。
- **站点撤回**：`DELETE /api/snapshots/:id` 用 `X-Revoke-Token`；上传响应带 `revokeToken`；`buildMetadata(profile, revokeHash)`；旧上传没有 hash 返回 403。示例 `.lvs` 是少量演示键，详情里明确标注，不要再写成完整配置。
- **文件大小**：`site/app.js` 已到 20,476B（钩子上限 20,480），下次改它之前必须先拆模块，不要再往里加；`frontend/dist/index.html` 19,447B，余量也不多。
- **`Restore` 签名**：新增 `preApplyName`（前端传本地化名称）；`RestoreInfo.preApply` 保留 `autoBackup` 别名；预览 mock/测试同步。`Manifest.Kind` 旧读取器忽略，网站重建 manifest 时丢弃。

## 结构

- `internal/lolcfg/`：INI/JSON 保真读写、快照、合并计划、还原、只读锁
- `internal/winproc/`：客户端进程守卫
- `cmd/lvault/`：CLI（detect / snapshot / plan / restore，默认 dry-run）
- `app.go` / `main.go`：Wails 绑定与窗口
- `frontend/dist/`：零依赖静态 UI（原生 HTML/CSS/JS）
- `site/`：设置库前端 + Cloudflare Pages Functions（`functions/`，上传/下载，Workers KV 存储）；部署见 `docs/站点部署.md`
- `wrangler.toml`：Pages 输出目录与 KV 绑定声明
- `.wip/`：本项目自己的审查/WIP 记录（gitignored）；跨项目交接仍走工作区 `.wip/handoffs/`。
