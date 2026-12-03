# LoadoutVault

An unofficial settings snapshot & profile manager for League of Legends (CN client first).

LoadoutVault captures your in-game settings into a portable snapshot, previews every
change before writing, and restores them to another install or another account on the
same machine — without touching the game process, memory, or match state.

> This is an early-stage project. The core library and CLI are under active development;
> the desktop UI comes next.

## What it does

- **Snapshot** `game.cfg`, `input.ini`, and `PersistedSettings.json` into one portable file.
- **Preview** a key-level diff before restoring: what will be written, what is skipped,
  and which hardware-bound settings (resolution, window mode, vsync, frame cap) stay
  with the target machine.
- **Restore safely**: automatic backup, atomic write, and read-only lock handling.
- **Account detection**: reads the logged-in Riot account from the local Riot Client
  API (read-only) and uses it as the default snapshot name.
- **Lock the local account settings**: keep `PersistedSettings.json` read-only so the
  game cannot replace a restored configuration on the next login. The restore dialog
  can set this in the same step.
- **Named snapshots**: rename or duplicate a snapshot to keep variants for different
  accounts; switching is selecting a snapshot and restoring it.
- **Profiles** (next): automatic switching when the logged-in account changes.

## Safety model

- Only file I/O, and only while the game client is closed.
- No process injection, no memory reads, no gameplay automation.
- Every restore backs up the current files first and reports the exact changes.
- Hardware-bound keys default to the target machine's values.

## Status

- [x] Repository scaffold, safety rules
- [x] INI/JSON key-level merge with diff report
- [x] Snapshot container + manifest
- [x] Restore plan (dry-run) and apply with backup/atomic write
- [x] CN install detection and CLI
- [x] Wails desktop UI
- [x] Named snapshots, rename/duplicate, manual switching
- [x] Account detection and optional lock-after-restore
- [x] Apply while the client is running (forced lock, next match/reconnect)
- [ ] Automatic switching on account login

## Switching accounts

1. Log in to the target account. Open LoadoutVault; the current account is detected
   and shown in the top bar.
2. Select the snapshot you want and click `应用到当前账号`.
3. Keep the forced lock. The file is written and locked immediately; the next match
   (or a reconnect/restart) uses it.

If the client is closed, the button becomes `还原到本机` and writes immediately; the
lock is optional in that mode.

The lock is what keeps the restored file from being replaced by the account's cloud
settings. With the lock on, every account on this PC sees the same configuration;
unlock it if you want the account's own cloud settings to win. Applying while the
client is running changes settings for the next match, not the one in progress.

## Build

```bash
go test ./...

# desktop app (the desktop,production tags are required; without them the
# Wails runtime exits immediately)
go build -tags "desktop,production" -ldflags "-H windowsgui" -o LoadoutVault.exe .

# CLI
go run ./cmd/lvault detect
```

## Disclaimer

LoadoutVault isn't endorsed by Riot Games and doesn't reflect the views or opinions of
Riot Games or anyone officially involved in producing or managing Riot Games properties.
Riot Games and all associated properties are trademarks or registered trademarks of Riot
Games, Inc. Riot Games does not endorse or sponsor this project.

## License

MIT
