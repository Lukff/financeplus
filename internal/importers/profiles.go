package importers

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	// ErrProfileNotFound: no saved mapping profile has the id (param id).
	ErrProfileNotFound = errs.New("import_profile_not_found")
	// ErrProfileName: the name is empty.
	ErrProfileName = errs.New("import_profile_name_empty")
	// ErrProfileNameTaken: another profile has the name (compared without case).
	ErrProfileNameTaken = errs.New("import_profile_name_taken")
)

// SaveProfile creates a profile (ID 0) or replaces the name, mapping and layout of an existing one,
// and returns its id. The write bumps the ledger's change counter like any other.
func SaveProfile(ctx context.Context, conn db.TxBeginner, p db.ImportProfile) (int64, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return 0, ErrProfileName
	}
	err := db.Write(ctx, conn, func(tx *sql.Tx) error {
		if p.ID == 0 {
			id, err := db.InsertImportProfile(ctx, tx, p)
			p.ID = id
			return err
		}
		return db.UpdateImportProfile(ctx, tx, p)
	})
	return p.ID, profileError(err, p.ID)
}

// RenameProfile changes a profile's name.
func RenameProfile(ctx context.Context, conn db.TxBeginner, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrProfileName
	}
	return profileError(db.Write(ctx, conn, func(tx *sql.Tx) error {
		return db.RenameImportProfile(ctx, tx, id, name)
	}), id)
}

// DeleteProfile removes a profile; what it imported stays, with no profile.
func DeleteProfile(ctx context.Context, conn db.TxBeginner, id int64) error {
	return db.Write(ctx, conn, func(tx *sql.Tx) error { return db.DeleteImportProfile(ctx, tx, id) })
}

func profileError(err error, id int64) error {
	switch {
	case errors.Is(err, db.ErrProfileNameTaken):
		return ErrProfileNameTaken
	case errors.Is(err, sql.ErrNoRows):
		return ErrProfileNotFound.With("id", id)
	}
	return err
}
