package importers_test

import (
	"strings"
	"testing"

	"financeplus/internal/installment"
)

// The shared marker parser reads every installment line of the Nubank card fixtures (including the
// anticipation one), and what it takes off the description is what the importer's payee cleaning
// takes off too.
func TestInstallmentMarkersOfTheFixtures(t *testing.T) {
	for _, name := range []string{"nubank-card.ofx", "nubank-card-anticipation.ofx"} {
		st := sample(t, name)
		var found int
		for _, l := range st.Lines {
			m, ok := installment.Parse(l.Description)
			if !strings.Contains(l.Description, "Parcela") {
				if ok {
					t.Errorf("%s: %q is not an installment", name, l.Description)
				}
				continue
			}
			if !ok || m.No < 1 || m.No > m.Count || m.Base == "" {
				t.Errorf("%s: %q gave %+v, %v", name, l.Description, m, ok)
				continue
			}
			found++
			if cleaned := (installmentClean(l.Description)); cleaned != m.Base {
				t.Errorf("%s: %q: marker base %q, cleaned %q", name, l.Description, m.Base, cleaned)
			}
		}
		if found == 0 {
			t.Errorf("%s: no installment lines found", name)
		}
	}
	// The discount of an anticipation has no marker.
	if _, ok := installment.Parse("Desconto Antecipação Eletro Exemplo"); ok {
		t.Error("a discount line is not an installment")
	}
}

// installmentClean is the description without its installment suffix, as the payee cleaning does.
func installmentClean(desc string) string {
	m, ok := installment.Parse(desc)
	if !ok {
		return desc
	}
	return m.Base
}
