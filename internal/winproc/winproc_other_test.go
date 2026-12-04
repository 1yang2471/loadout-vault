//go:build !windows

package winproc

import "testing"

func TestCheckClosedFailsClosedWithoutWindows(t *testing.T) {
	if err := CheckClosed(); err == nil {
		t.Fatal("CheckClosed returned nil on a platform without process detection")
	}
	if _, _, err := RunningErr(); err == nil {
		t.Fatal("RunningErr reported a known state on a platform without process detection")
	}
}
