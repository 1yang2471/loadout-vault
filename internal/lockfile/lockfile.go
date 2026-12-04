// Package lockfile serializes settings access across LoadoutVault processes.
// The GUI and the CLI share one lock file, so a restore in one process cannot
// interleave with a snapshot or a write in the other.
package lockfile

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrBusy reports that another LoadoutVault process holds the instance lock.
var ErrBusy = errors.New("lockfile: another process holds the instance lock")

// DefaultPath is the per-user lock file shared by every LoadoutVault process.
// The lock file itself is never deleted: unlinking a lock file while another
// process may still open it creates a race where both processes believe they
// hold the lock.
func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "LoadoutVault", "instance.lock"), nil
}
