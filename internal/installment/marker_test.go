package installment_test

import (
	"testing"

	"financeplus/internal/installment"
)

func TestParse(t *testing.T) {
	tests := []struct {
		desc string
		want installment.Marker
		ok   bool
	}{
		{"Amazon Marketplace - Parcela 2/6", installment.Marker{No: 2, Count: 6, Base: "Amazon Marketplace"}, true},
		{"Amazon BR VI - NuPay - Parcela 2/6", installment.Marker{No: 2, Count: 6, Base: "Amazon BR VI - NuPay"}, true},
		{"Loja Exemplo Parcela 3 de 10", installment.Marker{No: 3, Count: 10, Base: "Loja Exemplo"}, true},
		{"LOJA EXEMPLO - PARCELA 03/10", installment.Marker{No: 3, Count: 10, Base: "LOJA EXEMPLO"}, true},
		{"Servico PARC 4/12", installment.Marker{No: 4, Count: 12, Base: "Servico"}, true},
		{"Servico Parc. 04/12", installment.Marker{No: 4, Count: 12, Base: "Servico"}, true},
		{"Pg *Cabo Vermelho - Parcela 1/3", installment.Marker{No: 1, Count: 3, Base: "Pg *Cabo Vermelho"}, true},
		{"Loja - Parcela 48/48", installment.Marker{No: 48, Count: 48, Base: "Loja"}, true},
		{"Padaria Exemplo", installment.Marker{}, false},
		{"Loja - Parcela 0/6", installment.Marker{}, false},
		{"Loja - Parcela 7/6", installment.Marker{}, false},
		{"Loja - Parcela 1/1", installment.Marker{}, false},
		{"Loja - Parcela 1/49", installment.Marker{}, false},
		{"Parcela 3/10 da loja", installment.Marker{}, false}, // not at the end
		{"Loja 3/10", installment.Marker{}, false},            // without the word it is not a marker
		{"", installment.Marker{}, false},
	}
	for _, c := range tests {
		got, ok := installment.Parse(c.desc)
		if ok != c.ok || got != c.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v, %v", c.desc, got, ok, c.want, c.ok)
		}
	}
}
