//go:build !windows

package osinput

import "errors"

// ReadPointer is only meaningful on Windows.
func ReadPointer() (Pointer, error) {
	return Pointer{}, errors.New("pointer settings are only available on Windows")
}
