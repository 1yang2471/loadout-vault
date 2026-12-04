//go:build !windows

package osinput

import "errors"

// ReadDisplay is only meaningful on Windows.
func ReadDisplay() (Display, error) {
	return Display{}, errors.New("display settings are only available on Windows")
}
