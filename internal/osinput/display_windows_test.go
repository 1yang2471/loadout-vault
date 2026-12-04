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
	if display.RefreshHz != 0 && (display.RefreshHz < 20 || display.RefreshHz > 1000) {
		t.Fatalf("refresh = %d; want 20..1000 or unknown", display.RefreshHz)
	}
	if display.ScalePercent != 0 && (display.ScalePercent < 50 || display.ScalePercent > 500) {
		t.Fatalf("scale = %d; want 50..500 or unknown", display.ScalePercent)
	}
}

func TestScalePercentFromDPI(t *testing.T) {
	cases := []struct {
		dpi  uint32
		want int
	}{
		{0, 0},
		{96, 100},
		{120, 125},
		{144, 150},
		{168, 175},
		{192, 200},
		{240, 250},
	}
	for _, tc := range cases {
		if got := scalePercentFromDPI(tc.dpi); got != tc.want {
			t.Errorf("scalePercentFromDPI(%d) = %d; want %d", tc.dpi, got, tc.want)
		}
	}
}
