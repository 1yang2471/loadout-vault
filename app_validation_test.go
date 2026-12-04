package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"loadout-vault/internal/lolcfg"
	"loadout-vault/internal/riotclient"
)

func TestValidUpdateURL(t *testing.T) {
	valid := []string{
		"https://github.com/sunrise2471/loadout-vault/releases/",
		"https://github.com/sunrise2471/loadout-vault/releases/latest",
		"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.2.1",
		"https://github.com/sunrise2471/loadout-vault/releases/download/v0.2.1/LoadoutVault-Setup.exe",
	}
	for _, raw := range valid {
		if !validUpdateURL(raw) {
			t.Fatalf("validUpdateURL(%q) rejected a project release URL", raw)
		}
	}

	invalid := []string{
		"",
		"not a url",
		"http://github.com/sunrise2471/loadout-vault/releases/tag/v0.2.1",
		"https://evil.example/sunrise2471/loadout-vault/releases/tag/v0.2.1",
		"https://github.com.evil.example/sunrise2471/loadout-vault/releases/tag/v0.2.1",
		"https://github.com@evil.example/sunrise2471/loadout-vault/releases/tag/v0.2.1",
		"https://github.com:443/sunrise2471/loadout-vault/releases/tag/v0.2.1",
		"https://github.com/sunrise2471/other-project/releases/tag/v0.2.1",
		"https://github.com/sunrise2471/loadout-vault/releases-archive/x",
		"https://github.com/sunrise2471/loadout-vault/releases/../evil",
		"https://github.com/sunrise2471/loadout-vault/releases/../../other/repo",
		"https://github.com/sunrise2471/loadout-vault/releases/%2e%2e/evil",
		"https://github.com/sunrise2471/loadout-vault/releases/%2F%2Fevil.example",
		"https://github.com/sunrise2471/loadout-vault/releases/\\..\\..\\login",
	}
	for _, raw := range invalid {
		if validUpdateURL(raw) {
			t.Fatalf("validUpdateURL(%q) accepted a non-release URL", raw)
		}
	}
}

func TestOpenUpdatePageRejectsForeignURL(t *testing.T) {
	app := NewApp()
	if err := app.OpenUpdatePage("https://evil.example/releases/tag/v1"); err == nil {
		t.Fatal("OpenUpdatePage accepted a foreign URL")
	}
}

func TestCleanNameFiltersBeforeFallback(t *testing.T) {
	now := time.Date(2026, 12, 5, 9, 8, 7, 0, time.UTC)
	if got := cleanName("\x01\x02", "备用", now); got != "备用" {
		t.Fatalf("control-only name with fallback = %q; want 备用", got)
	}
	if got := cleanName("\x01", "\x02", now); got != "配置 2026-12-05 09:08" {
		t.Fatalf("control-only name and fallback = %q", got)
	}
	long := cleanName(strings.Repeat("名", 60), "", now)
	if len([]rune(long)) != 40 {
		t.Fatalf("long name has %d runes; want 40", len([]rune(long)))
	}
}

func TestSanitizeForShareDropsControlAndTruncates(t *testing.T) {
	snap := &lolcfg.Snapshot{
		Manifest: lolcfg.Manifest{Name: "\x01" + strings.Repeat("分享", 40)},
		Files:    map[string][]byte{},
	}
	share := sanitizeForShare(snap)
	if strings.ContainsFunc(share.Manifest.Name, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		t.Fatalf("share name kept control characters: %q", share.Manifest.Name)
	}
	if len([]rune(share.Manifest.Name)) > 40 {
		t.Fatalf("share name has %d runes; want at most 40", len([]rune(share.Manifest.Name)))
	}
}

func TestSafeFileStemCapsLengthAndReservedNames(t *testing.T) {
	if got := safeFileStem(strings.Repeat("a", 100)); len([]rune(got)) != 60 {
		t.Fatalf("long stem has %d runes; want 60", len([]rune(got)))
	}
	for _, reserved := range []string{"CON", "con.txt", "NUL", "COM1", "lpt9.log"} {
		got := safeFileStem(reserved)
		if windowsReservedName(got) {
			t.Fatalf("safeFileStem(%q) = %q, still a reserved device name", reserved, got)
		}
	}
}

