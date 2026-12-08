// Package db opens ledger databases (one SQLite file each), applies the embedded migrations and
// holds the hand-written, portable SQL of the repository layer. It knows nothing about other
// ledgers and keeps no global connection: callers own the *sql.DB it returns.
package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"financeplus/internal/currency"
	"financeplus/internal/errs"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// migrationFiles is what the app applies; only tests replace it (SetMigrations).
var migrationFiles fs.FS = embeddedMigrations

// baselineVersion is the first migration of the released schema. The development builds before
// it numbered theirs from 1, and their ledgers cannot be brought forward.
const baselineVersion = 100

var (
	// ErrSchemaTooNew: params found, supported.
	ErrSchemaTooNew = errs.New("schema_too_new")
	// ErrPreReleaseLedger: params found. A ledger left by a development build, before the baseline.
	ErrPreReleaseLedger = errs.New("pre_release_ledger")
	// ErrLedgerExists: param path.
	ErrLedgerExists = errs.New("ledger_file_exists")
	// ErrNotALedger: param path.
	ErrNotALedger = errs.New("not_a_ledger")
)

// Execer runs statements. Satisfied by *sql.DB and *sql.Tx, so repository functions compose
// inside one transaction.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Querier reads rows. Satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type DBTX interface {
	Execer
	Querier
}

func SupportedSchemaVersion() (int64, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, e := range entries {
		if m := migrationName.FindStringSubmatch(e.Name()); m != nil {
			v, _ := strconv.ParseInt(m[1], 10, 64)
			latest = max(latest, v)
		}
	}
	return latest, nil
}

var migrationName = regexp.MustCompile(`^(\d+)_.*\.sql$`)

// Open opens the ledger database at path (WAL mode, foreign keys on) and applies pending
// migrations. A file from a newer app version is refused with ErrSchemaTooNew and left untouched.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := migrate(ctx, conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// Create makes a new ledger file at path with the given display name and a fresh ledger_id.
// It refuses to touch an existing file.
func Create(ctx context.Context, path, name string) (*sql.DB, error) {
	id, err := NewUUID()
	if err != nil {
		return nil, err
	}
	return CreateWithID(ctx, path, id, name)
}

// CreateWithID is Create with a caller-chosen ledger_id, for callers that name the file after
// the id (internal/ledgers).
func CreateWithID(ctx context.Context, path, id, name string) (*sql.DB, error) {
	return CreateWithCurrency(ctx, path, id, name, currency.Default)
}

// CreateWithCurrency creates a new ledger with a caller-chosen ledger_id and main currency.
func CreateWithCurrency(ctx context.Context, path, id, name, cur string) (*sql.DB, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("ledger name is empty")
	}
	if cur == "" {
		cur = currency.Default
	}
	if !currency.Known(cur) {
		return nil, currency.ErrUnknownCurrency.With("currency", cur)
	}
	if _, err := os.Stat(path); err == nil {
		return nil, ErrLedgerExists.With("path", path)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	conn, err := Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := SetMeta(ctx, conn, MetaLedgerID, id); err != nil {
		conn.Close()
		return nil, err
	}
	if err := SetMeta(ctx, conn, MetaDisplayName, name); err != nil {
		conn.Close()
		return nil, err
	}
	if err := SetMeta(ctx, conn, MetaCurrency, cur); err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, `UPDATE accounts SET currency = ? WHERE parent_id IS NULL`, cur); err != nil {
		conn.Close()
		return nil, fmt.Errorf("set root account currencies: %w", err)
	}
	return conn, nil
}

