package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"financeplus/internal/textfold"
)

// AllEntriesFilter narrows the list of posted transactions across every account. Nil fields do
// not filter.
type AllEntriesFilter struct {
	DateFrom, DateTo *string // YYYY-MM-DD, inclusive
	Text             string  // substring of description, notes or payee name, ignoring case and accents
	// Amount (centavos, positive) matches the amount the transaction moves. With Text, a row
	// matching either one is kept: a typed "45,90" can be a description or an amount.
	Amount *int64
	// TagID keeps transactions with an Income/Expenses split tagged with this tag or a descendant,
	// and counts only those splits in the amount.
	TagID   *int64
	PayeeID *int64
	// AccountID keeps transactions with a split on this account.
	AccountID *int64
	// Untagged keeps transactions with an untagged Income/Expenses split and counts only those
	// splits in the amount.
	Untagged bool
}

// AllEntryAccount is a real (asset or liability) account a transaction touches.
type AllEntryAccount struct {
	ID int64
}

// AllEntryRow is one posted transaction. Amount is the negated raw sum of the counted
// Income/Expenses splits (spending negative, income positive); for a transfer, which has none, it
// is the absolute amount moved.
type AllEntryRow struct {
	TransactionID int64
	Date          string
	Time          *string
	Description   string
	Notes         string
	PayeeID       int64 // 0 when there is none
	PayeeName     string
	Amount        int64
	Transfer      bool
	// Untagged is set when any Income/Expenses split of the transaction has no tags.
	Untagged bool
	// Accounts are the real accounts touched, money out first.
	Accounts []AllEntryAccount
	// TagIDs are the distinct tags on the counted splits.
	TagIDs            []int64
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	ScheduleID        int64
	ScheduleName      string
}

// allEntriesCounted builds the condition over splits x and accounts a that selects the
// Income/Expenses splits counted for the filter, plus the WITH clause and arguments it needs.
func allEntriesCounted(f AllEntriesFilter) (with, cond string, args []any) {
	cond = `a.type IN ('income', 'expense') AND x.amount IS NOT NULL`
	if f.TagID != nil {
		with = `WITH RECURSIVE sub(id) AS (
			SELECT id FROM tags WHERE id = ?
			UNION ALL SELECT c.id FROM tags c JOIN sub ON c.parent_id = sub.id) `
		args = append(args, *f.TagID)
		cond += ` AND EXISTS (SELECT 1 FROM split_tags f WHERE f.split_id = x.id AND f.tag_id IN (SELECT id FROM sub))`
	}
	if f.Untagged {
		cond += ` AND NOT EXISTS (SELECT 1 FROM split_tags u WHERE u.split_id = x.id)`
	}
	return with, cond, args
}

// ListAllEntries returns one page of the posted transactions matching the filter, newest first
// (date, time with NULLs last, id), the number of matches and the sum of Amount over every
// matching non-transfer row, not only the page.
func ListAllEntries(ctx context.Context, q Querier, f AllEntriesFilter, limit, offset int) (rows []AllEntryRow, total int, sum int64, err error) {
	with, counted, args := allEntriesCounted(f)
	conds := []string{"t.status = 'posted'"}
	if f.DateFrom != nil {
		conds = append(conds, "t.date >= ?")
		args = append(args, *f.DateFrom)
	}
	if f.DateTo != nil {
		conds = append(conds, "t.date <= ?")
		args = append(args, *f.DateTo)
	}
	if f.PayeeID != nil {
		conds = append(conds, "t.payee_id = ?")
		args = append(args, *f.PayeeID)
	}
	if f.AccountID != nil {
		conds = append(conds, "EXISTS (SELECT 1 FROM splits y WHERE y.transaction_id = t.id AND y.account_id = ?)")
		args = append(args, *f.AccountID)
	}
	if f.TagID != nil || f.Untagged {
		conds = append(conds, "c.n > 0")
	}
	rs, err := q.QueryContext(ctx, with+`
		SELECT t.id, t.date, t.time, t.description, t.notes, COALESCE(c.n, 0), COALESCE(c.s, 0),
		       (SELECT COALESCE(SUM(CASE WHEN y.amount > 0 THEN y.amount END), 0) FROM splits y WHERE y.transaction_id = t.id),
		       COALESCE(pn.name, '')
		FROM transactions t
		LEFT JOIN payees pn ON pn.id = t.payee_id
		LEFT JOIN (SELECT x.transaction_id AS tid, COUNT(*) AS n, SUM(x.amount) AS s
		           FROM splits x JOIN accounts a ON a.id = x.account_id
		           WHERE `+counted+` GROUP BY x.transaction_id) c ON c.tid = t.id
		WHERE `+strings.Join(conds, " AND ")+`
		ORDER BY t.date DESC, t.time DESC, t.id DESC`, args...)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("list all entries: %w", err)
	}
	defer rs.Close()

	text := textfold.Fold(f.Text)
	var matched []AllEntryRow
	for rs.Next() {
		var (
			r     AllEntryRow
			tm    sql.NullString
			n     int
			s     int64
			moved int64
			payee string
		)
		if err := rs.Scan(&r.TransactionID, &r.Date, &tm, &r.Description, &r.Notes, &n, &s, &moved, &payee); err != nil {
			return nil, 0, 0, fmt.Errorf("scan all entries: %w", err)
		}
		// SQLite folds only ASCII case, so the text match runs in Go.
		if text != "" || f.Amount != nil {
			byText := text != "" && (strings.Contains(textfold.Fold(r.Description), text) ||
				strings.Contains(textfold.Fold(r.Notes), text) || strings.Contains(textfold.Fold(payee), text))
			byAmount := f.Amount != nil && moved == *f.Amount
			if !byText && !byAmount {
				continue
			}
		}
		if tm.Valid {
			v := tm.String
			r.Time = &v
		}
		if n == 0 {
			r.Transfer, r.Amount = true, moved
		} else {
			r.Amount = -s
			sum += r.Amount
		}
		matched = append(matched, r)
	}
	if err := rs.Err(); err != nil {
		return nil, 0, 0, err
	}
	rs.Close()

	total = len(matched)
	if offset >= total {
		return nil, total, sum, nil
	}
	page := matched[offset:min(offset+limit, total)]
	if err := fillAllEntryDetails(ctx, q, f, page); err != nil {
		return nil, 0, 0, err
	}
	return page, total, sum, nil
}

