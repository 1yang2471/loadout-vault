// Package osinput reads the Windows pointer settings that scale mouse movement.
package osinput

import (
	"fmt"
	"strconv"
	"strings"
)

// Pointer is the Windows pointer state a game sensitivity is tuned against.
type Pointer struct {
	Speed int  // MouseSensitivity, 1..20 (the Windows slider shows 11 notches)
	Accel bool // "提高指针精确度"
}

// Display is the primary monitor environment at snapshot time. It is reference
// data only: a snapshot never writes display settings back.
type Display struct {
	Width        int
	Height       int
	RefreshHz    int
	ScalePercent int
}

// parsePointer converts the registry strings into a Pointer.
func parsePointer(speed, accel string) (Pointer, error) {
	n, err := strconv.Atoi(strings.TrimSpace(speed))
	if err != nil || n < 1 || n > 20 {
		return Pointer{}, fmt.Errorf("unexpected MouseSensitivity %q", speed)
	}
	return Pointer{Speed: n, Accel: strings.TrimSpace(accel) != "0"}, nil
}
