package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"financeplus/internal/textfold"
)

// RegisterFilter narrows a register listing. Nil fields do not filter. Filters apply after the
// running balance is computed over the account's full history.
type RegisterFilter struct {
	DateFrom, DateTo *string // YYYY-MM-DD, inclusive
	Text             string  // substring of description or notes, ignoring case and accents
	AmountMin        *int64  // centavos, on the absolute amount, inclusive
	AmountMax        *int64
	// TagID keeps transactions with a split tagged with this tag or any of its descendants.
	TagID *int64
	// PayeeID keeps transactions of this payee.
	PayeeID *int64
	// Untagged keeps transactions with an Income/Expenses split that has no tags.
	Untagged bool
	// Reconcile keeps transactions whose splits on the account are all in this state: "none",
	// "cleared" or "reconciled" (a mix of states counts as "cleared"). Empty means no filter.
	Reconcile string
	// ImportBatchID keeps transactions this import batch created or linked as a transfer.
	ImportBatchID *int64
	// InstallmentPlanID keeps the transactions of this installment plan (installments and discounts).
	InstallmentPlanID *int64
	// ScheduleID keeps the transactions a schedule created or linked.
	ScheduleID *int64
}

// reconcileStateExpr is the reconcile state of the register row r on the account ?1: the common
// state of the account's splits in the transaction, or 'cleared' when they differ.
const reconcileStateExpr = `(SELECT CASE
		WHEN SUM(x.reconcile_state = 'reconciled') = COUNT(*) THEN 'reconciled'
		WHEN SUM(x.reconcile_state = 'none') = COUNT(*) THEN 'none'
		ELSE 'cleared' END
	FROM splits x WHERE x.transaction_id = r.id AND x.account_id = ?1)`

// RegisterRow is one transaction touching the account, with raw (debit positive) figures.
type RegisterRow struct {
	TransactionID int64
	Date          string
	Time          *string
	Description   string
	Notes         string
	// PayeeID is 0 and PayeeName empty when the transaction has no payee.
	PayeeID   int64
	PayeeName string
	// Amount is the net of the transaction's splits on this account (debits positive), in account currency.
	Amount int64
	// MainAmount is the net of the transaction's splits on this account in the ledger's main currency.
	MainAmount int64
	// Balance is the account's raw balance right after this transaction, in register order.
	Balance int64
	// SplitCount is the number of splits in the transaction.
	SplitCount int
	// CounterpartID and CounterpartName identify the other account when the transaction touches
	// exactly one other account; otherwise CounterpartID is 0 and Multiple is set.
	CounterpartID   int64
	CounterpartName string
	Multiple        bool
	// Untagged is set when an Income/Expenses split of the transaction has no tags.
	Untagged bool
	// ReconcileState is none | cleared | reconciled for the account's splits in the transaction;
	// ReconcileDate is the latest reconcile date among them, empty when none is reconciled.
	ReconcileState string
	ReconcileDate  string
	// InstallmentPlanID and InstallmentNo tie the transaction to an installment plan (zero for none; the
	// number is zero for the plan's discount); InstallmentCount is how many installments the plan has.
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	// ScheduleID and ScheduleName name the schedule the transaction belongs to (0 and empty for none).
	ScheduleID   int64
	ScheduleName string
}

