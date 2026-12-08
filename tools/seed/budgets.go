package main

import (
	"fmt"

	"financeplus/internal/ledgers"
	"financeplus/services"
)

// ---- budgets ----

type budgetDef struct {
	tag    string
	accs   []string // account keys; nil = every account
	amount int64
	month  string // "" = default
	note   string
}

func roundUp(x, step int64) int64 { return (x + step - 1) / step * step }

func (s *seeder) lastMonth() string { return monthOf(s.monthStart(1)) }

// budgetDefs derives each ceiling from last month's realized figure so the state it lands in is
// known: inside, near the ceiling or over it.
func (s *seeder) budgetDefs() []budgetDef {
	lm := s.lastMonth()
	r := func(tag string, accs ...string) int64 { return s.spend(lm, tag, accs) }
	defs := []budgetDef{
		{"Alimentação", nil, roundUp(r("Alimentação")*160/100, 100), "", "pai, folgado"},
		{"Mercado", nil, roundUp(r("Mercado")*100/92, 100), "", "filho do anterior, perto (~92%)"},
		{"Restaurante", []string{"VERDE", "AZUL"}, roundUp(r("Restaurante", "VERDE", "AZUL")*100/90, 100), "", "só dois cartões: o gasto no débito não conta"},
		{"Transporte", nil, roundUp(r("Transporte")*150/100, 100), "", "dentro"},
		{"Moradia", nil, roundUp(r("Moradia")+2500, 100), "", "perto (~99%)"},
		{"Lazer", nil, r("Lazer") * 80 / 100 / 100 * 100, "", "estourou; o estorno abate o realizado"},
		{"Saúde", nil, 30000, "", "sem gasto no mês passado"},
		{"Compras", nil, 30000, "", "parcela do notebook: 100% exato"},
	}
	for _, t := range []string{"Gasto 80,00", "Gasto 100,00", "Gasto 100,01", "Gasto 79,99"} {
		defs = append(defs, budgetDef{t, nil, 10000, lm, "limite de 100,00 só no mês passado"})
	}
	return defs
}

func (s *seeder) budgets(session *ledgers.Session) error {
	svc := services.NewBudgetService(session)
	for _, b := range s.budgetDefs() {
		in := services.BudgetInput{Month: b.month, TagID: s.tagIDs[b.tag], Amount: b.amount}
		for _, a := range b.accs {
			in.AccountIDs = append(in.AccountIDs, s.ids[a])
		}
		if _, err := svc.Create(in); err != nil {
			return fmt.Errorf("budget %s: %w", b.tag, err)
		}
	}
	return nil
}

// ---- sums over the records ----

func (s *seeder) tagHas(tags []string, want string) bool {
	for _, t := range tags {
		for cur := t; cur != ""; cur = s.parent[cur] {
			if cur == want {
				return true
			}
		}
	}
	return false
}

func hasAcc(r rec, accs []string) bool {
	if len(accs) == 0 {
		return true
	}
	for _, p := range r.splits {
		for _, a := range accs {
			if p.acc == a {
				return true
			}
		}
	}
	return false
}

// spend is the realized spending of a tag (with its descendants) in a month; a nil account list
// means every account. Refunds (negative Expenses splits) subtract.
func (s *seeder) spend(month, tag string, accs []string) int64 {
	var sum int64
	for _, r := range s.recs {
		if monthOf(r.date) != month || !hasAcc(r, accs) {
			continue
		}
		for _, p := range r.splits {
			if p.acc == "DESP" && s.tagHas(p.tags, tag) {
				sum += p.amt
			}
		}
	}
	return sum
}

// ---- the heavy profile ----

// load posts 10,000 small expenses over 24 months on one account, spread over a few tags.
func (s *seeder) load() error {
	names := []string{"Mercado", "Restaurante", "Combustível", "Lazer", "Saúde", "App", "Delivery", "Contas"}
	for i := 0; i < 10000; i++ {
		k := i % 24
		day := 1 + (i*7)%27
		date := s.day(k, day)
		if date > s.todayStr {
			date = s.day(k+1, day)
		}
		tag := names[i%len(names)]
		s.exp(date, fmt.Sprintf("Compra %05d", i), "CC", int64(1000+(i*37)%9000), tag)
		s.recs = s.recs[:0] // nothing reads the records here
	}
	return nil
}
