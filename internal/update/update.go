// Package update checks GitHub Releases for a newer build.
//
// The check is best-effort: an offline or rate-limited machine must not look
// broken, so callers treat every error as "no update".
package update

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// RepoReleases is the only release page this build may open. app.go and the
// update check share it so a username change has one place to touch.
const RepoReleases = "https://github.com/sunrise2471/loadout-vault/releases/"

// IsReleaseURL reports whether raw points into this project's release pages.
func IsReleaseURL(raw string) bool {
	return strings.HasPrefix(raw, RepoReleases)
}

// latestURL is a variable so tests can point it at a local server.
var latestURL = "https://api.github.com/repos/sunrise2471/loadout-vault/releases/latest"

type Release struct {
	Version string
	URL     string
}

type payload struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

// Check returns the latest release when it is newer than current, otherwise nil.
func Check(current string, client *http.Client) (*Release, error) {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, latestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LoadoutVault/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	var body payload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	version := strings.TrimPrefix(strings.TrimSpace(body.TagName), "v")
	if !newer(version, current) {
		return nil, nil
	}
	url := body.HTMLURL
	// The URL is opened in a browser, so only accept a link into this repo.
	if !IsReleaseURL(url) {
		url = RepoReleases + "latest"
	}
	return &Release{Version: version, URL: url}, nil
}

func newer(candidate, current string) bool {
	next, ok := parse(candidate)
	if !ok {
		return false
	}
	have, ok := parse(current)
	if !ok {
		return false
	}
	for i := range next {
		if next[i] != have[i] {
			return next[i] > have[i]
		}
	}
	return false
}

func parse(version string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimSpace(version), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		if idx := strings.IndexAny(part, "-+"); idx >= 0 {
			part = part[:idx]
		}
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return out, false
		}
		out[i] = value
	}
	return out, true
}
