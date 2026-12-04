package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReorderArgsMovesFlagsBeforePositional(t *testing.T) {
	got, err := reorderArgs([]string{"settings.lvs", "--dir", `D:\WeGameApps\英雄联盟`, "--yes"}, map[string]bool{"dir": true})
	if err != nil {
		t.Fatalf("reorderArgs: %v", err)
	}
	want := []string{"--dir", `D:\WeGameApps\英雄联盟`, "--yes", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}

func TestReorderArgsKeepsEqualsForm(t *testing.T) {
	got, err := reorderArgs([]string{"settings.lvs", "--dir=C:\\Game"}, map[string]bool{"dir": true})
	if err != nil {
		t.Fatalf("reorderArgs: %v", err)
	}
	want := []string{"--dir=C:\\Game", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}

func TestReorderArgsRejectsAFlagAsAValue(t *testing.T) {
	valueFlags := map[string]bool{"dir": true, "out": true, "dpi": true, "backup": true, "mouse": true}
	cases := [][]string{
		{"snapshot", "--out", "--force"},
		{"--dir", "--yes", "settings.lvs"},
		{"--backup", "--yes", "settings.lvs"},
		{"snapshot", "--dpi", "--force"},
		{"snapshot", "--mouse", "-fps"},
	}
	for _, args := range cases {
		got, err := reorderArgs(args, valueFlags)
		if err == nil {
			t.Fatalf("reorderArgs(%v) accepted %q as a value and returned %v", args, args[1], got)
		}
		if !strings.Contains(err.Error(), args[1]) {
			t.Fatalf("reorderArgs(%v) error %q does not name the flag", args, err)
		}
	}
	// A lone "-" is a positional/value separator, not a flag.
	got, err := reorderArgs([]string{"--out", "-", "settings.lvs"}, valueFlags)
	if err != nil {
		t.Fatalf("reorderArgs: %v", err)
	}
	want := []string{"--out", "-", "settings.lvs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderArgs = %#v; want %#v", got, want)
	}
}

func TestReorderArgsAcceptsNegativeNumericValues(t *testing.T) {
	valueFlags := map[string]bool{"dir": true, "out": true, "dpi": true, "mouse": true}
	for _, dpi := range []string{"-1", "-800"} {
		got, err := reorderArgs([]string{"snapshot", "--dpi", dpi, "--force"}, valueFlags)
		if err != nil {
			t.Fatalf("reorderArgs(--dpi %s): %v", dpi, err)
		}
		want := []string{"--dpi", dpi, "--force", "snapshot"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("reorderArgs(--dpi %s) = %#v; want %#v", dpi, got, want)
		}
	}
	// The value is accepted by the reorder step so that the regular range
	// validation can report the problem.
	if err := validateDPI(-800); err == nil {
		t.Fatal("validateDPI(-800) accepted an out-of-range value")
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
