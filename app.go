package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"loadout-vault/internal/lolcfg"
	"loadout-vault/internal/osinput"
	"loadout-vault/internal/riotclient"
	"loadout-vault/internal/update"
	"loadout-vault/internal/winproc"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx             context.Context
	installOverride string
	accountProvider func(installRoot string) (riotclient.Account, error)
	installProvider func() ([]lolcfg.Install, error)
	ensureClosed    func() error
	writing         atomic.Bool
	restoring       atomic.Bool
	installMu       sync.RWMutex
}

type InstallInfo struct {
	Root       string `json:"root"`
	ConfigDir  string `json:"configDir"`
	Region     string `json:"region"`
	CfgVersion string `json:"cfgVersion"`
	Locked     bool   `json:"locked"`
}

type SnapshotInfo struct {
	Name       string `json:"name"`
	Account    string `json:"account"`
	Path       string `json:"path"`
	CreatedAt  string `json:"createdAt"`
	CfgVersion string `json:"cfgVersion"`
	Resolution string `json:"resolution"`
	FileCount  int    `json:"fileCount"`
	// Platform is the server id (HN1) and PlatformName its Chinese label.
	Platform     string `json:"platform"`
	PlatformName string `json:"platformName"`
	Role         string `json:"role"`
	// Feel context: metadata only, never restored into the client.
	DPI            int                    `json:"dpi"`
	Mouse          string                 `json:"mouse"`
	OSPointerSpeed int                    `json:"osPointerSpeed"`
	OSAccel        *bool                  `json:"osAccel,omitempty"`
	Desktop        *lolcfg.DesktopContext `json:"desktop,omitempty"`
}

type AccountInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Platform     string `json:"platform"`
	PlatformName string `json:"platformName"`
}

type ChangeInfo struct {
	File    string `json:"file"`
	Section string `json:"section"`
	Key     string `json:"key"`
	Old     string `json:"old"`
	New     string `json:"new"`
	Source  string `json:"source"`
	Action  string `json:"action"`
	Reason  string `json:"reason"`
}

type PlanInfo struct {
	Changes          []ChangeInfo `json:"changes"`
	Updates          int          `json:"updates"`
	Adds             int          `json:"adds"`
	Kept             int          `json:"kept"`
	Skipped          int          `json:"skipped"`
	HasWrites        bool         `json:"hasWrites"`
	SourceVersion    string       `json:"sourceVersion"`
	TargetVersion    string       `json:"targetVersion"`
	AdditionsAllowed bool         `json:"additionsAllowed"`
	Snapshot         SnapshotInfo `json:"snapshot"`
	Install          InstallInfo  `json:"install"`
}

type RestoreInfo struct {
	Written    []string `json:"written"`
	BackupDir  string   `json:"backupDir"`
	Locked     bool     `json:"locked"`
	AutoBackup string   `json:"autoBackup"`
	Warning    string   `json:"warning"`
	// Failed is set when the files were backed up but could not all be
	// written. The backups are the way back, so they travel with the failure.
	Failed  bool   `json:"failed"`
	Message string `json:"message"`
}

func NewApp() *App {
	return &App{
		accountProvider: riotclient.CurrentAccount,
		installProvider: func() ([]lolcfg.Install, error) { return lolcfg.DetectInstalls() },
		ensureClosed:    winproc.CheckClosed,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	_ = os.MkdirAll(a.snapshotsDir(), 0o755)
}

func (a *App) appDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = "."
	}
	return filepath.Join(base, "LoadoutVault")
}

func (a *App) Version() string { return appVersion }

// ChooseInstallDir opens a folder picker for the client install path.
func (a *App) ChooseInstallDir() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("应用尚未启动")
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择英雄联盟安装目录 / Choose League install folder",
	})
}

type UpdateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	URL       string `json:"url"`
}

// CheckUpdate asks GitHub for a newer release. An offline or rate-limited
// machine quietly gets an empty result: a failed check is not an error the
// player can act on.
func (a *App) CheckUpdate() UpdateInfo {
	release, err := update.Check(appVersion, nil)
	if err != nil || release == nil {
		return UpdateInfo{}
	}
	return UpdateInfo{Available: true, Version: release.Version, URL: release.URL}
}

