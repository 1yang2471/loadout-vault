package lolcfg

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCreateSnapshotCapturesCoreFilesOnly(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte("[GameEvents]\nevtSysMenu=[Esc]\n"))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	writeTestFile(t, dir, "LeagueClientSettings.yaml", []byte("accountId: 123\n"))

	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if len(s.Files) != 3 {
		t.Fatalf("captured %d files; want 3: %v", len(s.Files), s.Files)
	}
	if _, ok := s.Files["LeagueClientSettings.yaml"]; ok {
		t.Fatal("client settings (contains accountId) must never enter a snapshot")
	}
	if s.Manifest.CfgVersion != "16.23.840.6595" {
		t.Fatalf("CfgVersion = %q", s.Manifest.CfgVersion)
	}
	if s.Manifest.Resolution != "2560x1440" {
		t.Fatalf("Resolution = %q", s.Manifest.Resolution)
	}
	if s.Manifest.Region != "TENCENT" {
		t.Fatalf("Region = %q", s.Manifest.Region)
	}
}

func TestSnapshotSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))

	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	path := filepath.Join(t.TempDir(), "settings.lvs")
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := LoadSnapshot(path)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	for name, want := range s.Files {
		if !bytes.Equal(loaded.Files[name], want) {
			t.Fatalf("%s changed across save/load", name)
		}
	}
	if loaded.Manifest.CfgVersion != s.Manifest.CfgVersion {
		t.Fatal("manifest changed across save/load")
	}
}

func TestSnapshotSaveOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	path := filepath.Join(t.TempDir(), "settings.lvs")
	if err := s.Save(path); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	s.Manifest.Name = "训练配置"
	if err := s.Save(path); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	loaded, err := LoadSnapshot(path)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	if loaded.Manifest.Name != "训练配置" {
		t.Fatalf("Name = %q; want 训练配置", loaded.Manifest.Name)
	}
}

func TestLoadSnapshotRejectsOversized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.lvs")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("game.cfg")
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1<<20)
	for i := 0; i < 33; i++ {
		if _, err := w.Write(buf); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSnapshot(path); err == nil {
		t.Fatal("LoadSnapshot accepted an oversized snapshot")
	}
}

func TestLoadSnapshotRejectsTamperedFile(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	s.Files[FileGameCFG] = []byte("tampered")
	path := filepath.Join(t.TempDir(), "tampered.lvs")
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := LoadSnapshot(path); err == nil {
		t.Fatal("LoadSnapshot accepted a file whose checksum does not match the manifest")
	}
}

func TestLoadSnapshotRejectsNewerFormat(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	s.Manifest.FormatVersion = snapshotFormatVersion + 1
	path := filepath.Join(t.TempDir(), "future.lvs")
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := LoadSnapshot(path); err == nil {
		t.Fatal("LoadSnapshot accepted an unknown future snapshot format")
	}
}
