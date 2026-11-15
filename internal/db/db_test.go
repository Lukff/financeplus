package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"modernc.org/sqlite"

	"financeplus/internal/errs"
)

func newLedger(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.db")
	conn, err := Create(context.Background(), path, "Test ledger")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, path
}

func TestCreateWritesIdentity(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)

	id, err := GetMeta(ctx, conn, MetaLedgerID)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Errorf("ledger_id %q is not a v4 UUID", id)
	}
	if name, _ := GetMeta(ctx, conn, MetaDisplayName); name != "Test ledger" {
		t.Errorf("display_name = %q", name)
	}
	if n, err := ChangeCounter(ctx, conn); err != nil || n != 0 {
		t.Errorf("change_counter = %d, %v", n, err)
	}
}

func TestCreateRefusesExistingFileAndEmptyName(t *testing.T) {
	ctx := context.Background()
	_, path := newLedger(t)
	if _, err := Create(ctx, path, "Again"); !errors.Is(err, ErrLedgerExists) {
		t.Errorf("existing file: err = %v", err)
	}
	if _, err := Create(ctx, filepath.Join(t.TempDir(), "x.db"), "  "); err == nil {
		t.Error("empty name should be refused")
	}
}

func TestOpenIsIdempotentAndKeepsIdentity(t *testing.T) {
	ctx := context.Background()
	first, path := newLedger(t)
	want, _ := GetMeta(ctx, first, MetaLedgerID)

	for range 2 {
		conn, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		if got, _ := GetMeta(ctx, conn, MetaLedgerID); got != want {
			t.Errorf("ledger_id changed: %q != %q", got, want)
		}
		var roots int
		conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE parent_id IS NULL`).Scan(&roots)
		if roots != 5 {
			t.Errorf("root accounts after reopen = %d, want 5 (seed must not repeat)", roots)
		}
		conn.Close()
	}
}

func TestPragmas(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	var fk int
	var mode string
	conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk)
	conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
	if fk != 1 || mode != "wal" {
		t.Errorf("foreign_keys=%d journal_mode=%q, want 1 and wal", fk, mode)
	}
}

func TestSeed(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)

	want := map[string]struct {
		typ         string
		placeholder bool
	}{
		"Assets": {"asset", true}, "Liabilities": {"liability", true}, "Income": {"income", false},
		"Expenses": {"expense", false}, "Equity": {"equity", true},
	}
	rows, err := conn.QueryContext(ctx, `SELECT name, type, placeholder FROM accounts WHERE parent_id IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := 0
	for rows.Next() {
		var name, typ string
		var ph bool
		rows.Scan(&name, &typ, &ph)
		w, ok := want[name]
		if !ok || w.typ != typ || w.placeholder != ph {
			t.Errorf("unexpected root %s/%s/%v", name, typ, ph)
		}
		got++
	}
	if got != len(want) {
		t.Errorf("roots = %d, want %d", got, len(want))
	}

	var groups int
	conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'tag_groups'`).Scan(&groups)
	if groups != 0 {
		t.Error("tag_groups still exists")
	}
	var tags int
	conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags`).Scan(&tags)
	if tags != 0 {
		t.Errorf("seed should have no tags, got %d", tags)
	}
}

func TestSchemaTooNewIsRefused(t *testing.T) {
	ctx := context.Background()
	conn, path := newLedger(t)
	supported, err := SupportedSchemaVersion()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
		t.Fatal(err)
	}
	conn.Close()

	_, err = Open(ctx, path)
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("Open: err = %v, want ErrSchemaTooNew", err)
	}
	if e, ok := errs.As(err); !ok || e.Params["found"] != supported+1 || e.Params["supported"] != supported {
		t.Errorf("params = %v", e)
	}

	if _, err := Inspect(ctx, path); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("Inspect: err = %v, want ErrSchemaTooNew", err)
	}
}

