//go:build !windows

package winproc

import "errors"

// RunningErr reports that process detection is unavailable on this platform.
// Callers treat the error as "state unknown", which is safer than "not running".
func RunningErr() (string, bool, error) {
	return "", false, errors.New("进程检测仅支持 Windows")
}

// CheckClosed fails closed: without process detection the client state is
// unknown, and an unknown state must never authorize a write.
func CheckClosed() error { return errors.New("当前平台不支持客户端状态检查") }
