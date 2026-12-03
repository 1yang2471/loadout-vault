package lolcfg

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSetLockedTogglesReadOnlyAndKeepsContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FilePersisted)
	content := []byte("{\"files\": []}\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	if locked, err := IsLocked(dir); err != nil || locked {
		t.Fatalf("IsLocked = %v, %v; want false, nil", locked, err)
	}
	if err := SetLocked(dir, true); err != nil {
		t.Fatalf("SetLocked(true): %v", err)
	}
	if locked, err := IsLocked(dir); err != nil || !locked {
		t.Fatalf("IsLocked = %v, %v; want true, nil", locked, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatal("locking changed the file contents")
	}
	if err := SetLocked(dir, false); err != nil {
		t.Fatalf("SetLocked(false): %v", err)
	}
	if locked, err := IsLocked(dir); err != nil || locked {
		t.Fatalf("IsLocked = %v, %v; want false, nil", locked, err)
	}
}

func TestSetLockedMissingFile(t *testing.T) {
	if err := SetLocked(t.TempDir(), true); err == nil {
		t.Fatal("SetLocked accepted a missing PersistedSettings.json")
	}
}