func (a *App) OpenUpdatePage(url string) error {
	// The URL comes from the frontend, so only a project release page may open.
	if !strings.HasPrefix(url, "https://github.com/sunrise2471/loadout-vault/releases/") {
		return fmt.Errorf("不是项目的发布页")
	}
	runtime.BrowserOpenURL(a.ctx, url)
	return nil
}

func (a *App) OpenDataFolder() error {
	dir := a.appDataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", dir).Start()
}

func (a *App) snapshotsDir() string { return filepath.Join(a.appDataDir(), "snapshots") }
func (a *App) backupsDir() string   { return filepath.Join(a.appDataDir(), "backups") }

func (a *App) DetectInstall() (InstallInfo, error) {
	return a.installInfo()
}

// ResetInstall forgets the manual choice and re-detects. "重新检测" must be
// able to show the picker again, otherwise a dual-client user is stuck on the
// first client until the app restarts.
func (a *App) ResetInstall() (InstallInfo, error) {
	a.installMu.Lock()
	a.installOverride = ""
	a.installMu.Unlock()
	return a.installInfo()
}

// CurrentAccount reads the logged-in Riot account, if the client is running.
func (a *App) CurrentAccount() (AccountInfo, error) {
	inst, err := a.installInfo()
	if err != nil {
		return AccountInfo{}, err
	}
	acct, err := a.currentAccount(inst.Root)
	if err != nil {
		return AccountInfo{}, err
	}
	return AccountInfo{
		ID:           acct.ID,
		Name:         acct.Name,
		Platform:     acct.Platform,
		PlatformName: riotclient.PlatformName(acct.Platform),
	}, nil
}

// ClientRunning reports whether the League client is running. It returns an
// error when the state cannot be determined, so an unknown state is never
// reported as "not running".
func (a *App) ClientRunning() (bool, error) {
	_, running, err := winproc.RunningErr()
	if err != nil {
		return false, err
	}
	return running, nil
}

func (a *App) currentAccount(installRoot string) (riotclient.Account, error) {
	if a.accountProvider == nil {
		return riotclient.Account{}, fmt.Errorf("账号识别不可用")
	}
	return a.accountProvider(installRoot)
}

func (a *App) UseInstall(path string) (InstallInfo, error) {
	cfg, err := resolveConfigDir(path)
	if err != nil {
		return InstallInfo{}, err
	}
	inst, err := infoForConfigDir(cfg)
	if err != nil {
		return InstallInfo{}, err
	}
	a.installMu.Lock()
	a.installOverride = cfg
	a.installMu.Unlock()
	return inst, nil
}

// SetLocked toggles the read-only bit on PersistedSettings.json. Unlocking and
// locking both require the client to be closed so the game cannot rewrite the
// file while the attribute changes.
func (a *App) SetLocked(locked bool) (InstallInfo, error) {
	inst, err := a.installInfo()
	if err != nil {
		return InstallInfo{}, err
	}
	if a.ensureClosed != nil {
		if err := a.ensureClosed(); err != nil {
			return InstallInfo{}, err
		}
	}
	if err := lolcfg.SetLocked(inst.ConfigDir, locked); err != nil {
		return InstallInfo{}, err
	}
	return infoForConfigDir(inst.ConfigDir)
}

