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
