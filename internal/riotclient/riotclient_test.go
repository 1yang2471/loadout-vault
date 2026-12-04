package riotclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestParseLockfile(t *testing.T) {
	port, token, err := parseLockfile([]byte("Riot Client:23240:23037:secret-token:https\n"))
	if err != nil {
		t.Fatalf("parseLockfile: %v", err)
	}
	if port != "23037" || token != "secret-token" {
		t.Fatalf("port=%q token=%q", port, token)
	}
	if _, _, err := parseLockfile([]byte("broken")); err == nil {
		t.Fatal("parseLockfile accepted a malformed lockfile")
	}
	for _, bad := range []string{
		"Riot Client:23240:1234@evil.com:secret-token:https",
		"Riot Client:23240:0:secret-token:https",
		"Riot Client:23240:99999:secret-token:https",
		"Riot Client:23240:abc:secret-token:https",
	} {
		if _, _, err := parseLockfile([]byte(bad)); err == nil {
			t.Fatalf("parseLockfile accepted invalid port in %q", bad)
		}
	}
}

func TestFindLockfileSkipsEmpty(t *testing.T) {
	root := t.TempDir()
	empty := filepath.Join(root, "Riot Client Data", "User Data", "Config", "lockfile")
	if err := os.MkdirAll(filepath.Dir(empty), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	league := filepath.Join(root, "LeagueClient", "lockfile")
	if err := os.MkdirAll(filepath.Dir(league), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(league, []byte("LeagueClient:1:1234:tok:https"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := FindLockfile(root)
	if err != nil {
		t.Fatalf("FindLockfile: %v", err)
	}
	if got != league {
		t.Fatalf("FindLockfile = %q; want %q", got, league)
	}
}

func writeTestLockfile(t *testing.T, root, port string) {
	t.Helper()
	path := filepath.Join(root, "Riot Client Data", "User Data", "Config", "lockfile")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("Riot Client:1:"+port+":tok:https"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCurrentAccountFromAliases(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "riot" || pass != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/player-account/aliases/v1/active":
			json.NewEncoder(w).Encode(map[string]any{"game_name": "叶的事业", "tag_line": "33827", "active": true})
		case "/rso-auth/v1/authorization":
			json.NewEncoder(w).Encode(map[string]any{"currentAccountId": 4131172136, "currentPlatformId": "HN1"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root := t.TempDir()
	writeTestLockfile(t, root, u.Port())

	acct, err := CurrentAccount(root)
	if err != nil {
		t.Fatalf("CurrentAccount: %v", err)
	}
	if acct.Name != "叶的事业#33827" || acct.ID != "4131172136" {
		t.Fatalf("account = %+v", acct)
	}
	if acct.Platform != "HN1" {
		t.Fatalf("Platform = %q; want HN1", acct.Platform)
	}
}

func TestCurrentAccountFallsBackToUserInfo(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/riot-client-auth/v1/userinfo":
			json.NewEncoder(w).Encode(map[string]any{"acct": map[string]any{"game_name": "小号", "tag_line": "0001"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root := t.TempDir()
	writeTestLockfile(t, root, u.Port())

	acct, err := CurrentAccount(root)
	if err != nil {
		t.Fatalf("CurrentAccount: %v", err)
	}
	if acct.Name != "小号#0001" {
		t.Fatalf("account = %+v", acct)
	}
}

func TestCurrentAccountWithoutLockfile(t *testing.T) {
	if _, err := CurrentAccount(t.TempDir()); err == nil {
		t.Fatal("CurrentAccount accepted a root with no lockfile")
	}
}

func TestCurrentAccountLive(t *testing.T) {
	root := os.Getenv("LV_LIVE_INSTALL")
	if root == "" {
		t.Skip("set LV_LIVE_INSTALL to the client install root to run")
	}
	acct, err := CurrentAccount(root)
	if err != nil {
		t.Fatalf("CurrentAccount: %v", err)
	}
	if acct.Name == "" {
		t.Fatal("live account has no display name")
	}
	t.Logf("live account: %s (id %s)", acct.Name, acct.ID)
}

func TestCurrentAccountDoesNotFollowRedirect(t *testing.T) {
	// A redirect on the lockfile port would send the basic-auth token to
	// whichever host it points at, so it must be refused instead of followed.
	var redirectsTo int
	evil := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectsTo++
		user, _, _ := r.BasicAuth()
		if user == "riot" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer evil.Close()
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL, http.StatusFound)
	}))
	defer source.Close()

	u, _ := url.Parse(source.URL)
	root := t.TempDir()
	writeTestLockfile(t, root, u.Port())
	if _, err := CurrentAccount(root); err == nil {
		t.Fatal("CurrentAccount followed a redirect")
	}
	if redirectsTo > 0 {
		t.Fatalf("redirected request reached the destination: %d calls", redirectsTo)
	}
}

func TestCurrentAccountSharesConnections(t *testing.T) {
	// The client must not be rebuilt per call, otherwise idle connections
	// accumulate without being reused.
	count := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		user, pass, ok := r.BasicAuth()
		if !ok || user != "riot" || pass != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/player-account/aliases/v1/active":
			json.NewEncoder(w).Encode(map[string]any{"game_name": "小号", "tag_line": "0001"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root := t.TempDir()
	writeTestLockfile(t, root, u.Port())

	for i := 0; i < 20; i++ {
		if _, err := CurrentAccount(root); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if count != 20*2 { // aliases + authorization per call
		t.Fatalf("request count = %d; want %d", count, 20*2)
	}
}
