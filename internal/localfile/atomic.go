// Package localfile writes Samuel's private ledgers and exported documents atomically.
package localfile

import (
	"os"
	"path/filepath"
)

func Write(path, pattern string, data []byte, dirMode, fileMode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Chmod(f.Name(), fileMode); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
