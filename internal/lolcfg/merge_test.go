package lolcfg

import (
	"bytes"
	"testing"
)

const sourceGameCFG = `[General]
CfgVersion=16.23.840.6595
Height=1440
Width=2560
WindowMode=1
GameMouseSpeed=7
ThemeMusic=1
`
const targetGameCFG = `[General]
CfgVersion=16.23.840.6595
Height=1080
Width=1920
WindowMode=2
GameMouseSpeed=11
ThemeMusic=0
`

const sourcePersisted = `{
    "description": "generated",
    "files": [
        {"name": "Game.cfg", "sections": [
            {"name": "General", "settings": [
                {"name": "GameMouseSpeed", "value": "7"},
                {"name": "NewKey", "value": "1"}
            ]}
        ]},
        {"name": "Input.ini", "sections": [
            {"name": "GameEvents", "settings": [
                {"name": "evtSysMenu", "value": "[F1]"},
                {"name": "evtUseItem7", "value": "[b]"}
            ]}
        ]}
    ]
}`
const targetPersisted = `{
    "description": "generated",
    "files": [
        {"name": "Game.cfg", "sections": [
            {"name": "General", "settings": [
                {"name": "GameMouseSpeed", "value": "11"},
                {"name": "TargetOnly", "value": "keep"}
            ]}
        ]},
        {"name": "Input.ini", "sections": [
            {"name": "GameEvents", "settings": [
                {"name": "evtSysMenu", "value": "[Esc]"}
            ]}
        ]}
    ]
}`

func TestBuildPlanRejectsOutOfRangeMouseSpeed(t *testing.T) {
	source := FileSet{GameCFG: []byte("[General]\nCfgVersion=16.23.840.6595\nGameMouseSpeed=30\n")}
	target := FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(targetPersisted)}
	if _, err := BuildPlan(source, target, Options{}); err == nil {
		t.Fatal("BuildPlan accepted GameMouseSpeed=30")
	}
}

func TestBuildPlanClassifiesChanges(t *testing.T) {
	source := FileSet{GameCFG: []byte(sourceGameCFG), Persisted: []byte(sourcePersisted)}
	target := FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(targetPersisted)}

	plan, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}

	assertChange := func(file, section, key string, want Action, wantNew string) {
		t.Helper()
		for _, c := range plan.Changes {
			if c.File == file && c.Section == section && c.Key == key {
				if c.Action != want {
					t.Fatalf("%s/%s/%s action = %s; want %s (reason %q)", file, section, key, c.Action, want, c.Reason)
				}
				if wantNew != "" && c.New != wantNew {
					t.Fatalf("%s/%s/%s new = %q; want %q", file, section, key, c.New, wantNew)
				}
				return
			}
		}
		t.Fatalf("no change reported for %s/%s/%s; changes: %+v", file, section, key, plan.Changes)
	}

	// Hardware-bound keys keep the target machine's values by default.
	assertChange("game.cfg", "General", "Height", ActionKeepHardware, "1080")
	assertChange("game.cfg", "General", "WindowMode", ActionKeepHardware, "2")
	// Portable settings update.
	assertChange("game.cfg", "General", "GameMouseSpeed", ActionUpdate, "7")
	assertChange("PersistedSettings.json:Game.cfg", "General", "GameMouseSpeed", ActionUpdate, "7")
	assertChange("PersistedSettings.json:Input.ini", "GameEvents", "evtSysMenu", ActionUpdate, "[F1]")
	// Same-version additions are allowed.
	assertChange("PersistedSettings.json:Game.cfg", "General", "NewKey", ActionAdd, "1")
	assertChange("PersistedSettings.json:Input.ini", "GameEvents", "evtUseItem7", ActionAdd, "[b]")
	// The version marker must never travel with a snapshot.
	assertChange("game.cfg", "General", "CfgVersion", ActionKeepVersion, "16.23.840.6595")
}

func TestBuildPlanBlocksAdditionsAcrossVersions(t *testing.T) {
	source := FileSet{GameCFG: []byte(sourceGameCFG), Persisted: []byte(sourcePersisted)}
	target := FileSet{
		GameCFG:   []byte("[General]\nCfgVersion=16.22.1\nHeight=1080\nGameMouseSpeed=11\n"),
		Persisted: []byte(targetPersisted),
	}
	plan, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if plan.AdditionsAllowed {
		t.Fatal("additions must be blocked when CfgVersion differs")
	}
	for _, c := range plan.Changes {
		if c.Action == ActionAdd {
			t.Fatalf("unexpected add across versions: %+v", c)
		}
		if c.Key == "NewKey" && c.Action != ActionSkipVersion {
			t.Fatalf("NewKey action = %s; want %s", c.Action, ActionSkipVersion)
		}
	}
}

