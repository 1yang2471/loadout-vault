package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"loadout-vault/internal/lolcfg"
	"loadout-vault/internal/riotclient"

	"golang.org/x/sys/windows"
)

const appGameCFG = `[General]
CfgVersion=16.23.843.7614
Height=1080
Width=1920
WindowMode=2
GameMouseSpeed=11
`

const appPersisted = `{
    "files": [
        {"name": "Game.cfg", "sections": [
            {"name": "General", "settings": [{"name": "GameMouseSpeed", "value": "11"}]}
        ]},
        {"name": "Input.ini", "sections": [
            {"name": "GameEvents", "settings": [{"name": "evtSysMenu", "value": "[Esc]"}]}
        ]}
    ]
}`

func newTestInstall(t *testing.T) (*App, string) {
	t.Helper()
	t.Setenv("AppData", t.TempDir())
	root := t.TempDir()
	cfg := filepath.Join(root, "Game", "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), []byte(appGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "input.ini"), []byte("[GameEvents]\nevtSysMenu=[Esc]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "PersistedSettings.json"), []byte(appPersisted), 0o644); err != nil {
		t.Fatal(err)
	}
	app := NewApp()
	app.accountProvider = func(string) (riotclient.Account, error) {
		return riotclient.Account{ID: "4131172136", Name: "叶的事业#33827"}, nil
	}
	if _, err := app.UseInstall(root); err != nil {
		t.Fatalf("UseInstall: %v", err)
	}
	return app, cfg
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// restoreWithPlan mirrors the GUI: preview the plan, then hand its token to
// Restore so the target must not have changed in between.
func restoreWithPlan(t *testing.T, app *App, path string, includeHardware, allowRunning bool) (RestoreInfo, error) {
	t.Helper()
	plan, err := app.Plan(path, includeHardware)
	if err != nil {
		t.Fatalf("Plan before Restore: %v", err)
	}
	return app.Restore(path, includeHardware, allowRunning, plan.Token, "")
}

func TestSanitizeForShare(t *testing.T) {
	snap := &lolcfg.Snapshot{
		Manifest: lolcfg.Manifest{
			Name:        "叶的事业#33827",
			AccountID:   "4131172136",
			AccountName: "叶的事业#33827",
		},
		Files: map[string][]byte{
			lolcfg.FileGameCFG:   []byte(appGameCFG),
			lolcfg.FilePersisted: []byte(appPersisted),
			"ItemSets.json":      []byte(`{"accountId":"4131172136"}`),
		},
	}
	share := sanitizeForShare(snap)
	if share.Manifest.AccountID != "" || share.Manifest.AccountName != "" {
		t.Fatalf("share manifest kept account identity: %+v", share.Manifest)
	}
	if share.Manifest.Name != "分享快照" {
		t.Fatalf("share name = %q; want 分享快照", share.Manifest.Name)
	}
	if _, ok := share.Files["ItemSets.json"]; ok {
		t.Fatal("share export kept ItemSets.json")
	}
	if len(share.Files) != 2 || len(share.Manifest.Files) != 2 {
		t.Fatalf("share files = %d, manifest files = %d; want 2", len(share.Files), len(share.Manifest.Files))
	}
	if snap.Manifest.AccountName != "叶的事业#33827" {
		t.Fatal("sanitizeForShare mutated the original snapshot")
	}

	snap.Manifest.Name = "叶的事业#33827 副本"
	share = sanitizeForShare(snap)
	if share.Manifest.Name != "副本" {
		t.Fatalf("share name = %q; want the account name removed and the rest kept", share.Manifest.Name)
	}

	// A very short account name must not mangle an ordinary name.
	snap.Manifest.Name = "aaaa"
	snap.Manifest.AccountName = "a"
	share = sanitizeForShare(snap)
	if share.Manifest.Name != "分享快照" {
		t.Fatalf("short account name produced %q; want 分享快照", share.Manifest.Name)
	}
}

