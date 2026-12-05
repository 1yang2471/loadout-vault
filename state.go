package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Local state is a convenience, never a source of truth: a missing or corrupt
// file must fall back to "nothing remembered" instead of failing the library.
const (
	stateFileName  = "state.json"
	sharesFileName = "shares.json"
)

type localState struct {
	// LastApplied is the snapshot the last successful restore wrote. The UI
	// prefers it at startup so an apply-backup ("pre-apply" snapshot) cannot
	// steal the selection just by being newer.
	LastApplied string `json:"lastApplied,omitempty"`
}

type shareRecord struct {
	ID           string `json:"id"`
	URL          string `json:"url"`
	Token        string `json:"token"`
	SnapshotPath string `json:"snapshotPath"`
	SnapshotName string `json:"snapshotName,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

type shareState struct {
	Shares []shareRecord `json:"shares"`
}

// LocalStateInfo reports a local-state problem the UI should show. A corrupt
// shares file is preserved, but its revoke tokens are no longer known to the
// app; deleting a snapshot before the backup is handled could orphan a public
// copy, so the UI warns instead of silently treating it as "never shared".
type LocalStateInfo struct {
	SharesCorrupt bool   `json:"sharesCorrupt"`
	SharesBackup  string `json:"sharesBackup,omitempty"`
}

func (a *App) statePath() string {
	return filepath.Join(a.appDataDir(), stateFileName)
}

func (a *App) sharesPath() string {
	return filepath.Join(a.appDataDir(), sharesFileName)
}

func (a *App) readStateLocked() localState {
	var st localState
	data, err := os.ReadFile(a.statePath())
	if err != nil {
		if !os.IsNotExist(err) {
			a.logf("读取本地状态失败：%v", err)
		}
		return st
	}
	if err := json.Unmarshal(data, &st); err != nil {
		a.logf("本地状态损坏，已忽略：%v", err)
		return localState{}
	}
	return st
}

func (a *App) writeStateLocked(st localState) error {
	return writeJSONAtomic(a.statePath(), st, 0o600)
}

// lastAppliedPath returns the remembered snapshot only if it still exists and
// still lives inside the snapshot library.
func (a *App) lastAppliedPath() string {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	path := strings.TrimSpace(a.readStateLocked().LastApplied)
	if path == "" {
		return ""
	}
	if err := a.ensureSnapshotPath(path); err != nil {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return filepath.Clean(path)
}

func (a *App) setLastApplied(path string) error {
	if err := a.ensureSnapshotPath(path); err != nil {
		return err
	}
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	st := a.readStateLocked()
	st.LastApplied = filepath.Clean(path)
	return a.writeStateLocked(st)
}

func (a *App) readSharesLocked() shareState {
	var state shareState
	data, err := os.ReadFile(a.sharesPath())
	if err != nil {
		if !os.IsNotExist(err) {
			a.logf("读取分享记录失败：%v", err)
		}
		return state
	}
	if err := json.Unmarshal(data, &state); err != nil {
		// The raw token exists only in this file. Do not let the next write
		// silently destroy the last copy of it: keep one fixed-name backup for
		// discoverability, and a timestamped one if a later corruption happens.
		a.logf("分享记录损坏，已保留原文件：%v", err)
		backup := a.sharesPath() + ".corrupt"
		if _, statErr := os.Stat(backup); statErr == nil {
			backup = a.sharesPath() + ".corrupt-" + time.Now().UTC().Format("20060102-150405.000000000")
		}
		if renameErr := os.Rename(a.sharesPath(), backup); renameErr != nil {
			a.logf("保留损坏的分享记录失败：%v", renameErr)
			// Rename can fail when another process holds the file; copy the
			// bytes so a later write cannot erase the only copy of the tokens.
			if writeErr := os.WriteFile(backup, data, 0o600); writeErr != nil {
				a.logf("复制损坏的分享记录失败：%v", writeErr)
			}
		}
		return shareState{}
	}
	return state
}

func (a *App) writeSharesLocked(state shareState) error {
	return writeJSONAtomic(a.sharesPath(), state, 0o600)
}

// LocalState preserves a corrupt live file first, then reports the newest
// preserved backup. The warning stays until the player moves or deletes that
// file (after saving any tokens they still need).
func (a *App) LocalState() LocalStateInfo {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	// This moves a corrupt live file to its .corrupt backup; the returned
	// share state is irrelevant here.
	_ = a.readSharesLocked()
	info := LocalStateInfo{}
	matches, err := filepath.Glob(a.sharesPath() + ".corrupt*")
	if err != nil || len(matches) == 0 {
		return info
	}
	sort.Strings(matches)
	info.SharesCorrupt = true
	info.SharesBackup = matches[len(matches)-1]
	return info
}

// sharesByPath maps a cleaned snapshot path to its uploaded gallery copy. The
// UI uses it to show "already shared" and offer a revoke.
func (a *App) sharesByPath() map[string]shareRecord {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	out := map[string]shareRecord{}
	for _, rec := range a.readSharesLocked().Shares {
		if rec.ID == "" || rec.Token == "" || rec.SnapshotPath == "" {
			continue
		}
		out[sharePathKey(rec.SnapshotPath)] = rec
	}
	return out
}

func sharePathKey(path string) string {
	return strings.ToLower(filepath.Clean(path))
}

func (a *App) shareForPath(path string) (shareRecord, bool) {
	rec, ok := a.sharesByPath()[sharePathKey(path)]
	return rec, ok
}

func (a *App) addShareRecord(rec shareRecord) error {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	state := a.readSharesLocked()
	state.Shares = append(state.Shares, rec)
	return a.writeSharesLocked(state)
}

func (a *App) removeShareRecord(id string) error {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	state := a.readSharesLocked()
	out := state.Shares[:0]
	for _, rec := range state.Shares {
		if rec.ID != id {
			out = append(out, rec)
		}
	}
	state.Shares = out
	return a.writeSharesLocked(state)
}

// writeJSONAtomic is the small-file equivalent of lolcfg's snapshot save:
// encode to a temp file in the same directory, sync, close, then rename.
func writeJSONAtomic(path string, value any, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".loadoutvault-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	enc := json.NewEncoder(tmp)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("保存本地状态失败：%w", err)
	}
	return nil
}
