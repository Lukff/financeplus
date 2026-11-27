package importers

import (
	"errors"
	"testing"
)

// How a statement line in one currency becomes the main-currency value of the entry and, on a
// transfer, the quantity in the other account's currency. Line amounts are in the file's (the
// account's) currency; the main currency is BRL.
func TestResolveTransferAmounts(t *testing.T) {
	converted := int64(-55000) // the plan's main-currency value of a -$100.00 line
	usdLine := PlannedLine{Line: StatementLine{Amount: -10000}, MainAmount: &converted}
	usdNoRate := PlannedLine{Line: StatementLine{Amount: -10000}}
	brlLine := PlannedLine{Line: StatementLine{Amount: -55000}}
	opts := func(main, cp map[int]int64) commitOptions {
		return commitOptions{mainAmounts: main, counterpartAmounts: cp}
	}
	tests := []struct {
		name            string
		line            PlannedLine
		acc, cp         string
		o               commitOptions
		wantMain, wantQ int64
		wantErr         error
	}{
		{"same currency, main account", brlLine, "BRL", "BRL", opts(nil, nil), -55000, 55000, nil},
		{"same currency, both USD: the plan's value", usdLine, "USD", "USD", opts(nil, nil), -55000, 10000, nil},
		{"both USD, the value typed in the review wins", usdLine, "USD", "USD", opts(map[int]int64{0: -56000}, nil), -56000, 10000, nil},
		{"both USD, no rate and nothing typed", usdNoRate, "USD", "USD", opts(nil, nil), 0, 0, ErrMissingMainAmount},
		{"USD to BRL: the reais received", usdLine, "USD", "BRL", opts(nil, map[int]int64{0: 54000}), -54000, 54000, nil},
		{"USD to BRL: received with the wrong sign", usdLine, "USD", "BRL", opts(nil, map[int]int64{0: -54000}), 0, 0, ErrMissingCounterpartAmount},
		{"USD to BRL: nothing typed, the plan's value", usdLine, "USD", "BRL", opts(nil, nil), -55000, 55000, nil},
		{"BRL to USD: the dollars received", brlLine, "BRL", "USD", opts(nil, map[int]int64{0: 10000}), -55000, 10000, nil},
		{"BRL to USD: dollars missing", brlLine, "BRL", "USD", opts(nil, nil), 0, 0, ErrMissingCounterpartAmount},
		{"main value typed with the wrong sign", usdLine, "USD", "USD", opts(map[int]int64{0: 56000}, nil), 0, 0, ErrMissingMainAmount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			main, q, err := resolveTransferAmounts(0, tt.line, tt.acc, tt.cp, "BRL", tt.o)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil || main != tt.wantMain || q != tt.wantQ {
				t.Fatalf("got (%d, %d, %v), want (%d, %d)", main, q, err, tt.wantMain, tt.wantQ)
			}
		})
	}
}