func fillAllEntryDetails(ctx context.Context, q Querier, f AllEntriesFilter, page []AllEntryRow) error {
	ids := make([]int64, len(page))
	at := make(map[int64]*AllEntryRow, len(page))
	for i := range page {
		ids[i] = page[i].TransactionID
		at[ids[i]] = &page[i]
	}
	marks, idList := idArgs(ids)

	rs, err := q.QueryContext(ctx, `
		SELECT t.id, COALESCE(t.payee_id, 0), COALESCE(p.name, ''),
		       EXISTS (SELECT 1 FROM splits x WHERE x.transaction_id = t.id AND `+untaggedSplit+`),
		       COALESCE(t.installment_plan_id, 0), COALESCE(t.installment_no, 0), COALESCE(ip.count, 0),
		       COALESCE(sc.id, 0), COALESCE(sc.name, '')
		FROM transactions t
		LEFT JOIN payees p ON p.id = t.payee_id
		LEFT JOIN installment_plans ip ON ip.id = t.installment_plan_id
		LEFT JOIN scheduled_transactions sc ON sc.id = t.schedule_id
		WHERE t.id IN (`+marks+`)`, idList...)
	if err != nil {
		return fmt.Errorf("all entries details: %w", err)
	}
	defer rs.Close()
	for rs.Next() {
		var id int64
		var r AllEntryRow
		if err := rs.Scan(&id, &r.PayeeID, &r.PayeeName, &r.Untagged, &r.InstallmentPlanID, &r.InstallmentNo,
			&r.InstallmentCount, &r.ScheduleID, &r.ScheduleName); err != nil {
			return fmt.Errorf("scan all entries details: %w", err)
		}
		d := at[id]
		d.PayeeID, d.PayeeName, d.Untagged = r.PayeeID, r.PayeeName, r.Untagged
		d.InstallmentPlanID, d.InstallmentNo, d.InstallmentCount = r.InstallmentPlanID, r.InstallmentNo, r.InstallmentCount
		d.ScheduleID, d.ScheduleName = r.ScheduleID, r.ScheduleName
	}
	if err := rs.Err(); err != nil {
		return err
	}
	rs.Close()

	// The account's net in the transaction decides the order: the one money left comes first.
	as, err := q.QueryContext(ctx, `
		SELECT x.transaction_id, x.account_id
		FROM splits x JOIN accounts a ON a.id = x.account_id
		WHERE a.type IN ('asset', 'liability') AND a.placeholder = 0 AND x.transaction_id IN (`+marks+`)
		GROUP BY x.transaction_id, x.account_id
		ORDER BY x.transaction_id, SUM(COALESCE(x.amount, 0)), x.account_id`, idList...)
	if err != nil {
		return fmt.Errorf("all entries accounts: %w", err)
	}
	defer as.Close()
	for as.Next() {
		var tid, aid int64
		if err := as.Scan(&tid, &aid); err != nil {
			return err
		}
		at[tid].Accounts = append(at[tid].Accounts, AllEntryAccount{ID: aid})
	}
	if err := as.Err(); err != nil {
		return err
	}
	as.Close()

	with, counted, args := allEntriesCounted(f)
	ts, err := q.QueryContext(ctx, with+`
		SELECT DISTINCT x.transaction_id, st.tag_id
		FROM splits x JOIN accounts a ON a.id = x.account_id JOIN split_tags st ON st.split_id = x.id
		WHERE `+counted+` AND x.transaction_id IN (`+marks+`)
		ORDER BY x.transaction_id, st.tag_id`, append(args, idList...)...)
	if err != nil {
		return fmt.Errorf("all entries tags: %w", err)
	}
	defer ts.Close()
	for ts.Next() {
		var tid, tag int64
		if err := ts.Scan(&tid, &tag); err != nil {
			return err
		}
		at[tid].TagIDs = append(at[tid].TagIDs, tag)
	}
	return ts.Err()
}
