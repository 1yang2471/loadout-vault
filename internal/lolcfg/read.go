package lolcfg

import (
	"fmt"
	"os"
	"path/filepath"
)

// ReadFileSet reads the three settings files from a Config directory.
// game.cfg and PersistedSettings.json are required; input.ini is optional.
func ReadFileSet(configDir string) (FileSet, error) {
	var out FileSet
	read := func(name string, required bool) ([]byte, error) {
		data, err := os.ReadFile(filepath.Join(configDir, name))
		if err != nil {
			if os.IsNotExist(err) && !required {
				return nil, nil
			}
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		return data, nil
	}
	var err error
	if out.GameCFG, err = read(FileGameCFG, true); err != nil {
		return out, err
	}
	if out.Persisted, err = read(FilePersisted, true); err != nil {
		return out, err
	}
	if out.InputINI, err = read(FileInputINI, false); err != nil {
		return out, err
	}
	return out, nil
}
