package services

import (
	"reflect"
	"testing"

	"financeplus/internal/ledgers"
)

// Sources needs no open ledger and must list every registered importer once, ordered by ID, so the
// import screen never keeps a list of its own.
func TestImportServiceSourcesListsEveryRegisteredImporter(t *testing.T) {
	session := ledgers.NewSession(ledgers.NewManager(t.TempDir()))
	t.Cleanup(func() { session.Close() })
	got := NewImportService(session).Sources()

	want := []ImportSource{
		{ID: "mercadopago", Name: "Mercado Pago", Extensions: []string{"csv"}, AccountKinds: []string{"bank"}},
		{ID: "mercadopago-card", Name: "Mercado Pago", Extensions: []string{"pdf"}, AccountKinds: []string{"credit_card"}},
		{ID: "ofx", Name: "OFX", Extensions: []string{"ofx", "qfx"}, AccountKinds: []string{"bank", "credit_card"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sources = %+v\nwant     %+v", got, want)
	}
}