func TestImportSnapshotFile(t *testing.T) {
	app, _ := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	imported, err := app.importSnapshotFile(snap.Path)
	if err != nil {
		t.Fatalf("importSnapshotFile: %v", err)
	}
	if imported.Path == snap.Path || imported.Name != snap.Name {
		t.Fatalf("imported = %+v; want a separate copy of %+v", imported, snap)
	}
	if _, err := lolcfg.LoadSnapshot(imported.Path); err != nil {
		t.Fatalf("imported snapshot is not loadable: %v", err)
	}
	list, err := app.ListSnapshots()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSnapshots = %+v, %v; want 2", list, err)
	}
}

func TestRestoreAutoBackupsTargetAccount(t *testing.T) {
	t.Setenv("AppData", t.TempDir())

	root := t.TempDir()
	cfg := filepath.Join(root, "Game", "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), []byte(appGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "input.ini"), []byte("[GameEvents]\nevtSysMenu=[Esc]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "PersistedSettings.json"), []byte(appPersisted), 0o644); err != nil {
		t.Fatal(err)
	}

	account := riotclient.Account{ID: "4131172136", Name: "叶的事业#33827", Platform: "HN1"}
	app := NewApp()
	app.accountProvider = func(string) (riotclient.Account, error) { return account, nil }
	if _, err := app.UseInstall(root); err != nil {
		t.Fatalf("UseInstall: %v", err)
	}
	snap, err := app.CreateSnapshot("", "", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	// Switch to another account with its own value, then apply A's snapshot.
	account = riotclient.Account{ID: "9001", Name: "战争学院#12345", Platform: "HN1"}
	other := bytes.Replace([]byte(appGameCFG), []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=9"), 1)
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), other, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := restoreWithPlan(t, app, snap.Path, false, true)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if result.PreApply == "" || result.AutoBackup != result.PreApply {
		t.Fatalf("restore did not return one rollback point: %+v", result)
	}
	backup, err := lolcfg.LoadSnapshot(result.PreApply)
	if err != nil {
		t.Fatalf("LoadSnapshot pre-apply: %v", err)
	}
	if backup.Manifest.Kind != "pre-apply" {
		t.Fatalf("pre-apply kind = %q; want pre-apply", backup.Manifest.Kind)
	}
	if backup.Manifest.AccountName != "战争学院#12345" {
		t.Fatalf("pre-apply account = %q", backup.Manifest.AccountName)
	}
	if backup.Manifest.Platform != "HN1" {
		t.Fatalf("pre-apply platform = %q; want HN1", backup.Manifest.Platform)
	}
	ini, err := lolcfg.ParseINI(backup.Files[lolcfg.FileGameCFG])
	if err != nil {
		t.Fatal(err)
	}
	if speed, _ := ini.Get("General", "GameMouseSpeed"); speed != "9" {
		t.Fatalf("pre-apply captured speed %q; want the target's 9", speed)
	}
	list, err := app.ListSnapshots()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSnapshots = %+v, %v; want 2", list, err)
	}

	// Even though the target account now has a snapshot, the next apply still
	// creates a fresh rollback point: an old snapshot is not the current state.
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), bytes.Replace([]byte(appGameCFG), []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=1"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := restoreWithPlan(t, app, snap.Path, false, true)
	if err != nil {
		t.Fatalf("second Restore: %v", err)
	}
	if second.PreApply == "" || second.PreApply == result.PreApply {
		t.Fatalf("second restore did not create a new rollback point: %+v", second)
	}
	if second.BackupDir == result.BackupDir {
		t.Fatalf("restore reused backup dir %s", result.BackupDir)
	}
	secondBackup, err := lolcfg.LoadSnapshot(second.PreApply)
	if err != nil {
		t.Fatalf("LoadSnapshot second pre-apply: %v", err)
	}
	secondINI, err := lolcfg.ParseINI(secondBackup.Files[lolcfg.FileGameCFG])
	if err != nil {
		t.Fatal(err)
	}
	if speed, _ := secondINI.Get("General", "GameMouseSpeed"); speed != "1" {
		t.Fatalf("second pre-apply captured speed %q; want 1", speed)
	}
	if list, err := app.ListSnapshots(); err != nil || len(list) != 3 {
		t.Fatalf("ListSnapshots after second restore = %+v, %v; want 3", list, err)
	}
}

