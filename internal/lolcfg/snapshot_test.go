package lolcfg

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestLoadSnapshotRejectsDuplicateManifest(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	path := filepath.Join(t.TempDir(), "dup.lvs")
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// Rewrite the archive with a second manifest.json entry.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "dup2.lvs")
	out, err := os.Create(f)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		w, err := zw.Create(zf.Name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	// Add a second manifest.json entry on top of the copied one.
	w2, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w2.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSnapshot(f); err == nil {
		t.Fatal("LoadSnapshot accepted a snapshot with a duplicate manifest.json")
	}
}

func TestLoadSnapshotRejectsMissingCoreFile(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	delete(s.Files, FileGameCFG)
	s.Manifest.Files = slices.DeleteFunc(s.Manifest.Files, func(m FileMeta) bool {
		return m.Name == FileGameCFG
	})
	path := filepath.Join(t.TempDir(), "nocore.lvs")
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := LoadSnapshot(path); err == nil {
		t.Fatal("LoadSnapshot accepted a snapshot without game.cfg")
	}
}

func TestCreateSnapshotRejectsBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(`{"files":[{"name":"Game.cfg","sec`))
	if _, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{}); err == nil {
		t.Fatal("CreateSnapshot accepted a half-written PersistedSettings.json")
	}
}

func TestCreateSnapshotRejectsEmptyOrBrokenCoreFiles(t *testing.T) {
	cases := []struct {
		name      string
		gameCFG   string
		persisted string
	}{
		{"empty game.cfg", "", targetPersisted},
		{"whitespace game.cfg", " \r\n\t", targetPersisted},
		{"game.cfg without section", "CfgVersion=16.23.840.6595\nGameMouseSpeed=7\n", targetPersisted},
		{"empty persisted", sourceGameCFG, ""},
		{"whitespace persisted", sourceGameCFG, "  \n"},
		{"persisted is null", sourceGameCFG, "null"},
		{"persisted is not an object", sourceGameCFG, `[1,2,3]`},
		{"persisted has trailing garbage", sourceGameCFG, targetPersisted + "x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, dir, FileGameCFG, []byte(tc.gameCFG))
			writeTestFile(t, dir, FilePersisted, []byte(tc.persisted))
			if _, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{}); err == nil {
				t.Fatal("CreateSnapshot accepted a broken core file")
			}
		})
	}
}

func TestCreateSnapshotRejectsEmptyInputINI(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FileInputINI, []byte(" \n"))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	if _, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{}); err == nil {
		t.Fatal("CreateSnapshot accepted an empty input.ini")
	}
}

func TestValidateCoreFilesAcceptsRealShape(t *testing.T) {
	files := map[string][]byte{
		// A BOM and CRLF are what the client writes; a section with a trailing
		// comment must still count.
		FileGameCFG:   []byte("\xEF\xBB\xBF[General] ; client\r\nCfgVersion=16.23.840.6595\r\n"),
		FileInputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		FilePersisted: []byte(targetPersisted),
	}
	if err := validateCoreFiles(files); err != nil {
		t.Fatalf("valid core files were rejected: %v", err)
	}
}

// rewriteSnapshotFile changes one file and keeps the manifest checksum/size in
// sync, so LoadSnapshot gets past the integrity checks and reaches validation.
func rewriteSnapshotFile(t *testing.T, s *Snapshot, name string, data []byte) {
	t.Helper()
	s.Files[name] = data
	sum := sha256.Sum256(data)
	for i := range s.Manifest.Files {
		if s.Manifest.Files[i].Name == name {
			s.Manifest.Files[i].SHA256 = hex.EncodeToString(sum[:])
			s.Manifest.Files[i].Size = int64(len(data))
			return
		}
	}
	t.Fatalf("manifest has no entry for %s", name)
}

func TestLoadSnapshotRejectsEmptyOrBrokenCoreFiles(t *testing.T) {
	cases := []struct {
		name string
		file string
		data []byte
	}{
		{"empty game.cfg", FileGameCFG, nil},
		{"game.cfg without section", FileGameCFG, []byte("CfgVersion=1\n")},
		{"empty persisted", FilePersisted, []byte(" \n")},
		{"persisted is not an object", FilePersisted, []byte("null")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
			writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
			s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
			if err != nil {
				t.Fatalf("CreateSnapshot: %v", err)
			}
			rewriteSnapshotFile(t, s, tc.file, tc.data)
			path := filepath.Join(t.TempDir(), "broken.lvs")
			if err := s.Save(path); err != nil {
				t.Fatalf("Save: %v", err)
			}
			if _, err := LoadSnapshot(path); err == nil {
				t.Fatal("LoadSnapshot accepted a broken core file")
			}
		})
	}
}

func TestSnapshotSaveCleansTempOnRenameFailure(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	target := filepath.Join(t.TempDir(), "occupied.lvs")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(target); err == nil {
		t.Fatal("Save succeeded when the target was a directory")
	}
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".loadoutvault-") {
			t.Fatalf("failed Save left temp file %q behind", e.Name())
		}
	}
}

func TestLoadManifestReadsOnlyMetadata(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, FileGameCFG, []byte(sourceGameCFG))
	writeTestFile(t, dir, FilePersisted, []byte(targetPersisted))
	s, err := CreateSnapshot(dir, "TENCENT", SnapshotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s.Manifest.Name = "只读清单"
	path := filepath.Join(t.TempDir(), "manifest.lvs")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	manifest, err := LoadManifest(path)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if manifest.Name != "只读清单" || manifest.CreatedAt.IsZero() {
		t.Fatalf("manifest = %+v", manifest)
	}

	// A corrupt archive must be reported, not silently skipped by the caller.
	broken := filepath.Join(t.TempDir(), "broken.lvs")
	if err := os.WriteFile(broken, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(broken); err == nil {
		t.Fatal("LoadManifest accepted a file that is not a zip")
	}
}
