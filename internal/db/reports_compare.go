package db

import (
	"context"
	"fmt"
)

// ReportPairRow is the figure of the splits that sit under both tag A and tag B (each with its
// descendants), with A < B.
type ReportPairRow struct {
	TagA, TagB int64
	Amount     int64
	Count      int
}

// ReportCompareTags computes, in three grouped queries over one shared selection, everything the
// tag comparison needs: the per-tag month series (each tag with its descendants), the figure of
// every pair of tags that share at least one split, and the distinct total of the splits under at
// least one of tagIDs. The scope's own TagIDs and IncludeUntagged must be empty (the selection is
// tagIDs). A split counts once per tag, once per pair and once in the total.
func ReportCompareTags(ctx context.Context, q Querier, s ReportScope, tagIDs []int64) (series []ReportTagMonthRow, pairs []ReportPairRow, total int64, count int, err error) {
	_, where, _ := s.build("", nil)
	marks, selArgs := idArgs(tagIDs)
	cte := `sel(root, id) AS (SELECT id, id FROM tags WHERE id IN (` + marks + `)
			UNION SELECT sel.root, c.id FROM tags c JOIN sel ON c.parent_id = sel.id),
		m(root, sid, month, amt) AS (SELECT DISTINCT sel.root, x.id, substr(t.date, 1, 7), ` + s.sign() + ` * x.amount` +
		reportFrom + ` JOIN split_tags st ON st.split_id = x.id JOIN sel ON sel.id = st.tag_id WHERE ` + where + `)`
	// build appends the From/To/type arguments of the WHERE after the CTE arguments, which is
	// exactly where m's own WHERE placeholders sit in the statement.
	with, _, args := s.build(cte, selArgs)

	rows, err := q.QueryContext(ctx, with+` SELECT root, month, SUM(amt), COUNT(*) FROM m GROUP BY root, month ORDER BY 1, 2`, args...)
	if err != nil {
		return nil, nil, 0, 0, fmt.Errorf("report compare series: %w", err)
	}
	for rows.Next() {
		var r ReportTagMonthRow
		if err = rows.Scan(&r.TagID, &r.Month, &r.Amount, &r.Count); err != nil {
			rows.Close()
			return nil, nil, 0, 0, err
		}
		series = append(series, r)
	}
	if err = rows.Close(); err != nil {
		return nil, nil, 0, 0, err
	}
	if err = rows.Err(); err != nil {
		return nil, nil, 0, 0, err
	}

	prows, err := q.QueryContext(ctx, with+` SELECT a.root, b.root, SUM(a.amt), COUNT(*) FROM m a JOIN m b ON a.sid = b.sid AND a.root < b.root
		GROUP BY a.root, b.root ORDER BY 1, 2`, args...)
	if err != nil {
		return nil, nil, 0, 0, fmt.Errorf("report compare pairs: %w", err)
	}
	for prows.Next() {
		var r ReportPairRow
		if err = prows.Scan(&r.TagA, &r.TagB, &r.Amount, &r.Count); err != nil {
			prows.Close()
			return nil, nil, 0, 0, err
		}
		pairs = append(pairs, r)
	}
	if err = prows.Close(); err != nil {
		return nil, nil, 0, 0, err
	}
	if err = prows.Err(); err != nil {
		return nil, nil, 0, 0, err
	}

	err = q.QueryRowContext(ctx, with+` SELECT COALESCE(SUM(amt), 0), COUNT(*) FROM (SELECT DISTINCT sid, amt FROM m)`, args...).Scan(&total, &count)
	if err != nil {
		return nil, nil, 0, 0, fmt.Errorf("report compare total: %w", err)
	}
	return series, pairs, total, count, nil
}
