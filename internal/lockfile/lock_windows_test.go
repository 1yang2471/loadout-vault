//go:build windows

package lockfile

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestAcquireHidesTheLockFileOnWindows(t *testing.T) {
	path := PathForConfigDir(t.TempDir())
	lock, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer lock.Release()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := windows.GetFileAttributes(name)
	if err != nil {
		t.Fatalf("GetFileAttributes: %v", err)
	}
	if attrs&windows.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Fatalf("lock file attributes = %#x; want the hidden bit", attrs)
	}
}
