package lolcfg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// SchemaKey is one setting name and the JSON-ish type it stores. The value
// itself is deliberately absent: a schema describes structure, never content.
type SchemaKey struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// SchemaSection is a section of settings. Group is the inner file name for
// PersistedSettings.json entries (Game.cfg / Input.ini) and empty for sections
// read directly from game.cfg or input.ini.
type SchemaSection struct {
	Group string      `json:"group,omitempty"`
	Name  string      `json:"name"`
	Keys  []SchemaKey `json:"keys"`
}

type SchemaFile struct {
	Name     string          `json:"name"`
	Sections []SchemaSection `json:"sections"`
}

// Schema is the structural fingerprint of the three settings files: which
// sections and keys exist and what type each key holds. It never carries a
// setting value, so it is safe to show, diff and store.
type Schema struct {
	Version string       `json:"version"`
	Files   []SchemaFile `json:"files"`
	Hash    string       `json:"hash"`
}

// SchemaChange names one key-level difference between two schemas.
type SchemaChange struct {
	File    string `json:"file"`
	Group   string `json:"group,omitempty"`
	Section string `json:"section"`
	Key     string `json:"key"`
	OldType string `json:"oldType,omitempty"`
	NewType string `json:"newType,omitempty"`
}

// SchemaDiff is the key-level difference between two schemas. Every slice is
// initialized by DiffSchema so a JSON encoder writes [] rather than null.
type SchemaDiff struct {
	OldVersion   string         `json:"oldVersion"`
	NewVersion   string         `json:"newVersion"`
	Added        []SchemaChange `json:"added"`
	Removed      []SchemaChange `json:"removed"`
	TypeChanged  []SchemaChange `json:"typeChanged"`
	AddedFiles   []string       `json:"addedFiles"`
	RemovedFiles []string       `json:"removedFiles"`
}

// BuildSchema turns the three settings files into a schema. Empty and missing
// files are skipped. Files are emitted in a fixed order (game.cfg, input.ini,
// PersistedSettings.json); sections are sorted by group and name, keys by name,
// and duplicate keys are kept once.
func BuildSchema(files FileSet) (*Schema, error) {
	schema := &Schema{Files: []SchemaFile{}}

	if !emptySettingsFile(files.GameCFG) {
		ini, err := ParseINI(files.GameCFG)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", FileGameCFG, err)
		}
		schema.Version, _ = ini.Get("General", "CfgVersion")
		schema.Files = append(schema.Files, iniSchemaFile(FileGameCFG, ini))
	}
	if !emptySettingsFile(files.InputINI) {
		ini, err := ParseINI(files.InputINI)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", FileInputINI, err)
		}
		schema.Files = append(schema.Files, iniSchemaFile(FileInputINI, ini))
	}
	if !emptySettingsFile(files.Persisted) {
		file, err := persistedSchemaFile(files.Persisted)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", FilePersisted, err)
		}
		schema.Files = append(schema.Files, file)
	}

	hash, err := schemaHash(schema)
	if err != nil {
		return nil, err
	}
	schema.Hash = hash
	return schema, nil
}

// KeyCount is the number of keys in the schema.
func (s *Schema) KeyCount() int {
	if s == nil {
		return 0
	}
	n := 0
	for _, f := range s.Files {
		for _, sec := range f.Sections {
			n += len(sec.Keys)
		}
	}
	return n
}

// SectionCount is the number of sections across all files.
func (s *Schema) SectionCount() int {
	if s == nil {
		return 0
	}
	n := 0
	for _, f := range s.Files {
		n += len(f.Sections)
	}
	return n
}

// emptySettingsFile treats a whitespace-only file as empty, matching the
// snapshot validation's notion of an empty settings file.
func emptySettingsFile(data []byte) bool {
	return len(bytes.TrimSpace(data)) == 0
}