func TestSanitizeContextDropsOutOfRangeValues(t *testing.T) {
	clean := sanitizeContext(&lolcfg.SnapshotContext{
		DPI:            -5,
		Mouse:          "\x01" + strings.Repeat("m", 80),
		OSPointerSpeed: 9999,
		Desktop:        &lolcfg.DesktopContext{Width: 1, Height: 2, RefreshHz: 3, ScalePercent: 4},
	})
	if clean == nil {
		t.Fatal("mouse text should survive while the invalid numbers are dropped")
	}
	if clean.DPI != 0 || clean.OSPointerSpeed != 0 || clean.Desktop != nil {
		t.Fatalf("out-of-range values survived: %+v", clean)
	}
	if len([]rune(clean.Mouse)) != 40 || strings.ContainsRune(clean.Mouse, '\x01') {
		t.Fatalf("mouse = %q; want 40 clean runes", clean.Mouse)
	}

	valid := sanitizeContext(&lolcfg.SnapshotContext{
		DPI:            800,
		Mouse:          "G Pro X",
		OSPointerSpeed: 12,
		Desktop:        &lolcfg.DesktopContext{Width: 2560, Height: 1440, RefreshHz: 165, ScalePercent: 125},
	})
	if valid == nil || valid.DPI != 800 || valid.OSPointerSpeed != 12 || valid.Desktop == nil {
		t.Fatalf("valid context was dropped: %+v", valid)
	}
}

