// Command seed creates a profile with invented data for manual checks of the app: accounts, cards,
// tags, 14 months of entries, schedules and budgets. Everything is written through the services the
// screens call, so the invariants hold. -data is required, so a run never lands among real profiles.
//
//	go run ./tools/seed -data <folder>/FinancePlus          # profile "Teste"
//	go run ./tools/seed -data <folder>/FinancePlus -load    # 10,000 entries, for performance
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"sort"
	"time"

	"financeplus/internal/ledgers"
	"financeplus/internal/schedule"
	"financeplus/services"
)

// split is one side of a record. acc is a key of the accounts below, or "DESP" / "REC" for the
// Expenses and Income sides; amt is raw centavos (debit positive).
type split struct {
	acc  string
	amt  int64
	tags []string
}

// rec is one posted transaction as the tool expects the ledger to hold it.
type rec struct {
	date, desc string
	splits     []split
}

type account struct {
	key, name, kind, group string
	closing, due           int
	opening                int64
	card                   bool
}

var accountDefs = []account{
	{key: "CC", name: "Conta Corrente", kind: "checking", group: "Bancos", opening: 500000},
	{key: "POUP", name: "Poupança", kind: "savings", group: "Bancos", opening: 2000000},
	{key: "DIN", name: "Carteira", kind: "cash", group: "Dinheiro", opening: 30000},
	{key: "INV", name: "Corretora Exemplo", kind: "investment", group: "Investimentos", opening: 1500000},
	{key: "AZUL", name: "Cartão Azul", kind: "credit_card", group: "Cartões", closing: 25, due: 5, card: true},
	{key: "VERDE", name: "Cartão Verde", kind: "credit_card", group: "Cartões", closing: 8, due: 18, card: true},
	{key: "ROXO", name: "Cartão Roxo", kind: "credit_card", group: "Cartões", closing: 15, due: 25, card: true},
}

// tagTree lists root tags and their children, in creation order.
var tagTree = []struct {
	root     string
	children []string
}{
	{"Moradia", []string{"Aluguel", "Condomínio", "Contas"}},
	{"Alimentação", []string{"Mercado", "Restaurante", "Delivery"}},
	{"Transporte", []string{"Combustível", "App"}},
	{"Lazer", nil},
	{"Saúde", nil},
	{"Compras", []string{"Eletrônicos"}},
	{"Quem", []string{"Casa", "Individual"}},
	{"Limites", []string{"Gasto 80,00", "Gasto 100,00", "Gasto 100,01", "Gasto 79,99"}},
}

type seeder struct {
	today    time.Time
	todayStr string
	ids      map[string]int64 // account key -> id
	tagIDs   map[string]int64
	parent   map[string]string // tag -> parent tag
	expRoot  int64
	incRoot  int64
	tx       *services.TransactionService
	recs     []rec
}

