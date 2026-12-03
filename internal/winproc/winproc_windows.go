//go:build windows

package winproc

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
)

// createNoWindow keeps the console helper from flashing a window in the GUI app.
const createNoWindow = 0x08000000

var tasklistCommand = "tasklist"

var leagueProcesses = []string{"LeagueClientUx.exe", "LeagueClient.exe", "League of Legends.exe"}

// Running reports a running League process, if any. Errors are ignored for
// callers that only need a best-effort signal; use CheckClosed for guards.
func Running() (string, bool) {
	name, ok, _ := RunningErr()
	return name, ok
}

// RunningErr reports a running League process and an error when the process
// list could not be read.
func RunningErr() (string, bool, error) {
	return running()
}

// CheckClosed refuses to write while any League process is running. It fails
// closed when the process list cannot be read, so an unknown state never
// authorizes a write.
func CheckClosed() error {
	name, ok, err := running()
	if err != nil {
		return fmt.Errorf("无法确认客户端状态：%w", err)
	}
	if ok {
		return fmt.Errorf("%s 正在运行，请先关闭客户端", name)
	}
	return nil
}

func running() (string, bool, error) {
	cmd := exec.Command(tasklistCommand, "/FO", "CSV", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	if err != nil {
		return "", false, err
	}
	name, ok, err := parseTasklist(out)
	if err != nil {
		return "", false, fmt.Errorf("无法解析进程列表: %w", err)
	}
	return name, ok, nil
}

// parseTasklist reads tasklist /FO CSV /NH output and matches exact image names,
// so processes such as MyLeagueClient.exe do not count as the League client.
// It reports a parse error when the CSV is truncated, because a partial process
// list cannot be trusted to say "not running".
func parseTasklist(out []byte) (string, bool, error) {
	r := csv.NewReader(bytes.NewReader(out))
	r.FieldsPerRecord = -1
	truncated := false
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			// A line that cannot be parsed means the list is incomplete.
			truncated = true
			break
		}
		if len(record) == 0 {
			continue
		}
		name := strings.TrimSpace(record[0])
		for _, target := range leagueProcesses {
			if strings.EqualFold(name, target) {
				return target, true, nil
			}
		}
	}
	if truncated {
		return "", false, fmt.Errorf("CSV 输出不完整")
	}
	return "", false, nil
}
