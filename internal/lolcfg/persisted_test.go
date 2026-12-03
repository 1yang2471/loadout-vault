package lolcfg

import (
	"bytes"
	"testing"
)

const persistedFixture = `{
    "description": "generated",
    "files": [
        {
            "name": "Game.cfg",
            "sections": [
                {
                    "name": "General",
                    "settings": [
                        {"name": "CfgVersion", "value": "16.23.840.6595"},
                        {"name": "GameMouseSpeed", "value": "11", "note": "keep-me"}
                    ]
                }
            ]
        },
        {
            "name": "Input.ini",
            "sections": [
                {
                    "name": "GameEvents",
                    "settings": [
                        {"name": "evtSysMenu", "value": "[Esc]"}
                    ]
                }
            ]
        }
    ],
    "futureField": {"a": 1}
}`

func TestPersistedSetUpdatesValueAndPreservesUnknownFields(t *testing.T) {
	p, err := ParsePersisted([]byte(persistedFixture))
	if err != nil {
		t.Fatalf("ParsePersisted: %v", err)
	}
	if v, ok := p.Get("Game.cfg", "General", "GameMouseSpeed"); !ok || v != "11" {
		t.Fatalf("Get = %q, %v; want 11, true", v, ok)
	}
	if !p.Set("Game.cfg", "General", "GameMouseSpeed", "7") {
		t.Fatal("Set existing setting returned false")
	}
	if p.Set("Game.cfg", "General", "NotThere", "x") {
		t.Fatal("Set invented a setting the target does not contain")
	}

	out, err := p.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	p2, err := ParsePersisted(out)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if v, _ := p2.Get("Game.cfg", "General", "GameMouseSpeed"); v != "7" {
		t.Fatalf("after Set = %q; want 7", v)
	}
	if _, ok := p2.Get("Game.cfg", "General", "CfgVersion"); !ok {
		t.Fatal("unrelated setting was dropped")
	}
	if !containsJSONField(out, "futureField") || !containsJSONField(out, "note") {
		t.Fatalf("unknown fields were dropped:\n%s", out)
	}
}

func containsJSONField(data []byte, field string) bool {
	return bytes.Contains(data, []byte(`"`+field+`"`))
}
