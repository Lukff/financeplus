package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

// installed makes a data folder with a ledger in it, next to a sync folder, and two saved
// passwords plus one of another program.
func installed(t *testing.T) (dataDir, synced string) {
	t.Helper()
	root := t.TempDir()
	dataDir = filepath.Join(root, appDirName)
	synced = filepath.Join(root, "cloud", "ledger.age")
	for _, path := range []string{filepath.Join(dataDir, "ledgers", "a.db"), filepath.Join(dataDir, settingsFile), synced} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range [][2]string{{keyringService, "ledger:a"}, {keyringService, "sync:gone"}, {"Other", "ledger:a"}} {
		if err := keyring.Set(e[0], e[1], "secret"); err != nil {
			t.Fatal(err)
		}
	}
	return dataDir, synced
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestRemoveLocalData(t *testing.T) {
	keyring.MockInit()
	dataDir, synced := installed(t)
	if err := RemoveLocalData(dataDir); err != nil {
		t.Fatal(err)
	}
	if exists(dataDir) || exists(dataDir+removingSuffix) {
		t.Error("data folder left behind")
	}
	if !exists(synced) {
		t.Error("the sync folder was touched")
	}
	for _, account := range []string{"ledger:a", "sync:gone"} {
		if _, err := keyring.Get(keyringService, account); !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("%s still saved: %v", account, err)
		}
	}
	if _, err := keyring.Get("Other", "ledger:a"); err != nil {
		t.Errorf("another program's secret: %v", err)
	}
	// Nothing left to remove is not a failure.
	if err := RemoveLocalData(dataDir); err != nil {
		t.Errorf("second removal: %v", err)
	}
}

func TestRemoveLocalDataKeepsEverythingWithoutTheVault(t *testing.T) {
	keyring.MockInitWithError(errors.New("vault locked"))
	t.Cleanup(keyring.MockInit)
	dataDir := filepath.Join(t.TempDir(), appDirName)
	ledger := filepath.Join(dataDir, "ledger.db")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledger, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveLocalData(dataDir); err == nil {
		t.Fatal("removal reported success")
	}
	if !exists(ledger) {
		t.Error("the ledger was lost")
	}
}

func TestRemoveLocalDataWhileInUse(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to move a folder with an open file")
	}
	keyring.MockInit()
	dataDir, _ := installed(t)
	open, err := os.Open(filepath.Join(dataDir, "ledgers", "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	if err := RemoveLocalData(dataDir); err == nil {
		t.Fatal("removal reported success")
	}
	if !exists(filepath.Join(dataDir, settingsFile)) {
		t.Error("files were removed from a folder in use")
	}
	if _, err := keyring.Get(keyringService, "ledger:a"); err != nil {
		t.Errorf("password removed from a running app: %v", err)
	}
}

func TestRemoveLocalDataRefusesAnotherFolder(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	if err := RemoveLocalData(dir); err == nil || !exists(dir) {
		t.Fatalf("removed %q: %v", dir, err)
	}
}
