package sync

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"financeplus/internal/config"
)

// The codes a failed read or write of the folder file turns into decide what the user is told.
func TestFolderErrorCodes(t *testing.T) {
	other := errors.New("disk full")
	tests := []struct {
		name string
		got  error
		want error
	}{
		{"remote: both forms", remoteFileError(fmt.Errorf("wrap: %w", ErrFolderBothForms)), ErrFolderBothForms},
		{"remote: missing file", remoteFileError(fmt.Errorf("open: %w", fs.ErrNotExist)), ErrRemoteMissing},
		{"remote: anything else", remoteFileError(other), ErrFolderUnavailable},
		{"write: folder gone", folderWriteError(fmt.Errorf("create: %w", fs.ErrNotExist)), ErrFolderUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !errors.Is(tt.got, tt.want) {
				t.Fatalf("got %v, want %v", tt.got, tt.want)
			}
		})
	}

	// Any other write failure keeps its cause and is not reported as a missing folder.
	err := folderWriteError(other)
	if !errors.Is(err, other) || errors.Is(err, ErrFolderUnavailable) {
		t.Fatalf("folderWriteError(other) = %v", err)
	}
}

// Without a system keyring nothing is remembered and every call says so (Linux without a
// Secret Service): the app then asks for the password each time.
func TestNoKeyring(t *testing.T) {
	var k noKeyring
	if k.Available() {
		t.Fatal("Available() = true")
	}
	if err := k.Remember("ledger", "secret"); !errors.Is(err, config.ErrKeyringUnavailable) {
		t.Fatalf("Remember: %v", err)
	}
	if p, ok, err := k.Recall("ledger"); p != "" || ok || !errors.Is(err, config.ErrKeyringUnavailable) {
		t.Fatalf("Recall = %q, %v, %v", p, ok, err)
	}
	if err := k.Forget("ledger"); !errors.Is(err, config.ErrKeyringUnavailable) {
		t.Fatalf("Forget: %v", err)
	}
}
