package lockfile

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAcquireIsExclusiveAndReusable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "instance.lock")
	lock, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if _, err := Acquire(path); !errors.Is(err, ErrBusy) {
		t.Fatalf("second Acquire = %v; want ErrBusy", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	// Release must be safe to repeat: callers use a deferred release.
	if err := lock.Release(); err != nil {
		t.Fatalf("second Release: %v", err)
	}
	again, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
	if err := again.Release(); err != nil {
		t.Fatalf("Release again: %v", err)
	}
	third, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire after the second Release: %v", err)
	}
	if err := third.Release(); err != nil {
		t.Fatalf("Release third: %v", err)
	}
}

func TestDefaultPathStaysInUserConfigDir(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	if !strings.HasSuffix(path, filepath.Join("LoadoutVault", "instance.lock")) {
		t.Fatalf("DefaultPath = %q; want ...%s", path, filepath.Join("LoadoutVault", "instance.lock"))
	}
}
