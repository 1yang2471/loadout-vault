package main

import (
	"os"
	"path/filepath"
	"testing"

	"loadout-vault/internal/lolcfg"
)

func TestUpdateSnapshotMetaKeepsDesktopContext(t *testing.T) {
	app, cfg := newTestInstall(t)
	desktop := &lolcfg.DesktopContext{Width: 2560, Height: 1440, RefreshHz: 165, ScalePercent: 125}
	snap, err := lolcfg.CreateSnapshot(cfg, "TENCENT", lolcfg.SnapshotOptions{
		Context: &lolcfg.SnapshotContext{DPI: 800, Desktop: desktop},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(app.snapshotsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(app.snapshotsDir(), "desktop.lvs")
	if err := snap.Save(path); err != nil {
		t.Fatal(err)
	}

	updated, err := app.UpdateSnapshotMeta(path, SnapshotMeta{DPI: 1200, Role: "mid"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Desktop == nil || *updated.Desktop != *desktop {
		t.Fatalf("desktop = %+v; want %+v", updated.Desktop, desktop)
	}
	if updated.DPI != 1200 || updated.Role != "mid" {
		t.Fatalf("edited fields = dpi %d role %q", updated.DPI, updated.Role)
	}

	saved, err := lolcfg.LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Manifest.Context == nil || saved.Manifest.Context.Desktop == nil {
		t.Fatal("desktop reference is missing from the saved manifest")
	}
	if *saved.Manifest.Context.Desktop != *desktop {
		t.Fatalf("saved desktop = %+v; want %+v", saved.Manifest.Context.Desktop, desktop)
	}
}
