package lolcfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectInstallsFindsCNLayoutAndDedupes(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "英雄联盟（含经典模式）")
	if err := os.MkdirAll(filepath.Join(root, "Game", "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Game", "Config", FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "LeagueClient", "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(base, "not-a-game")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}

	// base is a parent directory (like D:\WeGameApps); root is passed twice.
	installs, err := detectInstalls([]string{base, other}, root, root)
	if err != nil {
		t.Fatalf("detectInstalls: %v", err)
	}
	if len(installs) != 1 {
		t.Fatalf("found %d installs; want 1: %+v", len(installs), installs)
	}
	got := installs[0]
	if got.Root != root {
		t.Fatalf("Root = %q; want %q", got.Root, root)
	}
	if got.ConfigDir != filepath.Join(root, "Game", "Config") {
		t.Fatalf("ConfigDir = %q", got.ConfigDir)
	}
	if got.Region != "TENCENT" {
		t.Fatalf("Region = %q; want TENCENT", got.Region)
	}
}

func TestDetectInstallsFindsRiotLayout(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "League of Legends")
	cfg := filepath.Join(root, "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}

	installs, err := detectInstalls([]string{root})
	if err != nil {
		t.Fatalf("detectInstalls: %v", err)
	}
	if len(installs) != 1 {
		t.Fatalf("found %d installs; want 1: %+v", len(installs), installs)
	}
	got := installs[0]
	if got.Root != root {
		t.Fatalf("Root = %q; want %q", got.Root, root)
	}
	if got.ConfigDir != cfg {
		t.Fatalf("ConfigDir = %q; want %q", got.ConfigDir, cfg)
	}
	if got.Region != "RIOT" {
		t.Fatalf("Region = %q; want RIOT", got.Region)
	}
}

func TestDetectInstallsReportsBothFamilies(t *testing.T) {
	base := t.TempDir()
	cnRoot := filepath.Join(base, "英雄联盟（含经典模式）")
	riotRoot := filepath.Join(base, "League of Legends")
	for _, cfg := range []string{
		filepath.Join(cnRoot, "Game", "Config"),
		filepath.Join(riotRoot, "Config"),
	} {
		if err := os.MkdirAll(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg, FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	installs, err := detectInstalls([]string{base})
	if err != nil {
		t.Fatalf("detectInstalls: %v", err)
	}
	if len(installs) != 2 {
		t.Fatalf("found %d installs; want 2: %+v", len(installs), installs)
	}
}

func TestResolveConfigDirAcceptsBothLayouts(t *testing.T) {
	base := t.TempDir()
	cnRoot := filepath.Join(base, "cn")
	riotRoot := filepath.Join(base, "riot")
	cnCfg := filepath.Join(cnRoot, "Game", "Config")
	riotCfg := filepath.Join(riotRoot, "Config")
	for _, cfg := range []string{cnCfg, riotCfg} {
		if err := os.MkdirAll(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg, FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cases := map[string]string{
		cnRoot:   cnCfg,
		cnCfg:    cnCfg,
		riotRoot: riotCfg,
		riotCfg:  riotCfg,
	}
	for in, want := range cases {
		got, ok := ResolveConfigDir(in)
		if !ok {
			t.Fatalf("ResolveConfigDir(%q) found nothing", in)
		}
		if got != want {
			t.Fatalf("ResolveConfigDir(%q) = %q; want %q", in, got, want)
		}
	}
	if _, ok := ResolveConfigDir(filepath.Join(base, "nope")); ok {
		t.Fatal("ResolveConfigDir accepted a directory without game.cfg")
	}
}

func TestInstallForConfigDirDerivesRootPerLayout(t *testing.T) {
	base := t.TempDir()
	cnRoot := filepath.Join(base, "cn")
	riotRoot := filepath.Join(base, "riot")
	cnCfg := filepath.Join(cnRoot, "Game", "Config")
	riotCfg := filepath.Join(riotRoot, "Config")
	for _, cfg := range []string{cnCfg, riotCfg} {
		if err := os.MkdirAll(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg, FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, want := range []Install{
		{Root: cnRoot, ConfigDir: cnCfg, Region: "TENCENT"},
		{Root: riotRoot, ConfigDir: riotCfg, Region: "RIOT"},
	} {
		got, ok := InstallForConfigDir(want.ConfigDir)
		if !ok {
			t.Fatalf("InstallForConfigDir(%q) failed", want.ConfigDir)
		}
		if got != want {
			t.Fatalf("InstallForConfigDir(%q) = %+v; want %+v", want.ConfigDir, got, want)
		}
	}
}

func TestDetectInstallsIgnoresIncompleteDirectories(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "no-config")
	// LeagueClient exists but Game/Config/game.cfg does not.
	if err := os.MkdirAll(filepath.Join(root, "LeagueClient", "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	installs, err := detectInstalls([]string{base}, root)
	if err != nil {
		t.Fatalf("detectInstalls: %v", err)
	}
	if len(installs) != 0 {
		t.Fatalf("found incomplete install: %+v", installs)
	}
}

func TestInstallAtRejectsGameCFGDirectory(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "Game", "Config")
	if err := os.MkdirAll(filepath.Join(cfg, FileGameCFG), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := installAt(root); ok {
		t.Fatal("installAt accepted a directory named game.cfg")
	}
}

func TestRegionOfDoesNotTreatRiotGameFolderAsCN(t *testing.T) {
	base := t.TempDir()
	// A Riot install whose install root is literally called "Game".
	root := filepath.Join(base, "Game")
	cfg := filepath.Join(root, "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "LeagueClient"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := RegionOf(cfg); got != "RIOT" {
		t.Fatalf("RegionOf(%q) = %q; want RIOT", cfg, got)
	}
	inst, ok := InstallForConfigDir(cfg)
	if !ok {
		t.Fatal("InstallForConfigDir failed")
	}
	if inst.Root != root || inst.Region != "RIOT" {
		t.Fatalf("install = %+v; want root %s region RIOT", inst, root)
	}

	// The real CN layout still wins: the client sits beside Game.
	cnRoot := filepath.Join(base, "cn")
	cnCfg := filepath.Join(cnRoot, "Game", "Config")
	if err := os.MkdirAll(cnCfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cnCfg, FileGameCFG), []byte(sourceGameCFG), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cnRoot, "LeagueClient"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := RegionOf(cnCfg); got != "TENCENT" {
		t.Fatalf("RegionOf(%q) = %q; want TENCENT", cnCfg, got)
	}
}
