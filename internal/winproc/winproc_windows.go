//go:build windows

package winproc

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// createNoWindow keeps the console helper from flashing a window in the GUI app.
const createNoWindow = 0x08000000

// Running reports a running League process, if any.
func Running() (string, bool) {
	cmd := exec.Command("tasklist", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	lower := strings.ToLower(string(out))
	for _, name := range []string{"LeagueClientUx.exe", "LeagueClient.exe", "League of Legends.exe"} {
		if strings.Contains(lower, strings.ToLower(name)) {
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
