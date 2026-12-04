package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteSnapshot(t *testing.T) {
	app, _ := newTestInstall(t)
	info, err := app.CreateSnapshot("", "delete me", SnapshotMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(info.Path); err != nil {
		t.Fatal(err)
	}
	if err := app.DeleteSnapshot(info.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(info.Path); !os.IsNotExist(err) {
		t.Fatalf("snapshot still exists: %v", err)
	}
	if err := app.DeleteSnapshot(info.Path); err == nil {
		t.Fatal("deleting a missing snapshot should fail")
	}
	outside := filepath.Join(t.TempDir(), "outside.lvs")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.DeleteSnapshot(outside); err == nil {
		t.Fatal("deleting a file outside the snapshot folder should fail")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file was removed: %v", err)
	}
}
