package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/importers"
	"financeplus/internal/ledgers"
)

// ReviewService serves the "A revisar" list (M2-S9, M2-S11): posted transactions with an
// Income/Expenses split that has no tags, each with the tag suggested for it when there is one.
type ReviewService struct {
	session *ledgers.Session
}

// NewReviewService returns the service over a session.
func NewReviewService(session *ledgers.Session) *ReviewService {
	return &ReviewService{session: session}
}

// ReviewQuery selects a page of the list. Null and empty values do not filter.
type ReviewQuery struct {
	// AccountID keeps transactions that touch this account; ImportBatchID those created by this
	// import batch.
	AccountID     *int64 `json:"accountId"`
	ImportBatchID *int64 `json:"importBatchId"`
	// DateFrom and DateTo are YYYY-MM-DD, inclusive.
	DateFrom string `json:"dateFrom"`
	DateTo   string `json:"dateTo"`
	// Limit is 1..500; Offset is the number of rows to skip from the newest.
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

func (q ReviewQuery) filter() db.ReviewFilter {
	var f db.ReviewFilter
	if q.AccountID != nil && *q.AccountID != 0 {
		f.AccountID = q.AccountID
	}
	if q.ImportBatchID != nil && *q.ImportBatchID != 0 {
		f.ImportBatchID = q.ImportBatchID
	}
	if q.DateFrom != "" {
		f.DateFrom = &q.DateFrom
	}
	if q.DateTo != "" {
		f.DateTo = &q.DateTo
	}
	return f
}

// ReviewSuggestionView is the tag offered for an item. Source is "rule", "payee" or
// "history"; Confidence "high" or "low". Recorded is true when it is the suggestion the import
// stored, false when it was worked out now from the rules and the history.
type ReviewSuggestionView struct {
	Tag        TagRef `json:"tag"`
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
	Support    int    `json:"support"`
	Total      int    `json:"total"`
	Recorded   bool   `json:"recorded"`
}

// ReviewEntry is one transaction of the list. Amount is seen from the real account (negative for
// money out); AccountID is 0 and AccountName empty when the transaction touches several.
type ReviewEntry struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	// Time is HH:MM or empty.
	Time        string `json:"time"`
	Description string `json:"description"`
	// CleanedName is the merchant or counterparty read from the description, empty when there is
	// none; the rule offered after a correction is made from it.
	CleanedName string `json:"cleanedName"`
	Notes       string `json:"notes"`
	// Payee is null when the transaction has none.
	Payee       *Payee `json:"payee"`
	Amount      int64  `json:"amount"`
	AccountID   int64  `json:"accountId"`
	AccountName string `json:"accountName"`
	// ImportBatchID is 0 when the transaction was not created by an import.
	ImportBatchID int64 `json:"importBatchId"`
	// Suggestion is null when there is nothing to offer.
	Suggestion *ReviewSuggestionView `json:"suggestion"`
}

// ReviewPage is a page of entries, newest first, and the number matching the filter.
type ReviewPage struct {
	Entries []ReviewEntry `json:"entries"`
	Total   int           `json:"total"`
}

// List returns a page of the to-review list.
func (s *ReviewService) List(q ReviewQuery) (ReviewPage, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ReviewPage{}, err
	}
	if q.Limit < 1 || q.Limit > 500 || q.Offset < 0 {
		return ReviewPage{}, bookkeeping.ErrInvalidRegisterPage.With("limit", q.Limit, "offset", q.Offset)
	}
	ctx := context.Background()
	page, err := bookkeeping.ReviewList(ctx, conn, q.filter(), q.Limit, q.Offset, importers.RuleTexts)
	if err != nil {
		return ReviewPage{}, err
	}
	tags, err := bookkeeping.LoadTagIndex(ctx, conn)
	if err != nil {
		return ReviewPage{}, err
	}
	names := map[int64]string{}
	out := ReviewPage{Total: page.Total, Entries: make([]ReviewEntry, 0, len(page.Items))}
	for _, it := range page.Items {
		e := ReviewEntry{
			TransactionID: it.TransactionID, Date: it.Date, Description: it.Description, Notes: it.Notes,
			Amount: it.Amount, AccountID: it.AccountID, ImportBatchID: it.ImportBatchID,
		}
		if it.Time != nil {
			e.Time = *it.Time
		}
		if texts := importers.RuleTexts(it.Description); len(texts) > 0 {
			e.CleanedName = texts[0]
		}
		if it.PayeeID != 0 {
			e.Payee = &Payee{ID: it.PayeeID, Name: it.PayeeName}
		}
		if it.AccountID != 0 {
			name, ok := names[it.AccountID]
			if !ok {
				if name, err = db.AccountPath(ctx, conn, it.AccountID); err != nil {
					return ReviewPage{}, err
				}
				names[it.AccountID] = name
			}
			e.AccountName = name
		}
		if sg := it.Suggestion; sg != nil {
			if t, ok := tags.Get(sg.TagID); ok {
				e.Suggestion = &ReviewSuggestionView{
					Tag: tagRef(t), Source: string(sg.Source), Confidence: string(sg.Confidence),
					Support: sg.Support, Total: sg.Total, Recorded: sg.Recorded,
				}
			}
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

// SelectAll returns the ids of every transaction matching the query's filters, newest first;
// Limit and Offset are ignored.
func (s *ReviewService) SelectAll(q ReviewQuery) ([]int64, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ids, err := bookkeeping.ReviewIDs(context.Background(), conn, q.filter())
	if ids == nil {
		ids = []int64{}
	}
	return ids, err
}

// Count returns the number of transactions in the whole list (no filters).
func (s *ReviewService) Count() (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.ReviewCount(context.Background(), conn)
}

// ReviewAssignment gives one transaction its tags (one or more, at most one per tree).
type ReviewAssignment struct {
	TransactionID int64   `json:"transactionId"`
	TagIDs        []int64 `json:"tagIds"`
}

// SetTags gives the same tags to every transaction, in one database transaction (all or none).
// The tags go on the transaction's Income/Expenses splits that have no tags; it returns how many
// transactions were changed (one tagged meanwhile is left alone). No tags fails with
// "review_no_tags" (param transaction_id), two tags of one tree with "tag_same_tree".
func (s *ReviewService) SetTags(transactionIDs []int64, tagIDs []int64) (int, error) {
	as := make([]bookkeeping.TagAssignment, len(transactionIDs))
	for i, id := range transactionIDs {
		as[i] = bookkeeping.TagAssignment{TransactionID: id, TagIDs: tagIDs}
	}
	return s.setTags(as)
}

// SetTagsEach gives each transaction its own tags (accepting several suggestions at once), in one
// database transaction, with the same rules as SetTags.
func (s *ReviewService) SetTagsEach(assignments []ReviewAssignment) (int, error) {
	as := make([]bookkeeping.TagAssignment, len(assignments))
	for i, a := range assignments {
		as[i] = bookkeeping.TagAssignment{TransactionID: a.TransactionID, TagIDs: a.TagIDs}
	}
	return s.setTags(as)
}

func (s *ReviewService) setTags(as []bookkeeping.TagAssignment) (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.SetTags(context.Background(), conn, as)
}
