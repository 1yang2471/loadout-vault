//go:build !windows

package winproc

import "errors"

// RunningErr reports that process detection is unavailable on this platform.
// Callers treat the error as "state unknown", which is safer than "not running".
func RunningErr() (string, bool, error) {
	return "", false, errors.New("进程检测仅支持 Windows")
}

func CheckClosed() error { return nil }