func (a *App) ListSnapshots() ([]SnapshotInfo, error) {
	entries, err := filepath.Glob(filepath.Join(a.snapshotsDir(), "*.lvs"))
	if err != nil {
		return nil, err
	}
	out := make([]SnapshotInfo, 0, len(entries))
	for _, path := range entries {
		snap, err := lolcfg.LoadSnapshot(path)
		if err != nil {
			continue
		}
		out = append(out, snapshotInfo(snap, path))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

// SnapshotMeta is what a player can say about a snapshot beyond the files:
// where the feel was tuned from, and what position it is for.
type SnapshotMeta struct {
	DPI            int    `json:"dpi"`
	Mouse          string `json:"mouse"`
	OSPointerSpeed int    `json:"osPointerSpeed"`
	OSAccel        *bool  `json:"osAccel"`
	Role           string `json:"role"`
}

func (a *App) CreateSnapshot(installRoot, name string, meta SnapshotMeta) (SnapshotInfo, error) {
	inst, err := a.resolveInstall(installRoot)
	if err != nil {
		return SnapshotInfo{}, err
	}
	ctx := lolcfg.SnapshotContext{DPI: meta.DPI, Mouse: meta.Mouse, OSPointerSpeed: meta.OSPointerSpeed, OSAccel: meta.OSAccel}
	if ptr, err := osinput.ReadPointer(); err == nil {
		if ctx.OSPointerSpeed == 0 {
			ctx.OSPointerSpeed = ptr.Speed
		}
		if ctx.OSAccel == nil {
			accel := ptr.Accel
			ctx.OSAccel = &accel
		}
	}
	if display, err := osinput.ReadDisplay(); err == nil {
		ctx.Desktop = &lolcfg.DesktopContext{
			Width:        display.Width,
			Height:       display.Height,
			RefreshHz:    display.RefreshHz,
			ScalePercent: display.ScalePercent,
		}
	}
	opts := lolcfg.SnapshotOptions{Role: cleanRole(meta.Role)}
	if !ctx.Empty() {
		opts.Context = &ctx
	}
	snap, err := lolcfg.CreateSnapshot(inst.ConfigDir, inst.Region, opts)
	if err != nil {
		return SnapshotInfo{}, err
	}
	account, _ := a.currentAccount(inst.Root)
	if account.Name != "" {
		snap.Manifest.AccountID = account.ID
		snap.Manifest.AccountName = account.Name
	}
	if account.Platform != "" {
		snap.Manifest.Platform = account.Platform
	}
	snap.Manifest.Name = cleanName(name, account.Name, time.Now())
	if err := os.MkdirAll(a.snapshotsDir(), 0o755); err != nil {
		return SnapshotInfo{}, err
	}
	path := a.newSnapshotPath()
	if err := snap.Save(path); err != nil {
		return SnapshotInfo{}, err
	}
	return snapshotInfo(snap, path), nil
}

// UpdateSnapshotMeta rewrites the player-authored part of a snapshot: the feel
// context and the position. The settings files are never touched.
func (a *App) UpdateSnapshotMeta(path string, meta SnapshotMeta) (SnapshotInfo, error) {
	if err := a.ensureSnapshotPath(path); err != nil {
		return SnapshotInfo{}, err
	}
	snap, err := lolcfg.LoadSnapshot(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	ctx := &lolcfg.SnapshotContext{
		DPI:            meta.DPI,
		Mouse:          strings.TrimSpace(meta.Mouse),
		OSPointerSpeed: meta.OSPointerSpeed,
		OSAccel:        meta.OSAccel,
	}
	// Desktop display is captured, not edited: keep it when the player edits
	// the rest of the feel profile.
	if snap.Manifest.Context != nil {
		ctx.Desktop = snap.Manifest.Context.Desktop
	}
	if ctx.Empty() {
		ctx = nil
	}
	snap.Manifest.Context = ctx
	snap.Manifest.Role = cleanRole(meta.Role)
	if err := snap.Save(path); err != nil {
		return SnapshotInfo{}, err
	}
	return snapshotInfo(snap, path), nil
}

func cleanRole(role string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(role) {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if runes := []rune(out); len(runes) > 12 {
		out = string(runes[:12])
	}
	return out
}

func (a *App) RenameSnapshot(path, name string) (SnapshotInfo, error) {
	if err := a.ensureSnapshotPath(path); err != nil {
		return SnapshotInfo{}, err
	}
	snap, err := lolcfg.LoadSnapshot(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	snap.Manifest.Name = cleanName(name, "", time.Now())
	if err := snap.Save(path); err != nil {
		return SnapshotInfo{}, err
	}
	return snapshotInfo(snap, path), nil
}

// DeleteSnapshot removes one snapshot file from the app data folder.
func (a *App) DeleteSnapshot(path string) error {
	if err := a.ensureSnapshotPath(path); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("快照不存在")
		}
		return err
	}
	return nil
}

// ExportSnapshot writes a share-safe copy of the snapshot (no account identity).
func (a *App) ExportSnapshot(path string) (string, error) {
	if err := a.ensureSnapshotPath(path); err != nil {
		return "", err
	}
	snap, err := lolcfg.LoadSnapshot(path)
	if err != nil {
		return "", err
	}
	share := sanitizeForShare(snap)
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出分享快照",
		DefaultFilename: "LoadoutVault-" + safeFileStem(share.Manifest.Name) + ".lvs",
		Filters: []runtime.FileFilter{
			{DisplayName: "LoadoutVault 快照 (*.lvs)", Pattern: "*.lvs"},
		},
	})
	if err != nil || dest == "" {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(dest), ".lvs") {
		dest += ".lvs"
	}
	if err := share.Save(dest); err != nil {
		return "", err
	}
	return dest, nil
}

// ImportSnapshot copies a user-selected .lvs file into the snapshot library.
func (a *App) ImportSnapshot() (SnapshotInfo, error) {
	src, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "导入快照",
		Filters: []runtime.FileFilter{
			{DisplayName: "LoadoutVault 快照 (*.lvs)", Pattern: "*.lvs"},
		},
	})
	if err != nil || src == "" {
		return SnapshotInfo{}, err
	}
	return a.importSnapshotFile(src)
}

