package bookkeeping

import (
	"context"
	"fmt"

	"financeplus/internal/db"
)

// Integrity issue codes (stable; they double as i18n keys when shown).
const (
	IssueUnbalanced          = "unbalanced_transaction"
	IssueTooFewSplits        = "too_few_splits"
	IssueSplitOnPlaceholder  = "split_on_placeholder"
	IssuePostedWithoutAmount = "posted_split_without_amount"
	IssueOrphanSplit         = "orphan_split"
	IssueOrphanSplitTag      = "orphan_split_tag"
	IssueOrphanAccount       = "orphan_account"
	IssueOrphanTag           = "orphan_tag"
	IssueOrphanPayee         = "orphan_payee"
)

// Issue is one integrity problem: what is wrong and the id of the row to look at.
type Issue struct {
	Code string
	ID   int64
}

func (i Issue) String() string { return fmt.Sprintf("%s(%d)", i.Code, i.ID) }

var integrityChecks = []struct {
	code  string
	query string // returns one id per offending row
}{
	{IssueUnbalanced, `
		SELECT transaction_id FROM splits
		GROUP BY transaction_id
		HAVING COUNT(amount) = COUNT(*) AND SUM(amount) <> 0`},
	{IssueTooFewSplits, `
		SELECT t.id FROM transactions t LEFT JOIN splits s ON s.transaction_id = t.id
		GROUP BY t.id HAVING COUNT(s.id) < 2`},
	{IssueSplitOnPlaceholder, `
		SELECT s.id FROM splits s JOIN accounts a ON a.id = s.account_id WHERE a.placeholder = 1`},
	{IssuePostedWithoutAmount, `
		SELECT s.id FROM splits s JOIN transactions t ON t.id = s.transaction_id
		WHERE t.status = 'posted' AND s.amount IS NULL`},
	{IssueOrphanSplit, `
		SELECT id FROM splits
		WHERE transaction_id NOT IN (SELECT id FROM transactions)
		   OR account_id NOT IN (SELECT id FROM accounts)`},
	{IssueOrphanSplitTag, `
		SELECT rowid FROM split_tags
		WHERE split_id NOT IN (SELECT id FROM splits) OR tag_id NOT IN (SELECT id FROM tags)`},
	{IssueOrphanAccount, `
		SELECT id FROM accounts WHERE parent_id IS NOT NULL AND parent_id NOT IN (SELECT id FROM accounts)`},
	{IssueOrphanTag, `
		SELECT id FROM tags
		WHERE group_id NOT IN (SELECT id FROM tag_groups)
		   OR (parent_id IS NOT NULL AND parent_id NOT IN (SELECT id FROM tags))`},
	{IssueOrphanPayee, `
		SELECT id FROM transactions WHERE payee_id IS NOT NULL AND payee_id NOT IN (SELECT id FROM payees)`},
}

// CheckIntegrity looks for rows that break the ledger's invariants: unbalanced transactions,
// splits on placeholder accounts, posted splits without an amount, and orphan rows. An empty
// result means the ledger is sound. It runs in tests, after imports and before sync push.
func CheckIntegrity(ctx context.Context, q db.Querier) ([]Issue, error) {
	var issues []Issue
	for _, c := range integrityChecks {
		rows, err := q.QueryContext(ctx, c.query)
		if err != nil {
			return nil, fmt.Errorf("integrity check %s: %w", c.code, err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, fmt.Errorf("integrity check %s: %w", c.code, err)
			}
			issues = append(issues, Issue{Code: c.code, ID: id})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("integrity check %s: %w", c.code, err)
		}
	}
	return issues, nil
}
