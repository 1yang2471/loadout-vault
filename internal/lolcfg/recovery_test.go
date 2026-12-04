package lolcfg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A crash can land between the three per-file steps of ApplyPlan: backup, then
// atomic write, for game.cfg, input.ini and PersistedSettings.json in that
// order. These tests rebuild every state that sequence can leave behind and
// check what the product can still do with it.

func recoveryOrigin() FileSet {
	return FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	}
}

func recoverySource() FileSet {
	return FileSet{
		GameCFG:   []byte(sourceGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[F1]\nevtUseItem7=[b]\n"),
		Persisted: []byte(sourcePersisted),
	}
}

func writeFileSet(t *testing.T, dir string, set FileSet) {
	t.Helper()
	for name, data := range map[string][]byte{
		FileGameCFG:   set.GameCFG,
		FileInputINI:  set.InputINI,
		FilePersisted: set.Persisted,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func setField(set FileSet, name string) []byte {
	switch name {
	case FileGameCFG:
		return set.GameCFG
	case FileInputINI:
		return set.InputINI
	default:
		return set.Persisted
	}
}

func sameFileSet(a, b FileSet) bool {
	return bytes.Equal(a.GameCFG, b.GameCFG) &&
		bytes.Equal(a.InputINI, b.InputINI) &&
		bytes.Equal(a.Persisted, b.Persisted)
}

func planFor(t *testing.T, dir string, source FileSet) *Plan {
	t.Helper()
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) == 0 {
		t.Fatal("fixture produced an empty plan")
	}
	return plan
}

// appliedSet runs a complete apply in a scratch copy and returns the bytes each
// touched file ends up with, so crash states can be rebuilt without guessing.
func appliedSet(t *testing.T) FileSet {
	t.Helper()
	full := t.TempDir()
	writeFileSet(t, full, recoveryOrigin())
	if _, err := ApplyPlan(planFor(t, full, recoverySource()), full, ApplyOptions{
		BackupDir: filepath.Join(t.TempDir(), "backup"),
	}); err != nil {
		t.Fatalf("complete apply: %v", err)
	}
	return readFileSet(t, full)
}

var applyOrder = []string{FileGameCFG, FileInputINI, FilePersisted}

// crashState rebuilds the directory a process killed before its k-th write
// leaves behind: the journal marker, k files written (each with its backup) and
// the rest untouched.
func crashState(t *testing.T, k int, after FileSet) (dir, backup string) {
	t.Helper()
	origin := recoveryOrigin()
	dir = t.TempDir()
	backup = filepath.Join(t.TempDir(), "backup")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := applyJournal{StartedAt: "2026-12-04T00:00:00Z", ConfigDir: dir}
	for _, name := range applyOrder {
		journal.Files = append(journal.Files, journalEntry{Name: name, Perm: 0o644})
	}
	data, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, applyJournalName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	writeFileSet(t, dir, origin)
	for i := 0; i < k; i++ {
		name := applyOrder[i]
		if err := os.WriteFile(filepath.Join(backup, name), setField(origin, name), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := writeFileAtomic(filepath.Join(dir, name), setField(after, name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, backup
}

func TestCrashStatesKeepTheOriginalSettingsRecoverable(t *testing.T) {
	after := appliedSet(t)
	origin := recoveryOrigin()

	for k := 0; k <= len(applyOrder); k++ {
		t.Run(fmt.Sprintf("wrote_%d", k), func(t *testing.T) {
			dir, backup := crashState(t, k, after)

			// Every file that reached disk has a byte-identical backup of what
			// was there before, so the player's original setup is never lost.
			for i := 0; i < k; i++ {
				got, err := os.ReadFile(filepath.Join(backup, applyOrder[i]))
				if err != nil {
					t.Fatalf("%s: backup missing after crash: %v", applyOrder[i], err)
				}
				if want := setField(origin, applyOrder[i]); !bytes.Equal(got, want) {
					t.Fatalf("%s: backup differs from the original file", applyOrder[i])
				}
			}
			// Restoring those backups by hand reproduces the original files.
			for i := 0; i < k; i++ {
				name := applyOrder[i]
				if err := os.WriteFile(filepath.Join(dir, name), setField(origin, name), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := readFileSet(t, dir); !sameFileSet(got, origin) {
				t.Fatal("restoring from backups did not reproduce the original files")
			}
		})
	}
}

func TestNextApplyCompletesAMixedState(t *testing.T) {
	after := appliedSet(t)

	// Killed after the first file: game.cfg is new, the other two are old.
	dir, _ := crashState(t, 1, after)
	plan := planFor(t, dir, recoverySource())
	if _, err := ApplyPlan(plan, dir, ApplyOptions{
		BackupDir: filepath.Join(t.TempDir(), "backup"),
	}); err != nil {
		t.Fatalf("apply on a mixed state failed: %v", err)
	}
	if got := readFileSet(t, dir); !sameFileSet(got, after) {
		t.Fatal("a second apply did not bring every file to the snapshot's values")
	}
	// The mixed state itself was overwritten, so the only copy of the true
	// original is the first crash's backup directory, which nothing points at.
}

func TestInterruptedApplyIsDetectableAndUndone(t *testing.T) {
	after := appliedSet(t)

	// Killed after the first two files: the directory still carries the journal.
	dir, backup := crashState(t, 2, after)
	pending, err := DetectInterruptedApply(backup)
	if err != nil {
		t.Fatal(err)
	}
	if pending == nil {
		t.Fatal("interrupted apply was not detected")
	}
	if len(pending.Files) != len(applyOrder) {
		t.Fatalf("journal lists %d files; want %d", len(pending.Files), len(applyOrder))
	}
	if pending.ConfigDir != dir {
		t.Fatalf("journal target = %q; want %q", pending.ConfigDir, dir)
	}

	written, err := RestoreBackup(backup, dir)
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if len(written) != 2 {
		t.Fatalf("restored %d files; want the 2 that reached disk", len(written))
	}
	if got := readFileSet(t, dir); !sameFileSet(got, recoveryOrigin()) {
		t.Fatal("restore did not bring back the pre-apply settings")
	}
	if pending, err := DetectInterruptedApply(backup); err != nil || pending != nil {
		t.Fatalf("journal survived a successful restore: %v %v", pending, err)
	}
}

func TestRestoreBackupRefusesAnotherInstall(t *testing.T) {
	after := appliedSet(t)
	_, backup := crashState(t, 1, after)
	other := t.TempDir()
	writeFileSet(t, other, recoveryOrigin())

	if _, err := RestoreBackup(backup, other); err == nil {
		t.Fatal("RestoreBackup wrote a CN backup into another install")
	}
	if got := readFileSet(t, other); !sameFileSet(got, recoveryOrigin()) {
		t.Fatal("the other install was modified before the target check")
	}
}

func TestCompletedApplyLeavesNoJournal(t *testing.T) {
	full := t.TempDir()
	writeFileSet(t, full, recoveryOrigin())
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(planFor(t, full, recoverySource()), full, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatal(err)
	}
	pending, err := DetectInterruptedApply(backup)
	if err != nil {
		t.Fatal(err)
	}
	if pending != nil {
		t.Fatalf("completed apply left a journal: %v", pending.Files)
	}
}

func TestRestoreBackupWithNoFilesWritten(t *testing.T) {
	// A crash between the journal and the first backup leaves k=0: the journal
	// exists, but there is nothing to restore. Recovery must still finish and
	// clear the marker instead of reporting a permanent pending state.
	dir, backup := crashState(t, 0, appliedSet(t))
	written, err := RestoreBackup(backup, dir)
	if err != nil {
		t.Fatalf("RestoreBackup(k=0): %v", err)
	}
	if len(written) != 0 {
		t.Fatalf("RestoreBackup(k=0) wrote %v", written)
	}
	if got := readFileSet(t, dir); !sameFileSet(got, recoveryOrigin()) {
		t.Fatal("k=0 recovery changed the untouched files")
	}
	if pending, err := DetectInterruptedApply(backup); err != nil || pending != nil {
		t.Fatalf("k=0 journal survived recovery: %+v %v", pending, err)
	}
}

func TestFailedApplyLeavesNoJournalWhenNothingWasWritten(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, recoveryOrigin())
	backup := filepath.Join(t.TempDir(), "backup")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	// A backup from an earlier run blocks the whole apply before any write.
	if err := os.WriteFile(filepath.Join(backup, FileGameCFG), []byte("older"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(planFor(t, dir, recoverySource()), dir, ApplyOptions{BackupDir: backup}); err == nil {
		t.Fatal("apply did not refuse an occupied backup directory")
	}
	if got := readFileSet(t, dir); !sameFileSet(got, recoveryOrigin()) {
		t.Fatal("refused apply modified the target files")
	}
	if pending, err := DetectInterruptedApply(backup); err != nil || pending != nil {
		t.Fatalf("refused apply wrote a journal: %v %v", pending, err)
	}
}

func TestRestoreBackupRefusesTruncatedBackup(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, recoveryOrigin())
	backup := filepath.Join(t.TempDir(), "backup")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	orig := recoveryOrigin().GameCFG
	journal := applyJournal{
		StartedAt: "2026-12-05T00:00:00Z",
		ConfigDir: dir,
		Files: []journalEntry{{
			Name:   FileGameCFG,
			Perm:   0o644,
			Size:   int64(len(orig)),
			SHA256: sha256Hex(orig),
		}},
	}
	data, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, applyJournalName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, FileGameCFG), orig[:len(orig)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreBackup(backup, dir); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("RestoreBackup accepted a truncated backup: %v", err)
	}
	if got := readFileSet(t, dir); !sameFileSet(got, recoveryOrigin()) {
		t.Fatal("refused recovery modified the target files")
	}
}

func TestRestoreBackupVerifiesAllBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	writeFileSet(t, dir, recoveryOrigin())
	backup := filepath.Join(t.TempDir(), "backup")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	origin := recoveryOrigin()
	journal := applyJournal{
		StartedAt: "2026-12-05T00:00:00Z",
		ConfigDir: dir,
		Files: []journalEntry{
			{Name: FileGameCFG, Perm: 0o644, Size: int64(len(origin.GameCFG)), SHA256: sha256Hex(origin.GameCFG)},
			{Name: FileInputINI, Perm: 0o644, Size: int64(len(origin.InputINI)), SHA256: sha256Hex(origin.InputINI)},
		},
	}
	data, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, applyJournalName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, FileGameCFG), origin.GameCFG, 0o644); err != nil {
		t.Fatal(err)
	}
	// The second backup is short: the first file must not be written at all.
	if err := os.WriteFile(filepath.Join(backup, FileInputINI), origin.InputINI[:2], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreBackup(backup, dir); err == nil {
		t.Fatal("RestoreBackup accepted a corrupt second backup")
	}
	if got := readFileSet(t, dir); !sameFileSet(got, recoveryOrigin()) {
		t.Fatal("partial recovery wrote the first file before detecting the corrupt second")
	}
}
