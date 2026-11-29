package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/ledgers"
)

func TestImportHistoryAndUndo(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	session := ledgers.NewSession(ledgers.NewManager(dataDir))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	if _, err := svc.History(); ToPayload(err).Code != "no_ledger_open" {
		t.Fatalf("without a ledger: %v", err)
	}
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	accounts := NewAccountService(session)
	checking, _ := accounts.Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	card, _ := accounts.Create(NewAccountInput{Name: "Nubank cartão", Kind: "credit_card", GroupName: "Cartões"})
	accData, cardData := readSample(t, "nubank-account.ofx"), readSample(t, "nubank-card.ofx")

	req := ImportRequest{Data: accData, FileName: "conta.ofx", AccountID: checking}
	ra, err := svc.Commit(ImportCommitRequest{ImportRequest: req})
	if err != nil {
		t.Fatal(err)
	}
	creq := ImportRequest{Data: cardData, FileName: "cartao.ofx", AccountID: card}
	plan, _ := svc.Plan(creq)
	var decisions []ImportLineDecision
	for _, l := range plan.Lines {
		if l.Status == "transfer_pair" {
			decisions = append(decisions, ImportLineDecision{Index: l.Index, Action: "link"})
		}
	}
	rc, err := svc.Commit(ImportCommitRequest{ImportRequest: creq, Decisions: decisions})
	if err != nil || rc.Linked != 1 {
		t.Fatalf("card: %v %+v", err, rc)
	}

	hist, err := svc.History()
	if err != nil || len(hist) != 2 || hist[0].ID != rc.BatchID || hist[1].ID != ra.BatchID {
		t.Fatalf("history: %v %+v", err, hist)
	}
	h := hist[1]
	if h.FileName != "conta.ofx" || h.SourceName == "" || h.AccountID != checking || !strings.Contains(h.AccountName, "Nubank") ||
		h.Created != 22 || h.Linked != 0 || h.Undone || h.PeriodStart == "" || h.CreatedAt == "" {
		t.Errorf("summary: %+v", h)
	}
	if c := hist[0]; c.Created != 42 || c.Linked != 1 {
		t.Errorf("summary of the batch with a link: %+v", c)
	}
	detail, err := svc.Batch(rc.BatchID)
	if err != nil || len(detail.Lines) != 43 {
		t.Fatalf("batch: %v", err)
	}
	linked := 0
	for _, l := range detail.Lines {
		if l.Linked {
			linked++
			if l.TransactionID == 0 || l.Outcome != "created" {
				t.Errorf("linked line: %+v", l)
			}
		}
	}
	if linked != 1 {
		t.Errorf("%d linked lines", linked)
	}
	if _, err := svc.Batch(999); ToPayload(err).Code != "import_batch_not_found" {
		t.Errorf("missing batch: %v", err)
	}

	pv, err := svc.UndoPreview(ra.BatchID)
	if err != nil || !pv.Blocked || len(pv.LaterBatchIDs) != 1 || pv.LaterBatchIDs[0] != rc.BatchID {
		t.Fatalf("preview: %v %+v", err, pv)
	}
	_, err = svc.Undo(ImportUndoRequest{BatchID: ra.BatchID, Confirm: true})
	if p := ToPayload(err); p.Code != "import_undo_linked_later" {
		t.Errorf("undo blocked: %+v", p)
	}
	backups := filepath.Join(dataDir, "backups", entry.ID)
	if _, err := os.Stat(backups); !os.IsNotExist(err) {
		t.Errorf("a refused undo made a snapshot: %v", err)
	}

	pv, err = svc.UndoPreview(rc.BatchID)
	if err != nil || pv.Blocked || pv.Delete != 42 || pv.Unlink != 1 || pv.NeedsConfirmation || pv.LaterBatchIDs == nil {
		t.Fatalf("card preview: %v %+v", err, pv)
	}
	res, err := svc.Undo(ImportUndoRequest{BatchID: rc.BatchID})
	if err != nil || res.Deleted != 42 || res.Unlinked != 1 {
		t.Fatalf("undo: %v %+v", err, res)
	}
	files, _ := os.ReadDir(backups)
	if len(files) != 1 || !strings.HasSuffix(files[0].Name(), "-"+ledgers.SnapshotBeforeUndo+".db") {
		t.Errorf("snapshot: %v", files)
	}
	if _, err := svc.Undo(ImportUndoRequest{BatchID: rc.BatchID}); ToPayload(err).Code != "import_batch_already_undone" {
		t.Errorf("twice: %v", err)
	}
	hist, _ = svc.History()
	if !hist[0].Undone || hist[0].UndoneAt == "" || hist[0].Created != 42 || hist[0].Linked != 1 {
		t.Errorf("undone summary: %+v", hist[0])
	}
	detail, _ = svc.Batch(rc.BatchID)
	for _, l := range detail.Lines {
		if l.TransactionID != 0 {
			t.Fatalf("line still linked after undo: %+v", l)
		}
		if l.Outcome == "created" && l.Linked && l.Amount != 74230 {
			t.Errorf("linked line: %+v", l)
		}
	}

	// An undone batch shows nothing, the payment it had linked included.
	page, err := NewRegisterService(session).List(RegisterQuery{AccountID: card, ImportBatchID: &rc.BatchID, Limit: 100})
	if err != nil || page.Total != 0 {
		t.Errorf("register of the undone batch: %v total %d", err, page.Total)
	}

	plan, _ = svc.Plan(creq)
	if plan.Counts.New != 42 || plan.Counts.TransferPair != 1 || plan.SameFileBatchID != 0 {
		t.Errorf("plan after undo: %+v", plan.Counts)
	}

	conn, _ := session.DB()
	if issues, err := bookkeeping.CheckIntegrity(ctx, conn); err != nil || len(issues) != 0 {
		t.Errorf("integrity: %v %v", issues, err)
	}
}
