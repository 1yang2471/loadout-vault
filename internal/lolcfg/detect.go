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
	cfg := filepath.Join(root, "Game", "Config")
	if _, err := os.Stat(filepath.Join(cfg, FileGameCFG)); err != nil {
		return Install{}, false
	}
	return Install{Root: root, ConfigDir: cfg, Region: "TENCENT"}, true
}

func defaultCandidates() []string {
	var out []string
	if v := os.Getenv("LV_INSTALL_DIR"); v != "" {
		out = append(out, v)
	}
	for _, drive := range []string{"C:", "D:", "E:", "F:"} {
		out = append(out, filepath.Join(drive+`\`, "WeGameApps"))
	}
	out = append(out,
		`C:\Program Files (x86)\英雄联盟`,
		`C:\Program Files\英雄联盟`,
		`C:\英雄联盟`,
	)
	return out
}
