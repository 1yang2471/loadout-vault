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
- **Lock the local account settings**: keep `PersistedSettings.json` read-only so the
  game cannot replace a restored configuration on the next login.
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
- [ ] Automatic switching on account login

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
