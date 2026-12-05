# LoadoutVault

**English** · [中文](README.zh-CN.md)

An unofficial settings snapshot & profile manager for League of Legends (CN client first).

LoadoutVault captures your in-game settings into a portable snapshot, previews every
change before writing, and restores them to another install or another account on the
same machine — without touching the game process, memory, or match state.

> An early-stage project, but the desktop app is usable today.

## Download & run

- **Installer** (`LoadoutVault-Setup.exe`) — per-user install (no admin), Start Menu
  shortcut, uninstall from Windows Settings. Download it from the
  [setting gallery](https://loadout-vault.pages.dev) (direct, recommended — no GitHub
  round-trip); [Releases](https://github.com/sunrise2471/loadout-vault/releases/latest)
  keeps the version history and checksums.
- **Portable** (`LoadoutVault-win64.zip`) — unzip and run `LoadoutVault.exe`; also on the
  gallery home page.

Requires Windows 10/11 x64 and the Microsoft Edge WebView2 runtime (preinstalled on
Windows 11). A bilingual quick-start guide is included as `使用说明.txt`.

## Setting gallery

Live at **https://loadout-vault.pages.dev** (Cloudflare Pages + Workers KV, free tier).

`site/` is the gallery frontend (static HTML/CSS/JS) plus Cloudflare Pages Functions for
upload/download, backed by Workers KV (`functions/`, `wrangler.toml`). Preview the static
part locally:

```bash
python -m http.server 8786 --directory site
# open http://127.0.0.1:8786
```

Access from mainland China can be unstable; this is a known trade-off of the free
Cloudflare deployment.

Uploads are validated and sanitized server-side (core files only, account identity
stripped, SHA-256 checked) before they are stored. Opening an uploaded snapshot
previews its game.cfg and input.ini keys before you download it. An upload returns a
one-time revoke code; the site stores only its SHA-256, and the code can delete that
public copy. The desktop client can upload directly and import a gallery link, so the
gallery can be used without manually moving files. Deployment steps live in
`docs/站点部署.md`. English server names in the gallery are display translations, not
official Riot names; samples are small demo fixtures, not full player configs.

## What it does

- **Snapshot** `game.cfg`, `input.ini`, and `PersistedSettings.json` into one portable file.
- **Preview** a key-level diff before restoring: what will be written, what is skipped,
  and which hardware-bound settings (resolution, window mode, vsync, frame cap) stay
  with the target machine.
- **Restore safely**: every restore saves a local pre-apply snapshot ("Rollback
  point") first, so one click can undo it; the raw files are backed up too, and an
  interrupted write is offered back on the next launch.
- **One-click rollback**: the apply result keeps the rollback point; roll back
  without leaving the app. A rollback itself saves the state it replaced.
- **Role tag**: snapshots can record a free-text position (上单/打野/中单/ADC/辅助 or
  your own wording); the gallery filters by it and shows the matching lane icon.
- **Feel context**: a snapshot can record the DPI, mouse model, Windows pointer
  state and desktop display (resolution, refresh rate, DPI scale). In-game
  sensitivity is relative, so DPI is the denominator; the desktop pointer is
  recorded as environment information (a 2026-12-04 measurement showed the game
  does not rewrite it). All of it is reference data — never written back to the
  client or the OS.
- **Bilingual UI**: the desktop app and the gallery switch between 中文 and English
  without a reload; the choice is remembered. The quick-start guide is bilingual
  too.
- **Update notice**: checks GitHub Releases at startup and shows a quiet link in the
  status bar when a newer build exists (no silent download or install).
- **Structure check**: after a game update, compare the current client structure
  with the last accepted baseline — added, removed, type-changed and file changes,
  with key names and types only, never values. Added or removed keys usually need
  no client update; renames, type changes or new core files may.
- **Account detection**: reads the logged-in Riot account from the local Riot Client
  API (read-only) and auto-selects that account's snapshot. The remembered last
  apply wins first; when there is no record and the account cannot be read, the app
  does not guess: no snapshot is selected until you pick one.
- **Optional lock**: make `PersistedSettings.json` read-only only if you want every
  account on this PC to share one configuration. Off by default, so in-game changes
  keep saving normally.
- **Named snapshots**: rename or duplicate a snapshot to keep variants for different
  accounts; switching is selecting a snapshot and restoring it. To delete one, open
  it and click Delete in the detail view (or remove its `.lvs` under `snapshots`
  and restart the app).
- **Share safely**: click Share to gallery to upload a sanitized copy without a
  file dialog; the gallery returns a share link and a one-time revoke code. Import
  a gallery link with Import from link, or export/import a `.lvs` offline. The
  account ID and name are stripped on both paths.
- **Profiles** (next): automatic switching when the logged-in account changes.

## Safety model

- Only file I/O. Writes are allowed while the client runs (the next restart or match
  picks them up); the client does not hold the settings files open.
- No process injection, no memory reads, no gameplay automation.
- Every restore saves a pre-apply snapshot (the rollback point) and raw copies of
  the current files first, then reports the exact changes.
- One click on the apply result rolls back to that point; the rollback saves the
  state it replaced, so it is not one-way. Rollback points are never fallback
  candidates for auto-selection (account match or newest) and are never uploaded;
  after a rollback the point is the remembered last apply and is selected.
- The gallery upload returns a one-time revoke code; the site stores only its hash.
- **The three settings files are written sequentially, not as one transaction.** A
  crash or power loss during the write window can leave them half-updated. Before
  the first write, the backup directory gets a marker; the next launch finds it and
  offers to put the original files back. The backup directory also keeps the
  originals for manual recovery. The app blocks closing during writes but cannot
  prevent an external kill.
- Hardware-bound keys default to the target machine's values.

## Status

- [x] Repository scaffold, safety rules
- [x] INI/JSON key-level merge with diff report
- [x] Snapshot container + manifest
- [x] Restore plan (dry-run) and apply with backup/atomic write
- [x] CN install detection and CLI
- [x] Wails desktop UI
- [x] Named snapshots, rename/duplicate, manual switching
- [x] Account detection and optional read-only lock
- [x] Apply while the client is running (takes effect on restart)
- [x] Cross-account apply without a lock (verified in-game)
- [x] Auto-select the snapshot matching the logged-in account
- [x] Always save a pre-apply rollback point, with one-click rollback
- [x] No guessing when the account is unknown; remembered last apply instead
- [x] Share-safe export and import (account identity stripped)
- [x] One-click gallery upload, link import and revoke code
- [ ] Automatic switching on account login

## Switching accounts

1. Log in to the target account. Open LoadoutVault; the current account is detected
   and shown in the top bar.
2. Select the snapshot you want and click Restore to this PC (it writes the local
   files the current account will adopt on the next restart).
3. Restart the client (or wait for the next match/reconnect). The settings are written
   immediately, with no read-only lock, so you can keep adjusting them in-game and
   they save normally. A rollback point was saved before the write; use the
   Roll back to pre-apply button if you change your mind.

The button is always Restore to this PC; it does not change with the client state.
If the client is running, the confirmation warns that its exit may flush
PersistedSettings.json back over the values just written; fully quitting first is
recommended.

Tested on the CN client: an unlocked write made while the client was running survived
a full restart, and the client re-saved it as its own setting. Cross-account was tested
too: an Ionia snapshot applied to an Institute of War account loaded completely in a practice
game. The optional lock in the detail view is off by default; turn it on only if you
want every account on this PC to use the same configuration (in-game changes will not
save while it is on).

## Build

```bash
go test ./...

# optional: icon + version resource (requires go-winres; generated .syso is ignored)
go install github.com/tc-hib/go-winres@latest
go generate ./...

# desktop app (the desktop,production tags are required; without them the
# Wails runtime exits immediately)
go build -tags "desktop,production" -ldflags "-H windowsgui" -o LoadoutVault.exe .

# Windows installer (requires Inno Setup 6)
iscc build/windows/LoadoutVault.iss

# portable zip
# zip LoadoutVault.exe, docs/使用说明.txt, README.md, CHANGELOG.md,
#     docs/changelog-archive.md and LICENSE together

# CLI
go run ./cmd/lvault detect
```

## Documentation

- [Snapshot format (.lvs) v1](https://github.com/sunrise2471/loadout-vault/blob/main/docs/snapshot-format.en.md)
- [Quick-start guide](https://github.com/sunrise2471/loadout-vault/blob/main/docs/%E4%BD%BF%E7%94%A8%E8%AF%B4%E6%98%8E.txt) (Chinese + English)
- [Gallery deployment](https://github.com/sunrise2471/loadout-vault/blob/main/docs/%E7%AB%99%E7%82%B9%E9%83%A8%E7%BD%B2.md) (Chinese; maintainer notes)

## Disclaimer

LoadoutVault isn't endorsed by Riot Games and doesn't reflect the views or opinions of
Riot Games or anyone officially involved in producing or managing Riot Games properties.
Riot Games and all associated properties are trademarks or registered trademarks of Riot
Games, Inc. Riot Games does not endorse or sponsor this project.

Lane icons are League of Legends client assets sourced from Community Dragon and bundled
locally; all rights remain with Riot Games. They are used only to identify a snapshot's
position.

The Cinzel typeface is licensed under the SIL Open Font License 1.1 (see
`site/assets/OFL-Cinzel.txt`). It is bundled for the wordmark and page titles
only; figures use the system mono stack.

The easter egg image (`assets/blg.jpg`) is a Bilibili Gaming championship
photograph taken from the maintainer's own desktop wallpaper. All rights remain
with the photographer and the team; it is bundled only as a hidden easter egg in
this non-commercial project and is not offered for reuse.

## License

MIT
