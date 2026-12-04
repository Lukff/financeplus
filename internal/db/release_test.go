package db_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
	"financeplus/internal/db/dbtest"
)

// TestALedgerOf010Opens is the promise to everyone who already has a ledger: this build opens the
// one 0.1.0 wrote, keeping every row.
func TestALedgerOf010Opens(t *testing.T) {
	for _, newer := range []bool{false, true} {
		name := "this build"
		if newer {
			name = "with one more migration"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "ledger.db")
			dbtest.Write010(t, path)

			raw, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			before := tableRows(t, raw)
			checkSound(t, raw)
			raw.Close()
			for table, n := range before {
				if n == 0 {
					t.Errorf("the 0.1.0 ledger has no row in %s", table)
				}
			}

			if newer {
				dbtest.NewerApp(t)
			}
			info, err := db.Inspect(ctx, path)
			if err != nil || info.LedgerID != dbtest.Release010ID || info.SchemaVersion != baseline {
				t.Fatalf("inspect = %+v, %v", info, err)
			}
			conn, err := db.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			after := tableRows(t, conn)
			for table, n := range before {
				if after[table] != n {
					t.Errorf("%s: %d rows, had %d", table, after[table], n)
				}
			}
			checkSound(t, conn)
		})
	}
}
