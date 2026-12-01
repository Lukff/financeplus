package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ImportProfile is a saved column mapping of the generic CSV importer.
type ImportProfile struct {
	ID   int64
	Name string
	// Settings is the mapping's JSON document, owned by the csvmap package.
	Settings string
	// LayoutKey identifies the header the mapping was made for, so a file with the same header gets
	// the profile suggested.
	LayoutKey string
	// LastAccountID is the account the profile imported into last, 0 when none or deleted since.
	LastAccountID int64
}

// ErrProfileNameTaken: another profile has the name (compared without case).
var ErrProfileNameTaken = errors.New("import profile name taken")

const profileColumns = `id, name, settings, layout_key, last_account_id`

func scanProfile(s scanner) (ImportProfile, error) {
	var p ImportProfile
	var last sql.NullInt64
	err := s.Scan(&p.ID, &p.Name, &p.Settings, &p.LayoutKey, &last)
	p.LastAccountID = last.Int64
	return p, err
}

func profileErr(what string, err error) error {
	if err != nil && strings.Contains(err.Error(), "import_profiles") && strings.Contains(err.Error(), "UNIQUE") {
		return ErrProfileNameTaken
	}
	return fmt.Errorf("%s: %w", what, err)
}

// InsertImportProfile saves a new profile and returns its id.
func InsertImportProfile(ctx context.Context, e Execer, p ImportProfile) (int64, error) {
	res, err := e.ExecContext(ctx,
		`INSERT INTO import_profiles (name, settings, layout_key, last_account_id) VALUES (?, ?, ?, ?)`,
		p.Name, p.Settings, p.LayoutKey, nullIfZero(p.LastAccountID))
	if err != nil {
		return 0, profileErr("insert import profile", err)
	}
	return res.LastInsertId()
}

// UpdateImportProfile replaces a profile's name, mapping and layout; sql.ErrNoRows when missing.
func UpdateImportProfile(ctx context.Context, e Execer, p ImportProfile) error {
	res, err := e.ExecContext(ctx,
		`UPDATE import_profiles SET name = ?, settings = ?, layout_key = ?,
		        updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
		p.Name, p.Settings, p.LayoutKey, p.ID)
	if err != nil {
		return profileErr("update import profile", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("update import profile %d: %w", p.ID, sql.ErrNoRows)
	}
	return nil
}

// RenameImportProfile changes only the name; sql.ErrNoRows when missing.
func RenameImportProfile(ctx context.Context, e Execer, id int64, name string) error {
	res, err := e.ExecContext(ctx,
		`UPDATE import_profiles SET name = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, name, id)
	if err != nil {
		return profileErr("rename import profile", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("rename import profile %d: %w", id, sql.ErrNoRows)
	}
	return nil
}

// DeleteImportProfile removes a profile; the batches it read keep their lines, with no profile.
func DeleteImportProfile(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM import_profiles WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete import profile: %w", err)
	}
	return nil
}

// SetImportProfileAccount remembers the account a profile imported into last.
func SetImportProfileAccount(ctx context.Context, e Execer, id, accountID int64) error {
	if _, err := e.ExecContext(ctx, `UPDATE import_profiles SET last_account_id = ? WHERE id = ?`, accountID, id); err != nil {
		return fmt.Errorf("set import profile account: %w", err)
	}
	return nil
}

// GetImportProfile wraps sql.ErrNoRows when missing.
func GetImportProfile(ctx context.Context, q Querier, id int64) (ImportProfile, error) {
	p, err := scanProfile(q.QueryRowContext(ctx, `SELECT `+profileColumns+` FROM import_profiles WHERE id = ?`, id))
	if err != nil {
		return ImportProfile{}, fmt.Errorf("get import profile %d: %w", id, err)
	}
	return p, nil
}

// ListImportProfiles returns every profile ordered by name.
func ListImportProfiles(ctx context.Context, q Querier) ([]ImportProfile, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+profileColumns+` FROM import_profiles ORDER BY LOWER(name), id`)
	if err != nil {
		return nil, fmt.Errorf("list import profiles: %w", err)
	}
	defer rows.Close()
	var out []ImportProfile
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
