//go:build windows

package osinput

import "golang.org/x/sys/windows/registry"

// ReadPointer reads the current user's pointer speed and acceleration from
// HKCU\Control Panel\Mouse.
func ReadPointer() (Pointer, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Mouse`, registry.QUERY_VALUE)
	if err != nil {
		return Pointer{}, err
	}
	defer key.Close()
	speed, _, err := key.GetStringValue("MouseSensitivity")
	if err != nil {
		return Pointer{}, err
	}
	accel, _, err := key.GetStringValue("MouseSpeed")
	if err != nil {
		return Pointer{}, err
	}
	return parsePointer(speed, accel)
}