func main() {
	load := flag.Bool("load", false, "create a profile with 10,000 entries instead")
	name := flag.String("name", "Teste", "profile name")
	dataDir := flag.String("data", "", "app data folder of the check (required)")
	flag.Parse()
	if *dataDir == "" {
		log.Fatal("-data is required: use a folder of the check, never the app's own")
	}
	ctx := context.Background()
	session := ledgers.NewSession(ledgers.NewManager(*dataDir))
	defer session.Close()
	entry, err := session.Manager().Create(ctx, *name)
	if err != nil {
		log.Fatalf("create profile: %v", err)
	}
	if _, err := session.Open(ctx, entry.ID, ""); err != nil {
		log.Fatalf("open profile: %v", err)
	}
	now := time.Now()
	s := &seeder{
		today:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		ids:    map[string]int64{},
		tagIDs: map[string]int64{},
		parent: map[string]string{},
		tx:     services.NewTransactionService(session),
	}
	s.todayStr = s.today.Format("2006-01-02")
	must(s.setup(session))
	if *load {
		must(s.load())
	} else {
		must(s.history())
		must(s.cards(session))
		must(s.schedules(session))
		must(s.budgets(session))
	}
	fmt.Printf("profile %q created in %s\n", *name, *dataDir)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// ---- setup ----

func (s *seeder) setup(session *ledgers.Session) error {
	acc := services.NewAccountService(session)
	tags := services.NewTagService(session)
	first := s.monthStart(13)
	for _, a := range accountDefs {
		id, err := acc.Create(services.NewAccountInput{
			Name: a.name, Kind: a.kind, GroupName: a.group, ClosingDay: a.closing, DueDay: a.due,
			OpeningBalance: a.opening, OpeningDate: first, OpeningDescription: "Saldo inicial",
			OpeningAccountName: "Saldos iniciais",
		})
		if err != nil {
			return fmt.Errorf("account %s: %w", a.name, err)
		}
		s.ids[a.key] = id
		if a.opening != 0 {
			s.recs = append(s.recs, rec{first, "Saldo inicial", []split{{a.key, a.opening, nil}, {"ABERT", -a.opening, nil}}})
		}
	}
	list, err := acc.List()
	if err != nil {
		return err
	}
	for _, v := range list {
		if v.Root && v.Type == "expense" {
			s.expRoot = v.ID
		}
		if v.Root && v.Type == "income" {
			s.incRoot = v.ID
		}
	}
	s.ids["DESP"], s.ids["REC"] = s.expRoot, s.incRoot
	for _, t := range tagTree {
		id, err := tags.CreateTag(services.NewTagInput{Name: t.root})
		if err != nil {
			return fmt.Errorf("tag %s: %w", t.root, err)
		}
		s.tagIDs[t.root] = id
		for _, c := range t.children {
			cid, err := tags.CreateTag(services.NewTagInput{ParentID: id, Name: c})
			if err != nil {
				return fmt.Errorf("tag %s: %w", c, err)
			}
			s.tagIDs[c] = cid
			s.parent[c] = t.root
		}
	}
	return nil
}

// ---- date helpers ----

// monthStart is the first day of the month k months before today's.
func (s *seeder) monthStart(k int) string {
	return time.Date(s.today.Year(), s.today.Month()-time.Month(k), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func (s *seeder) day(k, d int) string { return s.monthStart(k)[:8] + fmt.Sprintf("%02d", d) }

func monthOf(date string) string { return date[:7] }

func addMonths(month string, n int) string {
	t, _ := time.Parse("2006-01", month)
	return t.AddDate(0, n, 0).Format("2006-01")
}

// ---- posting ----

func (s *seeder) post(date, desc string, sp ...split) {
	if date > s.todayStr {
		return
	}
	in := services.TransactionInput{Date: date, Description: desc}
	for _, p := range sp {
		si := services.SplitInput{AccountID: s.ids[p.acc], Amount: p.amt}
		for _, t := range p.tags {
			id, ok := s.tagIDs[t]
			if !ok {
				log.Fatalf("unknown tag %q", t)
			}
			si.TagIDs = append(si.TagIDs, id)
		}
		in.Splits = append(in.Splits, si)
	}
	if _, err := s.tx.Create(in); err != nil {
		log.Fatalf("%s %s: %v", date, desc, err)
	}
	s.recs = append(s.recs, rec{date, desc, sp})
}

func (s *seeder) exp(date, desc, from string, amt int64, tags ...string) {
	s.post(date, desc, split{"DESP", amt, tags}, split{from, -amt, nil})
}

func (s *seeder) inc(date, desc, to string, amt int64) {
	s.post(date, desc, split{to, amt, nil}, split{"REC", -amt, nil})
}

func (s *seeder) xfer(date, desc, from, to string, amt int64) {
	s.post(date, desc, split{to, amt, nil}, split{from, -amt, nil})
}

// history writes 14 months of life (13 months back to today's month).
func (s *seeder) history() error {
	for k := 13; k >= 0; k-- {
		d := func(day int) string { return s.day(k, day) }
		s.inc(d(5), "Salário", "CC", 800000)
		s.xfer(d(6), "Reserva do mês", "CC", "POUP", 150000)
		if k%2 == 1 {
			s.xfer(d(7), "Aporte", "POUP", "INV", 100000)
		}
		s.exp(d(10), "Aluguel", "CC", 220000, "Aluguel")
		s.exp(d(10), "Condomínio", "CC", 48000, "Condomínio")
		s.exp(d(12), "Internet", "CC", 11990, "Contas")
		s.exp(d(20), "Conta de luz", "CC", 17000+int64(k%4)*1250, "Contas")

		mercado := []struct {
			day  int
			acc  string
			base int64
			tags []string
		}{
			{1, "CC", 38000, nil}, {9, "VERDE", 52000, []string{"Casa"}},
			{16, "CC", 41000, nil}, {23, "VERDE", 47000, []string{"Casa"}},
		}
		for _, m := range mercado {
			s.exp(d(m.day), "Mercado", m.acc, m.base+int64(k%3)*1500, append([]string{"Mercado"}, m.tags...)...)
		}
		s.exp(d(4), "Padaria", "DIN", 1800, "Mercado")
		s.exp(d(2), "Restaurante", "VERDE", 8500+int64(k%4)*1000, "Restaurante", "Individual")
		s.exp(d(20), "Restaurante", "VERDE", 11000, "Restaurante", "Individual")
		s.exp(d(14), "Delivery", "AZUL", 5400, "Delivery", "Casa")
		s.exp(d(8), "Combustível", "CC", 21000+int64(k%2)*3000, "Combustível")
		s.exp(d(15), "Corrida", "AZUL", 2800, "App")
		s.exp(d(27), "Corrida", "AZUL", 3100, "App")
		lazer := int64(18000)
		if k%3 == 0 {
			lazer = 32000
		}
		s.exp(d(18), "Cinema e passeio", "AZUL", lazer, "Lazer", "Individual")
		if k%2 == 0 {
			s.exp(d(21), "Farmácia", "CC", 9500, "Saúde")
		}
		if k >= 1 && k <= 3 {
			s.exp(d(11), "Compra sem classificar", "CC", 6700)
		}
		if k == 1 { // last full month: the special cases
			s.exp(d(25), "Restaurante no débito", "CC", 4000, "Restaurante", "Individual")
			s.post(d(22), "Estorno de ingresso", split{"CC", 12000, nil}, split{"DESP", -12000, []string{"Lazer", "Individual"}})
			s.exp(d(15), "Teste de limite", "CC", 8000, "Gasto 80,00")
			s.exp(d(15), "Teste de limite", "CC", 10000, "Gasto 100,00")
			s.exp(d(15), "Teste de limite", "CC", 10001, "Gasto 100,01")
			s.exp(d(15), "Teste de limite", "CC", 7999, "Gasto 79,99")
			s.exp(d(20), "Compra no Roxo", "ROXO", 18000, "Mercado")
		}
		if k == 0 {
			s.exp(d(1), "Compra no Roxo", "ROXO", 9500, "Mercado")
		}
	}
	return nil
}

// cards adds the notebook in installments and pays every statement already due.
func (s *seeder) cards(session *ledgers.Session) error {
	inst := services.NewInstallmentService(session)
	plan := services.InstallmentInput{
		CardID: s.ids["AZUL"], PurchaseDate: s.day(2, 12), Count: 10, Total: 300000,
		Description: "Notebook", TagIDs: []int64{s.tagIDs["Eletrônicos"]},
	}
	if _, err := inst.Create(plan); err != nil {
		return fmt.Errorf("installment plan: %w", err)
	}
	for _, k := range []int{2, 1} { // the two past installments are posted; the rest are forecasts
		date := s.day(k, 12)
		s.recs = append(s.recs, rec{date, "Notebook", []split{{"DESP", 30000, []string{"Eletrônicos"}}, {"AZUL", -30000, nil}}})
	}

	svc := services.NewCardService(session)
	for _, a := range accountDefs {
		if !a.card {
			continue
		}
		totals := map[string]int64{}
		for _, r := range s.recs {
			for _, p := range r.splits {
				if p.acc == a.key && p.amt < 0 {
					totals[statementOf(r.date, a.closing)] -= p.amt
				}
			}
		}
		var months []string
		for m := range totals {
			months = append(months, m)
		}
		sort.Strings(months)
		for _, m := range months {
			due := dueOf(m, a.closing, a.due)
			if due > s.todayStr || totals[m] <= 0 {
				continue
			}
			_, err := svc.Pay(services.PayStatementInput{
				CardID: s.ids[a.key], Month: m, FromID: s.ids["CC"], Date: due, Amount: totals[m],
				Description: "Pagamento da fatura",
			})
			if err != nil {
				return fmt.Errorf("pay %s %s: %w", a.name, m, err)
			}
			s.recs = append(s.recs, rec{due, "Pagamento da fatura", []split{{a.key, totals[m], nil}, {"CC", -totals[m], nil}}})
		}
	}
	return nil
}

func statementOf(date string, closing int) string {
	m := monthOf(date)
	for _, k := range []int{0, 1, -1} {
		key := addMonths(m, k)
		if date <= key+fmt.Sprintf("-%02d", closing) && date > addMonths(key, -1)+fmt.Sprintf("-%02d", closing) {
			return key
		}
	}
	return m
}

func dueOf(month string, closing, due int) string {
	c := month + fmt.Sprintf("-%02d", closing)
	d := month + fmt.Sprintf("-%02d", due)
	if d <= c {
		d = addMonths(month, 1) + fmt.Sprintf("-%02d", due)
	}
	return d
}

// nextOn is the first date after today that falls on the given day of the month.
func (s *seeder) nextOn(day int) string {
	t := s.today
	cand := time.Date(t.Year(), t.Month(), day, 0, 0, 0, 0, time.UTC)
	if !cand.After(t) {
		cand = time.Date(t.Year(), t.Month()+1, day, 0, 0, 0, 0, time.UTC)
	}
	return cand.Format("2006-01-02")
}

type sched struct {
	name, kind, from, to, state string
	amount                      int64
	day                         int
	tags                        []string
}

var scheduleDefs = []sched{
	{"Salário", "income", "", "CC", "fixed", 800000, 5, nil},
	{"Reserva do mês", "transfer", "CC", "POUP", "fixed", 150000, 6, nil},
	{"Aluguel", "expense", "CC", "", "fixed", 220000, 10, []string{"Aluguel"}},
	{"Condomínio", "expense", "CC", "", "fixed", 48000, 10, []string{"Condomínio"}},
	{"Internet", "expense", "CC", "", "estimated", 11990, 12, []string{"Contas"}},
	{"Pagamento do Cartão Verde", "transfer", "CC", "VERDE", "fixed", 100000, 18, nil},
	{"Conta de luz", "expense", "CC", "", "unknown", 0, 20, []string{"Contas"}},
}

func (s *seeder) schedules(session *ledgers.Session) error {
	svc := services.NewScheduleService(session)
	for _, d := range scheduleDefs {
		rule, err := schedule.ParseRule(fmt.Sprintf("%d *", d.day))
		if err != nil {
			return err
		}
		rule.Start = s.nextOn(d.day)
		in := services.ScheduleInput{
			Name: d.name, Kind: d.kind, AmountState: d.state, Amount: d.amount, Rule: rule, Adjust: "none",
			FromID: s.ids[d.from], ToID: s.ids[d.to],
		}
		if d.kind == "income" {
			in.FromID = s.incRoot
		}
		if d.kind == "expense" {
			in.ToID = s.expRoot
		}
		for _, t := range d.tags {
			in.TagIDs = append(in.TagIDs, s.tagIDs[t])
		}
		if _, err := svc.Create(in); err != nil {
			return fmt.Errorf("schedule %s: %w", d.name, err)
		}
	}
	return nil
}
