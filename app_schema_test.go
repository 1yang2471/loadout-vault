package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loadout-vault/internal/lolcfg"
)

func findSchemaChange(t *testing.T, changes []lolcfg.SchemaChange, file, group, section, key string) lolcfg.SchemaChange {
	t.Helper()
	for _, c := range changes {
		if c.File == file && c.Group == group && c.Section == section && c.Key == key {
			return c
		}
	}
	t.Fatalf("no change for %s %q %s.%s in %+v", file, group, section, key, changes)
	return lolcfg.SchemaChange{}
}

func TestSchemaReportCreatesBaseline(t *testing.T) {
	app, cfg := newTestInstall(t)
	gameBefore := mustRead(t, filepath.Join(cfg, lolcfg.FileGameCFG))
	persistedBefore := mustRead(t, filepath.Join(cfg, lolcfg.FilePersisted))

	report, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport: %v", err)
	}
	if !report.BaselineCreated {
		t.Fatal("first report did not create the baseline")
	}
	if report.Drift != nil {
		t.Fatalf("first report has drift: %+v", report.Drift)
	}
	if report.Baseline == nil {
		t.Fatal("first report has no baseline info")
	}
	if report.Current.Version != "16.23.843.7614" {
		t.Fatalf("Current.Version = %q", report.Current.Version)
	}
	if len(report.Current.Files) != 3 {
		t.Fatalf("Current.Files = %+v; want the three settings files", report.Current.Files)
	}
	if report.Baseline.Hash != report.Current.Hash || report.Baseline.Version != report.Current.Version {
		t.Fatalf("Baseline = %+v; want current %s/%s", report.Baseline, report.Current.Version, report.Current.Hash)
	}
	if report.Baseline.AcceptedAt == "" {
		t.Fatal("Baseline.AcceptedAt is empty")
	}

	// Reporting must not change the install.
	if got := mustRead(t, filepath.Join(cfg, lolcfg.FileGameCFG)); string(got) != string(gameBefore) {
		t.Fatal("SchemaReport modified game.cfg")
	}
	if got := mustRead(t, filepath.Join(cfg, lolcfg.FilePersisted)); string(got) != string(persistedBefore) {
		t.Fatal("SchemaReport modified PersistedSettings.json")
	}

	data := mustRead(t, app.schemaBaselinePath(cfg))
	for _, value := range []string{"1080", "1920", "[Esc]"} {
		if strings.Contains(string(data), value) {
			t.Fatalf("baseline file contains a setting value %q: %s", value, data)
		}
	}
	var stored schemaBaselineFile
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("baseline is not valid JSON: %v", err)
	}
	if stored.Version != report.Current.Version || stored.Hash != report.Current.Hash || stored.Schema.Hash != report.Current.Hash {
		t.Fatalf("stored baseline = %+v; want the current schema", stored)
	}
	if stored.AcceptedAt != report.Baseline.AcceptedAt {
		t.Fatalf("stored acceptedAt = %q; want %q", stored.AcceptedAt, report.Baseline.AcceptedAt)
	}

	second, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("second SchemaReport: %v", err)
	}
	if second.BaselineCreated {
		t.Fatal("second report created the baseline again")
	}
	if second.Drift != nil {
		t.Fatalf("second report has drift: %+v", second.Drift)
	}
	if second.Baseline == nil || second.Baseline.AcceptedAt != report.Baseline.AcceptedAt {
		t.Fatalf("second baseline = %+v; want the first one", second.Baseline)
	}
}

func TestSchemaReportDriftAfterKeyAdded(t *testing.T) {
	app, cfg := newTestInstall(t)
	if _, err := app.SchemaReport(""); err != nil {
		t.Fatalf("initial SchemaReport: %v", err)
	}

	path := filepath.Join(cfg, lolcfg.FileGameCFG)
	data := mustRead(t, path)
	data = append(data, []byte("NewKey=1\n")...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport after edit: %v", err)
	}
	if report.Baseline == nil || report.Baseline.Hash == report.Current.Hash {
		t.Fatal("baseline hash did not stay behind the current structure")
	}
	if report.Drift == nil {
		t.Fatal("no drift reported after adding a key")
	}
	drift := report.Drift
	if len(drift.Added) != 1 || len(drift.Removed) != 0 || len(drift.TypeChanged) != 0 {
		t.Fatalf("drift = %+v; want exactly one added key", drift)
	}
	added := findSchemaChange(t, drift.Added, lolcfg.FileGameCFG, "", "General", "NewKey")
	if added.NewType != "string" {
		t.Fatalf("added key type = %q; want string", added.NewType)
	}
	if len(drift.AddedFiles) != 0 || len(drift.RemovedFiles) != 0 {
		t.Fatalf("file-level drift = %+v/%+v; want none", drift.AddedFiles, drift.RemovedFiles)
	}
}

func TestSchemaReportTypeChange(t *testing.T) {
	app, cfg := newTestInstall(t)
	if _, err := app.AcceptSchemaBaseline(); err != nil {
		t.Fatalf("AcceptSchemaBaseline: %v", err)
	}

	path := filepath.Join(cfg, lolcfg.FilePersisted)
	changed := strings.Replace(appPersisted, `"value": "11"`, `"value": 12`, 1)
	if changed == appPersisted {
		t.Fatal("test fixture did not contain the string value to replace")
	}
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport: %v", err)
	}
	if report.Drift == nil {
		t.Fatal("no drift reported after a value-type change")
	}
	changedKey := findSchemaChange(t, report.Drift.TypeChanged, lolcfg.FilePersisted, "Game.cfg", "General", "GameMouseSpeed")
	if changedKey.OldType != "string" || changedKey.NewType != "number" {
		t.Fatalf("type change = %+v; want string -> number", changedKey)
	}
}

