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
	// ErrFileTooLarge fails when the chosen file exceeds MaxStatementFileSize. Params: size, max.
	ErrFileTooLarge   = errs.New("file_too_large")
	ErrFileUnreadable = errs.New("file_unreadable")
)

// PickFunc shows a native "open file" dialog and returns "" when cancelled. Supplied by main.go so
// this package stays free of Wails imports. button labels the confirm button: without it the Linux
// dialog says "Open" in any language.
type PickFunc func(title, button, filterName, filterPattern string) (string, error)

// PickFolderFunc shows a native "choose folder" dialog and returns "" when cancelled. Supplied by
// main.go like PickFunc.
type PickFolderFunc func(title, button string) (string, error)

// FileService reads picked files: native picker paths must be read here before passing to
// ImportService.
type FileService struct {
	pick       PickFunc
	pickFolder PickFolderFunc
}

func NewFileService(pick PickFunc, pickFolder PickFolderFunc) *FileService {
	return &FileService{pick: pick, pickFolder: pickFolder}
}

// PickFolder opens the folder dialog (title and button text come from the frontend, which owns the
// translations) and returns the chosen path, or "" when the user cancelled.
func (s *FileService) PickFolder(title, button string) (string, error) {
	return s.pickFolder(title, button)
}

// PickedFile is a file chosen in the dialog. Data is base64 in JSON.
type PickedFile struct {
	// Chosen is false when the user cancelled; the other fields are then empty.
	Chosen bool   `json:"chosen"`
	Name   string `json:"name"`
	Data   []byte `json:"data"`
}

// PickStatement opens the dialog (title, button and filter text come from the frontend, which owns
// the translations) and reads the chosen file. Cancelling is not an error. It fails with
// "file_too_large" or "file_unreadable".
func (s *FileService) PickStatement(title, button, filterName, filterPattern string) (PickedFile, error) {
	path, err := s.pick(title, button, filterName, filterPattern)
	if err != nil {
		return PickedFile{}, err
	}
	if path == "" {
		return PickedFile{Data: []byte{}}, nil
	}
	return readStatement(path)
}

// DroppedFile is a file the OS handed to the window. Error is set, and Data empty, when it could
// not be read. Data is base64 in JSON.
type DroppedFile struct {
	Name  string        `json:"name"`
	Data  []byte        `json:"data"`
	Error *ErrorPayload `json:"error,omitempty"`
}

// ReadDropped reads a file dropped on the window. It is not a method of FileService: a bound method
// would let the webview read any path.
func ReadDropped(path string) DroppedFile {
	file, err := readStatement(path)
	if err != nil {
		payload := ToPayload(err)
		return DroppedFile{Name: filepath.Base(path), Data: []byte{}, Error: &payload}
	}
	return DroppedFile{Name: file.Name, Data: file.Data}
}

func readStatement(path string) (PickedFile, error) {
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
