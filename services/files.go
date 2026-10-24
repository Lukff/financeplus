package services

import (
	"os"
	"path/filepath"

	"financeplus/internal/errs"
)

// MaxStatementFileSize is the largest statement file the picker reads (a year of transactions is
// well under a megabyte).
const MaxStatementFileSize = 20 << 20

var (
	// ErrFileTooLarge: the chosen file is bigger than MaxStatementFileSize (params size, max).
	ErrFileTooLarge = errs.New("file_too_large")
	// ErrFileUnreadable: the chosen file could not be read.
	ErrFileUnreadable = errs.New("file_unreadable")
)

// PickFunc shows a native "open file" dialog and returns the chosen path, or "" when the user
// cancelled. The Wails shell (main.go) supplies it, so this package stays free of Wails imports.
type PickFunc func(title, filterName, filterPattern string) (string, error)

// PickFolderFunc shows a native "choose folder" dialog and returns the chosen path, or "" when the
// user cancelled. Supplied by the Wails shell like PickFunc.
type PickFolderFunc func(title string) (string, error)

// FileService picks a file with the native dialog and hands its bytes to the frontend, which then
// sends them to ImportService. Dropped files do not come through here: the webview gives the
// frontend their bytes directly.
type FileService struct {
	pick       PickFunc
	pickFolder PickFolderFunc
}

// NewFileService returns the service over the shell's dialog.
func NewFileService(pick PickFunc, pickFolder PickFolderFunc) *FileService {
	return &FileService{pick: pick, pickFolder: pickFolder}
}

// PickFolder opens the folder dialog (the title comes from the frontend, which owns the
// translations) and returns the chosen path, or "" when the user cancelled.
func (s *FileService) PickFolder(title string) (string, error) {
	return s.pickFolder(title)
}

// PickedFile is a file chosen in the dialog. Data is base64 in JSON.
type PickedFile struct {
	// Chosen is false when the user cancelled; the other fields are then empty.
	Chosen bool   `json:"chosen"`
	Name   string `json:"name"`
	Data   []byte `json:"data"`
}

// PickStatement opens the dialog (title and filter text come from the frontend, which owns the
// translations) and reads the chosen file. Cancelling is not an error. It fails with
// "file_too_large" or "file_unreadable".
func (s *FileService) PickStatement(title, filterName, filterPattern string) (PickedFile, error) {
	path, err := s.pick(title, filterName, filterPattern)
	if err != nil {
		return PickedFile{}, err
	}
	if path == "" {
		return PickedFile{Data: []byte{}}, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return PickedFile{}, ErrFileUnreadable
	}
	if info.Size() > MaxStatementFileSize {
		return PickedFile{}, ErrFileTooLarge.With("size", info.Size(), "max", int64(MaxStatementFileSize))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return PickedFile{}, ErrFileUnreadable
	}
	return PickedFile{Chosen: true, Name: filepath.Base(path), Data: data}, nil
}
