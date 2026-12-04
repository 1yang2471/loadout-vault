//go:build windows

package osinput

import "testing"

func TestReadDisplay(t *testing.T) {
	display, err := ReadDisplay()
	if err != nil {
		t.Skipf("no display available: %v", err)
	}
	if display.Width < 640 || display.Height < 480 {
		t.Fatalf("display size = %dx%d; want at least 640x480", display.Width, display.Height)
	}
	if display.RefreshHz != 0 && (display.RefreshHz < 30 || display.RefreshHz > 500) {
		t.Fatalf("refresh = %d; want 30..500 or unknown", display.RefreshHz)
	}
	if display.ScalePercent != 0 && (display.ScalePercent < 50 || display.ScalePercent > 500) {
		t.Fatalf("scale = %d; want 50..500 or unknown", display.ScalePercent)
	}
}
