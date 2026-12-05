package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"loadout-vault/internal/lockfile"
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
	writing         atomic.Int32
	restoring       atomic.Bool
	installMu       sync.RWMutex
	stateMu         sync.Mutex
	galleryBase     string
	logMu           sync.Mutex
	// writeMu serializes operations that touch either the game config files
	// or the snapshot library: a recovery must not roll back files while a
	// restore is still writing them, and a snapshot must not be captured
	// halfway through an apply.
	writeMu sync.Mutex
}

type InstallInfo struct {
	Root       string `json:"root"`
	ConfigDir  string `json:"configDir"`
	Region     string `json:"region"`
	CfgVersion string `json:"cfgVersion"`
	// Locked is nil when the lock state could not be read. The UI must not show
	// an unknown state as "unlocked".
	Locked *bool `json:"locked"`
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
	// Invalid marks a file that is in the snapshot library but cannot be
	// loaded. It must stay visible so the player can delete it.
	Invalid   bool   `json:"invalid"`
	LoadError string `json:"loadError"`
	// Kind is "pre-apply" for the automatic rollback point. LastApplied marks
	// the snapshot the last successful restore wrote. Shared/ShareURL describe
	// the gallery copy, if this snapshot was uploaded from here.
	Kind        string `json:"kind,omitempty"`
	LastApplied bool   `json:"lastApplied,omitempty"`
	Shared      bool   `json:"shared,omitempty"`
	ShareURL    string `json:"shareUrl,omitempty"`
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
	// Token must be passed back to Restore: it proves the plan the player
	// confirmed is still the plan for the files on disk.
	Token string `json:"token"`
}

