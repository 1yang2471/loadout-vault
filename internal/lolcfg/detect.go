package lolcfg

import (
	"os"
	"path/filepath"
	"strings"
)

type Install struct {
	Root      string
	ConfigDir string
	Region    string
}

// layouts lists the client families this tool understands, in match order: the
// config directory sits below the install root at these segments.
var layouts = []struct {
	region string
	path   []string
}{
	{"TENCENT", []string{"Game", "Config"}}, // 国服 / WeGame
	{"RIOT", []string{"Config"}},            // 国际服 / Riot Client
}

// DetectInstalls looks at known CN client locations. extra paths are treated
// like additional candidates (either an install root or a parent directory).
func DetectInstalls(extra ...string) ([]Install, error) {
	return detectInstalls(defaultCandidates(), extra...)
}

func detectInstalls(candidates []string, extra ...string) ([]Install, error) {
	all := append(append([]string{}, candidates...), extra...)
	seen := map[string]bool{}
	var out []Install
	add := func(root string) {
		inst, ok := installAt(root)
		if !ok {
			return
		}
		key := strings.ToLower(filepath.Clean(inst.ConfigDir))
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, inst)
	}

	for _, cand := range all {
		cand = strings.TrimSpace(cand)
		if cand == "" {
			continue
		}
		if _, ok := installAt(cand); ok {
			add(cand)
			continue
		}
		// A WeGameApps-style parent directory: scan one level of children.
		entries, err := os.ReadDir(cand)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				add(filepath.Join(cand, e.Name()))
			}
		}
	}
	return out, nil
}

func installAt(root string) (Install, bool) {
	for _, layout := range layouts {
		cfg := filepath.Join(append([]string{root}, layout.path...)...)
		if !hasGameCFG(cfg) {
			continue
		}
		return Install{Root: root, ConfigDir: cfg, Region: layout.region}, true
	}
	return Install{}, false
}

// hasGameCFG is the single layout check: game.cfg must be a regular file, not a
// directory that happens to carry the name.
func hasGameCFG(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, FileGameCFG))
	return err == nil && info.Mode().IsRegular()
}

// RegionOf names the client family that owns an already resolved config
// directory. It is the single place the CN/Riot layout rule lives.
//
// A path alone is ambiguous: <root>/Game/Config is the CN layout, while a Riot
// install may live in a folder literally named "Game". The client folder tells
// them apart: in the CN layout it sits beside Game, in the Riot layout inside
// the install root that is itself called Game.
func RegionOf(configDir string) string {
	clean := filepath.Clean(configDir)
	parent := filepath.Dir(clean)
	if !strings.EqualFold(filepath.Base(parent), "Game") {
		return "RIOT"
	}
	root := filepath.Dir(parent)
	if hasLeagueClient(parent) && !hasLeagueClient(root) {
		return "RIOT"
	}
	return "TENCENT"
}

func hasLeagueClient(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "LeagueClient"))
	return err == nil && info.IsDir()
}

// RegionName is the label shown to players for a client family.
func RegionName(region string) string {
	switch strings.ToUpper(strings.TrimSpace(region)) {
	case "TENCENT":
		return "国服"
	case "RIOT":
		return "国际服"
	}
	return region
}

// ResolveConfigDir accepts either a config directory or an install root of any
// known layout and returns the directory that holds game.cfg.
func ResolveConfigDir(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	candidates := []string{abs}
	for _, layout := range layouts {
		candidates = append(candidates, filepath.Join(append([]string{abs}, layout.path...)...))
	}
	for _, cfg := range candidates {
		if hasGameCFG(cfg) {
			return cfg, true
		}
	}
	return "", false
}

// InstallForConfigDir resolves an already chosen config directory into an
// install, deriving the root and region from the layout.
func InstallForConfigDir(configDir string) (Install, bool) {
	if !hasGameCFG(configDir) {
		return Install{}, false
	}
	region := RegionOf(configDir)
	root := filepath.Dir(configDir)
	if region == "TENCENT" {
		root = filepath.Dir(root)
	}
	return Install{Root: root, ConfigDir: configDir, Region: region}, true
}

func defaultCandidates() []string {
	var out []string
	if v := os.Getenv("LV_INSTALL_DIR"); v != "" {
		out = append(out, v)
	}
	for _, drive := range []string{"C:", "D:", "E:", "F:"} {
		out = append(out, filepath.Join(drive+`\`, "WeGameApps"))
		out = append(out, filepath.Join(drive+`\`, "Riot Games", "League of Legends"))
	}
	out = append(out,
		`C:\Program Files (x86)\英雄联盟`,
		`C:\Program Files\英雄联盟`,
		`C:\英雄联盟`,
		`C:\Program Files\Riot Games\League of Legends`,
		`C:\Program Files (x86)\Riot Games\League of Legends`,
	)
	return out
}
