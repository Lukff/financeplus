package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"financeplus/internal/ledgers"
)

func readCSV(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", "importers", "csv", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A CSV nobody recognizes asks for a mapping; saved as a profile it is suggested for the next file
// with the same header, with the account it imported into, and the result goes through the usual
// plan and commit.
func TestImportServiceCSVMappingAndProfiles(t *testing.T) {
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	svc := NewImportService(session)
	entry, _ := session.Manager().Create(ctx, "Ana")
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		t.Fatal(err)
	}
	checking, err := NewAccountService(session).Create(NewAccountInput{Name: "Nubank", Kind: "checking", GroupName: "Bancos"})
	if err != nil {
		t.Fatal(err)
	}
	data := readCSV(t, "nubank-account.csv")

	f, err := svc.Read(data, "extrato.csv")
	if err != nil || !f.NeedsMapping || f.Mapping == nil || f.Mapping.ProfileID != 0 || f.Statement.Source != "csv" {
		t.Fatalf("read: %v %+v", err, f)
	}
	set := f.Mapping.Settings
	if set.Delimiter != "," || set.DateColumn != 0 || set.AmountColumn != 1 || set.DateFormat != "DD/MM/YYYY" {
		t.Fatalf("guess: %+v", set)
	}
	if _, err := svc.Plan(ImportRequest{Data: data, FileName: "extrato.csv", AccountID: checking}); ToPayload(err).Code != "csv_needs_mapping" {
		t.Fatalf("plan without a mapping: %v", err)
	}

	prev, err := svc.CSVPreview(ImportCSVPreviewRequest{Data: data, Settings: set})
	if err != nil || prev.Problem != nil || prev.Total != 22 || len(prev.Lines) != previewRows || prev.Columns != 4 || len(prev.Header) != 4 {
		t.Fatalf("preview: %v %+v", err, prev)
	}
	bad := set
	bad.DateFormat = "YYYY-MM-DD"
	prev, err = svc.CSVPreview(ImportCSVPreviewRequest{Data: data, Settings: bad})
	if err != nil || prev.Problem == nil || prev.Problem.Code != "csv_invalid_date" || prev.Problem.Params["line"] != 2 || len(prev.Rows) == 0 {
		t.Fatalf("preview of a bad mapping: %v %+v", err, prev.Problem)
	}
	incomplete := set
	incomplete.DescriptionColumns = nil
	if prev, err = svc.CSVPreview(ImportCSVPreviewRequest{Data: data, Settings: incomplete}); err != nil || prev.Problem == nil || prev.Problem.Code != "csv_invalid_settings" {
		t.Fatalf("preview of an incomplete mapping: %v %+v", err, prev.Problem)
	}

	if _, err := svc.ReadMapped(ImportMapRequest{Data: data, FileName: "extrato.csv", Settings: set, ProfileID: 99}); ToPayload(err).Code != "import_profile_not_found" {
		t.Fatalf("unknown profile: %v", err)
	}
	profile, err := svc.SaveProfile(ImportProfileSave{Name: "Nubank conta", Settings: set, Data: data})
	if err != nil || profile.ID == 0 {
		t.Fatalf("save: %v %+v", err, profile)
	}
	if _, err := svc.SaveProfile(ImportProfileSave{Name: "nubank CONTA", Settings: set, Data: data}); ToPayload(err).Code != "import_profile_name_taken" {
		t.Fatalf("same name: %v", err)
	}
	mapped, err := svc.ReadMapped(ImportMapRequest{Data: data, FileName: "extrato.csv", Settings: set, ProfileID: profile.ID})
	if err != nil || mapped.NeedsMapping || mapped.Statement.LineCount != 22 || mapped.Statement.AccountKind != "bank" || mapped.SuggestedAccountID != 0 {
		t.Fatalf("read mapped: %v %+v", err, mapped)
	}

	req := ImportRequest{Data: data, FileName: "extrato.csv", AccountID: checking, Settings: &set, ProfileID: profile.ID}
	plan, err := svc.Plan(req)
	if err != nil || plan.Counts.New != 22 || plan.Statement.Source != "csv" {
		t.Fatalf("plan: %v %+v", err, plan.Counts)
	}
	if res, err := svc.Commit(ImportCommitRequest{ImportRequest: req}); err != nil || res.Created != 22 {
		t.Fatalf("commit: %v %+v", err, res)
	}
	if plan, err = svc.Plan(req); err != nil || plan.Counts.Duplicate != 22 {
		t.Fatalf("again: %v %+v", err, plan.Counts)
	}

	// The next file with the same header gets the profile and the account it imported into.
	again, err := svc.Read(data, "outro.csv")
	if err != nil || !again.NeedsMapping || again.Mapping.ProfileID != profile.ID || again.SuggestedAccountID != checking {
		t.Fatalf("read again: %v %+v", err, again)
	}
	if other, err := svc.Read(readCSV(t, "nubank-card.csv"), "cartao.csv"); err != nil || other.Mapping.ProfileID != 0 || other.Mapping.Settings.Delimiter != "," {
		t.Fatalf("another header: %v %+v", err, other.Mapping)
	}

	if err := svc.RenameProfile(profile.ID, "Conta Nubank"); err != nil {
		t.Fatal(err)
	}
	list, err := svc.Profiles()
	if err != nil || len(list) != 1 || list[0].Name != "Conta Nubank" || list[0].LastAccountID != checking {
		t.Fatalf("profiles: %v %+v", err, list)
	}
	if err := svc.DeleteProfile(profile.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = svc.Profiles(); len(list) != 0 {
		t.Fatalf("after delete: %+v", list)
	}
	// What the profile imported stays: the same file with no profile finds its lines as duplicates.
	req.ProfileID = 0
	if plan, err = svc.Plan(req); err != nil || plan.Counts.Duplicate != 22 {
		t.Fatalf("after delete: %v %+v", err, plan.Counts)
	}
}