func iniSchemaFile(name string, ini *INIFile) SchemaFile {
	// Section names repeat when a file declares the same header twice; group
	// them so the schema has one entry per section.
	bySection := map[string]map[string]bool{}
	for _, e := range ini.Entries() {
		if bySection[e.Section] == nil {
			bySection[e.Section] = map[string]bool{}
		}
		bySection[e.Section][e.Key] = true
	}

	names := make([]string, 0, len(bySection))
	for section := range bySection {
		names = append(names, section)
	}
	sort.Strings(names)

	sections := make([]SchemaSection, 0, len(names))
	for _, section := range names {
		keyNames := make([]string, 0, len(bySection[section]))
		for key := range bySection[section] {
			keyNames = append(keyNames, key)
		}
		sort.Strings(keyNames)
		keys := make([]SchemaKey, 0, len(keyNames))
		for _, key := range keyNames {
			// INI values are untyped text; the JSON cache is where the client
			// records bools and numbers.
			keys = append(keys, SchemaKey{Name: key, Type: "string"})
		}
		sections = append(sections, SchemaSection{Name: section, Keys: keys})
	}
	return SchemaFile{Name: name, Sections: sections}
}

// schemaValueType maps a decoded JSON value to its schema type. Values decoded
// with UseNumber arrive as json.Number, never float64.
func schemaValueType(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case bool:
		return "bool"
	case json.Number:
		return "number"
	case nil:
		return "null"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "unknown"
	}
}

// persistedSchemaFile walks the document directly instead of using Entries:
// Entries drops bool/number/array/object values, and those are exactly the
// types a schema has to record.
func persistedSchemaFile(data []byte) (SchemaFile, error) {
	p, err := ParsePersisted(data)
	if err != nil {
		return SchemaFile{}, err
	}
	type sectionID struct{ group, name string }
	bySection := map[sectionID]map[string]string{}

	files, _ := p.doc["files"].([]any)
	for _, rawFile := range files {
		file, ok := rawFile.(map[string]any)
		if !ok {
			continue
		}
		group, _ := file["name"].(string)
		sections, _ := file["sections"].([]any)
		for _, rawSection := range sections {
			section, ok := rawSection.(map[string]any)
			if !ok {
				continue
			}
			sectionName, _ := section["name"].(string)
			id := sectionID{group: group, name: sectionName}
			settings, _ := section["settings"].([]any)
			for _, rawSetting := range settings {
				setting, ok := rawSetting.(map[string]any)
				if !ok {
					continue
				}
				key, _ := setting["name"].(string)
				if bySection[id] == nil {
					bySection[id] = map[string]string{}
				}
				if _, exists := bySection[id][key]; exists {
					continue // first occurrence wins, like a file's own order
				}
				bySection[id][key] = schemaValueType(setting["value"])
			}
		}
	}

	ids := make([]sectionID, 0, len(bySection))
	for id := range bySection {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if ids[i].group != ids[j].group {
			return ids[i].group < ids[j].group
		}
		return ids[i].name < ids[j].name
	})

	sections := make([]SchemaSection, 0, len(ids))
	for _, id := range ids {
		keys := make([]SchemaKey, 0, len(bySection[id]))
		for key, typ := range bySection[id] {
			keys = append(keys, SchemaKey{Name: key, Type: typ})
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i].Name < keys[j].Name })
		sections = append(sections, SchemaSection{Group: id.group, Name: id.name, Keys: keys})
	}
	return SchemaFile{Name: FilePersisted, Sections: sections}, nil
}