func (a *App) importSnapshotFile(src string) (SnapshotInfo, error) {
	snap, err := lolcfg.LoadSnapshot(src)
	if err != nil {
		return SnapshotInfo{}, err
	}
	if err := os.MkdirAll(a.snapshotsDir(), 0o755); err != nil {
		return SnapshotInfo{}, err
	}
	path := a.newSnapshotPath()
	if err := snap.Save(path); err != nil {
		return SnapshotInfo{}, err
	}
	return snapshotInfo(snap, path), nil
}

func sanitizeForShare(snap *lolcfg.Snapshot) *lolcfg.Snapshot {
	out := *snap
	out.Files = map[string][]byte{}
	out.Manifest.Files = nil
	for _, name := range []string{lolcfg.FileGameCFG, lolcfg.FileInputINI, lolcfg.FilePersisted} {
		data, ok := snap.Files[name]
		if !ok {
			continue
		}
		out.Files[name] = data
		sum := sha256.Sum256(data)
		out.Manifest.Files = append(out.Manifest.Files, lolcfg.FileMeta{
			Name:   name,
			SHA256: hex.EncodeToString(sum[:]),
			Size:   int64(len(data)),
		})
	}
	name := out.Manifest.Name
	if snap.Manifest.AccountName != "" {
		acct := snap.Manifest.AccountName
		if name == acct {
			name = "分享快照"
		} else if utf8.RuneCountInString(acct) >= 4 {
			// A long account name can be removed reliably without touching
			// ordinary words; a short one cannot be distinguished from
			// coincidence, so the whole name is replaced.
			name = strings.ReplaceAll(name, acct, "")
		} else {
			name = "分享快照"
		}
	}
	if snap.Manifest.AccountID != "" {
		name = strings.ReplaceAll(name, snap.Manifest.AccountID, "")
	}
	name = strings.TrimSpace(name)
	if name == "" || name == snap.Manifest.AccountName {
		name = "分享快照"
	}
	out.Manifest.Name = name
	out.Manifest.AccountID = ""
	out.Manifest.AccountName = ""
	return &out
}

func safeFileStem(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "分享快照"
	}
	replacer := strings.NewReplacer("\\", "-", "/", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	name = strings.TrimRight(replacer.Replace(name), " .")
	if name == "" {
		return "分享快照"
	}
	return name
}

