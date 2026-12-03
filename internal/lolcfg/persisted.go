package lolcfg

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// PersistedSettings is League's local cache of account-level settings.
// It keeps every field in the document (including fields this version does not
// know about) so that re-encoding never drops data added by a future patch.
type PersistedSettings struct {
	doc map[string]any
}

func ParsePersisted(data []byte) (*PersistedSettings, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return &PersistedSettings{doc: doc}, nil
}

func (p *PersistedSettings) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep < > & as-is, matching the game client's output
	enc.SetIndent("", "    ")
	if err := enc.Encode(p.doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Get returns the value of file/section/key.
func (p *PersistedSettings) Get(file, section, key string) (string, bool) {
	s, ok := p.findSetting(file, section, key)
	if !ok {
		return "", false
	}
	return valueString(s["value"])
}

func valueString(v any) (string, bool) {
	switch t := v.(type) {
	case string:
		return t, true
	case json.Number:
		return t.String(), true
	case bool:
		return strconv.FormatBool(t), true
	default:
		return "", false
	}
}

// Set updates an existing setting and reports whether it existed. The original
// JSON type is preserved when it is a boolean or number.
func (p *PersistedSettings) Set(file, section, key, value string) bool {
	s, ok := p.findSetting(file, section, key)
	if !ok {
		return false
	}
	switch s["value"].(type) {
	case bool:
		if b, err := strconv.ParseBool(value); err == nil {
			s["value"] = b
			return true
		}
	case json.Number:
		if _, err := strconv.ParseFloat(value, 64); err == nil {
			s["value"] = json.Number(value)
			return true
		}
	}
	s["value"] = value
	return true
}

type PersistedEntry struct {
	File    string
	Section string
	Key     string
	Value   string
}

func (p *PersistedSettings) Entries() []PersistedEntry {
	var out []PersistedEntry
	files, _ := p.doc["files"].([]any)
	for _, rawFile := range files {
		f, ok := rawFile.(map[string]any)
		if !ok {
			continue
		}
		name, _ := f["name"].(string)
		sections, _ := f["sections"].([]any)
		for _, rawSection := range sections {
			sec, ok := rawSection.(map[string]any)
			if !ok {
				continue
			}
			sectionName, _ := sec["name"].(string)
			settings, _ := sec["settings"].([]any)
			for _, rawSetting := range settings {
				st, ok := rawSetting.(map[string]any)
				if !ok {
					continue
				}
				key, _ := st["name"].(string)
				value, ok := valueString(st["value"])
				if !ok {
					continue
				}
				out = append(out, PersistedEntry{File: name, Section: sectionName, Key: key, Value: value})
			}
		}
	}
	return out
}

func (p *PersistedSettings) HasSection(file, section string) bool {
	files, _ := p.doc["files"].([]any)
	for _, rawFile := range files {
		f, ok := rawFile.(map[string]any)
		if !ok || f["name"] != file {
			continue
		}
		sections, _ := f["sections"].([]any)
		for _, rawSection := range sections {
			sec, ok := rawSection.(map[string]any)
			if ok && sec["name"] == section {
				return true
			}
		}
	}
	return false
}

// Add appends a setting to an existing section. A missing section is reported
// to the caller instead of being created silently.
func (p *PersistedSettings) Add(file, section, key, value string) bool {
	sec, ok := p.findSection(file, section)
	if !ok {
		return false
	}
	settings, _ := sec["settings"].([]any)
	sec["settings"] = append(settings, map[string]any{"name": key, "value": value})
	return true
}

func (p *PersistedSettings) findSection(file, section string) (map[string]any, bool) {
	files, _ := p.doc["files"].([]any)
	for _, rawFile := range files {
		f, ok := rawFile.(map[string]any)
		if !ok || f["name"] != file {
			continue
		}
		sections, _ := f["sections"].([]any)
		for _, rawSection := range sections {
			sec, ok := rawSection.(map[string]any)
			if ok && sec["name"] == section {
				return sec, true
			}
		}
	}
	return nil, false
}

func (p *PersistedSettings) findSetting(file, section, key string) (map[string]any, bool) {
	files, _ := p.doc["files"].([]any)
	for _, rawFile := range files {
		f, ok := rawFile.(map[string]any)
		if !ok || f["name"] != file {
			continue
		}
		sections, _ := f["sections"].([]any)
		for _, rawSection := range sections {
			sec, ok := rawSection.(map[string]any)
			if !ok || sec["name"] != section {
				continue
			}
			settings, _ := sec["settings"].([]any)
			for _, rawSetting := range settings {
				st, ok := rawSetting.(map[string]any)
				if !ok || st["name"] != key {
					continue
				}
				return st, true
			}
		}
	}
	return nil, false
}
