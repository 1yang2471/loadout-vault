// Package lockfile serializes settings access across LoadoutVault processes.
// The GUI and the CLI share one lock file per install, so a restore in one
// process cannot interleave with a snapshot or a write in the other. The lock
// lives inside the install's config directory, so different Windows users of
// the same install also exclude each other.
package lockfile

import (
	"errors"
	"path/filepath"
)

// ErrBusy reports that another LoadoutVault process holds the install lock.
var ErrBusy = errors.New("lockfile: another process holds the install lock")

// PathForConfigDir is the lock file shared by every LoadoutVault process that
// touches this install. Keeping it next to the settings means every Windows
// user of the same install contends on the same file. The lock file itself is
// never deleted: unlinking a lock file while another process may still open it
// creates a race where both processes believe they hold the lock.
func PathForConfigDir(configDir string) string {
	return filepath.Join(configDir, ".loadoutvault.lock")
}
