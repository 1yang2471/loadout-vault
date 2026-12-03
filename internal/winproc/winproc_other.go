//go:build !windows

package winproc

func Running() (string, bool) { return "", false }

func CheckClosed() error { return nil }