type RestoreInfo struct {
	Written   []string `json:"written"`
	BackupDir string   `json:"backupDir"`
	Locked    bool     `json:"locked"`
	// PreApply is the rollback point created before this apply. AutoBackup is
	// kept as an alias for older frontends; both name the same snapshot.
	PreApply   string `json:"preApply"`
	AutoBackup string `json:"autoBackup"`
	Warning    string `json:"warning"`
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
		galleryBase:     defaultGalleryBase,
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

// logf appends one line to the GUI log. It never logs account names or setting
// values: this file is for diagnosing swallowed errors and file paths.
func (a *App) logf(format string, args ...any) {
	const maxLogBytes = 1 << 20
	dir := filepath.Join(a.appDataDir(), "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(dir, "app.log")
	a.logMu.Lock()
	defer a.logMu.Unlock()
	if info, err := os.Stat(path); err == nil && info.Size() >= maxLogBytes {
		// One file, bounded: a long-running install cannot grow it forever.
		_ = os.Truncate(path, 0)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	line := time.Now().Format(time.RFC3339) + " " + fmt.Sprintf(format, args...) + "\n"
	_, _ = f.WriteString(line)
}

// beginWrite/endWrite count concurrent state-changing operations. The window
// close guard checks the counter so closing cannot interrupt a restore, a
// recovery, or a lock toggle.
func (a *App) beginWrite() { a.writing.Add(1) }
func (a *App) endWrite()   { a.writing.Add(-1) }

// acquireInstallLock takes the cross-process lock for one install. It keeps the
// GUI and the CLI from touching the same install at the same time; because the
// lock file lives inside the install, different Windows users of the same
// install exclude each other too. Callers must already hold writeMu: the order
// is always writeMu, then the install lock.
func (a *App) acquireInstallLock(inst InstallInfo) (func(), error) {
	lock, err := lockfile.Acquire(lockfile.PathForConfigDir(inst.ConfigDir))
	if err != nil {
		if errors.Is(err, lockfile.ErrBusy) {
			return nil, fmt.Errorf("另一个 LoadoutVault 进程正在读写设置，请稍后再试")
		}
		return nil, fmt.Errorf("获取进程锁失败：%w", err)
	}
	return func() { _ = lock.Release() }, nil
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

// updateReleasesPrefix is the only path this build may open in a browser.
// Keep it in sync with update.RepoReleases and the site's download link.
const updateReleasesPrefix = "/sunrise2471/loadout-vault/releases/"

// validUpdateURL reports whether raw points at this project's release pages.
// The URL comes from the frontend, so parsing it is not optional: a plain
// string prefix would accept https://github.com.evil.example/... and paths that
// climb out with "..". Escaped characters are rejected outright because they
// can hide either.
func validUpdateURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		return false
	}
	if u.RawPath != "" || strings.Contains(raw, "%") || strings.Contains(raw, `\`) {
		return false
	}
	if !strings.HasPrefix(u.Path, updateReleasesPrefix) {
		return false
	}
	clean := path.Clean(u.Path)
	// The release root ("/releases/") cleans to a path without the trailing
	// slash; both it and anything below it are allowed.
	if clean != strings.TrimSuffix(updateReleasesPrefix, "/") && !strings.HasPrefix(clean, updateReleasesPrefix) {
		return false
	}
	return true
}

func (a *App) OpenUpdatePage(url string) error {
	// The URL comes from the frontend, so only a project release page may open.
	if !validUpdateURL(url) {
		return fmt.Errorf("不是项目的发布页")
	}
	// Wails v2's runtime.BrowserOpenURL has no return value, so there is no
	// browser error to propagate here.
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
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	// The write guard covers the whole operation, including install resolution,
	// so the window close guard cannot interrupt it.
	a.beginWrite()
	defer a.endWrite()
	inst, err := a.installInfo()
	if err != nil {
		a.logf("切换锁定失败（定位安装）: %v", err)
		return InstallInfo{}, err
	}
	release, err := a.acquireInstallLock(inst)
	if err != nil {
		a.logf("切换锁定失败（进程锁）: %v", err)
		return InstallInfo{}, err
	}
	defer release()
	if a.ensureClosed != nil {
		if err := a.ensureClosed(); err != nil {
			a.logf("切换锁定失败（客户端未关闭）: %v", err)
			return InstallInfo{}, err
		}
	}
	if err := lolcfg.SetLocked(inst.ConfigDir, locked); err != nil {
		a.logf("切换锁定失败（%s）: %v", inst.ConfigDir, err)
		return InstallInfo{}, err
	}
	return infoForConfigDir(inst.ConfigDir)
}

func (a *App) ListSnapshots() ([]SnapshotInfo, error) {
	entries, err := filepath.Glob(filepath.Join(a.snapshotsDir(), "*.lvs"))
	if err != nil {
		return nil, err
	}
	type snapshotEntry struct {
		info    SnapshotInfo
		created time.Time
		file    string
	}
	items := make([]snapshotEntry, 0, len(entries))
	lastApplied := a.lastAppliedPath()
	shares := a.sharesByPath()
	for _, path := range entries {
		file := filepath.Base(path)
		manifest, err := lolcfg.LoadManifest(path)
		if err != nil {
			items = append(items, snapshotEntry{
				info: SnapshotInfo{
					Name:      fallbackSnapshotName(path),
					Path:      path,
					Invalid:   true,
					LoadError: err.Error(),
				},
				file: file,
			})
			continue
		}
		info := snapshotInfoFromManifest(manifest, path)
		if lastApplied != "" && sharePathKey(info.Path) == sharePathKey(lastApplied) {
			info.LastApplied = true
		}
		if rec, ok := shares[sharePathKey(info.Path)]; ok {
			info.Shared = true
			info.ShareURL = rec.URL
		}
		items = append(items, snapshotEntry{
			info:    info,
			created: manifest.CreatedAt,
			file:    file,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].created.Equal(items[j].created) {
			return items[i].created.After(items[j].created)
		}
		return items[i].file < items[j].file
	})
	out := make([]SnapshotInfo, 0, len(items))
	for _, item := range items {
		out = append(out, item.info)
	}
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
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	inst, err := a.resolveInstall(installRoot)
	if err != nil {
		return SnapshotInfo{}, err
	}
	release, err := a.acquireInstallLock(inst)
	if err != nil {
		a.logf("创建快照失败（进程锁）: %v", err)
		return SnapshotInfo{}, err
	}
	defer release()
	var ctx lolcfg.SnapshotContext
	if clean := sanitizeContext(&lolcfg.SnapshotContext{DPI: meta.DPI, Mouse: meta.Mouse, OSPointerSpeed: meta.OSPointerSpeed, OSAccel: meta.OSAccel}); clean != nil {
		ctx = *clean
	}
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
		ctx.Desktop = sanitizeDesktop(&lolcfg.DesktopContext{
			Width:        display.Width,
			Height:       display.Height,
			RefreshHz:    display.RefreshHz,
			ScalePercent: display.ScalePercent,
		})
	}
	opts := lolcfg.SnapshotOptions{Role: cleanRole(meta.Role)}
	if !ctx.Empty() {
		opts.Context = &ctx
	}
	snap, err := lolcfg.CreateSnapshot(inst.ConfigDir, inst.Region, opts)
	if err != nil {
		return SnapshotInfo{}, err
	}
	account, err := a.currentAccount(inst.Root)
	if err != nil {
		a.logf("创建快照时读取当前账号失败（%s）: %v", inst.Root, err)
	}
	if account.Name != "" {
		snap.Manifest.AccountID = account.ID
		snap.Manifest.AccountName = account.Name
	}
	if account.Platform != "" {
		snap.Manifest.Platform = sanitizePlatform(account.Platform)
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
	var desktop *lolcfg.DesktopContext
	// Desktop display is captured, not edited: keep it when the player edits
	// the rest of the feel profile.
	if snap.Manifest.Context != nil {
		desktop = sanitizeDesktop(snap.Manifest.Context.Desktop)
	}
	ctx := sanitizeContext(&lolcfg.SnapshotContext{
		DPI:            meta.DPI,
		Mouse:          meta.Mouse,
		OSPointerSpeed: meta.OSPointerSpeed,
		OSAccel:        meta.OSAccel,
		Desktop:        desktop,
	})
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
	// Deleting the local file would orphan the public copy and its revoke code.
	// Make the user revoke first instead of silently leaving an unmanageable
	// upload behind.
	if _, ok := a.shareForPath(path); ok {
		return fmt.Errorf("这份快照已分享到设置库，请先撤回再删除")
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
	// Imported files come from another machine; keep the optional metadata in
	// the same ranges the site and the docs use instead of trusting the file.
	snap.Manifest.Context = sanitizeContext(snap.Manifest.Context)
	snap.Manifest.Role = cleanRole(snap.Manifest.Role)
	snap.Manifest.Platform = sanitizePlatform(snap.Manifest.Platform)
	// An imported file is a user snapshot, never this machine's rollback point.
	snap.Manifest.Kind = ""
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
	out.Manifest.Kind = ""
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
	// The same control-character and length policy as cleanName: this name is
	// written to a file and shown in the share dialog.
	name = strings.TrimSpace(cleanText(strings.TrimSpace(name), 40))
	if name == "" || name == snap.Manifest.AccountName {
		name = "分享快照"
	}
	out.Manifest.Name = name
	out.Manifest.AccountID = ""
	out.Manifest.AccountName = ""
	return &out
}

func safeFileStem(name string) string {
	const maxStemRunes = 60
	name = strings.TrimSpace(cleanText(strings.TrimSpace(name), maxStemRunes))
	if name == "" {
		return "分享快照"
	}
	replacer := strings.NewReplacer("\\", "-", "/", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	name = strings.TrimRight(replacer.Replace(name), " .")
	if name == "" {
		return "分享快照"
	}
	if windowsReservedName(name) {
		name = "快照-" + name
		if runes := []rune(name); len(runes) > maxStemRunes {
			name = string(runes[:maxStemRunes])
		}
	}
	return name
}

// windowsReservedName covers the device names Windows refuses even with an
// extension (CON.txt is the console, not a file).
func windowsReservedName(name string) bool {
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	case "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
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
	// A copy is a normal user snapshot; copying a rollback point must not make
	// another rollback point that the auto-selector has to ignore.
	snap.Manifest.Kind = ""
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

func (a *App) Restore(snapshotPath string, includeHardware bool, allowRunning bool, planToken string, preApplyName string) (RestoreInfo, error) {
	if !a.restoring.CompareAndSwap(false, true) {
		return RestoreInfo{}, fmt.Errorf("另一个还原正在进行")
	}
	defer a.restoring.Store(false)
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	// The write guard covers the whole operation, including install resolution,
	// so the window close guard cannot interrupt it.
	a.beginWrite()
	defer a.endWrite()
	inst, err := a.installInfo()
	if err != nil {
		a.logf("还原失败（定位安装）: %v", err)
		return RestoreInfo{}, err
	}
	release, err := a.acquireInstallLock(inst)
	if err != nil {
		a.logf("还原失败（进程锁）: %v", err)
		return RestoreInfo{}, err
	}
	defer release()
	// Check the cheap precondition before reading the snapshot and target files.
	if strings.TrimSpace(planToken) == "" {
		return RestoreInfo{}, fmt.Errorf("缺少计划标识，请重新预览后再还原")
	}
	plan, _, planInst, err := a.buildPlan(snapshotPath, includeHardware)
	if err != nil {
		a.logf("还原失败（读取计划）: %v", err)
		return RestoreInfo{}, err
	}
	// The plan must belong to the install that is locked: UseInstall can move
	// the selection between the lock and the plan build.
	if !strings.EqualFold(planInst.ConfigDir, inst.ConfigDir) {
		a.logf("还原失败（安装路径在加锁后发生变化）: %s -> %s", inst.ConfigDir, planInst.ConfigDir)
		return RestoreInfo{}, fmt.Errorf("安装路径在加锁后发生变化，请重试")
	}
	if plan.Token != planToken {
		return RestoreInfo{}, fmt.Errorf("设置文件或快照在预览后发生了变化，请重新预览后再还原")
	}
	if !hasWrites(plan) {
		return RestoreInfo{}, fmt.Errorf("没有需要写入的项")
	}
	ensureClosed := a.ensureClosed
	if allowRunning {
		ensureClosed = nil
	} else if ensureClosed != nil {
		if err := ensureClosed(); err != nil {
			a.logf("还原被客户端守卫阻止（%s）: %v", inst.ConfigDir, err)
			return RestoreInfo{}, err
		}
	}
	preApply, backupWarning, err := a.createPreApplySnapshot(inst, preApplyName)
	if err != nil {
		a.logf("还原前保存回滚点失败（%s）: %v", inst.ConfigDir, err)
		return RestoreInfo{}, fmt.Errorf("保存回滚点失败：%w", err)
	}
	// Re-read once more after the guard/backup work: the game or the user can
	// still change the files while those run.
	fresh, _, _, err := a.buildPlan(snapshotPath, includeHardware)
	if err != nil {
		a.discardPreApply(preApply)
		return RestoreInfo{}, err
	}
	if fresh.Token != plan.Token {
		a.discardPreApply(preApply)
		return RestoreInfo{}, fmt.Errorf("设置文件或快照在预览后发生了变化，请重新预览后再还原")
	}
	if err := os.MkdirAll(a.backupsDir(), 0o755); err != nil {
		a.discardPreApply(preApply)
		a.logf("还原创建备份目录失败（%s）: %v", a.backupsDir(), err)
		return RestoreInfo{}, err
	}
	backup, err := os.MkdirTemp(a.backupsDir(), "restore-"+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		a.discardPreApply(preApply)
		a.logf("还原创建备份目录失败（%s）: %v", a.backupsDir(), err)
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
		a.logf("还原写入失败（%s，备份 %s）: %v", inst.ConfigDir, backup, err)
		return RestoreInfo{
			BackupDir:  backup,
			PreApply:   preApply,
			AutoBackup: preApply,
			Failed:     true,
			Message:    err.Error(),
			Warning:    backupWarning,
		}, nil
	}
	warning := backupWarning
	if result.Warning != "" {
		if warning != "" {
			warning += " "
		}
		warning += result.Warning
	}
	if err := a.setLastApplied(snapshotPath); err != nil {
		a.logf("记录上次应用失败（%s）: %v", snapshotPath, err)
		if warning != "" {
			warning += " "
		}
		warning += "设置已写入，但无法记录上次应用：" + err.Error()
	}
	locked, err := lolcfg.IsLocked(inst.ConfigDir)
	if err != nil {
		a.logf("还原后读取锁定状态失败（%s）: %v", inst.ConfigDir, err)
		if warning != "" {
			warning += " "
		}
		warning += "设置已写入，但读取锁定状态失败：" + err.Error()
		return RestoreInfo{
			Written:    result.Written,
			BackupDir:  backup,
			PreApply:   preApply,
			AutoBackup: preApply,
			Warning:    warning,
		}, nil
	}
	return RestoreInfo{Written: result.Written, BackupDir: backup, Locked: locked, PreApply: preApply, AutoBackup: preApply, Warning: warning}, nil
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
	// NewerInvalid reports a damaged, newer journal that cannot be restored but
	// must not be hidden behind an older valid recovery.
	NewerInvalid      bool   `json:"newerInvalid,omitempty"`
	NewerInvalidDir   string `json:"newerInvalidDir,omitempty"`
	NewerInvalidError string `json:"newerInvalidError,omitempty"`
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
	var newestValid, newestInvalid *RecoveryInfo
	var validName, invalidName string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// Backup directories are named restore-<timestamp>-*, so the greatest
		// name is the most recent run. Track valid and invalid runs separately:
		// a fresh broken journal must not hide an older one that can still be
		// restored.
		dir := filepath.Join(a.backupsDir(), entry.Name())
		pending, err := lolcfg.DetectInterruptedApply(dir)
		if err != nil {
			if newestInvalid == nil || entry.Name() > invalidName {
				newestInvalid = &RecoveryInfo{Found: true, BackupDir: dir, Invalid: true, Error: err.Error()}
				invalidName = entry.Name()
			}
			continue
		}
		if pending == nil || entry.Name() <= validName {
			continue
		}
		newestValid = &RecoveryInfo{
			Found:     true,
			BackupDir: pending.BackupDir,
			StartedAt: pending.StartedAt,
			ConfigDir: pending.ConfigDir,
			Files:     pending.Files,
		}
		validName = entry.Name()
	}
	if newestValid != nil {
		if newestInvalid != nil && invalidName > validName {
			newestValid.NewerInvalid = true
			newestValid.NewerInvalidDir = newestInvalid.BackupDir
			newestValid.NewerInvalidError = newestInvalid.Error
		}
		return *newestValid, nil
	}
	if newestInvalid != nil {
		return *newestInvalid, nil
	}
	return RecoveryInfo{}, nil
}

// RecoverBackup restores the files an interrupted apply had already written.
func (a *App) RecoverBackup(backupDir string) (RecoveryResult, error) {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	// The write guard must already cover install resolution: the window close
	// guard must not interrupt the operation while the install is being found.
	a.beginWrite()
	defer a.endWrite()
	if err := a.ensureBackupPath(backupDir); err != nil {
		a.logf("恢复备份失败（%s）: %v", backupDir, err)
		return RecoveryResult{}, err
	}
	inst, err := a.installInfo()
	if err != nil {
		a.logf("恢复备份失败（定位安装）: %v", err)
		return RecoveryResult{}, err
	}
	release, err := a.acquireInstallLock(inst)
	if err != nil {
		a.logf("恢复备份失败（进程锁）: %v", err)
		return RecoveryResult{}, err
	}
	defer release()
	written, err := lolcfg.RestoreBackup(backupDir, inst.ConfigDir)
	if err != nil {
		a.logf("恢复备份失败（%s -> %s）: %v", backupDir, inst.ConfigDir, err)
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

// createPreApplySnapshot always saves the current settings before a write, so
// every apply has a user-visible rollback point even when the account cannot be
// read or already has other snapshots. A failure here aborts the apply: writing
// without a way back is worse than not writing.
func (a *App) createPreApplySnapshot(inst InstallInfo, name string) (string, string, error) {
	var warning string
	account, err := a.currentAccount(inst.Root)
	if err != nil {
		a.logf("保存回滚点前读取当前账号失败（%s）: %v", inst.Root, err)
		warning = "未能读取当前账号，回滚点没有账号信息"
	} else if account.Name == "" {
		a.logf("保存回滚点前未读取到当前账号（%s）", inst.Root)
		warning = "未能读取当前账号，回滚点没有账号信息"
	}
	snap, err := lolcfg.CreateSnapshot(inst.ConfigDir, inst.Region, lolcfg.SnapshotOptions{})
	if err != nil {
		return "", warning, err
	}
	snap.Manifest.Kind = "pre-apply"
	if account.Name != "" {
		snap.Manifest.AccountID = account.ID
		snap.Manifest.AccountName = account.Name
		snap.Manifest.Platform = sanitizePlatform(account.Platform)
	}
	if strings.TrimSpace(name) == "" {
		name = "回滚点 " + time.Now().Format("01-02 15:04")
	}
	snap.Manifest.Name = cleanName(name, account.Name, time.Now())
	if err := os.MkdirAll(a.snapshotsDir(), 0o755); err != nil {
		return "", warning, err
	}
	path := a.newSnapshotPath()
	if err := snap.Save(path); err != nil {
		return "", warning, err
	}
	return path, warning, nil
}

// discardPreApply removes a rollback point created by this Restore call when
// the apply stops before writing anything. The file is not referenced by
// state yet, so leaving it would only add an orphan to the library.
func (a *App) discardPreApply(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		a.logf("清理未使用的回滚点失败（%s）: %v", path, err)
	}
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
	Locked     *bool  `json:"locked"`
	// Error keeps a detected install visible when its details cannot be read,
	// instead of silently dropping it from the picker.
	Error string `json:"error,omitempty"`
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
			out = append(out, InstallOption{
				Root:       inst.Root,
				ConfigDir:  inst.ConfigDir,
				Region:     inst.Region,
				RegionName: lolcfg.RegionName(inst.Region),
				Error:      err.Error(),
			})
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
	return InstallInfo{
		Root:       inst.Root,
		ConfigDir:  cfg,
		Region:     inst.Region,
		CfgVersion: version,
		Locked:     lockState(cfg),
	}, nil
}

func lockState(configDir string) *bool {
	locked, err := lolcfg.IsLocked(configDir)
	if err != nil {
		return nil
	}
	return &locked
}

func resolveConfigDir(p string) (string, error) {
	cfg, ok := lolcfg.ResolveConfigDir(p)
	if !ok {
		return "", fmt.Errorf("不是有效的英雄联盟配置目录：%s", p)
	}
	return cfg, nil
}

func snapshotInfo(s *lolcfg.Snapshot, path string) SnapshotInfo {
	return snapshotInfoFromManifest(&s.Manifest, path)
}

func snapshotInfoFromManifest(m *lolcfg.Manifest, path string) SnapshotInfo {
	name := strings.TrimSpace(m.Name)
	if name == "" {
		name = fallbackSnapshotName(path)
	}
	var dpi, pointerSpeed int
	var mouse string
	var accel *bool
	var desktop *lolcfg.DesktopContext
	if c := m.Context; c != nil {
		dpi, mouse, pointerSpeed, accel = c.DPI, c.Mouse, c.OSPointerSpeed, c.OSAccel
		desktop = c.Desktop
	}
	return SnapshotInfo{
		Name:           name,
		Account:        m.AccountName,
		Path:           path,
		CreatedAt:      m.CreatedAt.Local().Format("2006-01-02 15:04"),
		CfgVersion:     m.CfgVersion,
		Resolution:     m.Resolution,
		FileCount:      len(m.Files),
		Platform:       m.Platform,
		PlatformName:   riotclient.PlatformName(m.Platform),
		Role:           m.Role,
		DPI:            dpi,
		Mouse:          mouse,
		OSPointerSpeed: pointerSpeed,
		OSAccel:        accel,
		Desktop:        desktop,
		Kind:           m.Kind,
	}
}

func fallbackSnapshotName(path string) string {
	return strings.TrimPrefix(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), "loadout-")
}

// cleanText drops control characters and caps the rune count. Both the display
// name and the share filename go through it.
func cleanText(value string, max int) string {
	var b strings.Builder
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if max > 0 {
		if runes := []rune(out); len(runes) > max {
			out = string(runes[:max])
		}
	}
	return out
}

func cleanName(name, fallback string, now time.Time) string {
	name = strings.TrimSpace(cleanText(strings.TrimSpace(name), 40))
	if name == "" {
		name = strings.TrimSpace(cleanText(strings.TrimSpace(fallback), 40))
	}
	if name == "" {
		name = "配置 " + now.Format("2006-01-02 15:04")
	}
	return name
}

// sanitizeContext is shared by create/edit/import. Out-of-range values are
// dropped rather than rejected, matching the site and the snapshot docs.
func sanitizeContext(in *lolcfg.SnapshotContext) *lolcfg.SnapshotContext {
	if in == nil {
		return nil
	}
	out := lolcfg.SnapshotContext{}
	if in.DPI >= 1 && in.DPI <= 32000 {
		out.DPI = in.DPI
	}
	out.Mouse = strings.TrimSpace(cleanText(in.Mouse, 40))
	if in.OSPointerSpeed >= 1 && in.OSPointerSpeed <= 20 {
		out.OSPointerSpeed = in.OSPointerSpeed
	}
	out.OSAccel = in.OSAccel
	out.Desktop = sanitizeDesktop(in.Desktop)
	if out.Empty() {
		return nil
	}
	return &out
}

func sanitizeDesktop(in *lolcfg.DesktopContext) *lolcfg.DesktopContext {
	if in == nil {
		return nil
	}
	out := lolcfg.DesktopContext{}
	if in.Width >= 640 && in.Width <= 10000 && in.Height >= 480 && in.Height <= 10000 {
		out.Width, out.Height = in.Width, in.Height
	}
	if in.RefreshHz >= 20 && in.RefreshHz <= 1000 {
		out.RefreshHz = in.RefreshHz
	}
	if in.ScalePercent >= 50 && in.ScalePercent <= 500 {
		out.ScalePercent = in.ScalePercent
	}
	if out == (lolcfg.DesktopContext{}) {
		return nil
	}
	return &out
}

func sanitizePlatform(platform string) string {
	platform = strings.ToUpper(strings.TrimSpace(platform))
	if len(platform) < 1 || len(platform) > 12 {
		return ""
	}
	for _, r := range platform {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return ""
		}
	}
	return platform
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
		Token:            plan.Token,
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
