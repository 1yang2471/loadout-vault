package lolcfg

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// applyJournalName marks a backup directory whose apply has started but not
// finished. A leftover journal is the only evidence that the three files may
// hold a mix of old and new settings.
const applyJournalName = ".applying.json"

// applyJournalCompletedName is the journal after an apply finished but the
// marker could not be removed. It is deliberately a different name: the
// recovery scan must not report a completed apply as interrupted.
const applyJournalCompletedName = ".applying.completed.json"

type applyJournal struct {
	StartedAt string `json:"startedAt"`
	// ConfigDir is the install this apply targeted. Without it a recovery run
	// cannot tell the CN client from the international one.
	ConfigDir string         `json:"configDir,omitempty"`
	Files     []journalEntry `json:"files"`
}

type journalEntry struct {
	Name string `json:"name"`
	Perm uint32 `json:"perm"`
	// Size and SHA256 describe the backup copy. A crash while the backup was
	// being written leaves a truncated file; restoring it would corrupt a
	// target that was still intact. Older journals have neither field, so a
	// zero-size empty backup cannot be told apart from a legacy entry.
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// PendingApply describes a backup directory left behind by an interrupted apply.
type PendingApply struct {
	BackupDir string
	StartedAt string
	ConfigDir string
	Files     []string
}

// DetectInterruptedApply returns nil when the directory has no unfinished apply.
func DetectInterruptedApply(backupDir string) (*PendingApply, error) {
	data, err := os.ReadFile(filepath.Join(backupDir, applyJournalName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var j applyJournal
	if err := json.Unmarshal(data, &j); err != nil {
		return nil, fmt.Errorf("读取写入记录失败: %w", err)
	}
	pending := &PendingApply{BackupDir: backupDir, StartedAt: j.StartedAt, ConfigDir: j.ConfigDir}
	for _, f := range j.Files {
		pending.Files = append(pending.Files, f.Name)
	}
	return pending, nil
}

// RestoreBackup puts the journaled files back from the backup directory. Files
// the interrupted apply never reached have no backup and are left untouched.
func RestoreBackup(backupDir, configDir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(backupDir, applyJournalName))
	if err != nil {
		return nil, fmt.Errorf("没有未完成的写入记录: %w", err)
	}
	var j applyJournal
	if err := json.Unmarshal(data, &j); err != nil {
		return nil, fmt.Errorf("读取写入记录失败: %w", err)
	}
	if strings.TrimSpace(j.ConfigDir) == "" {
		return nil, fmt.Errorf("写入记录缺少客户端安装目录，无法确认恢复目标")
	}
	want, err := filepath.Abs(j.ConfigDir)
	if err != nil {
		return nil, fmt.Errorf("写入记录中的安装目录无效: %w", err)
	}
	got, err := filepath.Abs(configDir)
	if err != nil {
		return nil, fmt.Errorf("当前安装目录无效: %w", err)
	}
	if !strings.EqualFold(want, got) {
		return nil, fmt.Errorf("这份备份属于另一个客户端安装，不能恢复到当前目录")
	}
	type restoreItem struct {
		name string
		data []byte
		perm os.FileMode
	}
	// Verify every backup before writing any of them: a corrupt later entry
	// must not leave the first file already rolled back.
	items := make([]restoreItem, 0, len(j.Files))
	for _, f := range j.Files {
		// The journal is written by us, but a name outside the three known files
		// would still let a tampered file redirect a write anywhere.
		if f.Name != FileGameCFG && f.Name != FileInputINI && f.Name != FilePersisted {
			return nil, fmt.Errorf("写入记录包含未知文件: %s", f.Name)
		}
		orig, err := os.ReadFile(filepath.Join(backupDir, f.Name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		// A crash during the backup write leaves a short file. Never copy that
		// over the target; the journal records what the backup must contain.
		if f.SHA256 != "" && (int64(len(orig)) != f.Size || sha256Hex(orig) != f.SHA256) {
			return nil, fmt.Errorf("备份 %s 与写入记录不一致，拒绝恢复", f.Name)
		}
		items = append(items, restoreItem{name: f.Name, data: orig, perm: journalPerm(f.Perm)})
	}
	written := []string{}
	for _, item := range items {
		path := filepath.Join(configDir, item.name)
		if err := os.Chmod(path, item.perm|0o200); err != nil && !os.IsNotExist(err) {
			return written, fmt.Errorf("解锁 %s: %w", item.name, err)
		}
		if err := writeFileAtomic(path, item.data, item.perm|0o200); err != nil {
			return written, fmt.Errorf("还原 %s: %w", item.name, err)
		}
		if err := os.Chmod(path, item.perm); err != nil {
			return written, fmt.Errorf("还原 %s 权限: %w", item.name, err)
		}
		written = append(written, item.name)
	}
	if err := os.Remove(filepath.Join(backupDir, applyJournalName)); err != nil && !os.IsNotExist(err) {
		return written, err
	}
	return written, nil
}

// journalPerm keeps only permission bits a settings file can meaningfully
// have. A corrupted journal must not chmod the target with setuid or execute
// bits; an empty value falls back to a normal file mode.
func journalPerm(raw uint32) os.FileMode {
	perm := os.FileMode(raw) & 0o666
	if perm&0o400 == 0 {
		// No read bit: not a mode a settings file can be used with, and a
		// corrupted journal must not leave the file unreadable.
		return 0o644
	}
	return perm
}

type ApplyOptions struct {
	// BackupDir receives the untouched originals before any write. Required.
	BackupDir string
	// EnsureClosed must return an error when the game client is running.
	EnsureClosed func() error
}

type ApplyResult struct {
	Written []string
	Backups []string
	// Warning carries a non-fatal problem after every write succeeded, such as
	// a recovery marker that could not be removed.
	Warning string
}

type pendingWrite struct {
	name     string
	orig     []byte
	data     []byte
	perm     os.FileMode
	readonly bool
}

// removeFile is a variable so the journal-cleanup failure path can be tested.
var removeFile = os.Remove

// ApplyPlan writes only update/add changes. It backs up every touched file,
// writes through a temporary file, and restores the original read-only state.
func ApplyPlan(plan *Plan, configDir string, opts ApplyOptions) (*ApplyResult, error) {
	iniChanges := map[string][]Change{}
	persistedChanges := map[string][]Change{}
	for _, c := range plan.Changes {
		if c.Action != ActionUpdate && c.Action != ActionAdd {
			continue
		}
		if strings.HasPrefix(c.File, FilePersisted+":") {
			inner := strings.TrimPrefix(c.File, FilePersisted+":")
			persistedChanges[inner] = append(persistedChanges[inner], c)
		} else {
			iniChanges[c.File] = append(iniChanges[c.File], c)
		}
	}

	var pending []pendingWrite
	for _, name := range []string{FileGameCFG, FileInputINI} {
		changes, ok := iniChanges[name]
		if !ok {
			continue
		}
		path := filepath.Join(configDir, name)
		orig, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		f, err := ParseINI(orig)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		for _, c := range changes {
			if !f.Set(c.Section, c.Key, c.New) && !f.Add(c.Section, c.Key, c.New) {
				return nil, fmt.Errorf("cannot write %s/%s/%s: section is missing", name, c.Section, c.Key)
			}
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		pending = append(pending, pendingWrite{
			name:     name,
			orig:     orig,
			data:     f.Bytes(),
			perm:     info.Mode().Perm(),
			readonly: info.Mode().Perm()&0o200 == 0,
		})
	}

	if len(persistedChanges) > 0 {
		path := filepath.Join(configDir, FilePersisted)
		orig, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", FilePersisted, err)
		}
		p, err := ParsePersisted(orig)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", FilePersisted, err)
		}
		innerNames := make([]string, 0, len(persistedChanges))
		for inner := range persistedChanges {
			innerNames = append(innerNames, inner)
		}
		sort.Strings(innerNames)
		for _, inner := range innerNames {
			for _, c := range persistedChanges[inner] {
				if p.Set(inner, c.Section, c.Key, c.New) {
					continue
				}
				// Set fails for a missing setting and for a value whose type the
				// target cannot hold. Only the former may fall back to Add; an
				// Add on an existing key would create a duplicate entry.
				if p.Has(inner, c.Section, c.Key) {
					return nil, fmt.Errorf("cannot write %s/%s/%s/%s: value type is incompatible", FilePersisted, inner, c.Section, c.Key)
				}
				if !p.Add(inner, c.Section, c.Key, c.New) {
					return nil, fmt.Errorf("cannot write %s/%s/%s/%s: section is missing", FilePersisted, inner, c.Section, c.Key)
				}
			}
		}
		data, err := p.Bytes()
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		pending = append(pending, pendingWrite{
			name:     FilePersisted,
			orig:     orig,
			data:     data,
			perm:     info.Mode().Perm(),
			readonly: info.Mode().Perm()&0o200 == 0,
		})
	}

	if len(pending) == 0 {
		return &ApplyResult{}, nil
	}
	if opts.EnsureClosed != nil {
		if err := opts.EnsureClosed(); err != nil {
			return nil, fmt.Errorf("pre-flight check failed: %w", err)
		}
	}
	if opts.BackupDir == "" {
		return nil, fmt.Errorf("backup directory is required")
	}
	if err := os.MkdirAll(opts.BackupDir, 0o755); err != nil {
		return nil, err
	}

	result := &ApplyResult{Written: []string{}, Backups: []string{}}
	// Refuse before touching anything if a previous backup is already there:
	// overwriting it would destroy the only older copy of these files.
	for _, pw := range pending {
		if _, err := os.Stat(filepath.Join(opts.BackupDir, pw.name)); err == nil {
			return nil, fmt.Errorf("backup %s already exists in %s", pw.name, opts.BackupDir)
		}
	}
	journal := applyJournal{StartedAt: time.Now().UTC().Format(time.RFC3339), ConfigDir: configDir}
	for _, pw := range pending {
		journal.Files = append(journal.Files, journalEntry{
			Name:   pw.name,
			Perm:   uint32(pw.perm),
			Size:   int64(len(pw.orig)),
			SHA256: sha256Hex(pw.orig),
		})
	}
	journalPath := filepath.Join(opts.BackupDir, applyJournalName)
	journalData, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return nil, err
	}
	// The marker goes down before the first write: whatever happens next, the
	// directory can be recognised as an apply that may not have finished.
	// Atomic + synced, so a crash cannot leave a half-written journal that
	// describes backups which do not exist yet.
	if err := writeFileAtomic(journalPath, journalData, 0o644); err != nil {
		return nil, fmt.Errorf("写入恢复标记失败: %w", err)
	}
	var done []pendingWrite
	fail := func(err error) (*ApplyResult, error) {
		failures := rollback(done, configDir)
		if len(failures) == 0 {
			_ = os.Remove(journalPath)
		}
		return nil, withRollback(err, failures)
	}
	for _, pw := range pending {
		path := filepath.Join(configDir, pw.name)
		backup := filepath.Join(opts.BackupDir, pw.name)
		if err := writeFileAtomic(backup, pw.orig, 0o644); err != nil {
			return fail(fmt.Errorf("backup %s: %w", pw.name, err))
		}
		result.Backups = append(result.Backups, backup)

		if pw.readonly {
			if err := os.Chmod(path, pw.perm|0o200); err != nil {
				return fail(fmt.Errorf("unlock %s: %w", pw.name, err))
			}
		}
		if err := writeFileAtomic(path, pw.data, pw.perm|0o200); err != nil {
			_ = os.Chmod(path, pw.perm)
			return fail(fmt.Errorf("write %s: %w", pw.name, err))
		}
		done = append(done, pw)
		if err := os.Chmod(path, pw.perm); err != nil {
			return fail(fmt.Errorf("restore mode on %s: %w", pw.name, err))
		}
		result.Written = append(result.Written, pw.name)
	}
	if err := removeFile(journalPath); err != nil && !os.IsNotExist(err) {
		// The writes are already complete, so this must not turn into a failed
		// restore. Renaming the marker keeps the recovery scan from reporting
		// the finished apply as interrupted.
		completed := filepath.Join(opts.BackupDir, applyJournalCompletedName)
		if rerr := os.Rename(journalPath, completed); rerr != nil {
			result.Warning = "写入已完成，但恢复标记未能清除：" + err.Error()
		}
	}
	return result, nil
}

func withRollback(err error, failures []string) error {
	if len(failures) == 0 {
		return err
	}
	return fmt.Errorf("%w; 回滚也失败：%s", err, strings.Join(failures, "; "))
}

func rollback(done []pendingWrite, configDir string) []string {
	var failures []string
	for _, pw := range done {
		path := filepath.Join(configDir, pw.name)
		if pw.readonly {
			if err := os.Chmod(path, pw.perm|0o200); err != nil {
				failures = append(failures, pw.name+": unlock: "+err.Error())
			}
		}
		if err := writeFileAtomic(path, pw.orig, pw.perm|0o200); err != nil {
			failures = append(failures, pw.name+": restore: "+err.Error())
		}
		if err := os.Chmod(path, pw.perm); err != nil {
			failures = append(failures, pw.name+": mode: "+err.Error())
		}
	}
	return failures
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".loadoutvault-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	// Flush before rename: otherwise a power loss can leave a renamed file
	// with empty or partial content on disk.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
