package lolcfg

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// A snapshot carries an optional "feel context": the numbers that make the
// in-game sensitivity meaningful on another machine. It is metadata only and
// must never take part in a restore.

func TestSnapshotContextSurvivesSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(sourcePersisted))

	accel := false
	ctx := &SnapshotContext{DPI: 800, Mouse: "Logitech G Pro X", OSPointerSpeed: 12, OSAccel: &accel}
	snap, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{Context: ctx})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ctx.lvs")
	if err := snap.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Context == nil {
		t.Fatal("context was dropped")
	}
	got := *loaded.Manifest.Context
	if got.DPI != 800 || got.Mouse != "Logitech G Pro X" || got.OSPointerSpeed != 12 || got.OSAccel == nil || *got.OSAccel {
		t.Fatalf("context = %+v", got)
	}
}

func TestSnapshotWithoutContextStaysBackwardCompatible(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(sourcePersisted))

	snap, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "plain.lvs")
	if err := snap.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Context != nil {
		t.Fatalf("empty context should be omitted, got %+v", loaded.Manifest.Context)
	}
}

func TestContextIsNotPartOfTheRestorePlan(t *testing.T) {
	// The context lives in the manifest only; the files a plan is built from
	// are the three settings files, so a different context cannot change a plan.
	base := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(sourcePersisted),
	}
	target := FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	}
	plan, err := BuildPlan(base, target, Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(sourcePersisted))
	accel := true
	snap, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{Context: &SnapshotContext{DPI: 1600, OSAccel: &accel}})
	if err != nil {
		t.Fatal(err)
	}
	fromSnapshot, err := BuildPlan(snap.FileSet(), target, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != len(fromSnapshot.Changes) {
		t.Fatalf("context changed the plan: %d vs %d changes", len(plan.Changes), len(fromSnapshot.Changes))
	}
}

func TestContextJSONUsesStableFieldNames(t *testing.T) {
	accel := true
	data, err := json.Marshal(SnapshotContext{
		DPI:            800,
		Mouse:          "X",
		OSPointerSpeed: 10,
		OSAccel:        &accel,
		Desktop:        &DesktopContext{Width: 2560, Height: 1440, RefreshHz: 165, ScalePercent: 125},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"dpi":800,"mouse":"X","osPointerSpeed":10,"osAccel":true,"desktop":{"width":2560,"height":1440,"refreshHz":165,"scalePercent":125}}`
	if string(data) != want {
		t.Fatalf("json = %s; want %s", data, want)
	}
}

func TestSnapshotContextEmpty(t *testing.T) {
	if !(SnapshotContext{}).Empty() {
		t.Fatal("zero context should be empty")
	}
	if (SnapshotContext{DPI: 800}).Empty() {
		t.Fatal("context with DPI should not be empty")
	}
	if (SnapshotContext{Desktop: &DesktopContext{Width: 1920, Height: 1080}}).Empty() {
		t.Fatal("context with a desktop reference should not be empty")
	}
}
