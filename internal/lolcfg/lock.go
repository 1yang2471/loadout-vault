package lolcfg

import (
	"os"
	"path/filepath"
)

// IsLocked reports whether PersistedSettings.json is read-only. League writes
// that file on exit and may refresh it from the account's server settings, so
// the lock is what keeps a restored configuration in place.
func IsLocked(configDir string) (bool, error) {
	info, err := os.Stat(filepath.Join(configDir, FilePersisted))
	if err != nil {
		return false, err
	}
	return info.Mode().Perm()&0o200 == 0, nil
}

// SetLocked toggles the read-only bit on PersistedSettings.json without
// touching its contents.
func SetLocked(configDir string, locked bool) error {
	path := filepath.Join(configDir, FilePersisted)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	perm := info.Mode().Perm()
	if locked {
		perm &^= 0o200
	} else {
		perm |= 0o200
	}
	return os.Chmod(path, perm)
}
