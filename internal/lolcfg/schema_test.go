package lolcfg

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const schemaGameCFGFixture = `[General]
CfgVersion=16.23.843.7614
Height=1080
GameMouseSpeed=11

[Performance]
ShadowQuality=2
`

const schemaInputINIFixture = `[GameEvents]
evtSysMenu=[Esc]
evtUseItem7=[b]
`

const schemaPersistedFixture = `{
    "files": [
        {"name": "Game.cfg", "sections": [
            {"name": "General", "settings": [
                {"name": "GameMouseSpeed", "value": "11"},
                {"name": "ShowCursor", "value": true},
                {"name": "MapSize", "value": 5},
                {"name": "Nothing", "value": null},
                {"name": "Layout", "value": [1, 2]},
                {"name": "Extras", "value": {"a": 1}}
            ]}
        ]},
        {"name": "Input.ini", "sections": [
            {"name": "GameEvents", "settings": [
                {"name": "evtSysMenu", "value": "[Esc]"}
            ]}
        ]}
    ]
}`

func mustBuildSchema(t *testing.T, files FileSet) *Schema {
	t.Helper()
	schema, err := BuildSchema(files)
	if err != nil {
		t.Fatalf("BuildSchema: %v", err)
	}
	return schema
}

func schemaFileByName(t *testing.T, schema *Schema, name string) SchemaFile {
	t.Helper()
	for _, f := range schema.Files {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("schema has no file %q; files = %+v", name, schema.Files)
	return SchemaFile{}
}

func schemaSectionByID(t *testing.T, file SchemaFile, group, name string) SchemaSection {
	t.Helper()
	for _, sec := range file.Sections {
		if sec.Group == group && sec.Name == name {
			return sec
		}
	}
	t.Fatalf("file %q has no section %q/%q; sections = %+v", file.Name, group, name, file.Sections)
	return SchemaSection{}
}

func schemaKeyByName(t *testing.T, section SchemaSection, name string) SchemaKey {
	t.Helper()
	for _, key := range section.Keys {
		if key.Name == name {
			return key
		}
	}
	t.Fatalf("section %q/%q has no key %q; keys = %+v", section.Group, section.Name, name, section.Keys)
	return SchemaKey{}
}

func TestBuildSchemaMixedFiles(t *testing.T) {
	schema := mustBuildSchema(t, FileSet{
		GameCFG:   []byte(schemaGameCFGFixture),
		InputINI:  []byte(schemaInputINIFixture),
		Persisted: []byte(schemaPersistedFixture),
	})

	if schema.Version != "16.23.843.7614" {
		t.Fatalf("Version = %q; want 16.23.843.7614", schema.Version)
	}
	wantOrder := []string{FileGameCFG, FileInputINI, FilePersisted}
	if len(schema.Files) != len(wantOrder) {
		t.Fatalf("files = %+v; want %d files", schema.Files, len(wantOrder))
	}
	for i, name := range wantOrder {
		if schema.Files[i].Name != name {
			t.Fatalf("files[%d] = %q; want %q", i, schema.Files[i].Name, name)
		}
	}

	game := schemaFileByName(t, schema, FileGameCFG)
	if len(game.Sections) != 2 || game.Sections[0].Name != "General" || game.Sections[1].Name != "Performance" {
		t.Fatalf("game.cfg sections = %+v; want General then Performance", game.Sections)
	}
	general := schemaSectionByID(t, game, "", "General")
	wantKeys := []string{"CfgVersion", "GameMouseSpeed", "Height"}
	if len(general.Keys) != len(wantKeys) {
		t.Fatalf("General keys = %+v; want %v", general.Keys, wantKeys)
	}
	for i, name := range wantKeys {
		if general.Keys[i].Name != name || general.Keys[i].Type != "string" {
			t.Fatalf("General keys[%d] = %+v; want %q/string", i, general.Keys[i], name)
		}
	}

	input := schemaFileByName(t, schema, FileInputINI)
	if len(input.Sections) != 1 || input.Sections[0].Name != "GameEvents" {
		t.Fatalf("input.ini sections = %+v; want one GameEvents", input.Sections)
	}

	persisted := schemaFileByName(t, schema, FilePersisted)
	if len(persisted.Sections) != 2 {
		t.Fatalf("persisted sections = %+v; want two", persisted.Sections)
	}
	cacheGeneral := schemaSectionByID(t, persisted, "Game.cfg", "General")
	if len(cacheGeneral.Keys) != 6 {
		t.Fatalf("persisted Game.cfg/General keys = %+v; want six", cacheGeneral.Keys)
	}
	wantTypes := map[string]string{
		"Extras":         "object",
		"GameMouseSpeed": "string",
		"Layout":         "array",
		"MapSize":        "number",
		"Nothing":        "null",
		"ShowCursor":     "bool",
	}
	for key, want := range wantTypes {
		if got := schemaKeyByName(t, cacheGeneral, key); got.Type != want {
			t.Fatalf("persisted key %q type = %q; want %q", key, got.Type, want)
		}
	}
	// Keys stay sorted by name.
	for i := 1; i < len(cacheGeneral.Keys); i++ {
		if cacheGeneral.Keys[i-1].Name >= cacheGeneral.Keys[i].Name {
			t.Fatalf("persisted keys are not sorted: %+v", cacheGeneral.Keys)
		}
	}

	if got := schema.KeyCount(); got != 13 {
		t.Fatalf("KeyCount = %d; want 13", got)
	}
	if got := schema.SectionCount(); got != 5 {
		t.Fatalf("SectionCount = %d; want 5", got)
	}
}

func TestBuildSchemaSortsAndDeduplicates(t *testing.T) {
	schema := mustBuildSchema(t, FileSet{
		GameCFG: []byte("[Zeta]\nb=1\na=2\n[Alpha]\nz=1\na=2\n[Zeta]\na=3\n"),
	})
	game := schemaFileByName(t, schema, FileGameCFG)
	if len(game.Sections) != 2 || game.Sections[0].Name != "Alpha" || game.Sections[1].Name != "Zeta" {
		t.Fatalf("sections = %+v; want Alpha then Zeta", game.Sections)
	}
	zeta := schemaSectionByID(t, game, "", "Zeta")
	if len(zeta.Keys) != 2 || zeta.Keys[0].Name != "a" || zeta.Keys[1].Name != "b" {
		t.Fatalf("Zeta keys = %+v; want deduplicated and sorted [a b]", zeta.Keys)
	}
	if got := schema.KeyCount(); got != 4 {
		t.Fatalf("KeyCount = %d; want 4", got)
	}

	// Duplicate persisted settings collapse too; the first type wins.
	cache := mustBuildSchema(t, FileSet{
		Persisted: []byte(`{"files":[{"name":"Game.cfg","sections":[{"name":"General","settings":[
			{"name": "K", "value": true},
			{"name": "K", "value": "x"}
		]}]}]}`),
	})
	general := schemaSectionByID(t, schemaFileByName(t, cache, FilePersisted), "Game.cfg", "General")
	if len(general.Keys) != 1 || general.Keys[0].Name != "K" || general.Keys[0].Type != "bool" {
		t.Fatalf("duplicate persisted keys = %+v; want one bool K", general.Keys)
	}
}

func TestBuildSchemaSkipsEmptyAndMissingFiles(t *testing.T) {
	schema := mustBuildSchema(t, FileSet{
		GameCFG:   []byte("[General]\nA=1\n"),
		InputINI:  []byte(" \n\t\n"),
		Persisted: []byte(`{"files":[]}`),
	})
	if len(schema.Files) != 2 {
		t.Fatalf("files = %+v; want game.cfg and PersistedSettings.json only", schema.Files)
	}
	for _, f := range schema.Files {
		if f.Name == FileInputINI {
			t.Fatal("empty input.ini was kept")
		}
	}
	persisted := schemaFileByName(t, schema, FilePersisted)
	if len(persisted.Sections) != 0 || persisted.Sections == nil {
		t.Fatalf("empty persisted sections = %#v; want a non-nil empty slice", persisted.Sections)
	}

	empty := mustBuildSchema(t, FileSet{})
	if empty.Version != "" || len(empty.Files) != 0 {
		t.Fatalf("empty schema = %+v; want no version and no files", empty)
	}
	if len(empty.Hash) != 64 {
		t.Fatalf("empty schema hash = %q; want 64 hex chars", empty.Hash)
	}
	if empty.KeyCount() != 0 || empty.SectionCount() != 0 {
		t.Fatalf("empty schema counts = %d/%d; want 0/0", empty.SectionCount(), empty.KeyCount())
	}
	var nilSchema *Schema
	if nilSchema.KeyCount() != 0 || nilSchema.SectionCount() != 0 {
		t.Fatal("nil schema counts must be 0")
	}
}

func TestBuildSchemaRejectsInvalidPersisted(t *testing.T) {
	if _, err := BuildSchema(FileSet{Persisted: []byte("{not json")}); err == nil {
		t.Fatal("invalid PersistedSettings.json was accepted")
	}
}

func TestSchemaHashIsStableAndOrderIndependent(t *testing.T) {
	a := mustBuildSchema(t, FileSet{
		GameCFG:  []byte("[Beta]\nb=1\n[Alpha]\na=2\n"),
		InputINI: []byte("[GameEvents]\nz=[Esc]\n"),
		Persisted: []byte(`{"files":[{"name":"Input.ini","sections":[{"name":"GameEvents","settings":[
			{"name": "b", "value": true},
			{"name": "a", "value": 1}
		]}]}]}`),
	})
	b := mustBuildSchema(t, FileSet{
		GameCFG:  []byte("[Alpha]\na=2\n[Beta]\nb=1\n"),
		InputINI: []byte("[GameEvents]\nz=[Esc]\n"),
		Persisted: []byte(`{"files":[{"name":"Input.ini","sections":[{"name":"GameEvents","settings":[
			{"name": "a", "value": 1},
			{"name": "b", "value": true}
		]}]}]}`),
	})
	if a.Hash != b.Hash {
		t.Fatalf("hash depends on source order: %s != %s", a.Hash, b.Hash)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("schemas differ:\n%+v\n%+v", a, b)
	}

	// A type change must change the hash.
	c := mustBuildSchema(t, FileSet{
		GameCFG:  []byte("[Beta]\nb=1\n[Alpha]\na=2\n"),
		InputINI: []byte("[GameEvents]\nz=[Esc]\n"),
		Persisted: []byte(`{"files":[{"name":"Input.ini","sections":[{"name":"GameEvents","settings":[
			{"name": "b", "value": "true"},
			{"name": "a", "value": 1}
		]}]}]}`),
	})
	if a.Hash == c.Hash {
		t.Fatal("hash ignored a value type change")
	}
}

func TestDiffSchemaKeyAndFileChanges(t *testing.T) {
	oldFiles := FileSet{
		GameCFG:  []byte("[General]\nA=1\nB=2\nKeep=3\n"),
		InputINI: []byte("[GameEvents]\nK=1\n"),
		Persisted: []byte(`{"files":[{"name":"Game.cfg","sections":[{"name":"General","settings":[
			{"name": "S", "value": true}
		]}]}]}`),
	}
	newFiles := FileSet{
		GameCFG: []byte("[General]\nA=1\nC=3\nKeep=3\n"),
		Persisted: []byte(`{"files":[{"name":"Game.cfg","sections":[{"name":"General","settings":[
			{"name": "S", "value": "true"}
		]}]}]}`),
	}
	diff := DiffSchema(mustBuildSchema(t, oldFiles), mustBuildSchema(t, newFiles))

	wantAdded := []SchemaChange{
		{File: FileGameCFG, Section: "General", Key: "C", NewType: "string"},
	}
	if !reflect.DeepEqual(diff.Added, wantAdded) {
		t.Fatalf("Added = %+v; want %+v", diff.Added, wantAdded)
	}
	wantRemoved := []SchemaChange{
		{File: FileGameCFG, Section: "General", Key: "B", OldType: "string"},
		{File: FileInputINI, Section: "GameEvents", Key: "K", OldType: "string"},
	}
	if !reflect.DeepEqual(diff.Removed, wantRemoved) {
		t.Fatalf("Removed = %+v; want %+v", diff.Removed, wantRemoved)
	}
	wantChanged := []SchemaChange{
		{File: FilePersisted, Group: "Game.cfg", Section: "General", Key: "S", OldType: "bool", NewType: "string"},
	}
	if !reflect.DeepEqual(diff.TypeChanged, wantChanged) {
		t.Fatalf("TypeChanged = %+v; want %+v", diff.TypeChanged, wantChanged)
	}
	if len(diff.AddedFiles) != 0 || diff.AddedFiles == nil {
		t.Fatalf("AddedFiles = %#v; want non-nil empty", diff.AddedFiles)
	}
	if !reflect.DeepEqual(diff.RemovedFiles, []string{FileInputINI}) {
		t.Fatalf("RemovedFiles = %+v; want [%s]", diff.RemovedFiles, FileInputINI)
	}
	if diff.OldVersion != "" || diff.NewVersion != "" {
		t.Fatalf("versions = %q -> %q; want empty", diff.OldVersion, diff.NewVersion)
	}
}

func TestDiffSchemaHandlesNil(t *testing.T) {
	newSchema := mustBuildSchema(t, FileSet{
		GameCFG:  []byte("[General]\nA=1\n"),
		InputINI: []byte("[GameEvents]\nK=1\n"),
	})
	addedAll := DiffSchema(nil, newSchema)
	if len(addedAll.Added) != 2 || len(addedAll.Removed) != 0 || len(addedAll.TypeChanged) != 0 {
		t.Fatalf("DiffSchema(nil, new) = %+v; want two added keys", addedAll)
	}
	if !reflect.DeepEqual(addedAll.AddedFiles, []string{FileGameCFG, FileInputINI}) {
		t.Fatalf("AddedFiles = %+v; want [game.cfg input.ini]", addedAll.AddedFiles)
	}

	removedAll := DiffSchema(newSchema, nil)
	if len(removedAll.Removed) != 2 || len(removedAll.Added) != 0 {
		t.Fatalf("DiffSchema(old, nil) = %+v; want two removed keys", removedAll)
	}
	if !reflect.DeepEqual(removedAll.RemovedFiles, []string{FileGameCFG, FileInputINI}) {
		t.Fatalf("RemovedFiles = %+v; want [game.cfg input.ini]", removedAll.RemovedFiles)
	}

	empty := DiffSchema(nil, nil)
	if empty.Added == nil || empty.Removed == nil || empty.TypeChanged == nil ||
		empty.AddedFiles == nil || empty.RemovedFiles == nil {
		t.Fatalf("empty diff has nil slices: %+v", empty)
	}
	if len(empty.Added)+len(empty.Removed)+len(empty.TypeChanged) != 0 {
		t.Fatalf("empty diff is not empty: %+v", empty)
	}
}

func TestSchemaJSONUsesArrays(t *testing.T) {
	data, err := json.Marshal(mustBuildSchema(t, FileSet{}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"files":[]`) {
		t.Fatalf("empty schema JSON = %s; want \"files\":[]", data)
	}

	data, err = json.Marshal(DiffSchema(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"added":[]`, `"removed":[]`, `"typeChanged":[]`, `"addedFiles":[]`, `"removedFiles":[]`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("empty diff JSON = %s; want %s", data, want)
		}
	}
}
