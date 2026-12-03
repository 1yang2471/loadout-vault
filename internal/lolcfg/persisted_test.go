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

func TestPersistedPreservesLargeNumbersAndNonStringValues(t *testing.T) {
	raw := `{
	    "big": 12345678901234567890,
	    "files": [
	        {"name": "Game.cfg", "sections": [
	            {"name": "General", "settings": [
	                {"name": "Flag", "value": true},
	                {"name": "Speed", "value": 11}
	            ]}
	        ]}
	    ]
	}`
	p, err := ParsePersisted([]byte(raw))
	if err != nil {
		t.Fatalf("ParsePersisted: %v", err)
	}
	if v, ok := p.Get("Game.cfg", "General", "Flag"); !ok || v != "true" {
		t.Fatalf("bool value = %q, %v", v, ok)
	}
	if v, ok := p.Get("Game.cfg", "General", "Speed"); !ok || v != "11" {
		t.Fatalf("number value = %q, %v", v, ok)
	}
	p.Set("Game.cfg", "General", "Flag", "false")
	p.Set("Game.cfg", "General", "Speed", "12")
	out, err := p.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if !bytes.Contains(out, []byte(`"value": false`)) || !bytes.Contains(out, []byte(`"value": 12`)) {
		t.Fatalf("Set changed JSON value types:\n%s", out)
	}
	if !bytes.Contains(out, []byte("12345678901234567890")) {
		t.Fatalf("large integer lost precision:\n%s", out)
	}
}

func containsJSONField(data []byte, field string) bool {
	return bytes.Contains(data, []byte(`"`+field+`"`))
}
