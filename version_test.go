package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The version lives in three places: the Go constant, the Inno Setup script and
// the Windows resource file. 0.1.0 shipped with a stale exe version because one
// of them lagged. This test fails instead of relying on a release checklist.
func TestVersionResourcesMatchAppVersion(t *testing.T) {
	iss, err := os.ReadFile("build/windows/LoadoutVault.iss")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^#define MyAppVersion "([^"]+)"`).FindSubmatch(iss)
	if match == nil {
		t.Fatal("LoadoutVault.iss: MyAppVersion not found")
	}
	if got := string(match[1]); got != appVersion {
		t.Errorf("LoadoutVault.iss MyAppVersion = %q, want %q", got, appVersion)
	}
	match = regexp.MustCompile(`(?m)^VersionInfoVersion=([0-9.]+)$`).FindSubmatch(iss)
	if match == nil {
		t.Fatal("LoadoutVault.iss: VersionInfoVersion not found")
	}
	if got, want := string(match[1]), appVersion+".0"; got != want {
		t.Errorf("LoadoutVault.iss VersionInfoVersion = %q, want %q", got, want)
	}

	raw, err := os.ReadFile("build/windows/winres.json")
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		RTVersion map[string]map[string]struct {
			Fixed struct {
				FileVersion    string `json:"file_version"`
				ProductVersion string `json:"product_version"`
			} `json:"fixed"`
			Info map[string]struct {
				FileVersion    string `json:"FileVersion"`
				ProductVersion string `json:"ProductVersion"`
			} `json:"info"`
		} `json:"RT_VERSION"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("winres.json: %v", err)
	}
	block, ok := res.RTVersion["#1"]["0000"]
	if !ok {
		t.Fatal("winres.json: RT_VERSION #1/0000 not found")
	}
	if got, want := block.Fixed.FileVersion, appVersion+".0"; got != want {
		t.Errorf("winres.json fixed file_version = %q, want %q", got, want)
	}
	if got, want := block.Fixed.ProductVersion, appVersion+".0"; got != want {
		t.Errorf("winres.json fixed product_version = %q, want %q", got, want)
	}
	if len(block.Info) != 1 {
		t.Fatalf("winres.json: want exactly one version info block, got %d", len(block.Info))
	}
	for _, info := range block.Info {
		if info.FileVersion != appVersion {
			t.Errorf("winres.json FileVersion = %q, want %q", info.FileVersion, appVersion)
		}
		if info.ProductVersion != appVersion {
			t.Errorf("winres.json ProductVersion = %q, want %q", info.ProductVersion, appVersion)
		}
	}

	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(changelog), "## "+appVersion+" ") {
		t.Errorf("CHANGELOG.md has no %q release section", "## "+appVersion)
	}
}
