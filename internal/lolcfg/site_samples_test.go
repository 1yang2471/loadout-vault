package lolcfg

import (
	"path/filepath"
	"testing"
)

// The sample snapshots committed under site/files/ are shared fixtures: the
// cloud upload code (tests/functions.test.mjs) validates the same files, so a
// change in either implementation has to keep these loadable.
func TestCommittedSampleSnapshots(t *testing.T) {
	for _, name := range []string{"mid-55", "adc-45", "jg-40"} {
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
	}
}
