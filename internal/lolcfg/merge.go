package lolcfg

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	FileGameCFG   = "game.cfg"
	FileInputINI  = "input.ini"
	FilePersisted = "PersistedSettings.json"
)

type Action string

const (
	ActionUpdate       Action = "update"
	ActionAdd          Action = "add"
	ActionKeepHardware Action = "keep-hardware"
	ActionKeepVersion  Action = "keep-version"
	ActionSkipVersion  Action = "skip-version"
	ActionSkipSection  Action = "skip-section"
)

type Change struct {
	File    string
	Section string
	Key     string
	Old     string // current target value
	New     string // value that will be written; empty when skipped
	Source  string // value offered by the snapshot
	Action  Action
	Reason  string
}

type FileSet struct {
	GameCFG   []byte
	InputINI  []byte
	Persisted []byte
}

type Options struct {
	// IncludeHardware also migrates resolution/window/quality keys instead of
	// keeping the target machine's values.
	IncludeHardware bool
}

type Plan struct {
	Changes          []Change
	SourceVersion    string
	TargetVersion    string
	AdditionsAllowed bool
	// Token identifies the exact inputs the plan was built from. A caller that
	// showed the plan to the user must pass the token back when applying it, so
	// a target file or snapshot changed in between cannot be overwritten with
	// stale values.
	Token string
}

// hardwareKeys are tied to the target machine's display, GPU, or input
// devices. They are kept by default so a snapshot from another machine cannot
// force an unsupported resolution or device selection.
var hardwareKeys = map[string]bool{
	"Height":              true,
	"Width":               true,
	"WindowMode":          true,
	"WaitForVerticalSync": true,
	"FrameCapType":        true,
	"ShadowQuality":       true,
	"EnvironmentQuality":  true,
	"EffectsQuality":      true,
	"CharacterQuality":    true,
	"EnableFXAA":          true,
	"VideoQuality":        true,
	"VideoFrameRate":      true,
	"ScaleVideo":          true,
	"AudioQuality":        true,
	"InputDevice":         true,
}

// versionKeys describe the schema the rest of the file is written against.
// They must stay with the target install.
var versionKeys = map[string]bool{
	"CfgVersion": true,
}

func BuildPlan(source, target FileSet, opts Options) (*Plan, error) {
	plan := &Plan{}

	srcGame, err := optionalINI(source.GameCFG)
	if err != nil {
		return nil, fmt.Errorf("parse source game.cfg: %w", err)
	}
	tgtGame, err := optionalINI(target.GameCFG)
	if err != nil {
		return nil, fmt.Errorf("parse target game.cfg: %w", err)
	}
	if srcGame != nil {
		plan.SourceVersion, _ = srcGame.Get("General", "CfgVersion")
	}
	if err := validateSourceValues(srcGame, nil); err != nil {
		return nil, err
	}
	if tgtGame != nil {
		plan.TargetVersion, _ = tgtGame.Get("General", "CfgVersion")
	}
	plan.AdditionsAllowed = plan.SourceVersion != "" && plan.SourceVersion == plan.TargetVersion

	if srcGame != nil && tgtGame != nil {
		mergeINI(plan, FileGameCFG, srcGame, tgtGame, opts)
	}

	srcInput, err := optionalINI(source.InputINI)
	if err != nil {
		return nil, fmt.Errorf("parse source input.ini: %w", err)
	}
	tgtInput, err := optionalINI(target.InputINI)
	if err != nil {
		return nil, fmt.Errorf("parse target input.ini: %w", err)
	}
	switch {
	case srcInput != nil && tgtInput != nil:
		mergeINI(plan, FileInputINI, srcInput, tgtInput, opts)
	case srcInput != nil:
		// The target install has no input.ini: every captured key would be
		// invisible in the plan, so report the whole file as skipped instead.
		plan.skipFile(FileInputINI, srcInput.Entries(), "target file is missing")
	case tgtInput != nil:
		plan.add(FileInputINI, SettingEntry{}, "", ActionSkipSection, "source file is missing")
	}

	if len(source.Persisted) > 0 && len(target.Persisted) > 0 {
		srcP, err := ParsePersisted(source.Persisted)
		if err != nil {
			return nil, fmt.Errorf("parse source %s: %w", FilePersisted, err)
		}
		if err := validateSourceValues(nil, srcP); err != nil {
			return nil, err
		}
		tgtP, err := ParsePersisted(target.Persisted)
		if err != nil {
			return nil, fmt.Errorf("parse target %s: %w", FilePersisted, err)
		}
		mergePersisted(plan, srcP, tgtP, opts)
	}

	plan.Token = planToken(source, target, opts)
	return plan, nil
}

// planToken hashes every input the plan depends on. Each field is prefixed
// with its length so that moving a byte from one file to another cannot keep
// the same token.
func planToken(source, target FileSet, opts Options) string {
	h := sha256.New()
	writeField := func(data []byte) {
		var length [8]byte
		binary.LittleEndian.PutUint64(length[:], uint64(len(data)))
		_, _ = h.Write(length[:])
		_, _ = h.Write(data)
	}
	if opts.IncludeHardware {
		writeField([]byte{1})
	} else {
		writeField([]byte{0})
	}
	writeField(source.GameCFG)
	writeField(source.InputINI)
	writeField(source.Persisted)
	writeField(target.GameCFG)
	writeField(target.InputINI)
	writeField(target.Persisted)
	return hex.EncodeToString(h.Sum(nil))
}

