//go:build windows

package lockfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Lock is an open handle on the instance lock file. Windows enforces the
// exclusivity through the share mode: an exclusive handle makes every later
// CreateFile on the same file fail while it is open.
type Lock struct {
	handle windows.Handle
}

// Acquire opens path with no sharing and keeps the handle open until Release.
// The lock is tied to the handle, so a crash closes it with the process.
func Acquire(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // no sharing: exclusive
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}
	// The lock sits in the game's config folder, which players browse. Hiding
	// it is cosmetic: when the filesystem refuses the attribute (or the game
	// directory is read-only for attributes), the lock still works.
	_ = windows.SetFileAttributes(name, windows.FILE_ATTRIBUTE_HIDDEN)
	return &Lock{handle: handle}, nil
}

// Release closes the handle. Calling it more than once is a no-op.
func (l *Lock) Release() error {
	if l == nil || l.handle == windows.InvalidHandle {
		return nil
	}
	handle := l.handle
	l.handle = windows.InvalidHandle
	if err := windows.CloseHandle(handle); err != nil {
		return fmt.Errorf("close lock file: %w", err)
	}
	return nil
}
