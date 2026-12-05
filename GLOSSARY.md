# LoadoutVault

一个本地优先的英雄联盟设置快照工具：本机负责创建、预览、应用与回滚；公开设置库只负责上传与下载。

## Language

**快照 (snapshot)**:
A local `.lvs` file containing the three game settings files and their metadata.
_Avoid_: 配置, 存档, profile

**设置 (settings)**:
The in-game values stored in `game.cfg`, `input.ini` and `PersistedSettings.json`.
_Avoid_: 快照 (the container)

**配置 (config)**:
A snapshot as presented by the gallery. A display word, not a different artifact.
_Avoid_: 配置 for the local file

**设置库 (gallery)**:
The public website that lists, uploads and downloads snapshots. It never edits or applies settings.
_Avoid_: 编辑器, 云端, 在线还原

**上传 (upload)**:
Sending a snapshot from the local machine to the gallery. The gallery re-validates it and strips account identity.
_Avoid_: 同步, 发布

**分享到设置库 (share to gallery)**:
The client action that uploads a sanitized copy of the selected snapshot without a file dialog.
_Avoid_: 导出 (that is the offline file action)

**撤回码 (revoke token)**:
A secret returned when a snapshot is uploaded; it lets the uploader delete the public copy. The gallery stores only its hash.
_Avoid_: 密码, 删除链接

**下载 (download)**:
Retrieving a snapshot from the gallery to the local machine. Applying it is a separate local action.
_Avoid_: 应用 (as a synonym for download)

**链接导入 (link import)**:
Pasting a gallery link into the client to fetch, validate and save a snapshot. The link must point at the gallery; the client is not a general URL downloader.
_Avoid_: 在线应用

**本地操作 (local operations)**:
Creating, previewing, applying, backing up and rolling back snapshots on this machine. None of it happens online.
_Avoid_: 云端还原, 在线应用

**应用 (apply)**:
Writing a snapshot's keys into the current install's settings files.
_Avoid_: 还原 (when the source is another account's snapshot)

**还原 (restore)**:
Putting the local files back to a previous state, from an apply-backup or a pre-apply snapshot.
_Avoid_: 应用 (as a synonym)

**写入备份 (write backup)**:
The raw copies of the three files saved before an apply. Recovery data, not a named snapshot.
_Avoid_: 备份 alone (ambiguous with snapshot)

**应用前快照 (pre-apply snapshot)**:
A named snapshot saved automatically before an apply, used as the rollback point.
_Avoid_: 自动备份

**回滚点 (rollback point)**:
The user-facing name and badge for a pre-apply snapshot in the local library. It is never a fallback candidate for auto-selection (account match or newest); it can still be the preferred selection when it is the remembered last apply, because that is the state currently on disk.
_Avoid_: 备份目录

**上次应用 (last applied)**:
The snapshot most recently applied on this machine, recorded in local state and preferred when the app starts.
_Avoid_: 当前快照 (may be a rollback point)

**回滚 (rollback)**:
Restoring the pre-apply state after an apply.
_Avoid_: 撤销 (UI label may use it; the domain term is 回滚)

**目标账号 (target account)**:
The account currently logged in on this machine. It may be unknown; the app must not guess.
_Avoid_: 当前账号 when referring to the snapshot source

**本机 (this PC)**:
The local Windows install and its config directory; the write target.
_Avoid_: 当前账号 (a different thing)

**档案 (profile)**:
The optional reference metadata attached to a snapshot: role, DPI, mouse, pointer and desktop. Never applied.
_Avoid_: 档案 for the snapshot itself

**位置 (role)**:
A free-text lane label inside the profile; not a fixed enum.
_Avoid_: 分路 (when implying a fixed list)

**区服 (region)**:
The client family: TENCENT or RIOT.
_Avoid_: 大区

**大区 (platform)**:
The server id, e.g. `HN1` (艾欧尼亚). Display names are labels, not official Riot names.
_Avoid_: 区服

**示例 (sample)**:
A bundled demo snapshot in the gallery, not a player upload. It may contain only a subset of keys.
_Avoid_: 玩家分享

**结构检查 (schema check)**:
A comparison of section/key names and types against a baseline; it never reads or writes values.
_Avoid_: 设置对比

**锁定 (lock)**:
Making `PersistedSettings.json` read-only so the game cannot save over the files; off by default.
_Avoid_: 只读模式 (UI label is 锁定设置)