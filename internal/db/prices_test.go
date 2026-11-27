package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"financeplus/internal/db"
)

func TestPricesUnionAndTieBreak(t *testing.T) {
	ctx := context.Background()
	conn, err := db.CreateWithCurrency(ctx, filepath.Join(t.TempDir(), "usd.db"), "id1", "Main BRL", "BRL")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	usdAcc, err := db.InsertAccount(ctx, conn, db.NewAccountRow{
		Name: "Wise USD", Type: "asset", Subtype: "bank", Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	txID, err := db.InsertTransaction(ctx, conn, db.TransactionRow{
		Date: "2026-01-10", Description: "Coffee", Status: "posted",
	})
	if err != nil {
		t.Fatal(err)
	}
	amt, qty := int64(-5500), int64(-1000) // 5.50 BRL/USD
	if _, err := db.InsertSplit(ctx, conn, db.SplitRow{
		TransactionID: txID, AccountID: usdAcc, Amount: &amt, Quantity: &qty,
	}); err != nil {
		t.Fatal(err)
	}

	// Entry rate only on 2026-01-10.
	r, ok, err := db.LatestRateOnOrBefore(ctx, conn, "BRL", "USD", "2026-01-15")
	if err != nil || !ok || r.Source != db.PriceSourceEntry || r.Num != 5500 || r.Den != 1000 {
		t.Fatalf("entry rate = %+v, ok=%v, err=%v", r, ok, err)
	}
	if _, ok, err := db.LatestRateOnOrBefore(ctx, conn, "BRL", "USD", "2026-01-09"); err != nil || ok {
		t.Fatalf("before entry date should be missing: ok=%v err=%v", ok, err)
	}

	// Manual rate on the same day breaks the tie ahead of entry.
	mid, err := db.InsertPrice(ctx, conn, "2026-01-10", "USD", 29, 5) // 5.80
	if err != nil {
		t.Fatal(err)
	}
	r, ok, err = db.LatestRateOnOrBefore(ctx, conn, "BRL", "USD", "2026-01-10")
	if err != nil || !ok || r.Source != db.PriceSourceManual || r.Num != 29 || r.Den != 5 {
		t.Fatalf("manual tie-break = %+v, ok=%v, err=%v", r, ok, err)
	}

	all, err := db.ListPrices(ctx, conn, "BRL")
	if err != nil || len(all) != 2 {
		t.Fatalf("ListPrices = %+v, %v", all, err)
	}
	if all[0].Source != db.PriceSourceManual || all[1].Source != db.PriceSourceEntry {
		t.Fatalf("ListPrices order = %+v", all)
	}

	if deleted, err := db.DeletePrice(ctx, conn, mid); err != nil || !deleted {
		t.Fatalf("DeletePrice = %v, %v", deleted, err)
	}
	r, ok, err = db.LatestRateOnOrBefore(ctx, conn, "BRL", "USD", "2026-01-10")
	if err != nil || !ok || r.Source != db.PriceSourceEntry {
		t.Fatalf("after delete manual = %+v, ok=%v, err=%v", r, ok, err)
	}
}
