package lolcfg

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ApplyOptions struct {
	// BackupDir receives the untouched originals before any write. Required.
	BackupDir string
	// EnsureClosed must return an error when the game client is running.
	EnsureClosed func() error
}

type ApplyResult struct {
	Written []string
	Backups []string
}

type pendingWrite struct {
	name     string
	orig     []byte
	data     []byte
	perm     os.FileMode
	readonly bool
}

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
				if !p.Set(inner, c.Section, c.Key, c.New) && !p.Add(inner, c.Section, c.Key, c.New) {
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

	result := &ApplyResult{}
	// Refuse before touching anything if a previous backup is already there:
	// overwriting it would destroy the only older copy of these files.
	for _, pw := range pending {
		if _, err := os.Stat(filepath.Join(opts.BackupDir, pw.name)); err == nil {
			return nil, fmt.Errorf("backup %s already exists in %s", pw.name, opts.BackupDir)
		}
	}
	var done []pendingWrite
	for _, pw := range pending {
		path := filepath.Join(configDir, pw.name)
		backup := filepath.Join(opts.BackupDir, pw.name)
		if err := os.WriteFile(backup, pw.orig, 0o644); err != nil {
			return nil, withRollback(fmt.Errorf("backup %s: %w", pw.name, err), rollback(done, configDir))
		}
		result.Backups = append(result.Backups, backup)

		if pw.readonly {
			if err := os.Chmod(path, pw.perm|0o200); err != nil {
				return nil, withRollback(fmt.Errorf("unlock %s: %w", pw.name, err), rollback(done, configDir))
			}
		}
		if err := writeFileAtomic(path, pw.data, pw.perm|0o200); err != nil {
			_ = os.Chmod(path, pw.perm)
			return nil, withRollback(fmt.Errorf("write %s: %w", pw.name, err), rollback(done, configDir))
		}
		if err := os.Chmod(path, pw.perm); err != nil {
			return nil, withRollback(fmt.Errorf("restore mode on %s: %w", pw.name, err), rollback(append(done, pw), configDir))
		}
		done = append(done, pw)
		result.Written = append(result.Written, pw.name)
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
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