func (a *App) DuplicateSnapshot(path, name string) (SnapshotInfo, error) {
	if err := a.ensureSnapshotPath(path); err != nil {
		return SnapshotInfo{}, err
	}
	snap, err := lolcfg.LoadSnapshot(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	snap.Manifest.Name = cleanName(name, "", time.Now())
	if err := os.MkdirAll(a.snapshotsDir(), 0o755); err != nil {
		return SnapshotInfo{}, err
	}
	newPath := a.newSnapshotPath()
	if err := snap.Save(newPath); err != nil {
		return SnapshotInfo{}, err
	}
	return snapshotInfo(snap, newPath), nil
}

func (a *App) Plan(snapshotPath string, includeHardware bool) (PlanInfo, error) {
	plan, snap, inst, err := a.buildPlan(snapshotPath, includeHardware)
	if err != nil {
		return PlanInfo{}, err
	}
	return toPlanInfo(plan, snap, inst, snapshotPath), nil
}

func (a *App) Restore(snapshotPath string, includeHardware bool, allowRunning bool) (RestoreInfo, error) {
	if !a.restoring.CompareAndSwap(false, true) {
		return RestoreInfo{}, fmt.Errorf("另一个还原正在进行")
	}
	defer a.restoring.Store(false)
	a.writing.Store(true)
	defer a.writing.Store(false)
	plan, snap, inst, err := a.buildPlan(snapshotPath, includeHardware)
	if err != nil {
		return RestoreInfo{}, err
	}
	if !hasWrites(plan) {
		return RestoreInfo{}, fmt.Errorf("没有需要写入的项")
	}
	ensureClosed := a.ensureClosed
	if allowRunning {
		ensureClosed = nil
	} else if ensureClosed != nil {
		if err := ensureClosed(); err != nil {
			return RestoreInfo{}, err
		}
	}
	autoBackup, backupWarning, err := a.autoBackupTarget(inst, snap)
	if err != nil {
		return RestoreInfo{}, fmt.Errorf("备份当前账号设置失败：%w", err)
	}
	if err := os.MkdirAll(a.backupsDir(), 0o755); err != nil {
		return RestoreInfo{}, err
	}
	backup, err := os.MkdirTemp(a.backupsDir(), "restore-"+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		return RestoreInfo{}, err
	}
	// From here on the caller must learn where the backups are, even when the
	// write fails: they are the only way back to the previous settings. Wails
	// drops the result whenever a method returns an error, so a failed write is
	// reported through RestoreInfo instead.
	result, err := lolcfg.ApplyPlan(plan, inst.ConfigDir, lolcfg.ApplyOptions{
		BackupDir:    backup,
		EnsureClosed: ensureClosed,
	})
	if err != nil {
		return RestoreInfo{
			BackupDir:  backup,
			AutoBackup: autoBackup,
			Failed:     true,
			Message:    err.Error(),
			Warning:    backupWarning,
		}, nil
	}
	locked, err := lolcfg.IsLocked(inst.ConfigDir)
	if err != nil {
		warning := backupWarning
		if warning != "" {
			warning += " "
		}
		warning += "设置已写入，但读取锁定状态失败：" + err.Error()
		return RestoreInfo{
			Written:    result.Written,
			BackupDir:  backup,
			AutoBackup: autoBackup,
			Warning:    warning,
		}, nil
	}
	return RestoreInfo{Written: result.Written, BackupDir: backup, Locked: locked, AutoBackup: autoBackup, Warning: backupWarning}, nil
}

// RecoveryInfo reports a backup directory left behind by an apply that never
// finished, so the UI can offer to put the original settings back.
type RecoveryInfo struct {
	Found     bool     `json:"found"`
	BackupDir string   `json:"backupDir"`
	StartedAt string   `json:"startedAt"`
	ConfigDir string   `json:"configDir"`
	Files     []string `json:"files"`
	// Invalid marks a journal that cannot be read. It may still describe a
	// real interrupted apply, so the UI must show it instead of silently
	// skipping it; it must not offer the automatic restore.
	Invalid bool   `json:"invalid,omitempty"`
	Error   string `json:"error,omitempty"`
}

type RecoveryResult struct {
	Written       []string `json:"written"`
	ClientRunning bool     `json:"clientRunning"`
}

func (a *App) PendingRecovery() (RecoveryInfo, error) {
	entries, err := os.ReadDir(a.backupsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return RecoveryInfo{}, nil
		}
		return RecoveryInfo{}, err
	}
	var newest *RecoveryInfo
	var newestName string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// Backup directories are named restore-<timestamp>-*, so the greatest
		// name is the most recent run.
		if newest != nil && entry.Name() <= newestName {
			continue
		}
		dir := filepath.Join(a.backupsDir(), entry.Name())
		pending, err := lolcfg.DetectInterruptedApply(dir)
		if err != nil {
			newest = &RecoveryInfo{Found: true, BackupDir: dir, Invalid: true, Error: err.Error()}
			newestName = entry.Name()
			continue
		}
		if pending == nil {
			continue
		}
		newest = &RecoveryInfo{
			Found:     true,
			BackupDir: pending.BackupDir,
			StartedAt: pending.StartedAt,
			ConfigDir: pending.ConfigDir,
			Files:     pending.Files,
		}
		newestName = entry.Name()
	}
	if newest == nil {
		return RecoveryInfo{}, nil
	}
	return *newest, nil
}

