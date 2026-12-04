package services

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/errs"
)

func TestFileServicePickStatement(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "extrato.ofx")
	if err := os.WriteFile(small, []byte("OFXHEADER:100"), 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(dir, "grande.ofx")
	if err := os.WriteFile(big, make([]byte, MaxStatementFileSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("dialog failed")

	tests := []struct {
		name     string
		path     string
		pickErr  error
		wantCode string
		want     PickedFile
		wantErr  error
	}{
		{name: "file", path: small, want: PickedFile{Chosen: true, Name: "extrato.ofx", Data: []byte("OFXHEADER:100")}},
		{name: "cancelled", path: "", want: PickedFile{Data: []byte{}}},
		{name: "too large", path: big, wantCode: "file_too_large"},
		{name: "missing", path: filepath.Join(dir, "nope.ofx"), wantCode: "file_unreadable"},
		{name: "dialog error", pickErr: boom, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewFileService(func(string, string, string, string) (string, error) { return tt.path, tt.pickErr }, nil)
			got, err := s.PickStatement("t", "b", "f", "*.ofx")
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
			case tt.wantCode != "":
				e, ok := errs.As(err)
				if !ok || e.Code != tt.wantCode {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if got.Chosen != tt.want.Chosen || got.Name != tt.want.Name || string(got.Data) != string(tt.want.Data) {
					t.Fatalf("got %+v, want %+v", got, tt.want)
				}
			}
		})
	}
}
