//go:build !windows

package winproc

func CheckClosed() error { return nil }
