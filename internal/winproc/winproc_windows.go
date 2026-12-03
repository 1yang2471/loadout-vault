//go:build windows

package winproc

import (
	"fmt"
	"os/exec"
	"strings"
)

// Running reports a running League process, if any.
func Running() (string, bool) {
	for _, name := range []string{"LeagueClientUx.exe", "LeagueClient.exe", "League of Legends.exe"} {
		out, err := exec.Command("tasklist", "/NH", "/FI", "IMAGENAME eq "+name).Output()
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(string(out)), strings.ToLower(name)) {
			return name, true
		}
	}
	return "", false
}

// CheckClosed refuses to write while any League process is running.
func CheckClosed() error {
	if name, ok := Running(); ok {
		return fmt.Errorf("%s 正在运行，请先关闭客户端", name)
	}
	return nil
}
