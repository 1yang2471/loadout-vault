# LoadoutVault

[English](README.md) · **中文**

一个非官方的英雄联盟设置快照工具（国服优先）。

LoadoutVault 把游戏内设置保存成可携带的快照，写入前逐键预览差异，并还原到另一套客户端或同一台机器上的另一个账号——不注入游戏进程、不读内存、不碰对局。

> 项目还很早期，但桌面端已经可以日常使用。

## 下载与运行

- **安装包**（`LoadoutVault-Setup.exe`）：当前用户安装，不需要管理员，带开始菜单快捷方式，可从 Windows 设置卸载。从[设置库首页](https://loadout-vault.pages.dev)直接下载（推荐，不依赖 GitHub）；[Releases](https://github.com/sunrise2471/loadout-vault/releases/latest) 保留版本记录与哈希。
- **便携版**（`LoadoutVault-win64.zip`）：解压后直接运行 `LoadoutVault.exe`，同样可在设置库首页下载。

需要 Windows 10/11 x64 和 Microsoft Edge WebView2 运行时（Windows 11 自带）。安装包里附中英双语 `使用说明.txt`。

## 设置库

线上地址：**https://loadout-vault.pages.dev**（Cloudflare Pages + Workers KV，免费额度）。

`site/` 是设置库前端（静态 HTML/CSS/JS），上传/下载由 Cloudflare Pages Functions 提供，数据存在 Workers KV（`functions/`、`wrangler.toml`）。本地预览静态部分：

```bash
python -m http.server 8786 --directory site
# 打开 http://127.0.0.1:8786
```

国内访问 Cloudflare 可能不稳定，这是免费托管方案的已知取舍。

上传会在服务端重新校验和脱敏（只保留三个核心文件、剥离账号身份、校验 SHA-256）。打开上传的快照可以预览 game.cfg / input.ini 键值，再决定是否下载。部署步骤见 `docs/站点部署.md`。英文大区名是显示译名，不是官方英文服名。

## 它做什么

- **快照**：把 `game.cfg`、`input.ini`、`PersistedSettings.json` 保存成一个 `.lvs` 文件。
- **写入前预览**：逐键显示会写入什么、会跳过什么，以及哪些硬件相关项（分辨率、窗口模式、垂直同步、帧率上限）默认保留本机。
- **安全还原**：写前自动备份、临时文件 + 原子替换；上次写入中断时，下次启动会提示一键还原。
- **位置标签**：快照可以记录自由文本位置（上单/打野/中单/ADC/辅助或自定义），设置库按位置筛选并显示对应分路图标。
- **手感档案**：快照可以记录 DPI、鼠标型号、Windows 指针状态和桌面显示环境（分辨率、刷新率、DPI 缩放）。游戏内灵敏度是相对值，DPI 是分母；桌面指针只作环境记录（2026-12-04 实测游戏不会改写它）。这些全部只作参考，不会写回游戏或系统。
- **中英双语**：桌面客户端和设置库支持中英切换，不需要刷新页面，选择会被记住；使用说明也是双语的。
- **更新提示**：启动时查询 GitHub Releases，有新版本就在状态栏显示一个安静链接；不静默下载、不静默安装。
- **结构检查**：游戏更新后可对比当前客户端结构与上次接受的基线，列出新增、删除、类型变化和文件变化；只显示键名和类型，不读取设置值。新增或删除键通常不需要更新客户端，改名、类型变化或新增核心文件才需要。
- **账号识别**：只读调用本地 Riot Client API，读取当前登录账号，作为默认快照名。
- **可选锁定**：把 `PersistedSettings.json` 设为只读，适合让这台电脑上的所有账号共用一套配置。默认关闭，游戏内调整会正常保存。
- **命名快照**：重命名或复制快照，保留不同账号/不同位置的变体；切换就是选中快照并还原。删除快照：选中后在详情里点「删除」并确认；也可以打开「数据目录」→ `snapshots` 手动删除后重启。
- **安全分享**：导出时自动去掉账号 ID 和账号名；也可以导入别人发来的 `.lvs`。
- **自动切换**（后续）：登录账号变化时自动切换配置。

## 安全模型

- 只做文件读写。客户端运行时也可以写入（重启或下一局生效），客户端不会一直占用这些设置文件。
- 不注入进程、不读游戏内存、不操作对局。
- 每次还原前先备份当前文件，并报告具体改动。
- **三个设置文件是顺序写入，不是跨文件事务。** 写入窗口内崩溃或断电可能留下半更新状态。第一次写入前，备份目录会放一个标记；下次启动会提示并提供还原。备份目录同时保留原文件，供手动恢复。应用会在写入期间阻止关闭窗口，但无法阻止外部强杀。
- 硬件相关项默认保留目标机器的值。

## 状态

- [x] 仓库骨架与安全规则
- [x] INI/JSON 键级合并与差异报告
- [x] 快照容器与 manifest
- [x] 还原计划（dry-run）与备份/原子写
- [x] 国服安装识别与 CLI
- [x] Wails 桌面界面
- [x] 命名快照、重命名/复制、手动切换
- [x] 账号识别与可选只读锁定
- [x] 客户端运行时应用（重启后生效）
- [x] 无锁跨账号应用（已在游戏内验证）
- [x] 自动选中当前账号对应的快照
- [x] 覆盖前自动保存目标账号原设置
- [x] 可安全分享的导出/导入（剥离账号身份）
- [ ] 登录账号变化时自动切换

## 换号流程

1. 登录目标账号，打开 LoadoutVault；顶部会显示当前账号。
2. 选好快照，点「应用到当前账号」。
3. 重启客户端（或等下一局/重连）。设置会立即写入，没有只读锁，所以之后在游戏里继续调整也会正常保存。

客户端关闭时，按钮会变成「还原到本机」，立即写入。

已在国服实测：客户端运行时无锁写入，完整重启后仍然保留；跨账号也测过：艾欧尼亚的快照应用到战争学院账号，在训练模式里完整生效。详情页的锁定默认关闭；只有想让这台电脑上所有账号共用一套配置时才需要打开（打开后游戏内调整不会保存）。

## 构建

```bash
go test ./...

# 可选：图标与版本资源（需要 go-winres；生成的 .syso 不入库）
go install github.com/tc-hib/go-winres@latest
go generate ./...

# 桌面端（必须带 desktop,production 标签，否则 Wails 运行时立即退出）
go build -tags "desktop,production" -ldflags "-H windowsgui" -o LoadoutVault.exe .

# Windows 安装包（需要 Inno Setup 6）
iscc build/windows/LoadoutVault.iss

# 便携版
# 把 LoadoutVault.exe、docs/使用说明.txt、README.md、CHANGELOG.md、docs/changelog-archive.md 和 LICENSE 打进 zip

# CLI
go run ./cmd/lvault detect
```

## 文档

- [.lvs 快照格式（v1）](https://github.com/sunrise2471/loadout-vault/blob/main/docs/snapshot-format.md)
- [使用说明](https://github.com/sunrise2471/loadout-vault/blob/main/docs/%E4%BD%BF%E7%94%A8%E8%AF%B4%E6%98%8E.txt)（中英双语）
- [设置库部署](https://github.com/sunrise2471/loadout-vault/blob/main/docs/%E7%AB%99%E7%82%B9%E9%83%A8%E7%BD%B2.md)（维护者）

## 免责声明

LoadoutVault 不是 Riot Games 官方项目，不代表 Riot Games 或其关联人员的观点。Riot Games 及相关名称是 Riot Games, Inc. 的商标。Riot Games 没有认可或赞助本项目。

分路图标来自 Community Dragon 的 League of Legends 客户端素材，本地打包，权利归 Riot Games 所有，仅用于标识快照位置。

彩蛋图片（`assets/blg.jpg`）是 BLG 夺冠现场照，取自维护者自己的桌面壁纸；权利归摄影师与战队所有，仅作为本非商业项目的隐藏彩蛋打包，不提供再分发授权。

标题与品牌字使用的 Cinzel 字体按 SIL Open Font License 1.1 授权（见 `site/assets/OFL-Cinzel.txt`）；数字改用系统等宽字体。

## 许可证

MIT
