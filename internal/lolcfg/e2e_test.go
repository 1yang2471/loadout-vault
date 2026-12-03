package lolcfg

import (
	"os"
	"strings"
	"testing"
)

// TestApplyPlanRealConfigInvariant runs against a real config copy when the
// environment points at one. It is skipped in normal test runs.
//
//	LV_E2E_DIR=<Game/Config copy>
//	LV_E2E_SNAPSHOT=<snapshot.lvs>
//	LV_E2E_BACKUP=<empty backup dir>
func TestApplyPlanRealConfigInvariant(t *testing.T) {
	dir := os.Getenv("LV_E2E_DIR")
	snapPath := os.Getenv("LV_E2E_SNAPSHOT")
	backup := os.Getenv("LV_E2E_BACKUP")
	if dir == "" || snapPath == "" || backup == "" {
		t.Skip("set LV_E2E_DIR, LV_E2E_SNAPSHOT and LV_E2E_BACKUP to run")
	}

	snap, err := LoadSnapshot(snapPath)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	before := readFileSet(t, dir)
	source := FileSet{
		GameCFG:   snap.Files[FileGameCFG],
		InputINI:  snap.Files[FileInputINI],
		Persisted: snap.Files[FilePersisted],
	}
	plan, err := BuildPlan(source, before, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	result, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup})
	if err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}
	if len(result.Written) == 0 {
		t.Fatal("nothing was written")
	}

	after := readFileSet(t, dir)
	for _, c := range plan.Changes {
		got := settingValue(t, after, c)
		switch c.Action {
		case ActionUpdate, ActionAdd:
			if got != c.New {
				t.Fatalf("%s/%s/%s = %q; want %q (action %s)", c.File, c.Section, c.Key, got, c.New, c.Action)
			}
		case ActionKeepHardware, ActionKeepVersion:
			if got != c.Old {
				t.Fatalf("%s/%s/%s = %q; want kept %q (action %s)", c.File, c.Section, c.Key, got, c.Old, c.Action)
			}
		}
	}
	for _, path := range result.Backups {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("backup missing: %v", err)
		}
	}
}

func settingValue(t *testing.T, fs FileSet, c Change) string {
	t.Helper()
	if strings.HasPrefix(c.File, FilePersisted+":") {
		p, err := ParsePersisted(fs.Persisted)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := p.Get(strings.TrimPrefix(c.File, FilePersisted+":"), c.Section, c.Key)
		return v
	}
	var data []byte
	switch c.File {
	case FileGameCFG:
		data = fs.GameCFG
	case FileInputINI:
		data = fs.InputINI
	default:
		t.Fatalf("unknown file %q", c.File)
	}
	f, err := ParseINI(data)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := f.Get(c.Section, c.Key)
	return v
}
