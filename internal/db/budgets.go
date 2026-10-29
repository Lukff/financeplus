package db

import (
	"context"
	"fmt"
)

// Budget is a monthly ceiling for a tag. Month is "" for the default (every month) or "YYYY-MM"
// for an exception. AccountIDs is empty when the budget counts every account.
type Budget struct {
	ID         int64
	Month      string
	TagID      int64
	Amount     int64
	AccountIDs []int64
}

// ListBudgets returns every budget (default and exceptions) with its accounts, ordered by id.
func ListBudgets(ctx context.Context, q Querier) ([]Budget, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, COALESCE(month, ''), tag_id, amount FROM budgets ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	var out []Budget
	byID := map[int64]int{}
	for rows.Next() {
		var b Budget
		if err := rows.Scan(&b.ID, &b.Month, &b.TagID, &b.Amount); err != nil {
			rows.Close()
			return nil, err
		}
		b.AccountIDs = []int64{}
		byID[b.ID] = len(out)
		out = append(out, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	arows, err := q.QueryContext(ctx, `SELECT budget_id, account_id FROM budget_accounts ORDER BY budget_id, account_id`)
	if err != nil {
		return nil, fmt.Errorf("list budget accounts: %w", err)
	}
	defer arows.Close()
	for arows.Next() {
		var bid, aid int64
		if err := arows.Scan(&bid, &aid); err != nil {
			return nil, err
		}
		if i, ok := byID[bid]; ok {
			out[i].AccountIDs = append(out[i].AccountIDs, aid)
		}
	}
	return out, arows.Err()
}

// GetBudget returns one budget, or sql.ErrNoRows.
func GetBudget(ctx context.Context, q Querier, id int64) (Budget, error) {
	var b Budget
	err := q.QueryRowContext(ctx, `SELECT id, COALESCE(month, ''), tag_id, amount FROM budgets WHERE id = ?`, id).
		Scan(&b.ID, &b.Month, &b.TagID, &b.Amount)
	if err != nil {
		return Budget{}, err
	}
	b.AccountIDs = []int64{}
	rows, err := q.QueryContext(ctx, `SELECT account_id FROM budget_accounts WHERE budget_id = ? ORDER BY account_id`, id)
	if err != nil {
		return Budget{}, fmt.Errorf("budget accounts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a int64
		if err := rows.Scan(&a); err != nil {
			return Budget{}, err
		}
		b.AccountIDs = append(b.AccountIDs, a)
	}
	return b, rows.Err()
}

// InsertBudget adds a budget with its accounts and returns its id.
func InsertBudget(ctx context.Context, e Execer, b Budget) (int64, error) {
	var month any
	if b.Month != "" {
		month = b.Month
	}
	res, err := e.ExecContext(ctx, `INSERT INTO budgets (month, tag_id, amount) VALUES (?, ?, ?)`, month, b.TagID, b.Amount)
	if err != nil {
		return 0, fmt.Errorf("insert budget: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, ReplaceBudgetAccounts(ctx, e, id, b.AccountIDs)
}

// UpdateBudget changes the tag and amount of a budget (the month scope stays) and touches updated_at.
func UpdateBudget(ctx context.Context, e Execer, id, tagID, amount int64) error {
	_, err := e.ExecContext(ctx,
		`UPDATE budgets SET tag_id = ?, amount = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`,
		tagID, amount, id)
	if err != nil {
		return fmt.Errorf("update budget: %w", err)
	}
	return nil
}

// ReplaceBudgetAccounts makes accountIDs the only accounts of a budget.
func ReplaceBudgetAccounts(ctx context.Context, e Execer, budgetID int64, accountIDs []int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM budget_accounts WHERE budget_id = ?`, budgetID); err != nil {
		return fmt.Errorf("clear budget accounts: %w", err)
	}
	for _, a := range accountIDs {
		if _, err := e.ExecContext(ctx, `INSERT INTO budget_accounts (budget_id, account_id) VALUES (?, ?)`, budgetID, a); err != nil {
			return fmt.Errorf("insert budget account: %w", err)
		}
	}
	return nil
}

// DeleteBudget removes a budget; its accounts go with it.
func DeleteBudget(ctx context.Context, e Execer, id int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM budgets WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete budget: %w", err)
	}
	return nil
}

// CountBudgetsOfTag is how many budgets (default and exceptions) use a tag.
func CountBudgetsOfTag(ctx context.Context, q Querier, tagID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM budgets WHERE tag_id = ?`, tagID).Scan(&n)
	return n, err
}

// CountBudgetsOfAccount is how many budgets are narrowed to an account.
func CountBudgetsOfAccount(ctx context.Context, q Querier, accountID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM budget_accounts WHERE account_id = ?`, accountID).Scan(&n)
	return n, err
}
