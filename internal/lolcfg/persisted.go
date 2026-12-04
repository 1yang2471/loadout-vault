package lolcfg

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// PersistedSettings is League's local cache of account-level settings.
// It keeps every field in the document (including fields this version does not
// know about) so that re-encoding never drops data added by a future patch.
type PersistedSettings struct {
	doc map[string]any
}

func ParsePersisted(data []byte) (*PersistedSettings, error) {
	// The client has been seen writing a UTF-8 BOM in other config files; JSON
	// parsers reject it. Strip it before validating so a valid document with a
	// BOM is not reported as "the client is writing it right now".
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	// json.Valid rejects a truncated file that happens to end after a complete
	// value, and anything trailing the first value.
	if !json.Valid(data) {
		return nil, errors.New("invalid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if doc == nil {
		// "null" is valid JSON but not a settings document.
		return nil, errors.New("top-level JSON value is not an object")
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

// Set updates an existing setting and reports whether it existed and could be
// written. The target's JSON type is preserved: a bool only accepts the
// canonical "true"/"false" text, a number only accepts a valid JSON number, and
// a value of another type is never silently replaced with a string.
func (p *PersistedSettings) Set(file, section, key, value string) bool {
	s, ok := p.findSetting(file, section, key)
	if !ok {
		return false
	}
	switch s["value"].(type) {
	case string:
		s["value"] = value
		return true
	case bool:
		switch strings.TrimSpace(value) {
		case "true":
			s["value"] = true
			return true
		case "false":
			s["value"] = false
			return true
		}
		return false
	case json.Number:
		if !validJSONNumber(value) {
			return false
		}
		s["value"] = json.Number(value)
		return true
	}
	return false
}

// CanSet reports whether Set would accept value for an existing setting. A
// missing setting returns false: the caller must Add instead.
func (p *PersistedSettings) CanSet(file, section, key, value string) bool {
	s, ok := p.findSetting(file, section, key)
	if !ok {
		return false
	}
	switch s["value"].(type) {
	case string:
		return true
	case bool:
		switch strings.TrimSpace(value) {
		case "true", "false":
			return true
		}
		return false
	case json.Number:
		return validJSONNumber(value)
	}
	return false
}

// Has reports whether the setting exists, regardless of whether its value can
// be represented as text.
func (p *PersistedSettings) Has(file, section, key string) bool {
	_, ok := p.findSetting(file, section, key)
	return ok
}

// validJSONNumber accepts only a JSON number token. strconv.ParseFloat alone is
// too permissive (NaN, hex floats) and json.Valid alone also accepts objects,
// arrays, strings and bools.
func validJSONNumber(value string) bool {
	if !json.Valid([]byte(value)) {
		return false
	}
	_, err := strconv.ParseFloat(value, 64)
	return err == nil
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
