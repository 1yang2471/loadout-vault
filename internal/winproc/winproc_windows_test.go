//go:build windows

package winproc

import "testing"

func TestParseTasklistMatchesExactNames(t *testing.T) {
	out := []byte(`"MyLeagueClient.exe","111","Console","1","1,000 K"
"LeagueClientUx.exe","222","Console","1","1,000 K"
"League of Legends.exe","333","Console","1","1,000 K"
`)
	name, ok, err := parseTasklist(out)
	if err != nil {
		t.Fatalf("parseTasklist: %v", err)
	}
	if !ok || name != "LeagueClientUx.exe" {
		t.Fatalf("parseTasklist = %q, %v; want LeagueClientUx.exe", name, ok)
	}
}

func TestParseTasklistIgnoresLookalikes(t *testing.T) {
	out := []byte(`"MyLeagueClient.exe","111","Console","1","1,000 K"
"NotLeagueClientUx.exe","222","Console","1","1,000 K"
`)
	if name, ok, err := parseTasklist(out); err != nil || ok {
		t.Fatalf("parseTasklist = %q, %v, %v", name, ok, err)
	}
}

// A CSV line with an unterminated quote means the process list is incomplete;
// reporting "not running" from that would be a wrong "closed" verdict.
func TestParseTasklistReportsTruncatedOutput(t *testing.T) {
	truncated := []byte(`"MyLeagueClient.exe","111","Console","1"
"LeagueClientUx.exe","222`)
	name, ok, err := parseTasklist(truncated)
	if err == nil {
		t.Fatal("parseTasklist accepted truncated CSV without an error")
	}
	if ok {
		t.Fatal("truncated output reported a running process")
	}
	if name != "" {
		t.Fatalf("truncated output reported a process name %q", name)
	}
}

func TestCheckClosedFailsClosedWhenTasklistFails(t *testing.T) {
	old := tasklistCommand
	tasklistCommand = "loadout-vault-tasklist-does-not-exist"
	defer func() { tasklistCommand = old }()
	if err := CheckClosed(); err == nil {
		t.Fatal("CheckClosed treated an unknown process state as closed")
	}
}
