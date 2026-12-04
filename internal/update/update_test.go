package update

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(t *testing.T, status int, body string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got == "" {
			t.Error("request carried no User-Agent")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	previous := latestURL
	latestURL = server.URL
	t.Cleanup(func() { latestURL = previous })
}

func TestCheckReportsANewerRelease(t *testing.T) {
	serve(t, 200, `{"tag_name":"v0.1.1","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1"}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if release.Version != "0.1.1" {
		t.Fatalf("version = %q", release.Version)
	}
	if release.URL != "https://github.com/sunrise2471/loadout-vault/releases/tag/v0.1.1" {
		t.Fatalf("url = %q", release.URL)
	}
}

func TestCheckIgnoresSameOrOlderReleases(t *testing.T) {
	for _, tag := range []string{"v0.1.0", "0.1.0", "v0.0.9"} {
		serve(t, 200, `{"tag_name":"`+tag+`","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/x"}`)
		release, err := Check("0.1.0", nil)
		if err != nil {
			t.Fatal(err)
		}
		if release != nil {
			t.Fatalf("tag %s was treated as newer", tag)
		}
	}
}

func TestCheckIgnoresUnparsableTags(t *testing.T) {
	serve(t, 200, `{"tag_name":"nightly","html_url":"https://github.com/sunrise2471/loadout-vault/releases/tag/nightly"}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release != nil {
		t.Fatal("a tag without x.y.z was treated as an update")
	}
}

func TestCheckRejectsALinkOutsideTheRepo(t *testing.T) {
	serve(t, 200, `{"tag_name":"v9.9.9","html_url":"https://evil.example/x.exe"}`)
	release, err := Check("0.1.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if release == nil {
		t.Fatal("newer release was not reported")
	}
	if release.URL != RepoReleases+"latest" {
		t.Fatalf("foreign url was not replaced: %q", release.URL)
	}
}

func TestCheckFailsLoudlyOnlyToItsCaller(t *testing.T) {
	serve(t, 503, `{}`)
	if _, err := Check("0.1.0", nil); err == nil {
		t.Fatal("a failed request returned no error")
	}
	serve(t, 200, `not json`)
	if _, err := Check("0.1.0", nil); err == nil {
		t.Fatal("malformed json returned no error")
	}
}

func TestIsReleaseURL(t *testing.T) {
	if !IsReleaseURL(RepoReleases + "tag/v1.0.0") {
		t.Fatal("project release URL was rejected")
	}
	for _, raw := range []string{
		"https://evil.example/loadout-vault/releases/",
		"https://github.com/sunrise2471/loadout-vault",
		"javascript:alert(1)",
		"",
	} {
		if IsReleaseURL(raw) {
			t.Fatalf("IsReleaseURL(%q) = true", raw)
		}
	}
}
