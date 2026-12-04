package main

import (
	"testing"

	"loadout-vault/internal/lolcfg"
)

func TestUpdateSnapshotMetaKeepsDesktopContext(t *testing.T) {
	app, _ := newTestInstall(t)
	info, err := app.CreateSnapshot("", "desktop context", SnapshotMeta{DPI: 800})
	if err != nil {
		t.Fatal(err)
	}
	if info.Desktop == nil {
		t.Skip("no display information available")
	}
	updated, err := app.UpdateSnapshotMeta(info.Path, SnapshotMeta{DPI: 1200, Role: "mid"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Desktop == nil {
		t.Fatal("editing the feel profile dropped the desktop reference")
	}
	snap, err := lolcfg.LoadSnapshot(info.Path)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Manifest.Context == nil || snap.Manifest.Context.Desktop == nil {
		t.Fatal("desktop reference is missing from the saved manifest")
	}
}