func TestBuildPlanIncludeHardwareOverridesKeep(t *testing.T) {
	source := FileSet{GameCFG: []byte(sourceGameCFG)}
	target := FileSet{GameCFG: []byte(targetGameCFG)}
	plan, err := BuildPlan(source, target, Options{IncludeHardware: true})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	for _, c := range plan.Changes {
		if c.Key == "Height" {
			if c.Action != ActionUpdate || c.New != "1440" {
				t.Fatalf("Height = %+v; want update to 1440", c)
			}
			return
		}
	}
	t.Fatal("no Height change reported")
}

func TestBuildPlanReportsMissingInputFile(t *testing.T) {
	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[F1]\n"),
		Persisted: []byte(sourcePersisted),
	}
	target := FileSet{
		GameCFG:   []byte(targetGameCFG),
		Persisted: []byte(targetPersisted),
	}
	plan, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	found := false
	for _, c := range plan.Changes {
		if c.File == FileInputINI {
			found = true
			if c.Action != ActionSkipSection || c.Key != "evtSysMenu" || c.Reason != "target file is missing" {
				t.Fatalf("missing target input.ini produced %+v", c)
			}
		}
	}
	if !found {
		t.Fatalf("missing target input.ini disappeared from the plan: %+v", plan.Changes)
	}
}

func TestBuildPlanReportsMissingSourceInputFile(t *testing.T) {
	source := FileSet{
		GameCFG:   []byte(sourceGameCFG),
		Persisted: []byte(sourcePersisted),
	}
	target := FileSet{
		GameCFG:   []byte(targetGameCFG),
		InputINI:  []byte("[GameEvents]\nevtSysMenu=[Esc]\n"),
		Persisted: []byte(targetPersisted),
	}
	plan, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	for _, c := range plan.Changes {
		if c.File == FileInputINI {
			if c.Action != ActionSkipSection || c.Reason != "source file is missing" {
				t.Fatalf("missing source input.ini produced %+v", c)
			}
			return
		}
	}
	t.Fatalf("missing source input.ini disappeared from the plan: %+v", plan.Changes)
}

func TestBuildPlanTokenTracksEveryInput(t *testing.T) {
	source := FileSet{GameCFG: []byte(sourceGameCFG), Persisted: []byte(sourcePersisted)}
	target := FileSet{GameCFG: []byte(targetGameCFG), Persisted: []byte(targetPersisted)}
	first, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if len(first.Token) != 64 {
		t.Fatalf("token = %q; want 64 hex characters", first.Token)
	}
	again, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan again: %v", err)
	}
	if again.Token != first.Token {
		t.Fatalf("same inputs produced different tokens: %q vs %q", first.Token, again.Token)
	}

	hardware, err := BuildPlan(source, target, Options{IncludeHardware: true})
	if err != nil {
		t.Fatalf("BuildPlan include hardware: %v", err)
	}
	if hardware.Token == first.Token {
		t.Fatal("includeHardware did not change the token")
	}

	changedTarget := target
	changedTarget.GameCFG = bytes.Replace(target.GameCFG, []byte("GameMouseSpeed=11"), []byte("GameMouseSpeed=12"), 1)
	targetPlan, err := BuildPlan(source, changedTarget, Options{})
	if err != nil {
		t.Fatalf("BuildPlan changed target: %v", err)
	}
	if targetPlan.Token == first.Token {
		t.Fatal("a target byte change did not change the token")
	}

	changedSource := source
	changedSource.Persisted = bytes.Replace(source.Persisted, []byte(`"value": "7"`), []byte(`"value": "8"`), 1)
	sourcePlan, err := BuildPlan(changedSource, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan changed source: %v", err)
	}
	if sourcePlan.Token == first.Token {
		t.Fatal("a source byte change did not change the token")
	}
}

func TestBuildPlanTokenSeparatesFileBoundaries(t *testing.T) {
	// Same bytes overall, different split between fields: length prefixes must
	// keep the two tokens apart.
	a, err := BuildPlan(FileSet{GameCFG: []byte("[General]\nGameMouseSpeed=11\n\n")}, FileSet{}, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	b, err := BuildPlan(FileSet{GameCFG: []byte("[General]\nGameMouseSpeed=11\n"), InputINI: []byte("\n")}, FileSet{}, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if a.Token == b.Token {
		t.Fatal("moving a byte between fields kept the same token")
	}
}

func TestBuildPlanDoesNotKeepKeysMissingFromTarget(t *testing.T) {
	// The source has the hardware key and the version key; the target has
	// neither. They must be reported as skipped, not kept.
	source := FileSet{GameCFG: []byte("[General]\nCfgVersion=16.23.840.6595\nWidth=2560\nGameMouseSpeed=7\n")}
	target := FileSet{GameCFG: []byte("[General]\nGameMouseSpeed=11\n")}
	plan, err := BuildPlan(source, target, Options{})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	for _, key := range []string{"Width", "CfgVersion"} {
		found := false
		for _, c := range plan.Changes {
			if c.Key != key {
				continue
			}
			found = true
			if c.Action != ActionSkipSection || c.Reason != "key missing" {
				t.Fatalf("%s action = %s reason = %q; want skip for a missing key", key, c.Action, c.Reason)
			}
		}
		if !found {
			t.Fatalf("%s missing from the plan", key)
		}
	}
}