// RecoverBackup restores the files an interrupted apply had already written.
func (a *App) RecoverBackup(backupDir string) (RecoveryResult, error) {
	if err := a.ensureBackupPath(backupDir); err != nil {
		return RecoveryResult{}, err
	}
	inst, err := a.installInfo()
	if err != nil {
		return RecoveryResult{}, err
	}
	written, err := lolcfg.RestoreBackup(backupDir, inst.ConfigDir)
	if err != nil {
		return RecoveryResult{}, err
	}
	running, runningErr := a.ClientRunning()
	if runningErr != nil {
		// Unknown state: tell the caller a restart may be needed rather than
		// claiming the write took effect immediately.
		running = true
	}
	return RecoveryResult{Written: written, ClientRunning: running}, nil
}

func (a *App) ensureBackupPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(a.backupsDir())
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(dir, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("备份路径不在应用目录内")
	}
	return nil
}

// autoBackupTarget saves the logged-in account's current settings before they are
// overwritten, unless that account already has a snapshot or the applied snapshot
// belongs to it.
func (a *App) autoBackupTarget(inst InstallInfo, applied *lolcfg.Snapshot) (string, string, error) {
	account, err := a.currentAccount(inst.Root)
	if err != nil || account.Name == "" {
		return "", "未能读取当前账号，应用前没有自动保存快照", nil
	}
	// AccountID alone is not unique across regions; the platform disambiguates.
	if applied.Manifest.AccountID != "" && account.ID != "" &&
		applied.Manifest.AccountID == account.ID && applied.Manifest.Platform == account.Platform {
		return "", "", nil
	}
	if applied.Manifest.AccountID == "" && applied.Manifest.AccountName == account.Name {
		return "", "", nil
	}
	entries, err := filepath.Glob(filepath.Join(a.snapshotsDir(), "*.lvs"))
	if err != nil {
		return "", "", err
	}
	for _, path := range entries {
		existing, err := lolcfg.LoadSnapshot(path)
		if err != nil {
			continue
		}
		if existing.Manifest.AccountID != "" && account.ID != "" {
			if existing.Manifest.AccountID == account.ID && existing.Manifest.Platform == account.Platform {
				return "", "", nil
			}
			continue
		}
		if existing.Manifest.AccountName == account.Name {
			return "", "", nil
		}
	}
	snap, err := lolcfg.CreateSnapshot(inst.ConfigDir, inst.Region, lolcfg.SnapshotOptions{})
	if err != nil {
		return "", "", err
	}
	snap.Manifest.AccountID = account.ID
	snap.Manifest.AccountName = account.Name
	snap.Manifest.Name = cleanName(account.Name, "", time.Now())
	if err := os.MkdirAll(a.snapshotsDir(), 0o755); err != nil {
		return "", "", err
	}
	path := a.newSnapshotPath()
	if err := snap.Save(path); err != nil {
		return "", "", err
	}
	return path, "", nil
}

