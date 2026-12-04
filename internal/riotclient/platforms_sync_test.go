package riotclient

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The platform id -> name table lives in four places: the Go source of truth,
// the Cloudflare function, and the site/desktop dictionaries (zh + en). New
// servers are easy to add to one and forget the others, so this test fails
// instead of letting the gallery and the client drift apart.
var platformEntryPattern = regexp.MustCompile(`"?([A-Z0-9_]+)"?\s*:\s*"([^"]*)"`)

func readPlatformBlock(t *testing.T, path, marker string, occurrence int) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	offset := 0
	start := -1
	for i := 0; i < occurrence; i++ {
		index := strings.Index(text[offset:], marker)
		if index < 0 {
			t.Fatalf("%s: %q occurrence %d not found", path, marker, occurrence)
		}
		start = offset + index
		offset = start + len(marker)
	}
	open := strings.Index(text[start:], "{")
	if open < 0 {
		t.Fatalf("%s: no opening brace after %q", path, marker)
	}
	open += start
	depth := 0
	end := -1
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		t.Fatalf("%s: unbalanced platform block after %q", path, marker)
	}
	names := map[string]string{}
	for _, match := range platformEntryPattern.FindAllStringSubmatch(text[open:end+1], -1) {
		names[match[1]] = match[2]
	}
	if len(names) == 0 {
		t.Fatalf("%s: no platform entries in %q", path, marker)
	}
	return names
}

func platformKeyDiff(want, got map[string]string) string {
	var missing, extra []string
	for key := range want {
		if _, ok := got[key]; !ok {
			missing = append(missing, key)
		}
	}
	for key := range got {
		if _, ok := want[key]; !ok {
			extra = append(extra, key)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return fmt.Sprintf("missing=%v extra=%v", missing, extra)
}

func samePlatformKeys(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if _, ok := b[key]; !ok {
			return false
		}
	}
	return true
}

func TestPlatformTablesStayInSync(t *testing.T) {
	root := filepath.Join("..", "..")
	functions := readPlatformBlock(t, filepath.Join(root, "functions", "snapshot.js"), "const CN_PLATFORMS =", 1)
	if !maps.Equal(platformNames, functions) {
		t.Fatalf("functions/snapshot.js drifted from platforms.go (%s)", platformKeyDiff(platformNames, functions))
	}

	for _, pair := range []struct{ zh, en string }{
		{filepath.Join(root, "site", "i18n.js"), filepath.Join(root, "site", "i18n.js")},
		{filepath.Join(root, "frontend", "dist", "i18n.js"), filepath.Join(root, "frontend", "dist", "i18n-en.js")},
	} {
		zh := readPlatformBlock(t, pair.zh, "platforms: {", 1)
		en := readPlatformBlock(t, pair.en, "platforms: {", 1)
		if !maps.Equal(platformNames, zh) {
			t.Fatalf("%s: zh platform table drifted from platforms.go (%s)", pair.zh, platformKeyDiff(platformNames, zh))
		}
		if !samePlatformKeys(platformNames, en) {
			t.Fatalf("%s: en platform keys drifted from platforms.go (%s)", pair.en, platformKeyDiff(platformNames, en))
		}
		for id, name := range en {
			if strings.TrimSpace(name) == "" {
				t.Fatalf("%s: en platform %s has an empty name", pair.en, id)
			}
		}
	}
}
