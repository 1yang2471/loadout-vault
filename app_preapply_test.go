package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loadout-vault/internal/lolcfg"
)

// A rollback point is a normal snapshot with kind "pre-apply"; applying it
// must write the old values and create a new rollback point for the state it
// replaced, so a rollback is never one-way.
func TestApplyThenRollbackToPreApplySnapshot(t *testing.T) {
	app, cfg := newTestInstall(t)
	gamePath := filepath.Join(cfg, "game.cfg")

	original, err := app.CreateSnapshot("", "原始设置", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	changed := bytes.Replace([]byte(appGameCFG), []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=9"), 1)
	if err := os.WriteFile(gamePath, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := restoreWithPlan(t, app, original.Path, false, true)
	if err != nil {
		t.Fatalf("first Restore: %v", err)
	}
	if first.PreApply == "" {
		t.Fatal("first restore did not create a rollback point")
	}
	point, err := lolcfg.LoadSnapshot(first.PreApply)
	if err != nil {
		t.Fatalf("load rollback point: %v", err)
	}
	if point.Manifest.Kind != "pre-apply" {
		t.Fatalf("kind = %q; want pre-apply", point.Manifest.Kind)
	}
	if speed := snapshotGameSpeed(t, point); speed != "9" {
		t.Fatalf("rollback point speed = %q; want the target's 9", speed)
	}
	if speed := fileGameSpeed(t, gamePath); speed != "11" {
		t.Fatalf("after first restore speed = %q; want the snapshot's 11", speed)
	}

	// Roll back to the pre-apply state (speed 9). The rollback must itself
	// create a new rollback point holding the state it replaced (speed 11).
	second, err := restoreWithPlan(t, app, first.PreApply, false, true)
	if err != nil {
		t.Fatalf("rollback Restore: %v", err)
	}
	if second.PreApply == "" || second.PreApply == first.PreApply {
		t.Fatalf("rollback did not create a new point: %+v", second)
	}
	if speed := fileGameSpeed(t, gamePath); speed != "9" {
		t.Fatalf("after rollback speed = %q; want 9", speed)
	}
	point2, err := lolcfg.LoadSnapshot(second.PreApply)
	if err != nil {
		t.Fatalf("load second rollback point: %v", err)
	}
	if point2.Manifest.Kind != "pre-apply" {
		t.Fatalf("second kind = %q; want pre-apply", point2.Manifest.Kind)
	}
	if speed := snapshotGameSpeed(t, point2); speed != "11" {
		t.Fatalf("second rollback point speed = %q; want 11", speed)
	}

	// The last applied snapshot is now the rollback point, and the list marks
	// it so; the newer point is not mistaken for the last apply.
	if got := app.lastAppliedPath(); got == "" || !samePath(got, first.PreApply) {
		t.Fatalf("lastApplied = %q; want %q", got, first.PreApply)
	}
	list, err := app.ListSnapshots()
	if err != nil {
		t.Fatal(err)
	}
	var marked, pointCount int
	for _, snapshot := range list {
		if snapshot.LastApplied {
			marked++
			if !samePath(snapshot.Path, first.PreApply) {
				t.Fatalf("lastApplied marked %q; want %q", snapshot.Path, first.PreApply)
			}
		}
		if snapshot.Kind == "pre-apply" {
			pointCount++
		}
	}
	if marked != 1 || pointCount != 2 {
		t.Fatalf("lastApplied marks = %d, rollback points = %d; want 1 and 2", marked, pointCount)
	}
}

func TestRestoreDiscardsPreApplyWhenBackupDirFails(t *testing.T) {
	app, _ := newTestInstall(t)
	original, err := app.CreateSnapshot("", "原始设置", SnapshotMeta{})
	if err != nil {
		t.Fatal(err)
	}
	// Make the raw-backup directory impossible to create after the rollback
	// point has been saved: the apply stops before writing, so the point must
	// not be left behind as an orphan.
	if err := os.MkdirAll(app.appDataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.backupsDir(), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := app.Plan(original.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Restore(original.Path, false, true, plan.Token, "回滚点"); err == nil {
		t.Fatal("Restore succeeded with a file where the backup directory belongs")
	}
	list, err := app.ListSnapshots()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("snapshots = %d; want only the original (stray rollback point)", len(list))
	}
}

func snapshotGameSpeed(t *testing.T, snap *lolcfg.Snapshot) string {
	t.Helper()
	ini, err := lolcfg.ParseINI(snap.Files[lolcfg.FileGameCFG])
	if err != nil {
		t.Fatal(err)
	}
	speed, _ := ini.Get("General", "GameMouseSpeed")
	return speed
}

func fileGameSpeed(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ini, err := lolcfg.ParseINI(data)
	if err != nil {
		t.Fatal(err)
	}
	speed, _ := ini.Get("General", "GameMouseSpeed")
	return speed
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