func (a *App) buildPlan(snapshotPath string, includeHardware bool) (*lolcfg.Plan, *lolcfg.Snapshot, InstallInfo, error) {
	if strings.TrimSpace(snapshotPath) == "" {
		return nil, nil, InstallInfo{}, fmt.Errorf("缺少快照路径")
	}
	if err := a.ensureSnapshotPath(snapshotPath); err != nil {
		return nil, nil, InstallInfo{}, err
	}
	snap, err := lolcfg.LoadSnapshot(snapshotPath)
	if err != nil {
		return nil, nil, InstallInfo{}, err
	}
	inst, err := a.installInfo()
	if err != nil {
		return nil, nil, InstallInfo{}, err
	}
	target, err := lolcfg.ReadFileSet(inst.ConfigDir)
	if err != nil {
		return nil, nil, InstallInfo{}, err
	}
	plan, err := lolcfg.BuildPlan(snap.FileSet(), target, lolcfg.Options{IncludeHardware: includeHardware})
	if err != nil {
		return nil, nil, InstallInfo{}, err
	}
	return plan, snap, inst, nil
}

func (a *App) installInfo() (InstallInfo, error) {
	a.installMu.RLock()
	override := a.installOverride
	a.installMu.RUnlock()
	if override != "" {
		return infoForConfigDir(override)
	}
	installs, err := a.detectInstalls()
	if err != nil {
		return InstallInfo{}, err
	}
	switch len(installs) {
	case 0:
		return InstallInfo{}, fmt.Errorf("未找到英雄联盟客户端")
	case 1:
		return infoForConfigDir(installs[0].ConfigDir)
	default:
		return InstallInfo{}, fmt.Errorf("检测到 %d 个客户端安装，请手动指定一个", len(installs))
	}
}

func (a *App) detectInstalls() ([]lolcfg.Install, error) {
	if a.installProvider != nil {
		return a.installProvider()
	}
	return lolcfg.DetectInstalls()
}

// InstallOption is one detected client install, for the picker shown when more
// than one is present.
type InstallOption struct {
	Root       string `json:"root"`
	ConfigDir  string `json:"configDir"`
	Region     string `json:"region"`
	RegionName string `json:"regionName"`
	CfgVersion string `json:"cfgVersion"`
	Locked     bool   `json:"locked"`
}

func (a *App) ListInstalls() ([]InstallOption, error) {
	installs, err := a.detectInstalls()
	if err != nil {
		return nil, err
	}
	out := make([]InstallOption, 0, len(installs))
	for _, inst := range installs {
		info, err := infoForConfigDir(inst.ConfigDir)
		if err != nil {
			continue
		}
		out = append(out, InstallOption{
			Root:       info.Root,
			ConfigDir:  info.ConfigDir,
			Region:     info.Region,
			RegionName: lolcfg.RegionName(info.Region),
			CfgVersion: info.CfgVersion,
			Locked:     info.Locked,
		})
	}
	return out, nil
}

func (a *App) resolveInstall(root string) (InstallInfo, error) {
	if strings.TrimSpace(root) == "" {
		return a.installInfo()
	}
	// Resolving an explicit root must not change the global selection: a
	// one-off CLI/create call should not silently redirect later operations.
	cfg, err := resolveConfigDir(root)
	if err != nil {
		return InstallInfo{}, err
	}
	return infoForConfigDir(cfg)
}

func infoForConfigDir(cfg string) (InstallInfo, error) {
	inst, ok := lolcfg.InstallForConfigDir(cfg)
	if !ok {
		return InstallInfo{}, fmt.Errorf("不是有效的英雄联盟配置目录：%s", cfg)
	}
	data, err := os.ReadFile(filepath.Join(cfg, lolcfg.FileGameCFG))
	if err != nil {
		return InstallInfo{}, fmt.Errorf("读取 game.cfg 失败：%w", err)
	}
	ini, _ := lolcfg.ParseINI(data)
	version, _ := ini.Get("General", "CfgVersion")
	locked, _ := lolcfg.IsLocked(cfg)
	return InstallInfo{
		Root:       inst.Root,
		ConfigDir:  cfg,
		Region:     inst.Region,
		CfgVersion: version,
		Locked:     locked,
	}, nil
}

func resolveConfigDir(p string) (string, error) {
	cfg, ok := lolcfg.ResolveConfigDir(p)
	if !ok {
		return "", fmt.Errorf("不是有效的英雄联盟配置目录：%s", p)
	}
	return cfg, nil
}