// schemaHash hashes the canonical {version, files} shape. Because BuildSchema
// sorts and dedupes before this runs, the hash does not depend on the order
// sections and keys appear in the source files.
func schemaHash(s *Schema) (string, error) {
	payload := struct {
		Version string       `json:"version"`
		Files   []SchemaFile `json:"files"`
	}{Version: s.Version, Files: s.Files}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// DiffSchema compares two schemas by (file, group, section, key). A nil schema
// is treated as an empty one, so a first-time comparison reports every key.
func DiffSchema(old, new *Schema) SchemaDiff {
	diff := SchemaDiff{
		Added:        []SchemaChange{},
		Removed:      []SchemaChange{},
		TypeChanged:  []SchemaChange{},
		AddedFiles:   []string{},
		RemovedFiles: []string{},
	}
	if old != nil {
		diff.OldVersion = old.Version
	}
	if new != nil {
		diff.NewVersion = new.Version
	}

	oldKeys := flattenSchemaKeys(old)
	newKeys := flattenSchemaKeys(new)
	for id, newType := range newKeys {
		oldType, exists := oldKeys[id]
		switch {
		case !exists:
			diff.Added = append(diff.Added, SchemaChange{
				File: id.file, Group: id.group, Section: id.section, Key: id.key,
				NewType: newType,
			})
		case oldType != newType:
			diff.TypeChanged = append(diff.TypeChanged, SchemaChange{
				File: id.file, Group: id.group, Section: id.section, Key: id.key,
				OldType: oldType, NewType: newType,
			})
		}
	}
	for id, oldType := range oldKeys {
		if _, exists := newKeys[id]; exists {
			continue
		}
		diff.Removed = append(diff.Removed, SchemaChange{
			File: id.file, Group: id.group, Section: id.section, Key: id.key,
			OldType: oldType,
		})
	}

	oldFiles := schemaFileNames(old)
	newFiles := schemaFileNames(new)
	oldSet := make(map[string]bool, len(oldFiles))
	for _, name := range oldFiles {
		oldSet[name] = true
	}
	newSet := make(map[string]bool, len(newFiles))
	for _, name := range newFiles {
		newSet[name] = true
	}
	for _, name := range newFiles {
		if !oldSet[name] {
			diff.AddedFiles = append(diff.AddedFiles, name)
		}
	}
	for _, name := range oldFiles {
		if !newSet[name] {
			diff.RemovedFiles = append(diff.RemovedFiles, name)
		}
	}

	sortSchemaChanges(diff.Added)
	sortSchemaChanges(diff.Removed)
	sortSchemaChanges(diff.TypeChanged)
	sortSchemaFileNames(diff.AddedFiles)
	sortSchemaFileNames(diff.RemovedFiles)
	return diff
}

type schemaKeyID struct {
	file, group, section, key string
}

func flattenSchemaKeys(s *Schema) map[schemaKeyID]string {
	out := map[schemaKeyID]string{}
	if s == nil {
		return out
	}
	for _, f := range s.Files {
		for _, sec := range f.Sections {
			for _, k := range sec.Keys {
				id := schemaKeyID{file: f.Name, group: sec.Group, section: sec.Name, key: k.Name}
				if _, exists := out[id]; exists {
					continue
				}
				out[id] = k.Type
			}
		}
	}
	return out
}

func schemaFileNames(s *Schema) []string {
	if s == nil {
		return nil
	}
	names := make([]string, 0, len(s.Files))
	for _, f := range s.Files {
		names = append(names, f.Name)
	}
	return names
}

// schemaFileRank keeps diffs in the same file order BuildSchema emits.
func schemaFileRank(name string) int {
	switch name {
	case FileGameCFG:
		return 0
	case FileInputINI:
		return 1
	case FilePersisted:
		return 2
	}
	return 3
}

func sortSchemaFileNames(names []string) {
	sort.Slice(names, func(i, j int) bool {
		ri, rj := schemaFileRank(names[i]), schemaFileRank(names[j])
		if ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
}

func sortSchemaChanges(changes []SchemaChange) {
	sort.Slice(changes, func(i, j int) bool {
		a, b := changes[i], changes[j]
		if ra, rb := schemaFileRank(a.File), schemaFileRank(b.File); ra != rb {
			return ra < rb
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		if a.Section != b.Section {
			return a.Section < b.Section
		}
		return a.Key < b.Key
	})
}