// Backup writes a consistent copy of an open ledger to dest with VACUUM INTO (never a file
// copy: the database may have a WAL). The destination must not exist.
func Backup(ctx context.Context, conn *sql.DB, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return ErrLedgerExists.With("path", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return fmt.Errorf("create backup dir: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, dest); err != nil {
		return fmt.Errorf("backup to %s: %w", dest, err)
	}
	return nil
}

// LedgerInfo identifies a ledger file without opening it for writing.
type LedgerInfo struct {
	LedgerID string
	Name     string
	Currency string
	// Color and Icon are as stored: "" when never chosen.
	Color         string
	Icon          string
	SchemaVersion int64
}

// Inspect reads a ledger file's identity and schema version read-only, without migrating it.
// A file newer than this build returns ErrSchemaTooNew; a file that is not a ledger,
// ErrNotALedger.
func Inspect(ctx context.Context, path string) (LedgerInfo, error) {
	if _, err := os.Stat(path); err != nil {
		return LedgerInfo{}, fmt.Errorf("inspect %s: %w", path, err)
	}
	conn, err := sql.Open("sqlite", dsnReadOnly(path))
	if err != nil {
		return LedgerInfo{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer conn.Close()

	version, err := schemaVersion(ctx, conn)
	if err != nil {
		return LedgerInfo{}, ErrNotALedger.With("path", path).Wrap(err)
	}
	supported, err := SupportedSchemaVersion()
	if err != nil {
		return LedgerInfo{}, err
	}
	if err := checkVersion(version, supported); err != nil {
		return LedgerInfo{}, err
	}
	info := LedgerInfo{SchemaVersion: version}
	if info.LedgerID, err = GetMeta(ctx, conn, MetaLedgerID); err != nil {
		return LedgerInfo{}, ErrNotALedger.With("path", path).Wrap(err)
	}
	if info.Name, err = GetMeta(ctx, conn, MetaDisplayName); err != nil {
		return LedgerInfo{}, ErrNotALedger.With("path", path).Wrap(err)
	}
	if info.Currency, err = LedgerCurrency(ctx, conn); err != nil {
		return LedgerInfo{}, ErrNotALedger.With("path", path).Wrap(err)
	}
	look, err := MetaWithPrefix(ctx, conn, MetaLookPrefix)
	if err != nil {
		return LedgerInfo{}, ErrNotALedger.With("path", path).Wrap(err)
	}
	info.Color, info.Icon = look[MetaLookColor], look[MetaLookIcon]
	return info, nil
}

// dsn builds the connection string. The pragmas are applied to every connection in the pool.
// Transactions begin IMMEDIATE: writes read first, and in WAL a deferred transaction that read
// before another one committed cannot take the write lock and fails without waiting.
func dsn(path string) string {
	return path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
}

// dsnReadOnly builds a URI connection string that opens path strictly read-only, so SQLite never
// creates a missing file or switches a backup's journal mode to WAL.
func dsnReadOnly(path string) string {
	r := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")
	return "file:" + r.Replace(filepath.ToSlash(path)) + "?mode=ro&_pragma=busy_timeout(5000)"
}

func newProvider(conn *sql.DB) (*goose.Provider, error) {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, conn, sub)
}

func migrate(ctx context.Context, conn *sql.DB) error {
	provider, err := newProvider(conn)
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	current, err := schemaVersion(ctx, conn)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	latest, err := SupportedSchemaVersion()
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	if err := checkVersion(current, latest); err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// checkVersion refuses a schema this app cannot work with: newer than it knows, or from before the
// baseline. Zero is a file with no migrations yet.
func checkVersion(version, supported int64) error {
	switch {
	case version > supported:
		return ErrSchemaTooNew.With("found", version, "supported", supported)
	case version > 0 && version < baselineVersion:
		return ErrPreReleaseLedger.With("found", version)
	}
	return nil
}

// schemaVersion is the highest applied goose version, or 0 for a database with none.
func schemaVersion(ctx context.Context, q Querier) (int64, error) {
	var exists int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, nil
	}
	var v sql.NullInt64
	if err := q.QueryRowContext(ctx,
		`SELECT MAX(version_id) FROM goose_db_version WHERE is_applied = 1`).Scan(&v); err != nil {
		return 0, err
	}
	return v.Int64, nil
}

// NewUUID returns a random (version 4) UUID string.
func NewUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
