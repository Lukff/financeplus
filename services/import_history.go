package services

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
)

type ImportBatchSummary struct {
	ID int64 `json:"id"`
	// CreatedAt and UndoneAt are UTC timestamps (YYYY-MM-DDTHH:MM:SSZ); UndoneAt is empty while active.
	CreatedAt   string `json:"createdAt"`
	Source      string `json:"source"`
	SourceName  string `json:"sourceName"`
	FileName    string `json:"fileName"`
	AccountID   int64  `json:"accountId"`
	AccountName string `json:"accountName"`
	PeriodStart string `json:"periodStart"`
	PeriodEnd   string `json:"periodEnd"`
	Created     int    `json:"created"`
	// Linked counts the lines that turned an earlier transaction into a transfer; Created leaves
	// them out.
	Linked int `json:"linked"`
	// Matched counts the possible duplicates recorded as the entry they repeat.
	Matched   int    `json:"matched"`
	Duplicate int    `json:"duplicate"`
	Skipped   int    `json:"skipped"`
	Undone    bool   `json:"undone"`
	UndoneAt  string `json:"undoneAt"`
}

type ImportBatchLine struct {
	LineNo      int    `json:"lineNo"`
	Date        string `json:"date"`
	Time        string `json:"time"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	// Outcome is "created", "duplicate", "skipped" or "matched".
	Outcome string `json:"outcome"`
	// TransactionID is the created (or matched) transaction, 0 when none or no longer there.
	TransactionID int64 `json:"transactionId"`
	// Linked is true when the line turned an earlier transaction into a transfer instead of
	// creating one.
	Linked bool `json:"linked"`
}

// ImportBatchDetail keeps lines in file order.
type ImportBatchDetail struct {
	Batch ImportBatchSummary `json:"batch"`
	Lines []ImportBatchLine  `json:"lines"`
}

type ImportUndoPreview struct {
	BatchID int64 `json:"batchId"`
	Delete  int   `json:"delete"`
	// Demote is how many forecasts the batch replaced; the undo turns them back into forecasts.
	Demote int `json:"demote"`
	// PlansRemoved is how many installment plans the import created that the undo removes again.
	PlansRemoved int `json:"plansRemoved"`
	Unlink       int `json:"unlink"`
	// Matched is how many lines were matched to an entry; the undo only drops those links.
	Matched     int `json:"matched"`
	Reconciled  int `json:"reconciled"`
	Edited      int `json:"edited"`
	Retagged    int `json:"retagged"`
	Transferred int `json:"transferred"`
	LinkChanged int `json:"linkChanged"`
	// LaterBatchIDs are imports that linked one of this batch's transactions; undo them first.
	LaterBatchIDs []int64 `json:"laterBatchIds"`
	// Blocked is true when the undo is refused (reconciled or linked later).
	Blocked bool `json:"blocked"`
	// NeedsConfirmation is true when some transactions changed after the import.
	NeedsConfirmation bool `json:"needsConfirmation"`
}

// ImportUndoRequest asks to undo a batch; Confirm accepts changes the preview warned about.
type ImportUndoRequest struct {
	BatchID int64 `json:"batchId"`
	Confirm bool  `json:"confirm"`
}

type ImportUndoResult struct {
	Deleted int `json:"deleted"`
	Demoted int `json:"demoted"`
	// PlansRemoved is how many plans the import had created that went away with it.
	PlansRemoved int `json:"plansRemoved"`
	Unlinked     int `json:"unlinked"`
	LeftAsIs     int `json:"leftAsIs"`
}

// History lists every import batch, newest first, undone ones included.
func (s *ImportService) History() ([]ImportBatchSummary, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	batches, err := db.ListImportBatches(ctx, conn)
	if err != nil {
		return nil, err
	}
	out := make([]ImportBatchSummary, 0, len(batches))
	for _, b := range batches {
		sum, err := s.summary(ctx, conn, b)
		if err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, nil
}

// Batch fails with "import_batch_not_found".
func (s *ImportService) Batch(id int64) (ImportBatchDetail, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportBatchDetail{}, err
	}
	ctx := context.Background()
	b, err := getBatch(ctx, conn, id)
	if err != nil {
		return ImportBatchDetail{}, err
	}
	sum, err := s.summary(ctx, conn, b)
	if err != nil {
		return ImportBatchDetail{}, err
	}
	lines, err := db.ListImportLines(ctx, conn, id)
	if err != nil {
		return ImportBatchDetail{}, err
	}
	out := ImportBatchDetail{Batch: sum, Lines: make([]ImportBatchLine, 0, len(lines))}
	for _, l := range lines {
		_, linked, err := db.GetImportLineLink(ctx, conn, l.ID)
		if err != nil {
			return ImportBatchDetail{}, err
		}
		if !linked && l.Outcome == db.ImportCreated && l.TransactionID != 0 {
			owner, err := db.TransactionImportBatch(ctx, conn, l.TransactionID)
			if err != nil {
				return ImportBatchDetail{}, err
			}
			linked = owner != id
		}
		out.Lines = append(out.Lines, ImportBatchLine{
			LineNo: l.LineNo, Date: l.Date, Time: l.Time, Amount: l.Amount, Description: l.Description,
			Outcome: l.Outcome, TransactionID: l.TransactionID, Linked: linked,
		})
	}
	return out, nil
}

// UndoPreview computes the undo impact read-only. Fails with "import_batch_not_found" or
// "import_batch_already_undone".
func (s *ImportService) UndoPreview(id int64) (ImportUndoPreview, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportUndoPreview{}, err
	}
	p, err := bookkeeping.PreviewUndo(context.Background(), conn, id)
	if err != nil {
		return ImportUndoPreview{}, err
	}
	later := p.LaterBatchIDs
	if later == nil {
		later = []int64{}
	}
	return ImportUndoPreview{
		BatchID: p.BatchID, Delete: p.Delete, Demote: p.Demote, PlansRemoved: p.PlansRemoved, Unlink: p.Unlink, Matched: p.Matched, Reconciled: p.Reconciled,
		Edited: p.Edited, Retagged: p.Retagged, Transferred: p.Transferred,
		LinkChanged: p.LinkChanged, LaterBatchIDs: later,
		Blocked: p.Reconciled > 0 || len(p.LaterBatchIDs) > 0, NeedsConfirmation: p.NeedsConfirmation(),
	}, nil
}

// Undo undoes a whole batch: a VACUUM INTO snapshot of the ledger goes to the local backups
// folder first, then the batch's transactions are deleted (and its transfer links reverted) in
// one write transaction checked for integrity. Refusals ("import_batch_not_found",
// "import_batch_already_undone", "import_undo_linked_later", "import_undo_reconciled",
// "import_undo_needs_confirmation" unless confirm) are found before the snapshot is made.
func (s *ImportService) Undo(req ImportUndoRequest) (ImportUndoResult, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportUndoResult{}, err
	}
	ctx := context.Background()
	if err := bookkeeping.CheckUndo(ctx, conn, req.BatchID, req.Confirm); err != nil {
		return ImportUndoResult{}, err
	}
	path, err := s.session.Snapshot(ctx, ledgers.SnapshotBeforeUndo)
	if err != nil {
		return ImportUndoResult{}, err
	}
	r, err := bookkeeping.UndoImport(ctx, conn, req.BatchID, req.Confirm)
	if err != nil {
		return ImportUndoResult{}, err
	}
	slog.Info("import batch undone", "batch_id", req.BatchID, "deleted", r.Deleted,
		"unlinked", r.Unlinked, "snapshot", path)
	return ImportUndoResult{Deleted: r.Deleted, Demoted: r.Demoted, PlansRemoved: r.PlansRemoved, Unlinked: r.Unlinked, LeftAsIs: r.LeftAsIs}, nil
}

func getBatch(ctx context.Context, q db.Querier, id int64) (db.ImportBatch, error) {
	b, err := db.GetImportBatch(ctx, q, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return db.ImportBatch{}, bookkeeping.ErrImportBatchNotFound.With("batch_id", id)
		}
		return db.ImportBatch{}, err
	}
	return b, nil
}

func (s *ImportService) summary(ctx context.Context, q db.Querier, b db.ImportBatch) (ImportBatchSummary, error) {
	name, err := db.AccountPath(ctx, q, b.AccountID)
	if err != nil {
		return ImportBatchSummary{}, err
	}
	linked, err := db.CountImportLineLinks(ctx, q, b.ID)
	if err != nil {
		return ImportBatchSummary{}, err
	}
	sourceName := b.Source
	if imp, err := s.registry.Get(b.Source); err == nil {
		sourceName = imp.DisplayName()
	}
	return ImportBatchSummary{
		ID: b.ID, CreatedAt: b.CreatedAt, Source: b.Source, SourceName: sourceName, FileName: b.FileName,
		AccountID: b.AccountID, AccountName: name, PeriodStart: b.PeriodStart, PeriodEnd: b.PeriodEnd,
		Created: b.CreatedCount - linked, Linked: linked, Matched: b.MatchedCount, Duplicate: b.DuplicateCount, Skipped: b.SkippedCount,
		Undone: b.UndoneAt != "", UndoneAt: b.UndoneAt,
	}, nil
}