func TestInspect(t *testing.T) {
	ctx := context.Background()
	conn, path := newLedger(t)
	id, _ := GetMeta(ctx, conn, MetaLedgerID)
	conn.Close()

	info, err := Inspect(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	supported, _ := SupportedSchemaVersion()
	if info.LedgerID != id || info.Name != "Test ledger" || info.SchemaVersion != supported {
		t.Errorf("info = %+v", info)
	}
}

func TestInspectRejectsNonLedger(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "other.db")
	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	other.ExecContext(ctx, `CREATE TABLE unrelated (x INTEGER)`)
	other.Close()

	if _, err := Inspect(ctx, path); !errors.Is(err, ErrNotALedger) {
		t.Fatalf("err = %v, want ErrNotALedger", err)
	}
}

func TestBumpChangeCounter(t *testing.T) {
	ctx := context.Background()
	conn, _ := newLedger(t)
	for range 3 {
		if err := BumpChangeCounter(ctx, conn); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := ChangeCounter(ctx, conn); n != 3 {
		t.Errorf("change_counter = %d, want 3", n)
	}
}

func TestReadOnlyHelpersDoNotCreateOrModifyFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	dest := filepath.Join(dir, "out.db")

	if _, err := Inspect(ctx, missing); err == nil {
		t.Error("Inspect succeeded on missing file")
	}
	if _, _, err := ReadMetaReadOnly(ctx, missing, MetaLedgerID); err == nil {
		t.Error("ReadMetaReadOnly succeeded on missing file")
	}
	if err := BackupFile(ctx, missing, dest); err == nil {
		t.Error("BackupFile succeeded on missing file")
	}
	if _, err := ReadFileStats(ctx, missing); err == nil {
		t.Error("ReadFileStats succeeded on missing file")
	}
	for _, p := range []string{missing, dest} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("file %s should not exist: %v", filepath.Base(p), err)
		}
	}

	// Read-only checks on a backup file must not switch it to WAL or create -wal/-shm sidecars,
	// and must handle spaces, # and % in user profile paths.
	conn, _ := newLedger(t)
	specialDir := filepath.Join(dir, "perfil #1 100%")
	backupPath := filepath.Join(specialDir, "backup.db")
	copyPath := filepath.Join(specialDir, "copy.db")
	if err := Backup(ctx, conn, backupPath); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(ctx, backupPath); err != nil {
		t.Fatalf("Inspect backup: %v", err)
	}
	if _, err := ReadFileStats(ctx, backupPath); err != nil {
		t.Fatalf("ReadFileStats backup: %v", err)
	}
	if _, _, err := ReadMetaReadOnly(ctx, backupPath, MetaDisplayName); err != nil {
		t.Fatalf("ReadMetaReadOnly backup: %v", err)
	}
	if err := BackupFile(ctx, backupPath, copyPath); err != nil {
		t.Fatalf("BackupFile backup: %v", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(backupPath + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("read-only helper created %s: %v", suffix, err)
		}
	}
}

