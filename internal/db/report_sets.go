package db

import (
	"context"
	"fmt"
)

// ReportFilterSet is a saved filter of a report tab. Period is "" when none is stored.
type ReportFilterSet struct {
	ID         int64
	Tab        string
	Name       string
	Period     string
	IsDefault  bool
	TagIDs     []int64
	AccountIDs []int64
}

// ListReportFilterSets returns the sets of a tab (all tabs when tab is "") with their tags and
// accounts, ordered by id. Callers sort for display.
func ListReportFilterSets(ctx context.Context, q Querier, tab string) ([]ReportFilterSet, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, tab, name, COALESCE(period, ''), is_default FROM report_filter_sets
		WHERE ? = '' OR tab = ? ORDER BY id`, tab, tab)
	if err != nil {
		return nil, fmt.Errorf("list report filter sets: %w", err)
	}
	var out []ReportFilterSet
	for rows.Next() {
		var s ReportFilterSet
		var def int
		if err := rows.Scan(&s.ID, &s.Tab, &s.Name, &s.Period, &def); err != nil {
			rows.Close()
			return nil, err
		}
		s.IsDefault = def == 1
		out = append(out, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].TagIDs, err = setMembers(ctx, q, "report_filter_set_tags", "tag_id", out[i].ID); err != nil {
			return nil, err
		}
		if out[i].AccountIDs, err = setMembers(ctx, q, "report_filter_set_accounts", "account_id", out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetReportFilterSet returns one set, or sql.ErrNoRows.
func GetReportFilterSet(ctx context.Context, q Querier, id int64) (ReportFilterSet, error) {
	var s ReportFilterSet
	var def int
	err := q.QueryRowContext(ctx,
		`SELECT id, tab, name, COALESCE(period, ''), is_default FROM report_filter_sets WHERE id = ?`, id).
		Scan(&s.ID, &s.Tab, &s.Name, &s.Period, &def)
	if err != nil {
		return ReportFilterSet{}, err
	}
	s.IsDefault = def == 1
	if s.TagIDs, err = setMembers(ctx, q, "report_filter_set_tags", "tag_id", id); err != nil {
		return ReportFilterSet{}, err
	}
	s.AccountIDs, err = setMembers(ctx, q, "report_filter_set_accounts", "account_id", id)
	return s, err
}

func setMembers(ctx context.Context, q Querier, table, column string, setID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE set_id = ? ORDER BY %s`, column, table, column), setID)
	if err != nil {
		return nil, fmt.Errorf("report filter set members: %w", err)
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// InsertReportFilterSet adds a set (not the default) with its members and returns its id.
func InsertReportFilterSet(ctx context.Context, e Execer, s ReportFilterSet) (int64, error) {
	var period any
	if s.Period != "" {
		period = s.Period
	}
	res, err := e.ExecContext(ctx, `INSERT INTO report_filter_sets (tab, name, period) VALUES (?, ?, ?)`, s.Tab, s.Name, period)
	if err != nil {
		return 0, fmt.Errorf("insert report filter set: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, ReplaceReportFilterSetMembers(ctx, e, id, s.TagIDs, s.AccountIDs)
}

// ReplaceReportFilterSetMembers makes tagIDs and accountIDs the only members of a set.
func ReplaceReportFilterSetMembers(ctx context.Context, e Execer, setID int64, tagIDs, accountIDs []int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM report_filter_set_tags WHERE set_id = ?`, setID); err != nil {
		return fmt.Errorf("clear report filter set tags: %w", err)
	}
	if _, err := e.ExecContext(ctx, `DELETE FROM report_filter_set_accounts WHERE set_id = ?`, setID); err != nil {
		return fmt.Errorf("clear report filter set accounts: %w", err)
	}
	for _, id := range tagIDs {
		if _, err := e.ExecContext(ctx, `INSERT INTO report_filter_set_tags (set_id, tag_id) VALUES (?, ?)`, setID, id); err != nil {
			return fmt.Errorf("insert report filter set tag: %w", err)
		}
	}
	for _, id := range accountIDs {
		if _, err := e.ExecContext(ctx, `INSERT INTO report_filter_set_accounts (set_id, account_id) VALUES (?, ?)`, setID, id); err != nil {
			return fmt.Errorf("insert report filter set account: %w", err)
		}
	}
	return nil
}

// UpdateReportFilterSetPeriod sets the stored period ("" clears it) and touches updated_at.
func UpdateReportFilterSetPeriod(ctx context.Context, e Execer, id int64, period string) error {
	var p any
	if period != "" {
		p = period
	}
	_, err := e.ExecContext(ctx,
		`UPDATE report_filter_sets SET period = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, p, id)
	if err != nil {
		return fmt.Errorf("update report filter set period: %w", err)
	}
	return nil
}

// RenameReportFilterSet changes the name of a set.
func RenameReportFilterSet(ctx context.Context, e Execer, id int64, name string) error {
	_, err := e.ExecContext(ctx,
		`UPDATE report_filter_sets SET name = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?`, name, id)
	if err != nil {
		return fmt.Errorf("rename report filter set: %w", err)
	}
	return nil
}

// ClearReportFilterSetDefault unmarks the default of a tab.
func ClearReportFilterSetDefault(ctx context.Context, e Execer, tab string) error {
	_, err := e.ExecContext(ctx, `UPDATE report_filter_sets SET is_default = 0 WHERE tab = ? AND is_default = 1`, tab)
	if err != nil {
		return fmt.Errorf("clear report filter set default: %w", err)
	}
	return nil
}

// MarkReportFilterSetDefault marks a set as the default of its tab; clear the old one first.
func MarkReportFilterSetDefault(ctx context.Context, e Execer, id int64) error {
	_, err := e.ExecContext(ctx, `UPDATE report_filter_sets SET is_default = 1 WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("mark report filter set default: %w", err)
	}
	return nil
}

// DeleteReportFilterSet removes a set; its members go with it.
func DeleteReportFilterSet(ctx context.Context, e Execer, id int64) error {
	_, err := e.ExecContext(ctx, `DELETE FROM report_filter_sets WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete report filter set: %w", err)
	}
	return nil
}

// CountReportFilterSetsOfTag is how many saved sets use a tag.
func CountReportFilterSetsOfTag(ctx context.Context, q Querier, tagID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM report_filter_set_tags WHERE tag_id = ?`, tagID).Scan(&n)
	return n, err
}

// CountReportFilterSetsOfAccount is how many saved sets use an account.
func CountReportFilterSetsOfAccount(ctx context.Context, q Querier, accountID int64) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM report_filter_set_accounts WHERE account_id = ?`, accountID).Scan(&n)
	return n, err
}
