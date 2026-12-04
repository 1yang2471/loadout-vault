package riotclient

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Account struct {
	ID       string
	Name     string // game_name#tag_line
	Platform string // currentPlatformId, e.g. HN1
}

// CurrentAccount reads the logged-in Riot account from the local Riot Client
// API. This is a read-only request to 127.0.0.1; no process injection or game
// memory access.
func CurrentAccount(installRoot string) (Account, error) {
	lockfile, err := FindLockfile(installRoot)
	if err != nil {
		return Account{}, err
	}
	data, err := os.ReadFile(lockfile)
	if err != nil {
		return Account{}, err
	}
	port, token, err := parseLockfile(data)
	if err != nil {
		return Account{}, err
	}

	base := "https://127.0.0.1:" + port
	account, err := readAccount(base, token)
	if err != nil {
		return Account{}, err
	}
	return account, nil
}

// client is shared by every call: rebuilding an http.Client per call leaks
// idle connections, and a redirect must never be followed because the basic
// auth token would be forwarded to whatever the redirect points at.
var transport = &http.Transport{
	// The local Riot Client uses a self-signed certificate.
	TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
}

var client = &http.Client{
	Timeout:   2 * time.Second,
	Transport: transport,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func readAccount(base, token string) (Account, error) {
	// Every return path must release idle connections; several error branches
	// leave before the final request.
	defer transport.CloseIdleConnections()
	var alias struct {
		GameName string `json:"game_name"`
		TagLine  string `json:"tag_line"`
	}
	err := getJSON(base+"/player-account/aliases/v1/active", token, &alias)
	if err != nil {
		var info struct {
			Acct struct {
				GameName string `json:"game_name"`
				TagLine  string `json:"tag_line"`
			} `json:"acct"`
		}
		if err2 := getJSON(base+"/riot-client-auth/v1/userinfo", token, &info); err2 != nil {
			return Account{}, fmt.Errorf("读取 Riot Client 账号失败: %w（备用接口：%v）", err, err2)
		}
		alias.GameName = info.Acct.GameName
		alias.TagLine = info.Acct.TagLine
	}
	name := strings.TrimSpace(alias.GameName)
	if alias.TagLine != "" {
		name += "#" + alias.TagLine
	}
	if name == "" {
		return Account{}, fmt.Errorf("Riot Client 未返回当前账号")
	}

	account := Account{Name: name}
	var auth struct {
		CurrentAccountID  int64  `json:"currentAccountId"`
		CurrentPlatformID string `json:"currentPlatformId"`
	}
	if err := getJSON(base+"/rso-auth/v1/authorization", token, &auth); err == nil {
		if auth.CurrentAccountID != 0 {
			account.ID = strconv.FormatInt(auth.CurrentAccountID, 10)
		}
		account.Platform = strings.TrimSpace(auth.CurrentPlatformID)
	}
	return account, nil
}

// FindLockfile returns the first non-empty Riot Client lockfile under root.
func FindLockfile(root string) (string, error) {
	candidates := []string{
		filepath.Join(root, "Riot Client Data", "User Data", "Config", "lockfile"),
		filepath.Join(root, "Riot Client Data", "Metadata", "riot client", "lockfile"),
		filepath.Join(root, "lockfile"),
		filepath.Join(root, "LeagueClient", "lockfile"),
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if len(strings.TrimSpace(string(data))) == 0 {
			continue
		}
		return path, nil
	}
	return "", fmt.Errorf("未找到 Riot Client lockfile")
}

func parseLockfile(data []byte) (port, token string, err error) {
	parts := strings.Split(strings.TrimSpace(string(data)), ":")
	if len(parts) < 4 || parts[2] == "" || parts[3] == "" {
		return "", "", fmt.Errorf("lockfile 格式无效")
	}
	portNum, err := strconv.Atoi(parts[2])
	if err != nil || portNum < 1 || portNum > 65535 {
		return "", "", fmt.Errorf("lockfile 端口无效")
	}
	return strconv.Itoa(portNum), parts[3], nil
}

func getJSON(rawURL, token string, value any) error {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth("riot", token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(value)
}
