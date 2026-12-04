package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loadout-vault/internal/lockfile"
)

func TestRestoreRequiresMatchingPlanToken(t *testing.T) {
	app, cfg := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	gamePath := filepath.Join(cfg, "game.cfg")
	data := bytes.Replace([]byte(appGameCFG), []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=1"), 1)
	if err := os.WriteFile(gamePath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := app.Plan(snap.Path, false)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if plan.Token == "" {
		t.Fatal("Plan did not return a token")
	}
	if _, err := app.Restore(snap.Path, false, true, ""); err == nil || !strings.Contains(err.Error(), "缺少计划标识") {
		t.Fatalf("Restore with an empty token = %v; want the missing-token error", err)
	}

	// Change the target after the preview: the old token must be refused and
	// the target must stay exactly as it was.
	changed := bytes.Replace(data, []byte("GameMouseSpeed=1"), []byte("GameMouseSpeed=2"), 1)
	if err := os.WriteFile(gamePath, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Restore(snap.Path, false, true, plan.Token); err == nil || !strings.Contains(err.Error(), "发生了变化") {
		t.Fatalf("Restore with a stale token = %v; want the changed-inputs error", err)
	}
	if got := mustRead(t, gamePath); !bytes.Equal(got, changed) {
		t.Fatal("a stale restore wrote the target")
	}
	list, err := app.ListSnapshots()
	if err != nil || len(list) != 1 {
		t.Fatalf("stale token created an auto-backup: %d snapshots, %v", len(list), err)
	}

	// A fresh preview produces a new token and succeeds.
	fresh, err := app.Plan(snap.Path, false)
	if err != nil {
		t.Fatalf("Plan after the change: %v", err)
	}
	if fresh.Token == plan.Token {
		t.Fatal("token did not change with the target file")
	}
	result, err := app.Restore(snap.Path, false, true, fresh.Token)
	if err != nil {
		t.Fatalf("Restore with a fresh token: %v", err)
	}
	if len(result.Written) == 0 {
		t.Fatal("Restore with a fresh token wrote nothing")
	}
	if got := mustRead(t, gamePath); !bytes.Contains(got, []byte("GameMouseSpeed=11")) {
		t.Fatal("Restore with a fresh token did not apply the snapshot value")
	}
}

func TestRestoreRefusesWhileAnotherProcessHoldsTheLock(t *testing.T) {
	app, cfg := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	gamePath := filepath.Join(cfg, "game.cfg")
	changed := bytes.Replace([]byte(appGameCFG), []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=1"), 1)
	if err := os.WriteFile(gamePath, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := app.Plan(snap.Path, false)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	path, err := lockfile.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	lock, err := lockfile.Acquire(path)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	before := mustRead(t, gamePath)
	if _, err := app.Restore(snap.Path, false, true, plan.Token); err == nil || !strings.Contains(err.Error(), "另一个") {
		t.Fatalf("Restore with a held lock = %v; want the busy error", err)
	}
	if got := mustRead(t, gamePath); !bytes.Equal(got, before) {
		t.Fatal("Restore wrote the target while another process held the lock")
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := app.Restore(snap.Path, false, true, plan.Token); err != nil {
		t.Fatalf("Restore after Release: %v", err)
	}
	if got := mustRead(t, gamePath); !bytes.Contains(got, []byte("GameMouseSpeed=11")) {
		t.Fatal("Restore after Release did not apply the snapshot")
	}
}
