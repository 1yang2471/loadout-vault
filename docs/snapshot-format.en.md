# .lvs snapshot format (v1)

English · [中文](snapshot-format.md)

The desktop app (Go) and the gallery upload (Cloudflare Functions, JavaScript) both
read and write this format. The two implementations share no code, so the rules live
in this document, and `site/files/*.lvs` are golden samples read by both test suites:
`go test ./internal/lolcfg` and `node --test tests/*.test.mjs`.

## Container

- A regular ZIP file with the `.lvs` extension.
- Entries: `manifest.json` (required), `game.cfg` (required),
  `PersistedSettings.json` (required), `input.ini` (optional). No other entries are
  accepted.
- Entry names must not contain `..` or start with `/`; duplicate names are rejected,
  and `manifest.json` may appear only once.

## manifest.json

```json
{
  "formatVersion": 1,
  "name": "Display name",
  "accountId": "local snapshots only",
  "accountName": "local snapshots only",
  "createdAt": "2026-12-03T16:05:28.73Z",
  "region": "TENCENT",
  "platform": "HN1",
  "role": "Mid",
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

- `formatVersion` must be `1`; any other value is rejected.
- `files` must list exactly every non-manifest entry in the ZIP; `sha256` and `size`
  must match the actual content.
- `accountId` / `accountName` are local identity fields; **they must be removed** when
  exporting a share or uploading to the gallery.
- `region` is the client family: `TENCENT` (CN) or `RIOT` (global) — not the server.
- `platform` is the account's server (`currentPlatformId` from the Riot Client, e.g.
  `HN1`), used to tell Ionia from Black Rose. The format is `^[A-Z0-9_]{1,12}$`;
  uploads drop the whole field when it does not match, and unknown IDs are displayed
  as-is instead of being guessed.
- `role` is the position this configuration is for, **free text** (≤12 characters),
  not a fixed enum: players use their own wording (Top/Jungle/Mid/ADC/Support…). The
  upload form may override the value from the file; overlong input is truncated and
  control characters are removed. The gallery shows “Unclassified” when empty.
- `kind` is a **local-only marker**, currently only `pre-apply` (the automatic
  rollback point saved before an apply). Share export, upload and import clear it;
  the gallery ignores unknown fields, as do older clients.

## Feel context `context` (optional)

In-game sensitivity is relative: `55` means nothing without a DPI denominator (55 at
400 DPI and 55 at 1600 DPI feel completely different). `context` records that
denominator plus the desktop pointer state:

> **Measured (2026-12-04, CN client 16.23.843.7614)**: while changing the in-game mouse
> speed and throughout a whole match, the Windows pointer settings never changed
> (`MouseSensitivity` stayed 12). This shows the game did not rewrite the system
> pointer setting; **the system pointer only affects the desktop, not in-game feel**
> — useful environment information, but not part of the feel chain. Whether the game
> reads the system pointer setting was not tested in a separate controlled run.

| Field | Meaning | Range | Source |
|---|---|---|---|
| `dpi` | Mouse DPI | 1–32000 | manual |
| `mouse` | Mouse model | ≤40 characters | manual |
| `osPointerSpeed` | Windows `MouseSensitivity` | 1–20 (11 notches in the UI) | auto-read |
| `osAccel` | “Enhance pointer precision” | true/false | auto-read |
| `desktop.width` / `height` | Primary display resolution | 640–10000 × 480–10000 | auto-read |
| `desktop.refreshHz` | Primary display refresh rate | 20–1000 | auto-read |
| `desktop.scalePercent` | Windows DPI scaling | 50–500 | auto-read |

- **Recorded only, never restored**: the restore plan is generated solely from the
  three settings files; `context` never produces a write. Downloaders only replace
  in-game settings — DPI, mouse, system pointer and display environment must be
  adjusted outside the game by the user.
- All fields are optional; when absent the whole `context` is omitted, so old
  snapshots and snapshots without a profile stay unchanged.
- The server re-sanitizes uploads: out-of-range values are **dropped, not rejected**;
  the mouse model is truncated to 40 characters.
- The browser UI maps `MouseSensitivity` 1,2,4,…,20 to notches 1…11.

## Validation rules (enforced on upload and import)

| Rule | Limit |
|---|---|
| Entries | 64 |
| Single file after decompression | 32 MB |
| All files after decompression | 32 MB |
| Upload size | 24 MB (Workers KV value limit is 25 MB) |
| manifest size | 256 KB |
| Name length | truncated to 40 characters on upload; import keeps the original |

Decompression must count while reading and abort as soon as a limit is crossed —
never fully decompress and then check, or a small deflate bomb will exhaust memory.

## Sanitization (share export / gallery upload)

1. Keep only `game.cfg`, `input.ini`, and `PersistedSettings.json`.
2. Remove `accountId` and `accountName`.
3. Name handling: equal to the account name → `分享快照` (shared snapshot); account
   name at least 4 characters → remove it from the name; account name too short to
   identify reliably → replace the whole name with `分享快照`; then strip control
   characters and truncate to 40 characters. `accountId` is removed from the name
   as well.
4. Recompute the checksums in the manifest's `files` list.

## Encoding details

- `PersistedSettings.json` must be re-encoded with HTML escaping off (`<` must not
  become `\u003c`), with 4-space indentation and alphabetical order, matching the
  files written by the game client.
- `game.cfg` / `input.ini` are line-preserving INI text; keep the original line
  endings (CRLF/LF).
