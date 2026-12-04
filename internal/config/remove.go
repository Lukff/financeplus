package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

// removingSuffix names the data folder while it is being deleted.
const removingSuffix = ".removing"

// RemoveLocalData deletes everything the app keeps on this computer outside its program folder:
// the data folder (ledgers, backups, settings, logs) and every password it saved in the OS vault.
// Sync folders are elsewhere and are not touched. It is irreversible; only the uninstaller asks
// for it.
//
// The folder is first moved aside, which Windows refuses while the app has a file of it open, so
// a running app loses nothing. If the passwords cannot be removed, the folder is put back.
func RemoveLocalData(dataDir string) error {
	if filepath.Base(dataDir) != appDirName {
		return fmt.Errorf("refusing to remove %q: not the app's data folder", dataDir)
	}
	aside := dataDir + removingSuffix
	// Left by an earlier removal that could not finish.
	if err := os.RemoveAll(aside); err != nil {
		return fmt.Errorf("remove data: %w", err)
	}
	moved := true
	if err := os.Rename(dataDir, aside); errors.Is(err, fs.ErrNotExist) {
		moved = false
	} else if err != nil {
		return fmt.Errorf("data folder in use, nothing removed: %w", err)
	}
	if err := keyring.DeleteAll(keyringService); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		if moved {
			err = errors.Join(err, os.Rename(aside, dataDir))
		}
		return fmt.Errorf("remove saved passwords: %w", err)
	}
	if err := os.RemoveAll(aside); err != nil {
		return fmt.Errorf("remove data: %w", err)
	}
	return nil
}
