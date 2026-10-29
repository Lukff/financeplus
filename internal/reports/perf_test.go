package reports

import (
	"context"
	"fmt"
	"testing"
	"time"

	"financeplus/internal/bookkeeping"
)

// fill creates a ledger with n posted expenses over 24 months, written straight into the tables in
// one database transaction (writing 10,000 entries one by one through bookkeeping would only slow
// the test down; the shape is the same: two balanced splits each, 80% tagged, a quarter of those
// in two trees).
func fill(t testing.TB, n int) (*ledger, []int64) {
	l := newLedger(t)
	var tags []int64
	for r := 0; r < 4; r++ {
		root := l.tag(0, fmt.Sprintf("Root %d", r))
		tags = append(tags, root)
		for c := 0; c < 5; c++ {
			child := l.tag(root, fmt.Sprintf("Child %d.%d", r, c))
			tags = append(tags, child)
			tags = append(tags, l.tag(child, fmt.Sprintf("Leaf %d.%d", r, c)))
		}
	}
	ctx := context.Background()
	tx, err := l.conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	insTx, _ := tx.PrepareContext(ctx, `INSERT INTO transactions (date, description) VALUES (?, 'x')`)
	insSplit, _ := tx.PrepareContext(ctx, `INSERT INTO splits (transaction_id, account_id, amount) VALUES (?, ?, ?)`)
	insTag, _ := tx.PrepareContext(ctx, `INSERT INTO split_tags (split_id, tag_id) VALUES (?, ?)`)
	start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	from := []int64{l.bank, l.card, l.wallet}
	for i := 0; i < n; i++ {
		d := start.AddDate(0, 0, i%730).Format("2006-01-02")
		res, err := insTx.ExecContext(ctx, d)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		amt := int64(100 + i%9000)
		sres, err := insSplit.ExecContext(ctx, id, l.expenses, amt)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := insSplit.ExecContext(ctx, id, from[i%3], -amt); err != nil {
			t.Fatal(err)
		}
		if i%5 != 0 { // 80% tagged, in one or two trees
			sid, _ := sres.LastInsertId()
			a := tags[i%len(tags)]
			if _, err := insTag.ExecContext(ctx, sid, a); err != nil {
				t.Fatal(err)
			}
			if i%4 == 0 { // a second tag from the next tree (11 tags per tree)
				tree := (i % len(tags)) / 11
				b := tags[((tree+1)%4)*11+(i/7)%11]
				if _, err := insTag.ExecContext(ctx, sid, b); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return l, tags
}

func runReports(l *ledger, tags []int64) error {
	ctx := context.Background()
	f := Filter{From: "2025-01-01", To: "2026-12-31", TagIDs: []int64{tags[0], tags[3]}, IncludeUntagged: true,
		AccountIDs: []int64{l.bank, l.card}}
	if _, err := SpendingByMonth(ctx, l.conn, f, KindExpense); err != nil {
		return err
	}
	if _, err := SpendingByTag(ctx, l.conn, f, KindExpense, Grouping{}); err != nil {
		return err
	}
	if _, err := OverlapBetween(ctx, l.conn, f, KindExpense, tags[0], tags[3]); err != nil {
		return err
	}
	// And the unfiltered, widest case.
	w := Filter{From: "2025-01-01", To: "2026-12-31"}
	if _, err := SpendingByMonth(ctx, l.conn, w, KindExpense); err != nil {
		return err
	}
	_, err := SpendingByTag(ctx, l.conn, w, KindExpense, Grouping{})
	return err
}

// TestReportsWithTenThousandEntries asserts each report answers in under 300 ms with 10,000
// entries (the backlog's performance rule).
func TestReportsWithTenThousandEntries(t *testing.T) {
	if testing.Short() {
		t.Skip("large ledger")
	}
	l, tags := fill(t, 10000)
	ctx := context.Background()
	w := Filter{From: "2025-01-01", To: "2026-12-31"}
	f := Filter{From: "2025-01-01", To: "2026-12-31", TagIDs: []int64{tags[0], tags[3]}, IncludeUntagged: true,
		AccountIDs: []int64{l.bank, l.card}}
	cases := map[string]func() error{
		"by month, no filter": func() error { _, err := SpendingByMonth(ctx, l.conn, w, KindExpense); return err },
		"by month, filtered":  func() error { _, err := SpendingByMonth(ctx, l.conn, f, KindExpense); return err },
		"by tag, no filter":   func() error { _, err := SpendingByTag(ctx, l.conn, w, KindExpense, Grouping{}); return err },
		"by tag, filtered": func() error {
			_, err := SpendingByTag(ctx, l.conn, f, KindExpense, Grouping{ParentID: tags[0]})
			return err
		},
		"overlap, filtered": func() error { _, err := OverlapBetween(ctx, l.conn, f, KindExpense, tags[0], tags[3]); return err },
	}
	for name, run := range cases {
		start := time.Now()
		if err := run(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		d := time.Since(start)
		t.Logf("%s: %v", name, d)
		if d > 300*time.Millisecond {
			t.Errorf("%s took %v, want under 300ms", name, d)
		}
	}
	if issues, err := bookkeeping.CheckIntegrity(ctx, l.conn); err != nil {
		t.Fatal(err)
	} else if len(issues) != 0 {
		t.Errorf("integrity: %v", issues[:min(3, len(issues))])
	}
}

// BenchmarkReports10k times the whole set of reports on a 10,000 entry ledger.
func BenchmarkReports10k(b *testing.B) {
	l, tags := fill(b, 10000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := runReports(l, tags); err != nil {
			b.Fatal(err)
		}
	}
}