// ListRegister returns one page of the account's register, newest first (date, time with NULLs
// last, id), and the total number of rows matching the filter. Only posted transactions count.
func ListRegister(ctx context.Context, q Querier, accountID int64, f RegisterFilter, limit, offset int) ([]RegisterRow, int, error) {
	where, args := registerWhere(f)
	text := textfold.Fold(f.Text)

	var total int
	if text != "" {
		// SQLite folds only ASCII case, so the text match runs in Go over the candidate rows
		// (everything else filtered in SQL) and only the requested page is loaded in full.
		ids, err := matchingTextIDs(ctx, q, accountID, where, args, text)
		if err != nil {
			return nil, 0, err
		}
		total = len(ids)
		if offset >= len(ids) {
			return nil, total, nil
		}
		ids = ids[offset:min(offset+limit, len(ids))]
		marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		pageIDs := make([]any, len(ids))
		for i, id := range ids {
			pageIDs[i] = id
		}
		where, args = "WHERE r.id IN ("+marks+")", pageIDs
		limit, offset = len(ids), 0
	} else {
		countSQL := registerCTE + ` SELECT COUNT(*) FROM run r ` + where
		if err := q.QueryRowContext(ctx, countSQL, append([]any{accountID}, args...)...).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count register: %w", err)
		}
	}

	pageSQL := registerCTE + `
		SELECT r.id, r.date, r.time, r.description, r.notes, r.amt, r.main_amt, r.balance,
		       (SELECT COUNT(*) FROM splits x WHERE x.transaction_id = r.id),
		       (SELECT COUNT(DISTINCT x.account_id) FROM splits x
		         WHERE x.transaction_id = r.id AND x.account_id <> ?1),
		       COALESCE((SELECT MIN(x.account_id) FROM splits x
		         WHERE x.transaction_id = r.id AND x.account_id <> ?1), 0),
		       EXISTS (SELECT 1 FROM splits x WHERE x.transaction_id = r.id AND ` + untaggedSplit + `),
		       COALESCE(r.payee_id, 0), COALESCE(p.name, ''),
		       ` + reconcileStateExpr + `,
		       COALESCE((SELECT MAX(x.reconcile_date) FROM splits x
		         WHERE x.transaction_id = r.id AND x.account_id = ?1), ''),
		       COALESCE((SELECT x.installment_plan_id FROM transactions x WHERE x.id = r.id), 0),
		       COALESCE((SELECT x.installment_no FROM transactions x WHERE x.id = r.id), 0),
		       COALESCE((SELECT p.count FROM installment_plans p JOIN transactions x ON x.installment_plan_id = p.id WHERE x.id = r.id), 0),
		       COALESCE(sc.id, 0), COALESCE(sc.name, '')
		FROM run r LEFT JOIN payees p ON p.id = r.payee_id
		LEFT JOIN transactions rt ON rt.id = r.id
		LEFT JOIN scheduled_transactions sc ON sc.id = rt.schedule_id ` + where + `
		ORDER BY r.date DESC, r.time DESC, r.id DESC
		LIMIT ? OFFSET ?`
	rows, err := q.QueryContext(ctx, pageSQL, append(append([]any{accountID}, args...), limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list register: %w", err)
	}
	defer rows.Close()

	var out []RegisterRow
	for rows.Next() {
		var (
			r      RegisterRow
			t      sql.NullString
			others int
		)
		if err := rows.Scan(&r.TransactionID, &r.Date, &t, &r.Description, &r.Notes, &r.Amount,
			&r.MainAmount, &r.Balance, &r.SplitCount, &others, &r.CounterpartID, &r.Untagged,
			&r.PayeeID, &r.PayeeName, &r.ReconcileState, &r.ReconcileDate,
			&r.InstallmentPlanID, &r.InstallmentNo, &r.InstallmentCount, &r.ScheduleID, &r.ScheduleName); err != nil {
			return nil, 0, fmt.Errorf("scan register: %w", err)
		}
		if t.Valid {
			s := t.String
			r.Time = &s
		}
		if others > 1 {
			r.Multiple = true
			r.CounterpartID = 0
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()

	// Counterpart names are resolved for the page only.
	names := map[int64]string{}
	for i := range out {
		id := out[i].CounterpartID
		if id == 0 {
			continue
		}
		n, ok := names[id]
		if !ok {
			var err error
			if n, err = AccountPath(ctx, q, id); err != nil {
				return nil, 0, err
			}
			names[id] = n
		}
		out[i].CounterpartName = n
	}
	return out, total, nil
}

// registerCTE builds the account's per-transaction net amount and the running balance over the
// full history (ascending is the exact reverse of the register's descending order). Parameter ?1
// is the account id.
const registerCTE = `
WITH net AS (
	SELECT t.id, t.date, t.time, t.description, t.notes, t.payee_id,
	       SUM(s.quantity) AS amt, COALESCE(SUM(s.amount), 0) AS main_amt
	FROM splits s JOIN transactions t ON t.id = s.transaction_id
	WHERE s.account_id = ?1 AND t.status = 'posted' AND s.quantity IS NOT NULL
	GROUP BY t.id
),
run AS (
	SELECT id, date, time, description, notes, payee_id, amt, main_amt,
	       SUM(amt) OVER (ORDER BY date, time, id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS balance
	FROM net
)`

func registerWhere(f RegisterFilter) (string, []any) {
	var conds []string
	var args []any
	if f.DateFrom != nil {
		conds = append(conds, "r.date >= ?")
		args = append(args, *f.DateFrom)
	}
	if f.DateTo != nil {
		conds = append(conds, "r.date <= ?")
		args = append(args, *f.DateTo)
	}
	if f.AmountMin != nil {
		conds = append(conds, "ABS(r.amt) >= ?")
		args = append(args, *f.AmountMin)
	}
	if f.AmountMax != nil {
		conds = append(conds, "ABS(r.amt) <= ?")
		args = append(args, *f.AmountMax)
	}
	if f.TagID != nil {
		conds = append(conds, `r.id IN (
			SELECT x.transaction_id FROM splits x JOIN split_tags st ON st.split_id = x.id
			WHERE st.tag_id IN (
				WITH RECURSIVE sub(id) AS (
					SELECT id FROM tags WHERE id = ?
					UNION ALL
					SELECT t.id FROM tags t JOIN sub ON t.parent_id = sub.id
				) SELECT id FROM sub))`)
		args = append(args, *f.TagID)
	}
	if f.PayeeID != nil {
		conds = append(conds, "r.payee_id = ?")
		args = append(args, *f.PayeeID)
	}
	if f.Untagged {
		conds = append(conds, `EXISTS (SELECT 1 FROM splits x WHERE x.transaction_id = r.id AND `+untaggedSplit+`)`)
	}
	if f.Reconcile != "" {
		conds = append(conds, reconcileStateExpr+" = ?")
		args = append(args, f.Reconcile)
	}
	if f.ImportBatchID != nil {
		// A linked or matched transaction keeps the batch that created it (or none), so it is found
		// through the line.
		conds = append(conds, `r.id IN (SELECT x.id FROM transactions x WHERE x.import_batch_id = ?
			UNION SELECT l.transaction_id FROM import_lines l WHERE l.batch_id = ? AND l.outcome IN ('created', 'matched'))`)
		args = append(args, *f.ImportBatchID, *f.ImportBatchID)
	}
	if f.InstallmentPlanID != nil {
		conds = append(conds, "r.id IN (SELECT x.id FROM transactions x WHERE x.installment_plan_id = ?)")
		args = append(args, *f.InstallmentPlanID)
	}
	if f.ScheduleID != nil {
		conds = append(conds, "r.id IN (SELECT x.id FROM transactions x WHERE x.schedule_id = ?)")
		args = append(args, *f.ScheduleID)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// matchingTextIDs returns, in register order (newest first), the ids of the rows passing the SQL
// filter whose description or notes contain the already-folded text.
func matchingTextIDs(ctx context.Context, q Querier, accountID int64, where string, args []any, text string) ([]int64, error) {
	rows, err := q.QueryContext(ctx, registerCTE+`
		SELECT r.id, r.description, r.notes FROM run r `+where+`
		ORDER BY r.date DESC, r.time DESC, r.id DESC`, append([]any{accountID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("filter register text: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var (
			id          int64
			desc, notes string
		)
		if err := rows.Scan(&id, &desc, &notes); err != nil {
			return nil, err
		}
		if strings.Contains(textfold.Fold(desc), text) || strings.Contains(textfold.Fold(notes), text) {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// AccountPath returns the account's display path: names from the top joined with " > ",
// leaving out the placeholder root (Assets, Liabilities, Equity) but keeping Income and Expenses.
func AccountPath(ctx context.Context, q Querier, id int64) (string, error) {
	var path string
	err := q.QueryRowContext(ctx, `
		WITH RECURSIVE up(id, parent_id, name, placeholder, depth) AS (
			SELECT id, parent_id, name, placeholder, 0 FROM accounts WHERE id = ?
			UNION ALL
			SELECT a.id, a.parent_id, a.name, a.placeholder, up.depth + 1
			FROM accounts a JOIN up ON a.id = up.parent_id
		)
		SELECT COALESCE(group_concat(name, ' > '), '') FROM (
			SELECT name FROM up
			WHERE NOT (parent_id IS NULL AND placeholder = 1 AND depth > 0)
			ORDER BY depth DESC
		)`, id).Scan(&path)
	if err != nil {
		return "", fmt.Errorf("account path: %w", err)
	}
	return path, nil
}

type UpcomingRow struct {
	TransactionID int64
	Date          string
	Description   string
	PayeeName     string
	// Amount is the raw amount of the account's split (debit positive); nil while it is unknown.
	Amount    *int64
	Estimated bool
	// InstallmentPlanID, InstallmentNo and InstallmentCount tie it to an installment plan.
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	// ScheduleID is the scheduled transaction it comes from (0 for none).
	ScheduleID int64
}

// ListUpcoming returns the forecast transactions touching the account, oldest first. They never
// take part in balances; the register shows them apart.
func ListUpcoming(ctx context.Context, q Querier, accountID int64) ([]UpcomingRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.date, t.description, COALESCE(p.name, ''), s.quantity, s.amount_estimated,
		       COALESCE(t.installment_plan_id, 0), COALESCE(t.installment_no, 0), COALESCE(ip.count, 0), COALESCE(t.schedule_id, 0)
		FROM splits s
		JOIN transactions t ON t.id = s.transaction_id
		LEFT JOIN payees p ON p.id = t.payee_id
		LEFT JOIN installment_plans ip ON ip.id = t.installment_plan_id
		WHERE s.account_id = ? AND t.status = 'forecast'
		ORDER BY t.date, t.id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list upcoming: %w", err)
	}
	defer rows.Close()
	var out []UpcomingRow
	for rows.Next() {
		var (
			r   UpcomingRow
			amt sql.NullInt64
		)
		if err := rows.Scan(&r.TransactionID, &r.Date, &r.Description, &r.PayeeName, &amt, &r.Estimated,
			&r.InstallmentPlanID, &r.InstallmentNo, &r.InstallmentCount, &r.ScheduleID); err != nil {
			return nil, fmt.Errorf("list upcoming: %w", err)
		}
		if amt.Valid {
			r.Amount = &amt.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
