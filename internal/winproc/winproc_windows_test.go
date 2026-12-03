//go:build windows

package winproc

import "testing"

func TestParseTasklistMatchesExactNames(t *testing.T) {
	out := []byte(`"MyLeagueClient.exe","111","Console","1","1,000 K"
"LeagueClientUx.exe","222","Console","1","1,000 K"
"League of Legends.exe","333","Console","1","1,000 K"
`)
	name, ok := parseTasklist(out)
	if !ok || name != "LeagueClientUx.exe" {
		t.Fatalf("parseTasklist = %q, %v; want LeagueClientUx.exe", name, ok)
	}
}

func TestParseTasklistIgnoresLookalikes(t *testing.T) {
	out := []byte(`"MyLeagueClient.exe","111","Console","1","1,000 K"
"NotLeagueClientUx.exe","222","Console","1","1,000 K"
`)
	if name, ok := parseTasklist(out); ok {
		t.Fatalf("parseTasklist matched %q", name)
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