func TestRestoreFile(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	tmpDir := filepath.Join(dir, "tmp")

	// Destination starts large in WAL mode, with multiple connections having been used in the pool.
	dst, _ := newLedger(t)
	dst.SetMaxOpenConns(4)
	if err := Write(ctx, dst, func(tx *sql.Tx) error {
		pad := strings.Repeat("x", 1000)
		for i := range 200 {
			if err := SetMeta(ctx, tx, fmt.Sprintf("pad_%03d", i), pad); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES (?)`, fmt.Sprintf("OldTag-%03d", i)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c2, err := dst.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var beforeTags int
	if err := c2.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags`).Scan(&beforeTags); err != nil {
		c2.Close()
		t.Fatal(err)
	}
	c2.Close()
	if beforeTags != 200 {
		t.Fatalf("beforeTags = %d, want 200", beforeTags)
	}
	var largePages int
	if err := dst.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&largePages); err != nil {
		t.Fatal(err)
	}

	// Small source exported as a clean backup under a special-character Windows path, with a gap in
	// tags ids so sqlite_sequence > MAX(id) must survive the restore.
	srcPath := filepath.Join(dir, "src.db")
	srcConn, err := CreateWithID(ctx, srcPath, "ledger-restored", "Recebido")
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(ctx, srcConn, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES ('Comida'), ('Lazer')`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM tags WHERE name = 'Lazer'`)
		return err
	}); err != nil {
		srcConn.Close()
		t.Fatal(err)
	}
	snapPath := filepath.Join(dir, "perfil #1 100%", "snap.db")
	if err := Backup(ctx, srcConn, snapPath); err != nil {
		srcConn.Close()
		t.Fatal(err)
	}
	srcConn.Close()

	if err := RestoreFile(ctx, dst, snapPath, tmpDir); err != nil {
		t.Fatalf("RestoreFile (shrink): %v", err)
	}

	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(snapPath + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("RestoreFile created %s beside %s: %v", suffix, snapPath, err)
		}
	}
	var mode string
	var fk int
	dst.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
	dst.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk)
	if mode != "wal" || fk != 1 {
		t.Errorf("after restore: journal_mode=%q foreign_keys=%d, want wal and 1", mode, fk)
	}
	if gotID, _ := GetMeta(ctx, dst, MetaLedgerID); gotID != "ledger-restored" {
		t.Errorf("ledger_id = %q, want ledger-restored", gotID)
	}
	if gotName, _ := GetMeta(ctx, dst, MetaDisplayName); gotName != "Recebido" {
		t.Errorf("display_name = %q, want Recebido", gotName)
	}
	if _, err := GetMeta(ctx, dst, "pad_000"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("old meta row still present: err = %v", err)
	}
	var shrunkPages int
	dst.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&shrunkPages)
	if shrunkPages >= largePages {
		t.Errorf("page_count = %d, want < %d (truncation)", shrunkPages, largePages)
	}

	// Subsequent writes keep working and preserve sqlite_sequence's high-water mark.
	var insertedID int64
	if err := Write(ctx, dst, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES ('Transporte')`)
		if err != nil {
			return err
		}
		insertedID, err = res.LastInsertId()
		return err
	}); err != nil {
		t.Fatalf("Write after restore: %v", err)
	}
	if insertedID != 3 {
		t.Errorf("inserted tag id = %d, want 3 (sqlite_sequence preserved)", insertedID)
	}

	// Restore from a larger closed WAL source grows the destination again.
	growPath := filepath.Join(dir, "grow.db")
	growConn, err := CreateWithID(ctx, growPath, "ledger-restored", "Maior")
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(ctx, growConn, func(tx *sql.Tx) error {
		pad := strings.Repeat("y", 1000)
		for i := range 220 {
			if err := SetMeta(ctx, tx, fmt.Sprintf("grow_%03d", i), pad); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		growConn.Close()
		t.Fatal(err)
	}
	if err := CloseFile(growConn, growPath); err != nil {
		t.Fatal(err)
	}
	if err := RestoreFile(ctx, dst, growPath, tmpDir); err != nil {
		t.Fatalf("RestoreFile (grow): %v", err)
	}
	if gotName, _ := GetMeta(ctx, dst, MetaDisplayName); gotName != "Maior" {
		t.Errorf("after grow restore: display_name = %q, want Maior", gotName)
	}
	var grownPages int
	dst.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&grownPages)
	if grownPages <= shrunkPages {
		t.Errorf("page_count after grow = %d, want > %d", grownPages, shrunkPages)
	}
	counterBefore, _ := ChangeCounter(ctx, dst)

	// Invalid sources fail cleanly without changing dst.
	emptyPath := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	notLedgerPath := filepath.Join(dir, "other.db")
	other, err := sql.Open("sqlite", notLedgerPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = other.ExecContext(ctx, `CREATE TABLE unrelated (x INTEGER)`)
	other.Close()

	newerPath := filepath.Join(dir, "newer.db")
	newer, err := CreateWithID(ctx, newerPath, "ledger-restored", "Futuro")
	if err != nil {
		t.Fatal(err)
	}
	supported, _ := SupportedSchemaVersion()
	if _, err := newer.ExecContext(ctx, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`, supported+1); err != nil {
		newer.Close()
		t.Fatal(err)
	}
	newer.Close()

	corruptCopy := filepath.Join(dir, "truncated.db")
	raw, err := os.ReadFile(growPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= 8192 {
		t.Fatalf("growPath unexpectedly small: %d", len(raw))
	}
	if err := os.WriteFile(corruptCopy, raw[:len(raw)-8192], 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
		want error
	}{
		{"missing", filepath.Join(dir, "missing.db"), nil},
		{"empty", emptyPath, ErrNotALedger},
		{"non-ledger", notLedgerPath, ErrNotALedger},
		{"newer schema", newerPath, ErrSchemaTooNew},
		{"truncated mid-restore", corruptCopy, nil},
	} {
		err := RestoreFile(ctx, dst, tc.path, tmpDir)
		if err == nil {
			t.Errorf("%s: expected error", tc.name)
			continue
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	if gotName, _ := GetMeta(ctx, dst, MetaDisplayName); gotName != "Maior" {
		t.Errorf("failed restores changed display_name to %q", gotName)
	}
	if counterAfter, _ := ChangeCounter(ctx, dst); counterAfter != counterBefore {
		t.Errorf("failed restores changed change_counter from %d to %d", counterBefore, counterAfter)
	}
	if err := Write(ctx, dst, func(tx *sql.Tx) error {
		return SetMeta(ctx, tx, "after_failed", "ok")
	}); err != nil {
		t.Fatalf("Write after failed restores: %v", err)
	}

	// Restoring a source with a different page_size normalizes a temporary copy first because
	// SQLite refuses page-size mismatches into a WAL database.
	pgszRaw := filepath.Join(dir, "pgsz-8192-raw.db")
	rawPgsz, err := sql.Open("sqlite", pgszRaw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rawPgsz.ExecContext(ctx, `PRAGMA page_size = 8192; VACUUM`); err != nil {
		rawPgsz.Close()
		t.Fatal(err)
	}
	rawPgsz.Close()

	pgszConn, err := Open(ctx, pgszRaw)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		MetaLedgerID:      "ledger-restored",
		MetaDisplayName:   "Página 8192",
		MetaChangeCounter: "9",
	} {
		if err := SetMeta(ctx, pgszConn, k, v); err != nil {
			pgszConn.Close()
			t.Fatal(err)
		}
	}
	pgszPath := filepath.Join(dir, "pgsz-8192.db")
	if err := Backup(ctx, pgszConn, pgszPath); err != nil {
		pgszConn.Close()
		t.Fatal(err)
	}
	pgszConn.Close()

	var dstPageSize, srcPageSize int
	if err := dst.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&dstPageSize); err != nil {
		t.Fatal(err)
	}
	if dstPageSize != 4096 {
		t.Fatalf("dst page_size = %d, want 4096", dstPageSize)
	}
	roSrc, err := sql.Open("sqlite", dsnReadOnly(pgszPath))
	if err != nil {
		t.Fatal(err)
	}
	if err := roSrc.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&srcPageSize); err != nil {
		roSrc.Close()
		t.Fatal(err)
	}
	roSrc.Close()
	if srcPageSize != 8192 {
		t.Fatalf("src page_size = %d, want 8192", srcPageSize)
	}

	if err := RestoreFile(ctx, dst, pgszPath, tmpDir); err != nil {
		t.Fatalf("RestoreFile (page_size mismatch): %v", err)
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", tmpDir, err)
	}
	if len(entries) != 0 {
		t.Errorf("leftover temp files in %s: %d", tmpDir, len(entries))
	}
	dst.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
	dst.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&dstPageSize)
	if mode != "wal" || dstPageSize != 4096 {
		t.Errorf("after page-size restore: journal_mode=%q page_size=%d, want wal and 4096", mode, dstPageSize)
	}
	if gotName, _ := GetMeta(ctx, dst, MetaDisplayName); gotName != "Página 8192" {
		t.Errorf("after page-size restore: display_name = %q, want Página 8192", gotName)
	}
	roAfter, err := sql.Open("sqlite", dsnReadOnly(pgszPath))
	if err != nil {
		t.Fatal(err)
	}
	srcPageSize = 0
	if err := roAfter.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&srcPageSize); err != nil {
		roAfter.Close()
		t.Fatal(err)
	}
	roAfter.Close()
	if srcPageSize != 8192 {
		t.Errorf("source page_size changed to %d, want 8192", srcPageSize)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(pgszPath + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("RestoreFile created %s beside %s: %v", suffix, pgszPath, err)
		}
	}
}

