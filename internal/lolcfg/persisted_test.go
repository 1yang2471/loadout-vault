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

func TestPersistedSetPreservesTargetTypes(t *testing.T) {
	raw := `{
	    "files": [
	        {"name": "Game.cfg", "sections": [
	            {"name": "General", "settings": [
	                {"name": "Flag", "value": true},
	                {"name": "Speed", "value": 11},
	                {"name": "Label", "value": "old"}
	            ]}
	        ]}
	    ]
	}`
	p, err := ParsePersisted([]byte(raw))
	if err != nil {
		t.Fatalf("ParsePersisted: %v", err)
	}
	// A bool target must not accept a number's "0"/"1" spelling.
	if p.Set("Game.cfg", "General", "Flag", "0") {
		t.Fatal("Set wrote a number spelling into a bool setting")
	}
	if v, _ := p.Get("Game.cfg", "General", "Flag"); v != "true" {
		t.Fatalf("bool setting changed to %q", v)
	}
	// A number target must not accept arbitrary text.
	if p.Set("Game.cfg", "General", "Speed", "abc") {
		t.Fatal("Set wrote non-numeric text into a number setting")
	}
	if v, _ := p.Get("Game.cfg", "General", "Speed"); v != "11" {
		t.Fatalf("number setting changed to %q", v)
	}
	if !p.Set("Game.cfg", "General", "Label", "new") {
		t.Fatal("string setting rejected a string value")
	}
	if v, _ := p.Get("Game.cfg", "General", "Label"); v != "new" {
		t.Fatalf("string setting = %q; want new", v)
	}
	if !p.Set("Game.cfg", "General", "Flag", "false") {
		t.Fatal("bool setting rejected canonical false")
	}
	if !p.Set("Game.cfg", "General", "Speed", "12.5") {
		t.Fatal("number setting rejected a valid JSON number")
	}
	out, err := p.Bytes()
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	if !bytes.Contains(out, []byte(`"value": false`)) || !bytes.Contains(out, []byte(`"value": 12.5`)) {
		t.Fatalf("Set did not preserve target types:\n%s", out)
	}
	if !p.CanSet("Game.cfg", "General", "Flag", "true") || p.CanSet("Game.cfg", "General", "Flag", "1") {
		t.Fatal("CanSet disagrees with Set about bool conversion")
	}
}

func TestBuildPlanSkipsIncompatiblePersistedType(t *testing.T) {
	source := FileSet{
		GameCFG: []byte(sourceGameCFG),
		Persisted: []byte(`{"files":[{"name":"Game.cfg","sections":[{"name":"General","settings":[
			{"name":"Flag","value":0}
		]}]}]}`),
	}
	target := FileSet{
		GameCFG: []byte(targetGameCFG),
		Persisted: []byte(`{"files":[{"name":"Game.cfg","sections":[{"name":"General","settings":[
			{"name":"Flag","value":true}
		]}]}]}`),
	}
	plan, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	for _, c := range plan.Changes {
		if c.Key == "Flag" {
			if c.Action != ActionSkipSection || c.Reason != "target value type is incompatible" {
				t.Fatalf("incompatible type produced %+v", c)
			}
			return
		}
	}
	t.Fatalf("incompatible type change missing from plan: %+v", plan.Changes)
}

func containsJSONField(data []byte, field string) bool {
	return bytes.Contains(data, []byte(`"`+field+`"`))
}

func TestParsePersistedAcceptsUTF8BOM(t *testing.T) {
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"General":{"GameMouseSpeed":"11"}}`)...)
	if _, err := ParsePersisted(data); err != nil {
		t.Fatalf("ParsePersisted with BOM: %v", err)
	}
}
