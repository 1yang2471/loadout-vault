package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestPendingRecoverySurfacesBrokenJournal(t *testing.T) {
	app, _ := newTestInstall(t)
	dir := filepath.Join(app.backupsDir(), "restore-20260101-000000-broken")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".applying.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := app.PendingRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Found || !info.Invalid || info.Error == "" {
		t.Fatalf("broken journal = %+v; want a visible invalid recovery", info)
	}
}

func TestPendingRecoveryPrefersValidJournalOverNewerBrokenOne(t *testing.T) {
	app, cfg := newTestInstall(t)
	valid := filepath.Join(app.backupsDir(), "restore-20260101-000000-valid")
	if err := os.MkdirAll(valid, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := `{"startedAt":"2026-01-01T00:00:00Z","configDir":` +
		strconv.Quote(cfg) +
		`,"files":[{"name":"game.cfg","perm":420}]}`
	if err := os.WriteFile(filepath.Join(valid, ".applying.json"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(valid, "game.cfg"), []byte("[General]\nGameMouseSpeed=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(app.backupsDir(), "restore-20260102-000000-broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, ".applying.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	info, err := app.PendingRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Found || info.Invalid || info.BackupDir != valid {
		t.Fatalf("pending = %+v; want the older valid recovery %s", info, valid)
	}
	if !info.NewerInvalid || info.NewerInvalidDir != broken || info.NewerInvalidError == "" {
		t.Fatalf("pending = %+v; want the newer broken journal surfaced", info)
	}
}

func TestRecoverBackupRefusesAnotherInstall(t *testing.T) {
	app, currentCfg := newTestInstall(t)
	otherInstall := filepath.Join(t.TempDir(), "Game", "Config")
	backup := filepath.Join(app.backupsDir(), "restore-20260101-000000-test")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := `{"startedAt":"2026-01-01T00:00:00Z","configDir":` +
		strconv.Quote(otherInstall) +
		`,"files":[{"name":"game.cfg","perm":420}]}`
	if err := os.WriteFile(filepath.Join(backup, ".applying.json"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "game.cfg"), []byte("[General]\nGameMouseSpeed=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := app.RecoverBackup(backup); err == nil {
		t.Fatal("RecoverBackup wrote a backup belonging to another install")
	}
	if got := string(mustRead(t, filepath.Join(currentCfg, "game.cfg"))); got != appGameCFG {
		t.Fatalf("current install changed:\n%s", got)
	}
}
