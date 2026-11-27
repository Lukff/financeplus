package bookkeeping

import (
	"context"
	"database/sql"
	"errors"

	"financeplus/internal/db"
)

// A one-off forecast is a forecast transaction with neither a schedule nor an installment plan:
// something planned to happen once. It is written from the entry form (EntryInput.Forecast) and
// takes the same actions as a schedule's occurrence (realize, update, skip, delete).

// forecastOrigin returns where a forecast comes from, or ErrForecastNotFound for anything that is
// not the occurrence of a schedule or a one-off forecast (installments have their own actions).
func forecastOrigin(ctx context.Context, q db.Querier, id int64) (db.ForecastOrigin, error) {
	o, err := db.TransactionOrigin(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (!o.Forecast || o.ScheduleID == 0 && o.PlanID != 0) {
		return db.ForecastOrigin{}, ErrForecastNotFound.With("transaction_id", id)
	}
	return o, err
}

// entryKindOf tells a two-split transaction's kind from its accounts: an Expenses split makes it an
// expense, an Income split an income, two real accounts a transfer.
func entryKindOf(ctx context.Context, q db.Querier, splits []db.SplitRecord) (EntryKind, error) {
	kind := EntryTransfer
	for _, s := range splits {
		a, err := db.GetAccount(ctx, q, s.AccountID)
		if err != nil {
			return "", err
		}
		switch a.Type {
		case TypeExpense:
			return EntryExpense, nil
		case TypeIncome:
			kind = EntryIncome
		}
	}
	return kind, nil
}

// forecastKind is the kind of a forecast: its schedule's, or the one its accounts say.
func forecastKind(ctx context.Context, tx *sql.Tx, o db.ForecastOrigin, id int64) (EntryKind, error) {
	if o.ScheduleID != 0 {
		s, err := loadSchedule(ctx, tx, o.ScheduleID)
		return EntryKind(s.Kind), err
	}
	splits, err := db.ListTransactionSplits(ctx, tx, id)
	if err != nil {
		return "", err
	}
	return entryKindOf(ctx, tx, splits)
}

// updateOneOff rewrites a one-off forecast from the entry form. With in.Forecast off it is posted
// (the planned thing happened). The occurrences of a schedule are edited through UpdateOccurrence.
func updateOneOff(ctx context.Context, tx *sql.Tx, id int64, in EntryInput) error {
	o, err := forecastOrigin(ctx, tx, id)
	if err != nil {
		return err
	}
	splits, err := db.ListTransactionSplits(ctx, tx, id)
	if err != nil {
		return err
	}
	if o.ScheduleID != 0 || len(splits) != 2 {
		return ErrNotSimpleEntry.With("transaction_id", id, "splits", len(splits))
	}
	// The entry form writes the debit (To) first; with both amounts known the sign decides.
	debit, credit := splits[0], splits[1]
	if debit.Amount != nil && credit.Amount != nil && *debit.Amount < *credit.Amount {
		debit, credit = credit, debit
	}
	txIn, to, from, err := buildEntry(ctx, tx, in, debit.AccountID, credit.AccountID)
	if err != nil {
		return err
	}
	if err := checkAccounts(ctx, tx, txIn.Splits); err != nil {
		return err
	}
	var rows []int64
	if in.TagIDs != nil {
		if rows, err = entryTagIDs(ctx, tx, in.Kind, in.TagIDs); err != nil {
			return err
		}
	}
	if err := db.UpdateTransactionHeader(ctx, tx, id, db.TransactionRow{
		Date: txIn.Date, Time: txIn.Time, Description: txIn.Description, Notes: txIn.Notes,
	}); err != nil {
		return err
	}
	if in.Payee != nil {
		payeeID, err := resolvePayee(ctx, tx, *in.Payee)
		if err != nil {
			return err
		}
		if err := db.SetTransactionPayee(ctx, tx, id, payeeID); err != nil {
			return err
		}
	}
	d, c := txIn.Splits[0], txIn.Splits[1]
	if err := db.UpdateForecastSplit(ctx, tx, debit.ID, to, d.Amount, d.Quantity, d.Estimated); err != nil {
		return err
	}
	if err := db.UpdateForecastSplit(ctx, tx, credit.ID, from, c.Amount, c.Quantity, c.Estimated); err != nil {
		return err
	}
	if !in.Forecast {
		if err := db.SetTransactionStatusAndDate(ctx, tx, id, StatusPosted, txIn.Date); err != nil {
			return err
		}
	}
	return replaceEntryTags(ctx, tx, in, rows, debit.ID, credit.ID)
}

// OneOffList is the one-off forecasts of the Avulsos tab with their tags and, for a tag filter,
// the totals of what is planned and what was already posted with that tag.
type OneOffList struct {
	Items []db.OneOffForecast
	Tags  map[int64][]TagInfo
	// Planned is the net of the listed forecasts (expenses positive, incomes negative; transfers
	// and unknown amounts count as zero); Unknown counts those without an amount.
	Planned int64
	Unknown int
	// Posted and PostedCount are the posted entries with the tag (zero without a filter).
	Posted      int64
	PostedCount int
}

// ListOneOffs lists the one-off forecasts, all of them or those with tagID (or a descendant).
func ListOneOffs(ctx context.Context, q db.Querier, tagID int64) (OneOffList, error) {
	items, err := db.ListOneOffForecasts(ctx, q, tagID)
	if err != nil {
		return OneOffList{}, err
	}
	out := OneOffList{Items: items, Tags: map[int64][]TagInfo{}}
	ids := make([]int64, len(items))
	for i, f := range items {
		ids[i] = f.TransactionID
		switch {
		case f.Unknown:
			out.Unknown++
		case f.Kind == string(EntryExpense):
			out.Planned += f.Amount
		case f.Kind == string(EntryIncome):
			out.Planned -= f.Amount
		}
	}
	txTags, err := db.ListTransactionTags(ctx, q, ids)
	if err != nil {
		return OneOffList{}, err
	}
	idx, err := LoadTagIndex(ctx, q)
	if err != nil {
		return OneOffList{}, err
	}
	for _, t := range txTags {
		if info, ok := idx.Get(t.TagID); ok {
			out.Tags[t.TransactionID] = append(out.Tags[t.TransactionID], info)
		}
	}
	if tagID > 0 {
		if out.Posted, out.PostedCount, err = db.PostedTagTotal(ctx, q, tagID); err != nil {
			return OneOffList{}, err
		}
	}
	return out, nil
}
