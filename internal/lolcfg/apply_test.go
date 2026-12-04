package lolcfg

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func readFileSet(t *testing.T, dir string) FileSet {
	t.Helper()
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	return FileSet{GameCFG: read(FileGameCFG), InputINI: read(FileInputINI), Persisted: read(FilePersisted)}
}

func TestApplyPlanWritesBacksUpAndPreservesLock(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(targetGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	gamePath := filepath.Join(dir, FileGameCFG)
	if err := os.Chmod(gamePath, 0o444); err != nil {
		t.Fatal(err)
	}

	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[F1]\nevtUseItem7=[b]\n"),
		Persisted: []byte(sourcePersisted),
	}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}

	got, err := os.ReadFile(gamePath)
	if err != nil {
		t.Fatal(err)
	}
	ini, _ := ParseINI(got)
	if v, _ := ini.Get("General", "GameMouseSpeed"); v != "7" {
		t.Fatalf("GameMouseSpeed = %q; want 7", v)
	}
	if v, _ := ini.Get("General", "Height"); v != "1080" {
		t.Fatalf("Height = %q; want target 1080", v)
	}
	if v, _ := ini.Get("General", "CfgVersion"); v != "16.23.840.6595" {
		t.Fatalf("CfgVersion = %q; want target version", v)
	}
	if info, err := os.Stat(gamePath); err != nil || info.Mode().Perm()&0o200 != 0 {
		t.Fatalf("read-only lock was not preserved: mode=%v err=%v", info.Mode(), err)
	}

	backupData, err := os.ReadFile(filepath.Join(backup, FileGameCFG))
	if err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if !bytes.Equal(backupData, []byte(targetGameCFG)) {
		t.Fatal("backup does not contain the original file")
	}

	persistedData, err := os.ReadFile(filepath.Join(dir, FilePersisted))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := ParsePersisted(persistedData)
	if v, _ := p.Get("Input.ini", "GameEvents", "evtUseItem7"); v != "[b]" {
		t.Fatalf("evtUseItem7 = %q; want [b]", v)
	}
	if v, _ := p.Get("Game.cfg", "General", "TargetOnly"); v != "keep" {
		t.Fatalf("target-only setting was changed: %q", v)
	}
}

func TestApplyPlanAbortsWhenGuardFails(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(targetGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))

	source := FileSet{GameCFG: []byte(sourceGameCFG)}
	plan, err := BuildPlan(source, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup")
	_, err = ApplyPlan(plan, dir, ApplyOptions{
		BackupDir:    backup,
		EnsureClosed: func() error { return errors.New("client is running") },
	})
	if err == nil {
		t.Fatal("ApplyPlan ignored a failing guard")
	}
	got, _ := os.ReadFile(filepath.Join(dir, FileGameCFG))
	if !bytes.Equal(got, []byte(targetGameCFG)) {
		t.Fatal("guard failure still modified the target")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("guard failure still created a backup")
	}
}

func TestApplyPlanRefusesToOverwriteExistingBackup(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(targetGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	backup := t.TempDir()
	previous := []byte("an older backup that must survive")
	if err := os.WriteFile(filepath.Join(backup, FileGameCFG), previous, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := BuildPlan(FileSet{GameCFG: []byte(sourceGameCFG)}, readFileSet(t, dir), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyPlan(plan, dir, ApplyOptions{BackupDir: backup}); err == nil {
		t.Fatal("ApplyPlan overwrote an existing backup")
	}
	if got, _ := os.ReadFile(filepath.Join(backup, FileGameCFG)); !bytes.Equal(got, previous) {
		t.Fatal("older backup was replaced")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, FileGameCFG)); !bytes.Equal(got, []byte(targetGameCFG)) {
		t.Fatal("target was modified although the backup was refused")
	}
}

func TestJournalPermMasksAndFallsBack(t *testing.T) {
	cases := map[uint32]os.FileMode{
		0:      0o644,
		0o7777: 0o666,
		0o400:  0o400,
		0o600:  0o600,
		0o222:  0o644,
	}
	for raw, want := range cases {
		if got := journalPerm(raw); got != want {
			t.Fatalf("journalPerm(%#o) = %#o; want %#o", raw, got, want)
		}
	}
}

func TestApplyPlanRenamesJournalWhenItCannotBeRemoved(t *testing.T) {
	old := removeFile
	removeFile = func(string) error { return errors.New("journal is locked") }
	defer func() { removeFile = old }()

	dir := t.TempDir()
	writeFileSet(t, dir, recoveryOrigin())
	backup := filepath.Join(t.TempDir(), "backup")
	if _, err := ApplyPlan(planFor(t, dir, recoverySource()), dir, ApplyOptions{BackupDir: backup}); err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backup, applyJournalCompletedName)); err != nil {
		t.Fatalf("completed journal marker missing: %v", err)
	}
	if pending, err := DetectInterruptedApply(backup); err != nil || pending != nil {
		t.Fatalf("completed apply is still reported as interrupted: %+v %v", pending, err)
	}
}
