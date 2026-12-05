package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"loadout-vault/internal/lolcfg"
)

// SchemaBaselineInfo describes the last accepted structural baseline without
// carrying the baseline's full schema.
type SchemaBaselineInfo struct {
	Version    string `json:"version"`
	Hash       string `json:"hash"`
	AcceptedAt string `json:"acceptedAt"`
}

// SchemaSnapshotDiff compares a snapshot's structure against the current
// install. Old is the snapshot, new is the install.
type SchemaSnapshotDiff struct {
	Path string            `json:"path"`
	Name string            `json:"name"`
	Diff lolcfg.SchemaDiff `json:"diff"`
}

// SchemaReport is the read-only structural diagnosis shown in the UI.
type SchemaReport struct {
	Current         lolcfg.Schema       `json:"current"`
	Baseline        *SchemaBaselineInfo `json:"baseline,omitempty"`
	Drift           *lolcfg.SchemaDiff  `json:"drift,omitempty"`
	Snapshot        *SchemaSnapshotDiff `json:"snapshot,omitempty"`
	BaselineCreated bool                `json:"baselineCreated"`
	BaselineError   string              `json:"baselineError,omitempty"`
}

// schemaBaselineFile is the on-disk baseline. Schema carries the complete
// structure (names and types only, never values) so a drift can be explained
// offline.
type schemaBaselineFile struct {
	Version    string        `json:"version"`
	Hash       string        `json:"hash"`
	AcceptedAt string        `json:"acceptedAt"`
	Schema     lolcfg.Schema `json:"schema"`
}

// schemaBaselinePath keeps one baseline per install: a user with both the CN
// and international clients must not see one client's schema as drift in the
// other. The hash avoids putting a full path (with a user name) in the file name.
func (a *App) schemaBaselinePath(configDir string) string {
	key := strings.ToLower(filepath.Clean(configDir))
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(a.appDataDir(), "schema-baseline-"+hex.EncodeToString(sum[:8])+".json")
}

// currentSchema reads the three settings files and builds their schema. It is
// read-only: no write guard and no beginWrite, only the same process lock that
// snapshot/restore take so a concurrent restore cannot be read halfway through.
func (a *App) currentSchema() (lolcfg.Schema, string, error) {
	inst, err := a.installInfo()
	if err != nil {
		return lolcfg.Schema{}, "", err
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	release, err := a.acquireInstallLock(inst)
	if err != nil {
		return lolcfg.Schema{}, "", err
	}
	defer release()
	files, err := lolcfg.ReadFileSet(inst.ConfigDir)
	if err != nil {
		return lolcfg.Schema{}, "", fmt.Errorf("读取设置文件失败：%w", err)
	}
	schema, err := lolcfg.BuildSchema(files)
	if err != nil {
		return lolcfg.Schema{}, "", fmt.Errorf("解析设置结构失败：%w", err)
	}
	return *schema, inst.ConfigDir, nil
}

func (a *App) loadSchemaBaseline(path string) (*schemaBaselineFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var baseline schemaBaselineFile
	if err := json.Unmarshal(data, &baseline); err != nil {
		return nil, fmt.Errorf("结构基线文件损坏：%w", err)
	}
	if baseline.Hash == "" {
		return nil, fmt.Errorf("结构基线文件损坏：缺少 hash")
	}
	return &baseline, nil
}

// writeSchemaBaseline replaces one install's baseline atomically: a crash or
// power loss leaves either the old file or the new one, never a truncated one.
func (a *App) writeSchemaBaseline(path string, baseline schemaBaselineFile) error {
	data, err := json.MarshalIndent(baseline, "", "    ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".schema-baseline-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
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
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// SchemaReport builds the current schema, compares it with the accepted
// baseline and, when snapshotPath is given, with that snapshot. Nothing here
// changes the install; only a missing baseline is created, so the first report
// has a reference point.
func (a *App) SchemaReport(snapshotPath string) (SchemaReport, error) {
	current, configDir, err := a.currentSchema()
	if err != nil {
		return SchemaReport{}, err
	}
	report := SchemaReport{Current: current}
	baselinePath := a.schemaBaselinePath(configDir)

	baseline, err := a.loadSchemaBaseline(baselinePath)
	switch {
	case err == nil:
		report.Baseline = &SchemaBaselineInfo{
			Version:    baseline.Version,
			Hash:       baseline.Hash,
			AcceptedAt: baseline.AcceptedAt,
		}
		if baseline.Hash != current.Hash {
			drift := lolcfg.DiffSchema(&baseline.Schema, &current)
			report.Drift = &drift
		}
	case os.IsNotExist(err):
		acceptedAt := time.Now().UTC().Format(time.RFC3339)
		created := schemaBaselineFile{
			Version:    current.Version,
			Hash:       current.Hash,
			AcceptedAt: acceptedAt,
			Schema:     current,
		}
		if err := a.writeSchemaBaseline(baselinePath, created); err != nil {
			return SchemaReport{}, fmt.Errorf("写入结构基线失败：%w", err)
		}
		report.BaselineCreated = true
		report.Baseline = &SchemaBaselineInfo{
			Version:    created.Version,
			Hash:       created.Hash,
			AcceptedAt: created.AcceptedAt,
		}
	default:
		// A damaged baseline is reported, never overwritten: silently replacing
		// it would hide the corruption and lose the accepted reference.
		report.BaselineError = err.Error()
	}

	if path := strings.TrimSpace(snapshotPath); path != "" {
		if err := a.ensureSnapshotPath(path); err != nil {
			return SchemaReport{}, err
		}
		snap, err := lolcfg.LoadSnapshot(path)
		if err != nil {
			return SchemaReport{}, err
		}
		snapSchema, err := lolcfg.BuildSchema(snap.FileSet())
		if err != nil {
			return SchemaReport{}, fmt.Errorf("解析快照设置结构失败：%w", err)
		}
		name := strings.TrimSpace(snap.Manifest.Name)
		if name == "" {
			name = fallbackSnapshotName(path)
		}
		diff := lolcfg.DiffSchema(snapSchema, &current)
		report.Snapshot = &SchemaSnapshotDiff{Path: path, Name: name, Diff: diff}
	}
	return report, nil
}

// AcceptSchemaBaseline replaces the baseline with the current structure. It is
// the explicit "this drift is expected" action; it does not touch the install.
func (a *App) AcceptSchemaBaseline() (SchemaReport, error) {
	current, configDir, err := a.currentSchema()
	if err != nil {
		return SchemaReport{}, err
	}
	acceptedAt := time.Now().UTC().Format(time.RFC3339)
	baseline := schemaBaselineFile{
		Version:    current.Version,
		Hash:       current.Hash,
		AcceptedAt: acceptedAt,
		Schema:     current,
	}
	if err := a.writeSchemaBaseline(a.schemaBaselinePath(configDir), baseline); err != nil {
		return SchemaReport{}, fmt.Errorf("写入结构基线失败：%w", err)
	}
	return SchemaReport{
		Current: current,
		Baseline: &SchemaBaselineInfo{
			Version:    baseline.Version,
			Hash:       baseline.Hash,
			AcceptedAt: baseline.AcceptedAt,
		},
	}, nil
}
