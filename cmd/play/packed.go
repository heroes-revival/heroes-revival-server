package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"revival/internal/gamefs"
	"revival/internal/save"
)

// loadPacked loads the save the patcher put inside the app, if any. Each one
// is loaded a single time, so later progress is never undone; the progress it
// replaces stays in the backups.
func loadPacked(store *save.Store, gameFiles string) error {
	if os.Getenv("REVIVAL_DATA") == "" {
		return nil // only inside an app
	}
	data, err := gamefs.ReadFile(filepath.Join(gameFiles, "save-to-load.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	mark := filepath.Join(store.Dir(), "loaded-from-app.txt")
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	if old, err := os.ReadFile(mark); err == nil && string(old) == sum {
		return nil
	}
	if err := store.ImportData(data); err != nil {
		return err
	}
	return os.WriteFile(mark, []byte(sum), 0o600)
}
