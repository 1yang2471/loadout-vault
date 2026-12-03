package lolcfg

import (
	"bytes"
	"strings"
)

// INIFile is a line-preserving view of a League .cfg/.ini file.
// Lines keep their original terminators so that untouched content is written
// back byte-for-byte.
type INIFile struct {
	lines []string
}

func ParseINI(data []byte) (*INIFile, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	return &INIFile{lines: splitKeepEOL(string(data))}, nil
}

func (f *INIFile) Bytes() []byte {
	return []byte(strings.Join(f.lines, ""))
}

// Get returns the value of section/key. Section and key matching is exact.
func (f *INIFile) Get(section, key string) (string, bool) {
	i := f.find(section, key)
	if i < 0 {
		return "", false
	}
	line := strings.TrimRight(f.lines[i], "\r\n")
	eq := strings.Index(line, "=")
	return strings.TrimSpace(line[eq+1:]), true
}

// Set updates an existing section/key and reports whether it existed.
// It never adds keys: restoring unknown keys is a deliberate, reported action.
func (f *INIFile) Set(section, key, value string) bool {
	i := f.find(section, key)
	if i < 0 {
		return false
	}
	eol := "\n"
	if strings.HasSuffix(f.lines[i], "\r\n") {
		eol = "\r\n"
	}
	f.lines[i] = key + "=" + value + eol
	return true
}

type SettingEntry struct {
	Section string
	Key     string
	Value   string
}

// Entries returns every key in file order.
func (f *INIFile) Entries() []SettingEntry {
	var out []SettingEntry
	cur := ""
	for _, raw := range f.lines {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r\n"))
		switch {
		case line == "", strings.HasPrefix(line, ";"), strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			cur = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		out = append(out, SettingEntry{
			Section: cur,
			Key:     strings.TrimSpace(line[:eq]),
			Value:   strings.TrimSpace(line[eq+1:]),
		})
	}
	return out
}

func (f *INIFile) HasSection(section string) bool {
	for _, raw := range f.lines {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r\n"))
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") &&
			strings.TrimSpace(line[1:len(line)-1]) == section {
			return true
		}
	}
	return false
}

// Add appends a new key to an existing section. It never creates a section:
// a missing section is a schema difference the caller must report.
func (f *INIFile) Add(section, key, value string) bool {
	start, end := -1, len(f.lines)
	for i, raw := range f.lines {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r\n"))
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if start >= 0 {
				end = i
				break
			}
			if strings.TrimSpace(line[1:len(line)-1]) == section {
				start = i
			}
		}
	}
	if start < 0 {
		return false
	}
	eol := "\n"
	if strings.HasSuffix(f.lines[start], "\r\n") {
		eol = "\r\n"
	}
	out := make([]string, 0, len(f.lines)+1)
	out = append(out, f.lines[:end]...)
	if end > 0 && !strings.HasSuffix(f.lines[end-1], "\n") {
		out = append(out, eol)
	}
	out = append(out, key+"="+value+eol)
	out = append(out, f.lines[end:]...)
	f.lines = out
	return true
}

func (f *INIFile) find(section, key string) int {
	cur := ""
	for i, raw := range f.lines {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r\n"))
		switch {
		case line == "", strings.HasPrefix(line, ";"), strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			cur = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		if cur != section {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		if strings.TrimSpace(line[:eq]) == key {
			return i
		}
	}
	return -1
}

func splitKeepEOL(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