func TestAcceptSchemaBaselineClearsDrift(t *testing.T) {
	app, cfg := newTestInstall(t)
	if _, err := app.SchemaReport(""); err != nil {
		t.Fatalf("initial SchemaReport: %v", err)
	}
	path := filepath.Join(cfg, lolcfg.FileGameCFG)
	data := mustRead(t, path)
	if err := os.WriteFile(path, append(data, []byte("NewKey=1\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport before accept: %v", err)
	}
	if before.Drift == nil {
		t.Fatal("expected drift before accepting")
	}

	accepted, err := app.AcceptSchemaBaseline()
	if err != nil {
		t.Fatalf("AcceptSchemaBaseline: %v", err)
	}
	if accepted.BaselineCreated {
		t.Fatal("AcceptSchemaBaseline reported a creation")
	}
	if accepted.Drift != nil {
		t.Fatalf("AcceptSchemaBaseline returned drift: %+v", accepted.Drift)
	}
	if accepted.Baseline == nil || accepted.Baseline.Hash != accepted.Current.Hash ||
		accepted.Baseline.Version != accepted.Current.Version || accepted.Baseline.AcceptedAt == "" {
		t.Fatalf("accepted baseline = %+v; want the current schema", accepted.Baseline)
	}

	after, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport after accept: %v", err)
	}
	if after.Drift != nil {
		t.Fatalf("drift survived the accepted baseline: %+v", after.Drift)
	}
	if after.Baseline == nil || after.Baseline.Hash != accepted.Baseline.Hash {
		t.Fatalf("baseline after accept = %+v; want hash %s", after.Baseline, accepted.Baseline.Hash)
	}
}

func TestSchemaReportSnapshotDiff(t *testing.T) {
	app, cfg := newTestInstall(t)
	snap, err := app.CreateSnapshot("", "测试基线", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	path := filepath.Join(cfg, lolcfg.FileGameCFG)
	data := mustRead(t, path)
	if err := os.WriteFile(path, append(data, []byte("SnapNew=1\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := app.SchemaReport(snap.Path)
	if err != nil {
		t.Fatalf("SchemaReport with snapshot: %v", err)
	}
	if report.Snapshot == nil {
		t.Fatal("no snapshot comparison in the report")
	}
	if report.Snapshot.Path != snap.Path {
		t.Fatalf("snapshot path = %q; want %q", report.Snapshot.Path, snap.Path)
	}
	if report.Snapshot.Name != "测试基线" {
		t.Fatalf("snapshot name = %q; want 测试基线", report.Snapshot.Name)
	}
	diff := report.Snapshot.Diff
	if len(diff.Removed) != 0 || len(diff.TypeChanged) != 0 {
		t.Fatalf("snapshot diff = %+v; want only the new key", diff)
	}
	added := findSchemaChange(t, diff.Added, lolcfg.FileGameCFG, "", "General", "SnapNew")
	if added.NewType != "string" {
		t.Fatalf("snapshot-added key type = %q; want string", added.NewType)
	}
}

func TestSchemaReportCorruptBaseline(t *testing.T) {
	app, cfg := newTestInstall(t)
	baselinePath := app.schemaBaselinePath(cfg)
	if err := os.MkdirAll(filepath.Dir(baselinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	const broken = `{"version": "16.23.843.7614", "hash":`
	if err := os.WriteFile(baselinePath, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport with a corrupt baseline: %v", err)
	}
	if report.BaselineError == "" {
		t.Fatal("corrupt baseline was not reported")
	}
	if report.Baseline != nil || report.Drift != nil {
		t.Fatalf("report = %+v; want no baseline and no drift", report)
	}
	if report.BaselineCreated {
		t.Fatal("corrupt baseline was replaced")
	}
	if got := mustRead(t, baselinePath); string(got) != broken {
		t.Fatalf("corrupt baseline was overwritten: %q", got)
	}
	if report.Current.Version != "16.23.843.7614" {
		t.Fatalf("current schema missing: %+v", report.Current)
	}

	// Valid JSON that is not a baseline is corrupt too.
	if err := os.WriteFile(baselinePath, []byte(`{"version": "x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err = app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport with a hashless baseline: %v", err)
	}
	if report.BaselineError == "" {
		t.Fatal("baseline without a hash was accepted")
	}
}

func TestSchemaReportRejectsInvalidSnapshot(t *testing.T) {
	app, _ := newTestInstall(t)
	if _, err := app.SchemaReport(filepath.Join(t.TempDir(), "outside.lvs")); err == nil {
		t.Fatal("snapshot outside the library was accepted")
	}

	if err := os.MkdirAll(app.snapshotsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(app.snapshotsDir(), "broken.lvs")
	if err := os.WriteFile(broken, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SchemaReport(broken); err == nil {
		t.Fatal("invalid snapshot was accepted")
	}
}

func TestSchemaBaselinesArePerInstall(t *testing.T) {
	app, _ := newTestInstall(t)
	if _, err := app.SchemaReport(""); err != nil {
		t.Fatalf("SchemaReport first install: %v", err)
	}
	root := t.TempDir()
	cfg := filepath.Join(root, "Game", "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		lolcfg.FileGameCFG:   appGameCFG,
		lolcfg.FileInputINI:  "[GameEvents]\nevtSysMenu=[Esc]\n",
		lolcfg.FilePersisted: appPersisted,
	} {
		if err := os.WriteFile(filepath.Join(cfg, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.UseInstall(root); err != nil {
		t.Fatalf("UseInstall second install: %v", err)
	}
	second, err := app.SchemaReport("")
	if err != nil {
		t.Fatalf("SchemaReport second install: %v", err)
	}
	if !second.BaselineCreated {
		t.Fatal("second install reused the first install's schema baseline")
	}
}
