package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReorderArgsMovesFlagsBeforePositional(t *testing.T) {
	got := reorderArgs([]string{"settings.lvs", "--dir", `D:\WeGameApps\英雄联盟`, "--yes"}, map[string]bool{"dir": true})
	want := []string{"--dir", `D:\WeGameApps\英雄联盟`, "--yes", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}

func TestReorderArgsKeepsEqualsForm(t *testing.T) {
	got := reorderArgs([]string{"settings.lvs", "--dir=C:\\Game"}, map[string]bool{"dir": true})
	want := []string{"--dir=C:\\Game", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}

func TestValidateDPI(t *testing.T) {
	for _, dpi := range []int{0, 1, 800, 32000} {
		if err := validateDPI(dpi); err != nil {
			t.Fatalf("validateDPI(%d) = %v; want nil", dpi, err)
		}
	}
	for _, dpi := range []int{-1, 32001, 99999} {
		if err := validateDPI(dpi); err == nil {
			t.Fatalf("validateDPI(%d) accepted an out-of-range value", dpi)
		}
	}
}

func TestCheckSnapshotOutputRefusesOverwriteWithoutForce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.lvs")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkSnapshotOutput(path, false); err == nil {
		t.Fatal("existing snapshot was not protected")
	}
	if err := checkSnapshotOutput(path, true); err != nil {
		t.Fatalf("--force did not allow overwrite: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "new.lvs")
	if err := checkSnapshotOutput(missing, false); err != nil {
		t.Fatalf("missing output rejected: %v", err)
	}
	if err := checkSnapshotOutput(t.TempDir(), false); err == nil {
		t.Fatal("directory output was accepted")
	}
}