func TestUpdateSnapshotMetaEditsContextAndRole(t *testing.T) {
	app, _ := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "测试档", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	accel := false
	updated, err := app.UpdateSnapshotMeta(snap.Path, SnapshotMeta{
		DPI: 800, Mouse: "G Pro X", OSPointerSpeed: 12, OSAccel: &accel, Role: "打野",
	})
	if err != nil {
		t.Fatalf("UpdateSnapshotMeta: %v", err)
	}
	if updated.DPI != 800 || updated.Mouse != "G Pro X" || updated.Role != "打野" {
		t.Fatalf("updated = %+v", updated)
	}
	// The change has to survive a round trip through the file, not just the reply.
	loaded, err := lolcfg.LoadSnapshot(snap.Path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Context == nil || loaded.Manifest.Context.DPI != 800 {
		t.Fatalf("context not persisted: %+v", loaded.Manifest.Context)
	}
	if loaded.Manifest.Role != "打野" {
		t.Fatalf("role = %q", loaded.Manifest.Role)
	}

	// Clearing every field removes the context block and the role.
	cleared, err := app.UpdateSnapshotMeta(snap.Path, SnapshotMeta{})
	if err != nil {
		t.Fatalf("clearing: %v", err)
	}
	if cleared.DPI != 0 || cleared.Role != "" {
		t.Fatalf("cleared = %+v", cleared)
	}

	outside := filepath.Join(t.TempDir(), "elsewhere.lvs")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.UpdateSnapshotMeta(outside, SnapshotMeta{DPI: 800}); err == nil {
		t.Fatal("UpdateSnapshotMeta accepted a path outside the snapshot directory")
	}
}

func TestListInstallsWhenTwoClientsArePresent(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	writeConfigDir := func(root string, layout ...string) string {
		t.Helper()
		cfg := filepath.Join(append([]string{root}, layout...)...)
		if err := os.MkdirAll(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string]string{
			"game.cfg":               appGameCFG,
			"input.ini":              "[GameEvents]\nevtSysMenu=[Esc]\n",
			"PersistedSettings.json": appPersisted,
		} {
			if err := os.WriteFile(filepath.Join(cfg, name), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return cfg
	}
	cnRoot, riotRoot := t.TempDir(), t.TempDir()
	cnCfg := writeConfigDir(cnRoot, "Game", "Config")
	riotCfg := writeConfigDir(riotRoot, "Config")

	app := NewApp()
	app.installProvider = func() ([]lolcfg.Install, error) {
		return []lolcfg.Install{
			{Root: cnRoot, ConfigDir: cnCfg, Region: "TENCENT"},
			{Root: riotRoot, ConfigDir: riotCfg, Region: "RIOT"},
		}, nil
	}

	list, err := app.ListInstalls()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListInstalls = %+v, %v; want 2", list, err)
	}
	if list[0].RegionName != "国服" || list[1].RegionName != "国际服" {
		t.Fatalf("region names = %q, %q", list[0].RegionName, list[1].RegionName)
	}
	if list[1].Root != riotRoot || list[1].ConfigDir != riotCfg {
		t.Fatalf("second option = %+v", list[1])
	}

	// DetectInstall refuses to pick one silently; the picker is the way in.
	if _, err := app.DetectInstall(); err == nil {
		t.Fatal("DetectInstall picked one install silently")
	}
	chosen, err := app.UseInstall(riotCfg)
	if err != nil {
		t.Fatalf("UseInstall(%s): %v", riotCfg, err)
	}
	if chosen.Region != "RIOT" || chosen.Root != riotRoot {
		t.Fatalf("chosen = %+v", chosen)
	}
	if again, err := app.DetectInstall(); err != nil || again.ConfigDir != riotCfg {
		t.Fatalf("after choosing, DetectInstall = %+v, %v", again, err)
	}

	// "重新检测" must drop the manual choice and offer both clients again.
	if _, err := app.ResetInstall(); err == nil {
		t.Fatal("ResetInstall picked one install silently")
	}
	if app.installOverride != "" {
		t.Fatalf("ResetInstall kept the old choice: %q", app.installOverride)
	}
	if _, err := app.DetectInstall(); err == nil {
		t.Fatal("DetectInstall still used the old choice after reset")
	}
	// Resolving an explicit root is one-off and must not replace the choice.
	if got, err := app.resolveInstall(cnRoot); err != nil || got.ConfigDir != cnCfg {
		t.Fatalf("resolveInstall(cnRoot) = %+v, %v", got, err)
	}
	if app.installOverride != "" {
		t.Fatalf("resolveInstall changed the global choice to %q", app.installOverride)
	}
}

func TestUseInstallKeepsStateWhenValidationFails(t *testing.T) {
	app, cfg := newTestInstall(t)
	// A directory named game.cfg passes os.Stat but is not a settings file.
	bad := t.TempDir()
	if err := os.Mkdir(filepath.Join(bad, "game.cfg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := app.UseInstall(bad); err == nil {
		t.Fatal("UseInstall accepted a directory whose game.cfg is not a file")
	}
	inst, err := app.DetectInstall()
	if err != nil || inst.ConfigDir != cfg {
		t.Fatalf("after a failed UseInstall the install is %+v, %v; want %s", inst, err, cfg)
	}
}

func TestRestoreReportsBackupWhenApplyFails(t *testing.T) {
	app, cfg := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	// Give both files something to write, then hold PersistedSettings.json open
	// without file-sharing so it cannot be replaced. game.cfg is written first,
	// so the apply fails halfway and has to roll back.
	data := bytes.Replace([]byte(appGameCFG), []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=1"), 1)
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	persistedPath := filepath.Join(cfg, "PersistedSettings.json")
	persisted := bytes.Replace([]byte(appPersisted), []byte(`"value": "11"`), []byte(`"value": "3"`), 1)
	if err := os.WriteFile(persistedPath, persisted, 0o644); err != nil {
		t.Fatal(err)
	}
	gameBefore := mustRead(t, filepath.Join(cfg, "game.cfg"))
	handle, err := windows.CreateFile(windows.StringToUTF16Ptr(persistedPath),
		windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)

	info, err := restoreWithPlan(t, app, snap.Path, false, true)
	if err != nil {
		t.Fatalf("Restore returned an error instead of the backup location: %v", err)
	}
	if !info.Failed || info.Message == "" {
		t.Fatalf("Restore did not report the failed write: %+v", info)
	}
	if info.BackupDir == "" {
		t.Fatal("Restore hid the backup directory when the write failed")
	}
	if _, err := os.Stat(filepath.Join(info.BackupDir, "game.cfg")); err != nil {
		t.Fatalf("reported backup is not usable: %v", err)
	}
	windows.CloseHandle(handle)
	if got := mustRead(t, filepath.Join(cfg, "game.cfg")); !bytes.Equal(got, gameBefore) {
		t.Fatal("failed restore left game.cfg modified")
	}
}

func TestAppCreateListAndPlan(t *testing.T) {
	t.Setenv("AppData", t.TempDir())

	root := t.TempDir()
	cfg := filepath.Join(root, "Game", "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), []byte(appGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "input.ini"), []byte("[GameEvents]\nevtSysMenu=[Esc]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "PersistedSettings.json"), []byte(appPersisted), 0o644); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	app.accountProvider = func(string) (riotclient.Account, error) {
		return riotclient.Account{ID: "4131172136", Name: "叶的事业#33827"}, nil
	}
	install, err := app.UseInstall(root)
	if err != nil {
		t.Fatalf("UseInstall: %v", err)
	}
	if install.CfgVersion != "16.23.843.7614" {
		t.Fatalf("CfgVersion = %q", install.CfgVersion)
	}
	account, err := app.CurrentAccount()
	if err != nil || account.Name != "叶的事业#33827" {
		t.Fatalf("CurrentAccount = %+v, %v", account, err)
	}
	if install.Locked != nil && *install.Locked {
		t.Fatal("fresh config was reported as locked")
	}
	if err := lolcfg.SetLocked(cfg, true); err != nil {
		t.Fatal(err)
	}
	lockedInstall, err := app.DetectInstall()
	if err != nil {
		t.Fatal(err)
	}
	if lockedInstall.Locked == nil || !*lockedInstall.Locked {
		t.Fatal("lock state was not reported by DetectInstall")
	}
	if err := lolcfg.SetLocked(cfg, false); err != nil {
		t.Fatal(err)
	}

	snap, err := app.CreateSnapshot("", "", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if snap.Name != "叶的事业#33827" || snap.Account != "叶的事业#33827" {
		t.Fatalf("snapshot = %+v; want account as default name", snap)
	}
	list, err := app.ListSnapshots()
	if err != nil {
		t.Fatalf("ListSnapshots: %v", err)
	}
	if len(list) != 1 || list[0].Path != snap.Path {
		t.Fatalf("ListSnapshots = %+v; want one entry at %s", list, snap.Path)
	}

	renamed, err := app.RenameSnapshot(snap.Path, "夜战")
	if err != nil {
		t.Fatalf("RenameSnapshot: %v", err)
	}
	if renamed.Name != "夜战" {
		t.Fatalf("renamed name = %q", renamed.Name)
	}
	copied, err := app.DuplicateSnapshot(snap.Path, "夜战 副本")
	if err != nil {
		t.Fatalf("DuplicateSnapshot: %v", err)
	}
	if copied.Path == snap.Path || copied.Name != "夜战 副本" || copied.Account != "叶的事业#33827" {
		t.Fatalf("duplicate = %+v", copied)
	}
	list, err = app.ListSnapshots()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSnapshots after duplicate = %+v, %v; want 2", list, err)
	}
	// A real, loadable snapshot that merely lives outside the library must be
	// refused without being touched. It carries the renamed name from the
	// library copy it was copied from, so "夜战" proves it was not renamed to "x".
	outside := filepath.Join(t.TempDir(), "outside.lvs")
	if err := os.WriteFile(outside, mustRead(t, snap.Path), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.RenameSnapshot(outside, "x"); err == nil {
		t.Fatal("RenameSnapshot accepted a path outside the snapshot directory")
	}
	kept, err := lolcfg.LoadSnapshot(outside)
	if err != nil || kept.Manifest.Name != "夜战" {
		t.Fatalf("outside snapshot was modified: %+v, %v", kept.Manifest, err)
	}

	// Give the target a different value so the plan has work to do.
	data, err := os.ReadFile(filepath.Join(cfg, "game.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=1"), 1)
	if err := os.WriteFile(filepath.Join(cfg, "game.cfg"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := app.Plan(snap.Path, false)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if !plan.HasWrites || plan.Updates != 1 {
		t.Fatalf("plan writes=%v updates=%d; want one update", plan.HasWrites, plan.Updates)
	}
	if plan.Kept == 0 {
		t.Fatal("hardware-bound keys were not reported as kept")
	}
	if plan.Snapshot.Path != snap.Path {
		t.Fatalf("plan snapshot path = %q", plan.Snapshot.Path)
	}

	app.ensureClosed = func() error { return errors.New("client running") }
	if _, err := restoreWithPlan(t, app, snap.Path, false, false); err == nil {
		t.Fatal("Restore ignored the client-running guard")
	}
	if got := mustRead(t, filepath.Join(cfg, "game.cfg")); !bytes.Contains(got, []byte("GameMouseSpeed=1")) {
		t.Fatal("client-running guard failed but the target was still modified")
	}
	result, err := restoreWithPlan(t, app, snap.Path, false, true)
	if err != nil {
		t.Fatalf("Restore allowRunning: %v", err)
	}
	if len(result.Written) == 0 || result.Locked {
		t.Fatalf("restore result = %+v; allowRunning must not lock", result)
	}
	if locked, err := lolcfg.IsLocked(cfg); err != nil || locked {
		t.Fatalf("after restore locked=%v err=%v; want unlocked", locked, err)
	}
	app.ensureClosed = nil
	if _, err := app.SetLocked(true); err != nil {
		t.Fatalf("SetLocked(true): %v", err)
	}
	if locked, _ := lolcfg.IsLocked(cfg); !locked {
		t.Fatal("SetLocked(true) did not lock")
	}
	if _, err := app.SetLocked(false); err != nil {
		t.Fatalf("SetLocked(false): %v", err)
	}
	if locked, _ := lolcfg.IsLocked(cfg); locked {
		t.Fatal("SetLocked(false) did not unlock")
	}
}
