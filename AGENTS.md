# LoadoutVault

Windows 小工具：英雄联盟（国服优先）设置快照、分类迁移与手动配置档。非官方项目；不注入进程、不读游戏内存、不操作对局，只做客户端关闭时的文件读写。

## 测试约定

- `go test ./...`（提交前必须全绿；工作区提交测试门自动探测 `go.mod`）
- 用本机真实配置做只读验证：`go run ./cmd/lvault detect`；**禁止**把任何用户配置样本提交进仓库
- 核心逻辑在 `internal/lolcfg`，纯 Go、无 UI 依赖；Wails UI 只做薄层

## 特有坑（别踩）

- 设置分两层：**服务端按账号**（`PersistedSettings.json` 是缓存，`SettingsToPersist.json` 定义上云范围）+ **本地硬件项**（`game.cfg` 的 `Height/Width/WindowMode/WaitForVerticalSync/FrameCapType`，不上云）。跨账号还原若只写文件，登录时会被服务端设置拉取覆盖 → 需要保留/设置只读锁。
- 游戏退出会重写 `PersistedSettings.json`：还原必须在客户端进程退出后执行；写前自动备份、原子写、恢复原只读状态。
- 国服路径：`<root>/Game/Config/{game.cfg,input.ini,PersistedSettings.json}`；客户端另有 `<root>/LeagueClient/Config/LeagueClientSettings.yaml`（含 accountId，**禁止**纳入快照）。
- `PersistedSettings.json` 的只读锁是本工具的核心语义：不上锁时登录可能被账号服务端设置覆盖；上锁后游戏不会改写。锁切换要求客户端关闭。
- 快照存在 `%APPDATA%\LoadoutVault\snapshots`；显示名在 manifest 的 `name` 字段（为空回退文件名）。App 绑定只接受该目录内的 `.lvs`，防止路径穿越。
- 账号识别走 `internal/riotclient`：只读 Riot Client 本地 API（`Riot Client Data/User Data/Config/lockfile` + `/player-account/aliases/v1/active`）。国服 League lockfile 可能为空，不要依赖它；绝不写 LCU、不碰对局。
- manifest 的 `accountId`/`accountName` 是本地身份信息；将来分享/上传前必须剥离。
- 还原支持 `lockAfter`：写入后把 `PersistedSettings.json` 设为只读（或解除）。这是"切到目标账号后设置不被云端覆盖"的实际机制。
- 客户端运行时也允许应用（`allowRunning`）：跳过进程守卫，强制锁定；当前对局不生效，下一局/重连/重启生效。实测客户端不独占这两个文件，原子写可行；不要为此引入 LCU 写入。
- 快照 `Save` 是临时文件 + rename 的原子写；改名/复制会覆盖/新建同一个容器格式。
- 硬件绑定项默认保留目标机；键级合并只写目标可接受的范围，未知 key 跳过并进差异报告。
- Riot 政策：非商业、不暗示官方；产品名不使用 Riot 商标；README 必须含 "Riot Games does not endorse or sponsor this project."。
- 不碰 TP/ACE：不做 LCU 写入（v2 再评估）、不注入、不读内存。
- Wails 构建必须带 `-tags "desktop,production"`，否则进程立刻退出（实测）；GUI 产物用 `-ldflags "-H windowsgui"`。
- 前端无 `window.go` 时自动用 mock 数据，可直接浏览器预览：`python -m http.server --directory frontend/dist`。

## 结构

- `internal/lolcfg/`：INI/JSON 保真读写、快照、合并计划、还原、只读锁
- `internal/winproc/`：客户端进程守卫
- `cmd/lvault/`：CLI（detect / snapshot / plan / restore，默认 dry-run）
- `app.go` / `main.go`：Wails 绑定与窗口
- `frontend/dist/`：零依赖静态 UI（原生 HTML/CSS/JS）