func optionalINI(data []byte) (*INIFile, error) {
	if len(data) == 0 {
		return nil, nil
	}
	return ParseINI(data)
}

// validateSourceValues rejects values that are known to break the client.
func validateSourceValues(srcGame *INIFile, srcP *PersistedSettings) error {
	check := func(value string) error {
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 || n > 20 {
			return fmt.Errorf("GameMouseSpeed 超出 0–20 范围：%q", value)
		}
		return nil
	}
	if srcGame != nil {
		if value, ok := srcGame.Get("General", "GameMouseSpeed"); ok {
			if err := check(value); err != nil {
				return err
			}
		}
	}
	if srcP != nil {
		if value, ok := srcP.Get("Game.cfg", "General", "GameMouseSpeed"); ok {
			if err := check(value); err != nil {
				return err
			}
		}
	}
	return nil
}

func mergeINI(plan *Plan, file string, src, tgt *INIFile, opts Options) {
	for _, e := range src.Entries() {
		old, exists := tgt.Get(e.Section, e.Key)
		switch {
		case (versionKeys[e.Key] || (hardwareKeys[e.Key] && !opts.IncludeHardware)) && !exists:
			// A key the target does not have cannot be "kept": nothing is
			// preserved by leaving it out, and counting it as kept would hide
			// the gap in the diff.
			plan.add(file, e, "", ActionSkipSection, "key missing")
		case versionKeys[e.Key]:
			plan.add(file, e, old, ActionKeepVersion, "schema version stays with the target")
		case hardwareKeys[e.Key] && !opts.IncludeHardware:
			plan.add(file, e, old, ActionKeepHardware, "hardware-bound key")
		case exists && old == e.Value:
			continue
		case exists:
			plan.add(file, e, old, ActionUpdate, "")
		case !plan.AdditionsAllowed:
			plan.add(file, e, "", ActionSkipVersion, plan.versionReason())
		case !tgt.HasSection(e.Section):
			plan.add(file, e, "", ActionSkipSection, "target section is missing")
		default:
			plan.add(file, e, "", ActionAdd, "")
		}
	}
}

func mergePersisted(plan *Plan, src, tgt *PersistedSettings, opts Options) {
	for _, e := range src.Entries() {
		file := FilePersisted + ":" + e.File
		old, exists := tgt.Get(e.File, e.Section, e.Key)
		switch {
		case (versionKeys[e.Key] || (hardwareKeys[e.Key] && !opts.IncludeHardware)) && !exists:
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, "", ActionSkipSection, "key missing")
		case versionKeys[e.Key]:
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, old, ActionKeepVersion, "schema version stays with the target")
		case hardwareKeys[e.Key] && !opts.IncludeHardware:
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, old, ActionKeepHardware, "hardware-bound key")
		case exists && old == e.Value:
			continue
		case exists && !tgt.CanSet(e.File, e.Section, e.Key, e.Value):
			// The target stores this setting as a bool/number and the snapshot's
			// value cannot be converted without changing that type.
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, old, ActionSkipSection, "target value type is incompatible")
		case !exists && tgt.Has(e.File, e.Section, e.Key):
			// The setting exists with a value this build cannot read (for
			// example an object); adding it would create a duplicate key.
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, "", ActionSkipSection, "target value type is unsupported")
		case exists:
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, old, ActionUpdate, "")
		case !plan.AdditionsAllowed:
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, "", ActionSkipVersion, plan.versionReason())
		case !tgt.HasSection(e.File, e.Section):
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, "", ActionSkipSection, "target section is missing")
		default:
			plan.add(file, SettingEntry{Section: e.Section, Key: e.Key, Value: e.Value}, "", ActionAdd, "")
		}
	}
}

func (p *Plan) skipFile(file string, entries []SettingEntry, reason string) {
	if len(entries) == 0 {
		p.add(file, SettingEntry{}, "", ActionSkipSection, reason)
		return
	}
	for _, e := range entries {
		p.add(file, e, "", ActionSkipSection, reason)
	}
}

func (p *Plan) add(file string, e SettingEntry, old string, action Action, reason string) {
	c := Change{
		File:    file,
		Section: e.Section,
		Key:     e.Key,
		Old:     old,
		Source:  e.Value,
		Action:  action,
		Reason:  reason,
	}
	switch action {
	case ActionKeepHardware, ActionKeepVersion:
		c.New = old
	case ActionSkipVersion, ActionSkipSection:
		c.New = ""
	default:
		c.New = e.Value
	}
	p.Changes = append(p.Changes, c)
}

func (p *Plan) versionReason() string {
	return fmt.Sprintf("CfgVersion differs (source %q, target %q)", p.SourceVersion, p.TargetVersion)
}
