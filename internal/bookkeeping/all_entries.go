package bookkeeping

import (
	"context"
	"sort"

	"financeplus/internal/db"
)

type AllEntriesQuery struct {
	Filter db.AllEntriesFilter
	Limit  int // 1..MaxRegisterPageSize
	Offset int
}

// AllEntry is a posted transaction of the all-accounts list. See db.AllEntryRow for the sign rule.
type AllEntry struct {
	TransactionID int64
	Date          string
	Time          *string
	Description   string
	Notes         string
	PayeeID       int64 // 0 when there is none
	PayeeName     string
	Tags          []TagInfo
	Untagged      bool
	// AccountIDs and AccountNames are the real accounts touched, money out first.
	AccountIDs        []int64
	AccountNames      []string
	Amount            int64
	Transfer          bool
	InstallmentPlanID int64
	InstallmentNo     int
	InstallmentCount  int
	ScheduleID        int64
	ScheduleName      string
}

type AllEntriesPage struct {
	Entries []AllEntry
	Total   int
	// Sum is the Amount of every matching non-transfer entry, not only the page.
	Sum int64
}

// AllEntries lists the posted transactions across every account, newest first.
func AllEntries(ctx context.Context, q db.Querier, aq AllEntriesQuery) (AllEntriesPage, error) {
	if aq.Limit < 1 || aq.Limit > MaxRegisterPageSize || aq.Offset < 0 {
		return AllEntriesPage{}, ErrInvalidRegisterPage.With("limit", aq.Limit, "offset", aq.Offset)
	}
	rows, total, sum, err := db.ListAllEntries(ctx, q, aq.Filter, aq.Limit, aq.Offset)
	if err != nil {
		return AllEntriesPage{}, err
	}
	idx, err := LoadTagIndex(ctx, q)
	if err != nil {
		return AllEntriesPage{}, err
	}
	names := map[int64]string{}
	page := AllEntriesPage{Total: total, Sum: sum, Entries: make([]AllEntry, 0, len(rows))}
	for _, r := range rows {
		e := AllEntry{
			TransactionID: r.TransactionID, Date: r.Date, Time: r.Time, Description: r.Description, Notes: r.Notes,
			PayeeID: r.PayeeID, PayeeName: r.PayeeName, Untagged: r.Untagged, Amount: r.Amount, Transfer: r.Transfer,
			InstallmentPlanID: r.InstallmentPlanID, InstallmentNo: r.InstallmentNo, InstallmentCount: r.InstallmentCount,
			ScheduleID: r.ScheduleID, ScheduleName: r.ScheduleName,
		}
		for _, a := range r.Accounts {
			n, ok := names[a.ID]
			if !ok {
				// The list names real accounts only, so the account's own name is enough (no group path).
				acc, err := db.GetAccount(ctx, q, a.ID)
				if err != nil {
					return AllEntriesPage{}, err
				}
				n = acc.Name
				names[a.ID] = n
			}
			e.AccountIDs = append(e.AccountIDs, a.ID)
			e.AccountNames = append(e.AccountNames, n)
		}
		for _, id := range r.TagIDs {
			if info, ok := idx.Get(id); ok {
				e.Tags = append(e.Tags, info)
			}
		}
		sort.Slice(e.Tags, func(i, j int) bool { return e.Tags[i].Path < e.Tags[j].Path })
		page.Entries = append(page.Entries, e)
	}
	return page, nil
}
