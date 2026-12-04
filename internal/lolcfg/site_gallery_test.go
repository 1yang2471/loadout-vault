package lolcfg

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"loadout-vault/internal/riotclient"
)

// The gallery JSON is hand-written while the .lvs files are generated, so the
// two can drift silently. This test keeps every card's advertised metadata tied
// to the snapshot it downloads: region/platform/role/DPI plus the summary
// numbers shown on the card.
func TestGalleryMatchesCommittedSamples(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "site", "data", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gallery struct {
		Profiles []struct {
			Title          string `json:"title"`
			Region         string `json:"region"`
			Platform       string `json:"platform"`
			PlatformName   string `json:"platformName"`
			Role           string `json:"role"`
			DPI            int    `json:"dpi"`
			Mouse          string `json:"mouse"`
			OSPointerSpeed int    `json:"osPointerSpeed"`
			OSAccel        *bool  `json:"osAccel"`
			CfgVersion     string `json:"cfgVersion"`
			File           string `json:"file"`
			Summary        struct {
				MouseSpeed     int    `json:"mouseSpeed"`
				CameraSpeed    int    `json:"cameraSpeed"`
				KeyboardCamera int    `json:"keyboardCamera"`
				AttackMove     string `json:"attackMove"`
			} `json:"summary"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(raw, &gallery); err != nil {
		t.Fatal(err)
	}
	regions := map[string]string{"国服": "TENCENT", "国际服": "RIOT"}
	for _, profile := range gallery.Profiles {
		snap, err := LoadSnapshot(filepath.Join("..", "..", "site", profile.File))
		if err != nil {
			t.Fatalf("%s: %v", profile.File, err)
		}
		if snap.Manifest.Name != profile.Title {
			t.Fatalf("%s: name = %q; gallery says %q", profile.File, snap.Manifest.Name, profile.Title)
		}
		if want := regions[profile.Region]; snap.Manifest.Region != want {
			t.Fatalf("%s: region = %q; gallery says %q", profile.File, snap.Manifest.Region, profile.Region)
		}
		if snap.Manifest.Platform != profile.Platform {
			t.Fatalf("%s: platform = %q; gallery says %q", profile.File, snap.Manifest.Platform, profile.Platform)
		}
		if got := riotclient.PlatformName(snap.Manifest.Platform); got != profile.PlatformName {
			t.Fatalf("%s: platform name = %q; gallery says %q", profile.File, got, profile.PlatformName)
		}
		if snap.Manifest.Role != profile.Role {
			t.Fatalf("%s: role = %q; gallery says %q", profile.File, snap.Manifest.Role, profile.Role)
		}
		if snap.Manifest.CfgVersion != profile.CfgVersion {
			t.Fatalf("%s: cfgVersion = %q; gallery says %q", profile.File, snap.Manifest.CfgVersion, profile.CfgVersion)
		}
		if snap.Manifest.Context == nil {
			t.Fatalf("%s: snapshot has no context", profile.File)
		}
		if snap.Manifest.Context.DPI != profile.DPI {
			t.Fatalf("%s: dpi does not match the gallery", profile.File)
		}
		if snap.Manifest.Context.Mouse != profile.Mouse {
			t.Fatalf("%s: mouse = %q; gallery says %q", profile.File, snap.Manifest.Context.Mouse, profile.Mouse)
		}
		if snap.Manifest.Context.OSPointerSpeed != profile.OSPointerSpeed {
			t.Fatalf("%s: pointer speed = %d; gallery says %d", profile.File, snap.Manifest.Context.OSPointerSpeed, profile.OSPointerSpeed)
		}
		if profile.OSAccel != nil {
			if snap.Manifest.Context.OSAccel == nil || *snap.Manifest.Context.OSAccel != *profile.OSAccel {
				t.Fatalf("%s: osAccel does not match the gallery", profile.File)
			}
		}

		game, err := ParseINI(snap.Files[FileGameCFG])
		if err != nil {
			t.Fatalf("%s: game.cfg: %v", profile.File, err)
		}
		mouse, _ := game.Get("General", "GameMouseSpeed")
		mouseSteps, err := strconv.Atoi(mouse)
		if err != nil || mouseSteps*5 != profile.Summary.MouseSpeed {
			t.Fatalf("%s: mouse speed = %q; gallery says %d", profile.File, mouse, profile.Summary.MouseSpeed)
		}
		camera, _ := game.Get("General", "DynamicCameraSpeed")
		if got := percent(camera); got != profile.Summary.CameraSpeed {
			t.Fatalf("%s: camera speed = %d; gallery says %d", profile.File, got, profile.Summary.CameraSpeed)
		}
		keyboard, _ := game.Get("HUD", "KeyboardScrollSpeed")
		if got := percent(keyboard); got != profile.Summary.KeyboardCamera {
			t.Fatalf("%s: keyboard camera = %d; gallery says %d", profile.File, got, profile.Summary.KeyboardCamera)
		}
		attack := "右键"
		if value, _ := game.Get("General", "EnableLeftMouseButtonAttackMove"); value == "1" {
			attack = "左键"
		}
		if attack != profile.Summary.AttackMove {
			t.Fatalf("%s: attack move = %q; gallery says %q", profile.File, attack, profile.Summary.AttackMove)
		}
	}
}

func percent(value string) int {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return -1
	}
	return int(math.Round(number * 100))
}
