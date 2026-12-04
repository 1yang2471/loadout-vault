package lolcfg

import (
	"path/filepath"
	"testing"
)

// The sample snapshots committed under site/files/ are shared fixtures: the
// cloud upload code (tests/functions.test.mjs) validates the same files, so a
// change in either implementation has to keep these loadable.
func TestCommittedSampleSnapshots(t *testing.T) {
	for _, name := range []string{"mid-55", "adc-45", "jg-40", "top-45", "sup-40"} {
		path := filepath.Join("..", "..", "site", "files", name+".lvs")
		snap, err := LoadSnapshot(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if snap.Manifest.AccountID != "" || snap.Manifest.AccountName != "" {
			t.Fatalf("%s: manifest carries account identity", name)
		}
		if len(snap.Manifest.Files) != 3 || len(snap.Files) != 3 {
			t.Fatalf("%s: files = %v; want the three core files", name, sortedFileNames(snap.Files))
		}
		for _, core := range []string{FileGameCFG, FilePersisted} {
			if len(snap.Files[core]) == 0 {
				t.Fatalf("%s: %s is empty", name, core)
			}
		}
		// The gallery cards advertise a DPI and pointer speed for every sample,
		// so the downloadable file must carry the same context.
		ctx := snap.Manifest.Context
		if ctx == nil {
			t.Fatalf("%s: sample lost its feel context", name)
		}
		if ctx.DPI < 1 || ctx.OSPointerSpeed < 1 || ctx.OSPointerSpeed > 20 {
			t.Fatalf("%s: implausible context %+v", name, *ctx)
		}
		// The gallery cards group these by 区服 + 大区, so the files must agree.
		wantRegion := map[string]string{
			"mid-55": "TENCENT", "adc-45": "RIOT", "jg-40": "RIOT",
			"top-45": "TENCENT", "sup-40": "TENCENT",
		}[name]
		if snap.Manifest.Region != wantRegion {
			t.Fatalf("%s: region = %q; want %q", name, snap.Manifest.Region, wantRegion)
		}
		if snap.Manifest.Platform == "" {
			t.Fatalf("%s: sample lost its platform", name)
		}
		wantRole := map[string]string{
			"mid-55": "中单", "adc-45": "ADC", "jg-40": "打野",
			"top-45": "上单", "sup-40": "辅助",
		}[name]
		if snap.Manifest.Role != wantRole {
			t.Fatalf("%s: role = %q; want %q", name, snap.Manifest.Role, wantRole)
		}
	}
}
