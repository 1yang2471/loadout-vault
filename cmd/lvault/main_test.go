package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"loadout-vault/internal/lolcfg"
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

func TestPrintSchemaShowsCounts(t *testing.T) {
	schema := &lolcfg.Schema{
		Version: "16.23.843.7614",
		Hash:    "abc123",
		Files: []lolcfg.SchemaFile{
			{
				Name: lolcfg.FileGameCFG,
				Sections: []lolcfg.SchemaSection{
					{Name: "General", Keys: []lolcfg.SchemaKey{
						{Name: "Height", Type: "string"},
						{Name: "Width", Type: "string"},
					}},
				},
			},
		},
	}
	var buf bytes.Buffer
	printSchema(&buf, `C:\Game\Config`, schema)
	out := buf.String()
	for _, want := range []string{
		`config:   C:\Game\Config`,
		"version:  16.23.843.7614",
		"hash:     abc123",
		"files:    1",
		"sections: 1",
		"keys:     2",
		"game.cfg",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("printSchema output missing %q:\n%s", want, out)
		}
	}
}

func TestPrintSchemaDiffShowsChanges(t *testing.T) {
	diff := lolcfg.SchemaDiff{
		OldVersion: "16.23.1",
		NewVersion: "16.23.2",
		Added: []lolcfg.SchemaChange{
			{File: lolcfg.FileGameCFG, Section: "General", Key: "NewKey", NewType: "string"},
		},
		Removed: []lolcfg.SchemaChange{
			{File: lolcfg.FileInputINI, Section: "GameEvents", Key: "OldKey", OldType: "string"},
		},
		TypeChanged: []lolcfg.SchemaChange{
			{File: lolcfg.FilePersisted, Group: "Game.cfg", Section: "General", Key: "S", OldType: "bool", NewType: "string"},
		},
		AddedFiles:   []string{"extra.cfg"},
		RemovedFiles: []string{"input.ini"},
	}
	var buf bytes.Buffer
	printSchemaDiff(&buf, diff)
	out := buf.String()
	for _, want := range []string{
		"version:     16.23.1 -> 16.23.2",
		"added:       1",
		"removed:     1",
		"typeChanged: 1",
		"file added:   extra.cfg",
		"file removed: input.ini",
		"+ game.cfg General.NewKey (string)",
		"- input.ini GameEvents.OldKey (string)",
		"~ PersistedSettings.json:Game.cfg General.S (bool -> string)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("printSchemaDiff output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "more changes not shown") {
		t.Fatalf("small diff was truncated:\n%s", out)
	}
}

func TestPrintSchemaDiffTruncatesAt200(t *testing.T) {
	diff := lolcfg.SchemaDiff{
		OldVersion: "1",
		NewVersion: "2",
		Added:      make([]lolcfg.SchemaChange, 250),
	}
	for i := range diff.Added {
		diff.Added[i] = lolcfg.SchemaChange{
			File:    lolcfg.FileGameCFG,
			Section: "General",
			Key:     fmt.Sprintf("K%03d", i),
			NewType: "string",
		}
	}
	var buf bytes.Buffer
	printSchemaDiff(&buf, diff)
	out := buf.String()
	if got := strings.Count(out, "\n+ "); got != maxSchemaDiffChanges {
		t.Fatalf("printed %d change lines; want %d", got, maxSchemaDiffChanges)
	}
	if !strings.Contains(out, "50 more changes not shown") {
		t.Fatalf("truncation note missing:\n%s", out)
	}
}

func TestPrintSchemaDiffEmpty(t *testing.T) {
	var buf bytes.Buffer
	printSchemaDiff(&buf, lolcfg.SchemaDiff{})
	out := buf.String()
	if !strings.Contains(out, "version:     (unknown) -> (unknown)") {
		t.Fatalf("empty diff version line wrong:\n%s", out)
	}
	if !strings.Contains(out, "added:       0") || !strings.Contains(out, "typeChanged: 0") {
		t.Fatalf("empty diff counts wrong:\n%s", out)
	}
	if strings.Contains(out, "more changes not shown") {
		t.Fatalf("empty diff reported truncation:\n%s", out)
	}
}
