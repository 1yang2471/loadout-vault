# .lvs 快照格式（v1）

[English](snapshot-format.en.md) · 中文

桌面端（Go）与网站上传（Cloudflare Functions，JS）都读写这个格式。两份实现互不共享代码，
所以规则写在本文，并用 `site/files/*.lvs` 作为双方共用的黄金样例：
`go test ./internal/lolcfg` 与 `node --test tests/*.test.mjs` 都会读同一批文件。

## 容器

- 一个普通 ZIP 文件（扩展名 `.lvs`）。
- 条目：`manifest.json`（必须）、`game.cfg`（必须）、`PersistedSettings.json`（必须）、
  `input.ini`（可选）。其他条目一律不接受。
- 条目名不允许包含 `..`、不允许以 `/` 开头；不允许重名，`manifest.json` 只能出现一次。

## manifest.json

```json
{
  "formatVersion": 1,
  "name": "显示名",
  "accountId": "仅本地快照可有",
  "accountName": "仅本地快照可有",
  "createdAt": "2026-12-03T16:05:28.73Z",
  "region": "TENCENT",
  "platform": "HN1",
  "role": "中单",
  "kind": "pre-apply",
  "cfgVersion": "16.23.843.7614",
  "resolution": "1920x1080",
  "context": {
    "dpi": 800,
    "mouse": "G Pro X Superlight",
    "osPointerSpeed": 12,
    "osAccel": false,
    "desktop": { "width": 2560, "height": 1440, "refreshHz": 165, "scalePercent": 125 }
  },
  "files": [
    { "name": "game.cfg", "sha256": "<hex>", "size": 251 }
  ]
}
```

- `formatVersion` 必须为 `1`，其他值拒绝。
- `files` 必须恰好列出 ZIP 里的每个非 manifest 条目，`sha256` 与 `size` 必须匹配实际内容。
- `accountId` / `accountName` 是本地身份信息；**分享导出与上传到网站时必须移除**。
- `region` 是客户端家族：`TENCENT`（国服）或 `RIOT`（国际服），不是大区。
- `platform` 是账号所在服务器（Riot Client 的 `currentPlatformId`，如 `HN1`），用来区分艾欧尼亚和黑色玫瑰。
  格式为 `^[A-Z0-9_]{1,12}$`，上传时不符合的整字段丢弃；未知 ID 原样显示，不猜名字。
- `role` 是这份配置面向的位置，**自由文本**（≤12 字符），不强制枚举：玩家用自己的说法（中单/打野/辅助/ADC…）。
  上传时可用表单里的「常用位置」覆盖文件里的值，超长截断、控制字符剔除；为空时画廊显示「未分类」。
- `kind` 是**本地专用标记**，目前只有 `pre-apply`（应用前自动保存的回滚点）。分享导出、上传、导入都会清空它；
  网站按未知字段忽略，旧版本客户端也忽略。

## 手感档案 `context`（可选）

游戏内灵敏度是相对值：`55` 离开 DPI 就没有意义（400 DPI 的 55 和 1600 DPI 的 55 完全是两种手感）。
`context` 记录这个"分母"，外加桌面指针状态：

> **实测结论（2026-12-04，国服 16.23.843.7614）**：改游戏内鼠标速度、以及整个对局期间，
> Windows 指针设置都没有变化（`MouseSensitivity` 始终 12）。这说明游戏没有改写系统指针设置；
> **系统指针档位只影响桌面，不影响游戏内手感**——它是有用的环境信息，但不是手感链的一环。
> 系统指针是否参与游戏内瞄准没有单独做对照实验。

| 字段 | 含义 | 范围 | 来源 |
|---|---|---|---|
| `dpi` | 鼠标 DPI | 1–32000 | 手填 |
| `mouse` | 鼠标型号 | ≤40 字符 | 手填 |
| `osPointerSpeed` | Windows `MouseSensitivity` | 1–20（界面 11 档） | 自动读取 |
| `osAccel` | "提高指针精确度" | true/false | 自动读取 |
| `desktop.width` / `height` | 主显示器分辨率 | 640–10000 × 480–10000 | 自动读取 |
| `desktop.refreshHz` | 主显示器刷新率 | 20–1000 | 自动读取 |
| `desktop.scalePercent` | Windows DPI 缩放 | 50–500 | 自动读取 |

- **只做记录，永远不参与还原**：还原计划只由三个设置文件生成，`context` 不产生任何写入。
  下载者只会替换游戏内设置；DPI、鼠标、系统指针和显示环境需要用户自己在游戏外调整。
- 字段全部可选；缺省时整个 `context` 省略，旧快照与未填档案的快照保持原样。
- 上传时服务端会重新清洗：超范围的值**丢弃而不是拒绝**，型号截断到 40 字符。
- 浏览器界面按 11 档换算显示：`MouseSensitivity` 1,2,4,…,20 → 第 1…11 格。

## 校验规则（上传与导入都会执行）

| 规则 | 上限 |
|---|---|
| 条目数 | 64 |
| 单文件解压后 | 32 MB |
| 全部文件解压后合计 | 32 MB |
| 单次上传文件 | 24 MB（KV 单值上限 25 MB） |
| manifest 大小 | 256 KB |
| 名称长度 | 上传时截断到 40 个字符；导入保留原值 |

解压必须边读边计数，超过上限立即中止——不能先完整解压再检查，否则小体积的 deflate
炸弹会撑爆内存。

## 脱敏规则（分享导出 / 网站上传）

1. 只保留 `game.cfg`、`input.ini`、`PersistedSettings.json`。
2. 移除 `accountId`、`accountName`。
3. 名称处理：等于账号名 → `分享快照`；账号名至少 4 个字符 → 从名称中删除账号名；
   账号名过短无法可靠识别 → 整体替换为 `分享快照`；再过滤控制字符、截断到 40 字符。
   `accountId` 也会从名称中删除。
4. 重新计算 manifest 的 `files` 校验和。

## 编码细节

- `PersistedSettings.json` 重新编码时必须关闭 HTML 转义（`<` 不能变成 `\u003c`），
  并保持 4 空格缩进与字母序，与游戏客户端写出的文件一致。
- `game.cfg` / `input.ini` 是逐行保真的 INI 文本，保留原换行符（CRLF/LF）。
