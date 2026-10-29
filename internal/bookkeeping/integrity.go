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
	IssueOrphanImportBatch   = "orphan_import_batch"
	IssueOrphanImportLine    = "orphan_import_line"
	// A split carrying two or more tags of one tree (same root ancestor); the id is the split.
	IssueSplitTagsSameTree = "split_tags_same_tree"
	// A saved report filter with a tag or an account that no longer exists (the id is the set).
	IssueOrphanFilterSetMember = "orphan_filter_set_member"
	// Two or more defaults for one report tab (the id is the first set of the extra ones).
	IssueFilterSetTwoDefaults = "filter_set_two_defaults"
	// A budget on a missing tag (the id is the budget).
	IssueBudgetOrphanTag = "budget_orphan_tag"
	// A budget_accounts row pointing at a missing budget or account (the id is the budget).
	IssueOrphanBudgetAccount = "orphan_budget_account"
	// Two budgets of one tag and month value with overlapping account sets (the id is the first).
	IssueBudgetOverlap = "budget_overlap"
	// A transaction still created by an import batch that was undone.
	IssueUndoneImportTransaction = "undone_import_transaction"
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
		WHERE parent_id IS NOT NULL AND parent_id NOT IN (SELECT id FROM tags)`},
	{IssueSplitTagsSameTree, `
		WITH RECURSIVE tree (tag_id, root_id) AS (
			SELECT id, id FROM tags WHERE parent_id IS NULL
			UNION ALL
			SELECT t.id, tree.root_id FROM tags t JOIN tree ON t.parent_id = tree.tag_id
		)
		SELECT DISTINCT st.split_id FROM split_tags st JOIN tree ON tree.tag_id = st.tag_id
		GROUP BY st.split_id, tree.root_id HAVING COUNT(*) > 1`},
	{IssueOrphanPayee, `
		SELECT id FROM transactions WHERE payee_id IS NOT NULL AND payee_id NOT IN (SELECT id FROM payees)`},
	{IssueOrphanImportBatch, `
		SELECT id FROM transactions
		WHERE import_batch_id IS NOT NULL AND import_batch_id NOT IN (SELECT id FROM import_batches)`},
	{IssueOrphanImportLine, `
		SELECT id FROM import_lines
		WHERE batch_id NOT IN (SELECT id FROM import_batches)
		   OR (transaction_id IS NOT NULL AND transaction_id NOT IN (SELECT id FROM transactions))`},
	{IssueOrphanFilterSetMember, `
		SELECT DISTINCT set_id FROM report_filter_set_tags
		WHERE tag_id NOT IN (SELECT id FROM tags) OR set_id NOT IN (SELECT id FROM report_filter_sets)
		UNION
		SELECT DISTINCT set_id FROM report_filter_set_accounts
		WHERE account_id NOT IN (SELECT id FROM accounts) OR set_id NOT IN (SELECT id FROM report_filter_sets)`},
	{IssueFilterSetTwoDefaults, `
		SELECT MIN(id) FROM report_filter_sets WHERE is_default = 1 GROUP BY tab HAVING COUNT(*) > 1`},
	{IssueBudgetOrphanTag, `
		SELECT id FROM budgets WHERE tag_id NOT IN (SELECT id FROM tags)`},
	{IssueOrphanBudgetAccount, `
		SELECT DISTINCT budget_id FROM budget_accounts
		WHERE budget_id NOT IN (SELECT id FROM budgets) OR account_id NOT IN (SELECT id FROM accounts)`},
	{IssueBudgetOverlap, `
		SELECT DISTINCT a.id FROM budgets a
		JOIN budgets b ON b.id > a.id AND b.tag_id = a.tag_id AND COALESCE(b.month, '') = COALESCE(a.month, '')
		WHERE NOT EXISTS (SELECT 1 FROM budget_accounts WHERE budget_id = a.id)
		   OR NOT EXISTS (SELECT 1 FROM budget_accounts WHERE budget_id = b.id)
		   OR EXISTS (SELECT 1 FROM budget_accounts x JOIN budget_accounts y ON y.account_id = x.account_id
		              WHERE x.budget_id = a.id AND y.budget_id = b.id)`},
	{IssueUndoneImportTransaction, `
		SELECT t.id FROM transactions t JOIN import_batches b ON b.id = t.import_batch_id
		WHERE b.undone_at IS NOT NULL`},
}

// CheckIntegrity looks for rows that break the ledger's invariants: unbalanced transactions,
// splits on placeholder accounts, posted splits without an amount, splits with two tags of one
// tree, and orphan rows. An empty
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