func TestSanitizePlatform(t *testing.T) {
	cases := map[string]string{
		"HN1":           "HN1",
		" hn1 ":         "HN1",
		"":              "",
		"bad id!":       "",
		"ABCDEFGHIJKLM": "",
		"NJ100":         "NJ100",
	}
	for in, want := range cases {
		if got := sanitizePlatform(in); got != want {
			t.Fatalf("sanitizePlatform(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestUpdateSnapshotMetaDropsOutOfRangeValues(t *testing.T) {
	app, _ := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "手感", SnapshotMeta{})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := app.UpdateSnapshotMeta(snap.Path, SnapshotMeta{
		DPI:            -1,
		Mouse:          "\x02" + strings.Repeat("m", 80),
		OSPointerSpeed: 9999,
		Role:           strings.Repeat("r", 20),
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.DPI != 0 || updated.OSPointerSpeed != 0 {
		t.Fatalf("out-of-range numbers survived: %+v", updated)
	}
	if len([]rune(updated.Mouse)) != 40 || strings.ContainsRune(updated.Mouse, '\x02') {
		t.Fatalf("mouse = %q; want 40 clean runes", updated.Mouse)
	}
	if len([]rune(updated.Role)) != 12 {
		t.Fatalf("role = %q; want 12 runes", updated.Role)
	}
}

func TestImportSnapshotSanitizesManifest(t *testing.T) {
	app, _ := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "导入", SnapshotMeta{})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := lolcfg.LoadSnapshot(snap.Path)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Manifest.Context = &lolcfg.SnapshotContext{
		DPI:            99999,
		Mouse:          "\x03" + strings.Repeat("m", 80),
		OSPointerSpeed: 9999,
		Desktop:        &lolcfg.DesktopContext{Width: 1, Height: 2},
	}
	loaded.Manifest.Role = strings.Repeat("r", 30)
	loaded.Manifest.Platform = "not a platform!"
	src := filepath.Join(t.TempDir(), "import.lvs")
	if err := loaded.Save(src); err != nil {
		t.Fatal(err)
	}

	imported, err := app.importSnapshotFile(src)
	if err != nil {
		t.Fatalf("importSnapshotFile: %v", err)
	}
	if imported.DPI != 0 || imported.OSPointerSpeed != 0 || imported.Desktop != nil {
		t.Fatalf("import kept out-of-range metadata: %+v", imported)
	}
	if len([]rune(imported.Mouse)) != 40 || strings.ContainsRune(imported.Mouse, '\x03') {
		t.Fatalf("import mouse = %q", imported.Mouse)
	}
	if len([]rune(imported.Role)) != 12 || imported.Platform != "" {
		t.Fatalf("import role/platform = %q/%q", imported.Role, imported.Platform)
	}
}

func TestListSnapshotsSurfacesInvalidFile(t *testing.T) {
	app, _ := newTestInstall(t)
	valid, err := app.CreateSnapshot("", "好档", SnapshotMeta{})
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(app.snapshotsDir(), "broken.lvs")
	if err := os.WriteFile(broken, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := app.ListSnapshots()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("ListSnapshots = %+v; want 2 entries", list)
	}
	var invalid, loaded *SnapshotInfo
	for i := range list {
		if list[i].Invalid {
			invalid = &list[i]
		} else {
			loaded = &list[i]
		}
	}
	if invalid == nil || invalid.LoadError == "" || invalid.Path != broken {
		t.Fatalf("invalid entry = %+v", invalid)
	}
	if invalid.Name != "broken" {
		t.Fatalf("invalid entry name = %q; want filename fallback", invalid.Name)
	}
	if loaded == nil || loaded.Path != valid.Path {
		t.Fatalf("valid entry = %+v", loaded)
	}
	if err := app.DeleteSnapshot(invalid.Path); err != nil {
		t.Fatalf("invalid snapshot cannot be deleted: %v", err)
	}
}

func TestListSnapshotsSortsByManifestTimeThenFilename(t *testing.T) {
	app, cfg := newTestInstall(t)
	dir := app.snapshotsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, file string, created time.Time) {
		t.Helper()
		snap, err := lolcfg.CreateSnapshot(cfg, "TENCENT", lolcfg.SnapshotOptions{})
		if err != nil {
			t.Fatal(err)
		}
		snap.Manifest.Name = name
		snap.Manifest.CreatedAt = created
		if err := snap.Save(filepath.Join(dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	// Same minute: the old string sort would lose the newer file.
	write("旧", "loadout-old.lvs", time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	write("新", "loadout-new.lvs", time.Date(2026, 1, 1, 10, 0, 30, 0, time.UTC))
	// Equal timestamps fall back to the filename, stably.
	write("同B", "loadout-b.lvs", time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC))
	write("同A", "loadout-a.lvs", time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC))

	list, err := app.ListSnapshots()
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(list))
	for i, item := range list {
		got[i] = item.Name
	}
	want := []string{"同A", "同B", "新", "旧"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v; want %v", got, want)
	}
}

func TestListInstallsKeepsUnreadableEntry(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	root := t.TempDir()
	app := NewApp()
	app.installProvider = func() ([]lolcfg.Install, error) {
		return []lolcfg.Install{{Root: root, ConfigDir: filepath.Join(root, "Game", "Config"), Region: "TENCENT"}}, nil
	}
	list, err := app.ListInstalls()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Error == "" || list[0].Root != root {
		t.Fatalf("broken install disappeared from the picker: %+v", list)
	}
}

func TestInstallInfoLockedNilWhenStateUnknown(t *testing.T) {
	cfg := t.TempDir()
	if err := os.WriteFile(filepath.Join(cfg, lolcfg.FileGameCFG), []byte(appGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := infoForConfigDir(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if info.Locked != nil {
		t.Fatalf("locked = %v; want nil when PersistedSettings.json cannot be read", *info.Locked)
	}
}

func TestSetLockedMarksWriteInProgress(t *testing.T) {
	app, _ := newTestInstall(t)
	seen := false
	app.ensureClosed = func() error {
		seen = app.writing.Load() > 0
		return errors.New("stop")
	}
	if _, err := app.SetLocked(true); err == nil {
		t.Fatal("SetLocked ignored the client guard")
	}
	if !seen {
		t.Fatal("SetLocked did not mark the app as writing before the guard ran")
	}
	if app.writing.Load() != 0 {
		t.Fatalf("write counter = %d after failure; want 0", app.writing.Load())
	}
}

func TestRecoverBackupMarksWriteInProgress(t *testing.T) {
	app, cfg := newTestInstall(t)
	app.installMu.Lock()
	app.installOverride = ""
	app.installMu.Unlock()
	app.installProvider = func() ([]lolcfg.Install, error) {
		if app.writing.Load() == 0 {
			t.Error("RecoverBackup did not mark the app as writing")
		}
		inst, _ := lolcfg.InstallForConfigDir(cfg)
		return []lolcfg.Install{inst}, nil
	}

	backup := filepath.Join(app.backupsDir(), "restore-20260101-000000-recover")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatal(err)
	}
	journal := `{"startedAt":"2026-01-01T00:00:00Z","configDir":` +
		strconv.Quote(cfg) +
		`,"files":[{"name":"game.cfg","perm":420}]}`
	if err := os.WriteFile(filepath.Join(backup, ".applying.json"), []byte(journal), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backup, "game.cfg"), []byte(appGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.RecoverBackup(backup); err != nil {
		t.Fatalf("RecoverBackup: %v", err)
	}
	if app.writing.Load() != 0 {
		t.Fatalf("write counter = %d after recovery; want 0", app.writing.Load())
	}
}

func TestGUIDLogRecordsSwallowedAccountFailure(t *testing.T) {
	app, _ := newTestInstall(t)
	app.accountProvider = func(string) (riotclient.Account, error) {
		return riotclient.Account{}, errors.New("lockfile missing")
	}
	if _, err := app.CreateSnapshot("", "日志", SnapshotMeta{}); err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	logPath := filepath.Join(app.appDataDir(), "logs", "app.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("log not written: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "读取当前账号失败") || !strings.Contains(text, "lockfile missing") {
		t.Fatalf("account failure missing from log:\n%s", text)
	}
	if strings.Contains(text, "GameMouseSpeed") || strings.Contains(text, "叶的事业") {
		t.Fatalf("log contains settings or account data:\n%s", text)
	}
}

func TestGUIDLogTruncatesWhenFull(t *testing.T) {
	app, _ := newTestInstall(t)
	logPath := filepath.Join(app.appDataDir(), "logs", "app.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, bytes.Repeat([]byte("x"), (1<<20)+1), 0o644); err != nil {
		t.Fatal(err)
	}
	app.logf("after truncate")
	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() >= 1<<20 {
		t.Fatalf("log is still %d bytes; want the size cap enforced", info.Size())
	}
	if data, _ := os.ReadFile(logPath); !bytes.Contains(data, []byte("after truncate")) {
		t.Fatal("new entry missing after truncation")
	}
}
