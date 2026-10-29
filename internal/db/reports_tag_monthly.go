package db

import (
	"context"
	"fmt"
)

// ReportTagMonthRow is the figure of the splits carrying exactly one tag (descendants excluded) in
// one calendar month. TagID 0 stands for the splits with no tag at all.
type ReportTagMonthRow struct {
	TagID  int64
	Month  string // YYYY-MM
	Amount int64
	Count  int
}

// ReportByTagMonthly sums the scope per tag and calendar month in one grouped query. A split with
// tags in two trees shows up under both; within a tree it carries one tag, so rolling rows up a
// tree never double counts. The splits without tags come out under TagID 0. Pairs without splits
// are absent.
func ReportByTagMonthly(ctx context.Context, q Querier, s ReportScope) ([]ReportTagMonthRow, error) {
	with, where, args := s.build("", nil)
	rows, err := q.QueryContext(ctx, with+` SELECT COALESCE(st.tag_id, 0), substr(t.date, 1, 7), SUM(`+s.sign()+` * x.amount), COUNT(*)`+
		reportFrom+` LEFT JOIN split_tags st ON st.split_id = x.id WHERE `+where+
		` GROUP BY COALESCE(st.tag_id, 0), substr(t.date, 1, 7) ORDER BY 1, 2`, args...)
	if err != nil {
		return nil, fmt.Errorf("report by tag and month: %w", err)
	}
	defer rows.Close()
	var out []ReportTagMonthRow
	for rows.Next() {
		var r ReportTagMonthRow
		if err := rows.Scan(&r.TagID, &r.Month, &r.Amount, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