func TestRestoreFileCrashMidStep(t *testing.T) {
	ctx := context.Background()
	if os.Getenv("FINANCEPLUS_TEST_CRASH_MID_RESTORE") == "1" {
		dst, err := Open(ctx, os.Getenv("FINANCEPLUS_TEST_DST"))
		if err != nil {
			t.Fatalf("child Open: %v", err)
		}
		conn, err := dst.Conn(ctx)
		if err != nil {
			t.Fatalf("child Conn: %v", err)
		}
		err = conn.Raw(func(driverConn any) error {
			type restorer interface {
				NewRestore(srcURI string) (*sqlite.Backup, error)
			}
			b, err := driverConn.(restorer).NewRestore(dsnReadOnly(os.Getenv("FINANCEPLUS_TEST_SRC")))
			if err != nil {
				return err
			}
			more, err := b.Step(2)
			if err != nil {
				return err
			}
			if !more || b.Remaining() <= 0 {
				return fmt.Errorf("expected remaining pages mid-restore: more=%v remaining=%d", more, b.Remaining())
			}
			os.Exit(42)
			return nil
		})
		t.Fatalf("child crash setup failed: %v", err)
	}

	dir := t.TempDir()
	dstPath := filepath.Join(dir, "dst.db")
	dst, err := CreateWithID(ctx, dstPath, "ledger-crash", "Antes da queda")
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(ctx, dst, func(tx *sql.Tx) error {
		for i := range 50 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES (?)`, fmt.Sprintf("Keep-%03d", i)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		dst.Close()
		t.Fatal(err)
	}
	counterBefore, err := ChangeCounter(ctx, dst)
	if err != nil {
		dst.Close()
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}

	srcPath := filepath.Join(dir, "src.db")
	src, err := CreateWithID(ctx, srcPath, "ledger-crash", "Depois da queda")
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(ctx, src, func(tx *sql.Tx) error {
		pad := strings.Repeat("z", 1000)
		for i := range 200 {
			if err := SetMeta(ctx, tx, fmt.Sprintf("pad_%03d", i), pad); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO tags (name) VALUES (?)`, fmt.Sprintf("New-%03d", i)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		src.Close()
		t.Fatal(err)
	}
	if err := CloseFile(src, srcPath); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestRestoreFileCrashMidStep$")
	cmd.Env = append(os.Environ(),
		"FINANCEPLUS_TEST_CRASH_MID_RESTORE=1",
		"FINANCEPLUS_TEST_DST="+dstPath,
		"FINANCEPLUS_TEST_SRC="+srcPath,
	)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
		t.Fatalf("child exit = %v (want code 42), output:\n%s", err, out)
	}

	reopened, err := Open(ctx, dstPath)
	if err != nil {
		t.Fatalf("Open after crash: %v", err)
	}
	defer reopened.Close()

	if gotName, _ := GetMeta(ctx, reopened, MetaDisplayName); gotName != "Antes da queda" {
		t.Errorf("display_name after crash = %q, want Antes da queda", gotName)
	}
	if gotCounter, _ := ChangeCounter(ctx, reopened); gotCounter != counterBefore {
		t.Errorf("change_counter after crash = %d, want %d", gotCounter, counterBefore)
	}
	var tagCount int
	if err := reopened.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags`).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	if tagCount != 50 {
		t.Errorf("tag count after crash = %d, want 50", tagCount)
	}
	var integrity string
	if err := reopened.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil {
		t.Fatal(err)
	}
	if integrity != "ok" {
		t.Errorf("integrity_check after crash = %q, want ok", integrity)
	}
	if err := Write(ctx, reopened, func(tx *sql.Tx) error {
		return SetMeta(ctx, tx, "after_crash", "ok")
	}); err != nil {
		t.Fatalf("Write after crash: %v", err)
	}
}