func snapshotInfo(s *lolcfg.Snapshot, path string) SnapshotInfo {
	name := strings.TrimSpace(s.Manifest.Name)
	if name == "" {
		name = strings.TrimPrefix(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), "loadout-")
	}
	var dpi, pointerSpeed int
	var mouse string
	var accel *bool
	var desktop *lolcfg.DesktopContext
	if c := s.Manifest.Context; c != nil {
		dpi, mouse, pointerSpeed, accel = c.DPI, c.Mouse, c.OSPointerSpeed, c.OSAccel
		desktop = c.Desktop
	}
	return SnapshotInfo{
		Name:           name,
		Account:        s.Manifest.AccountName,
		Path:           path,
		CreatedAt:      s.Manifest.CreatedAt.Local().Format("2006-01-02 15:04"),
		CfgVersion:     s.Manifest.CfgVersion,
		Resolution:     s.Manifest.Resolution,
		FileCount:      len(s.Manifest.Files),
		Platform:       s.Manifest.Platform,
		PlatformName:   riotclient.PlatformName(s.Manifest.Platform),
		Role:           s.Manifest.Role,
		DPI:            dpi,
		Mouse:          mouse,
		OSPointerSpeed: pointerSpeed,
		OSAccel:        accel,
		Desktop:        desktop,
	}
}

func cleanName(name, fallback string, now time.Time) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.TrimSpace(fallback)
	}
	if name == "" {
		name = "配置 " + now.Format("2006-01-02 15:04")
	}
	// Control characters would break the manifest and the UI; drop them.
	runes := []rune{}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			continue
		}
		runes = append(runes, r)
	}
	name = string(runes)
	if len(runes) > 40 {
		name = string(runes[:40])
	}
	return name
}

func (a *App) newSnapshotPath() string {
	now := time.Now()
	for i := 0; i < 100; i++ {
		path := filepath.Join(a.snapshotsDir(), "loadout-"+now.Format("20060102-150405")+fmt.Sprintf("-%09d", now.Nanosecond()+i)+".lvs")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path
		}
	}
	return filepath.Join(a.snapshotsDir(), "loadout-"+now.Format("20060102-150405")+"-"+fmt.Sprint(now.UnixNano())+".lvs")
}

// ensureSnapshotPath keeps snapshot operations inside the app data directory.
func (a *App) ensureSnapshotPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(a.snapshotsDir())
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(dir, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("快照路径不在应用目录内")
	}
	if !strings.EqualFold(filepath.Ext(abs), ".lvs") {
		return fmt.Errorf("不是快照文件")
	}
	return nil
}

func hasWrites(plan *lolcfg.Plan) bool {
	for _, c := range plan.Changes {
		if c.Action == lolcfg.ActionUpdate || c.Action == lolcfg.ActionAdd {
			return true
		}
	}
	return false
}

func toPlanInfo(plan *lolcfg.Plan, snap *lolcfg.Snapshot, inst InstallInfo, path string) PlanInfo {
	info := PlanInfo{
		SourceVersion:    plan.SourceVersion,
		TargetVersion:    plan.TargetVersion,
		AdditionsAllowed: plan.AdditionsAllowed,
		Snapshot:         snapshotInfo(snap, path),
		Install:          inst,
	}
	for _, c := range plan.Changes {
		info.Changes = append(info.Changes, ChangeInfo{
			File:    c.File,
			Section: c.Section,
			Key:     c.Key,
			Old:     c.Old,
			New:     c.New,
			Source:  c.Source,
			Action:  string(c.Action),
			Reason:  c.Reason,
		})
		switch c.Action {
		case lolcfg.ActionUpdate:
			info.Updates++
		case lolcfg.ActionAdd:
			info.Adds++
		case lolcfg.ActionKeepHardware, lolcfg.ActionKeepVersion:
			info.Kept++
		case lolcfg.ActionSkipVersion, lolcfg.ActionSkipSection:
			info.Skipped++
		}
	}
	info.HasWrites = info.Updates+info.Adds > 0
	return info
}
