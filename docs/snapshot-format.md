# .lvs 快照格式（v1）

桌面端（Go）与网站上传（Cloudflare Functions，JS）都读写这个格式。两份实现互不共享代码，
所以规则写在本文，并用 `site/files/*.lvs` 作为双方共用的黄金样例：
`go test ./internal/lolcfg` 与 `node --test tests/` 都会读同一批文件。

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
  "cfgVersion": "16.23.843.7614",
  "resolution": "1920x1080",
  "files": [
    { "name": "game.cfg", "sha256": "<hex>", "size": 251 }
  ]
}
```

- `formatVersion` 必须为 `1`，其他值拒绝。
- `files` 必须恰好列出 ZIP 里的每个非 manifest 条目，`sha256` 与 `size` 必须匹配实际内容。
- `accountId` / `accountName` 是本地身份信息；**分享导出与网站上传播时必须移除**。

## 校验规则（上传与导入都会执行）

| 规则 | 上限 |
|---|---|
| 条目数 | 64 |
| 单文件解压后 | 32 MB |
| 全部文件解压后合计 | 32 MB |
| 单次上传文件 | 24 MB（KV 单值上限 25 MB） |
| manifest 大小 | 256 KB |
| 名称长度 | 40 个字符（超出截断） |

解压必须边读边计数，超过上限立即中止——不能先完整解压再检查，否则小体积的 deflate
炸弹会撑爆内存。

## 脱敏规则（分享导出 / 网站上传）

1. 只保留 `game.cfg`、`input.ini`、`PersistedSettings.json`。
2. 移除 `accountId`、`accountName`。
3. 名称处理：等于账号名 → `分享快照`；账号名至少 4 个字符 → 从名称中删除账号名；
   账号名过短无法可靠识别 → 整体替换为 `分享快照`；再过滤控制字符、截断到 40 字符。
4. 重新计算 manifest 的 `files` 校验和。

## 编码细节

- `PersistedSettings.json` 重新编码时必须关闭 HTML 转义（`<` 不能变成 `\u003c`），
  并保持 4 空格缩进与字母序，与游戏客户端写出的文件一致。
- `game.cfg` / `input.ini` 是逐行保真的 INI 文本，保留原换行符（CRLF/LF）。
