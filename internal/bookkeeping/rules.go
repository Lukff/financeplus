package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/errs"
)

var (
	// Params: rule_id.
	ErrRuleNotFound  = errs.New("rule_not_found")
	ErrRuleNameEmpty = errs.New("rule_name_empty")
	// Params: max.
	ErrRuleNameTooLong  = errs.New("rule_name_too_long")
	ErrRuleNoConditions = errs.New("rule_no_conditions")
	ErrRuleNoActions    = errs.New("rule_no_actions")
	// ErrRuleDescriptionOp (param op): not contains, starts_with or equals.
	ErrRuleDescriptionOp = errs.New("rule_description_op_invalid")
	// ErrRuleDescriptionEmpty: a description condition with no text.
	ErrRuleDescriptionEmpty = errs.New("rule_description_empty")
	// ErrRuleDescriptionTooLong (param max).
	ErrRuleDescriptionTooLong = errs.New("rule_description_too_long")
	// ErrRuleAmountRange (params min, max): a negative bound, or min above max.
	ErrRuleAmountRange = errs.New("rule_amount_range_invalid")
	// ErrRuleDirection (param direction): not in or out.
	ErrRuleDirection = errs.New("rule_direction_invalid")
	// ErrRuleAccount (param account_id): the account condition is missing or not a real account.
	ErrRuleAccount = errs.New("rule_account_invalid")
	// ErrRuleTag (param tag_id): a tag of the actions does not exist.
	ErrRuleTag = errs.New("rule_tag_invalid")
	// ErrRuleTagSameTree (params tag_id, other_tag_id, root_tag_id): two tags of one tree.
	ErrRuleTagSameTree = errs.New("rule_tag_same_tree")
	// ErrRulePayee (param payee_id): a payee (condition or action) that does not exist.
	ErrRulePayee = errs.New("rule_payee_invalid")
	// ErrRuleContinue: only rules that add tags (and set no payee or other account) may continue.
	ErrRuleContinue = errs.New("rule_continue_not_allowed")
	// ErrRuleCounterpart (param account_id): the other account is missing, not a real account,
	// closed or a placeholder.
	ErrRuleCounterpart = errs.New("rule_counterpart_invalid")
	// ErrRuleCounterpartExclusive: the other account together with tags or a payee.
	ErrRuleCounterpartExclusive = errs.New("rule_counterpart_with_payee_or_tags")
	// ErrRuleCounterpartSameAccount (param account_id): the account condition is the other account
	// itself, so the rule could never apply.
	ErrRuleCounterpartSameAccount = errs.New("rule_counterpart_same_account")
	// ErrRuleMove (params position, count): the new position is out of range.
	ErrRuleMove = errs.New("rule_move_invalid")
)

// MaxRuleNameLength and MaxRuleTextLength bound the name and the description condition, in characters.
const (
	MaxRuleNameLength = 80
	MaxRuleTextLength = 200
)

type RuleInput struct {
	Name     string
	Enabled  bool
	Continue bool
	categorize.Conditions
	categorize.Actions
}

// RuleInfo is a rule as listed: with what is broken in it (categorize.Problem* codes) and the
// names of its payees ("" when missing).
type RuleInfo struct {
	categorize.Rule
	Problems     []string
	PayeeName    string // the payee condition
	SetPayeeName string // the payee action
}

// RuleBook is what evaluating rules needs: every rule and the references they may name.
type RuleBook struct {
	Rules []categorize.Rule
	Refs  categorize.Refs
}

// Evaluate gives the line tags and a payee, leaving out the rules that set another account: what
// the line gets as an ordinary income or expense.
func (b RuleBook) Evaluate(l categorize.Line) categorize.Result {
	return categorize.Evaluate(categorize.WithoutTransfers(b.Rules), b.Refs, l)
}

// Match runs every rule: the result carries the other account when a transfer rule wins the line.
func (b RuleBook) Match(l categorize.Line) categorize.Result {
	return categorize.Evaluate(b.Rules, b.Refs, l)
}

// Texts gives the other readings of a raw description (the cleaned merchant name) that the
// description condition also looks at. The import pipeline owns the cleaning, so the callers pass
// it in; nil means none.
type Texts func(description string) []string

func ruleFromRow(r db.Rule) categorize.Rule {
	return categorize.Rule{
		ID: r.ID, Name: r.Name, Priority: r.Priority, Enabled: r.Enabled, Continue: r.Continue,
		Conditions: categorize.Conditions{
			DescriptionOp: categorize.DescriptionOp(r.DescriptionOp), Description: r.Description,
			PayeeID: r.PayeeID, AmountMin: r.AmountMin, AmountMax: r.AmountMax,
			Direction: categorize.Direction(r.Direction), AccountID: r.AccountID,
		},
		Actions: categorize.Actions{TagIDs: r.TagIDs, PayeeID: r.SetPayeeID, CounterpartID: r.SetCounterpartID},
	}
}

func LoadRuleBook(ctx context.Context, q db.Querier) (RuleBook, error) {
	rows, err := db.ListRules(ctx, q)
	if err != nil {
		return RuleBook{}, err
	}
	refs, err := loadRuleRefs(ctx, q)
	if err != nil {
		return RuleBook{}, err
	}
	b := RuleBook{Refs: refs, Rules: make([]categorize.Rule, len(rows))}
	for i, r := range rows {
		b.Rules[i] = ruleFromRow(r)
	}
	return b, nil
}

func loadRuleRefs(ctx context.Context, q db.Querier) (categorize.Refs, error) {
	meta, err := loadTagMeta(ctx, q)
	if err != nil {
		return categorize.Refs{}, err
	}
	refs := categorize.Refs{Tags: make(map[int64]categorize.TagFact, len(meta))}
	for id, m := range meta {
		refs.Tags[id] = categorize.TagFact{RootID: m.root}
	}
	if refs.Payees, err = db.AllIDs(ctx, q, "payees"); err != nil {
		return categorize.Refs{}, err
	}
	if refs.Accounts, err = db.AllIDs(ctx, q, "accounts"); err != nil {
		return categorize.Refs{}, err
	}
	if refs.Counterparts, err = db.TransferAccountIDs(ctx, q); err != nil {
		return categorize.Refs{}, err
	}
	return refs, nil
}

// ListRules returns every rule in evaluation order, with its problems and payee names.
func ListRules(ctx context.Context, q db.Querier) ([]RuleInfo, error) {
	b, err := LoadRuleBook(ctx, q)
	if err != nil {
		return nil, err
	}
	payees, err := db.ListPayees(ctx, q)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(payees))
	for _, p := range payees {
		names[p.ID] = p.Name
	}
	out := make([]RuleInfo, len(b.Rules))
	for i, r := range b.Rules {
		out[i] = RuleInfo{Rule: r, Problems: r.Problems(b.Refs),
			PayeeName: names[r.Conditions.PayeeID], SetPayeeName: names[r.Actions.PayeeID]}
		if out[i].Problems == nil {
			out[i].Problems = []string{}
		}
	}
	return out, nil
}

func GetRule(ctx context.Context, q db.Querier, id int64) (RuleInfo, error) {
	all, err := ListRules(ctx, q)
	if err != nil {
		return RuleInfo{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return RuleInfo{}, ErrRuleNotFound.With("rule_id", id)
}

func checkRule(ctx context.Context, q db.Querier, in RuleInput) (RuleInput, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" {
		return in, ErrRuleNameEmpty
	}
	if utf8.RuneCountInString(in.Name) > MaxRuleNameLength {
		return in, ErrRuleNameTooLong.With("max", MaxRuleNameLength)
	}
	c := &in.Conditions
	if c.DescriptionOp != "" {
		if !c.DescriptionOp.Valid() {
			return in, ErrRuleDescriptionOp.With("op", string(c.DescriptionOp))
		}
		c.Description = strings.Join(strings.Fields(c.Description), " ")
		if c.Description == "" {
			return in, ErrRuleDescriptionEmpty
		}
		if utf8.RuneCountInString(c.Description) > MaxRuleTextLength {
			return in, ErrRuleDescriptionTooLong.With("max", MaxRuleTextLength)
		}
	} else {
		c.Description = ""
	}
	if (c.AmountMin != nil && *c.AmountMin < 0) || (c.AmountMax != nil && *c.AmountMax < 0) ||
		(c.AmountMin != nil && c.AmountMax != nil && *c.AmountMin > *c.AmountMax) ||
		(c.AmountMin != nil && *c.AmountMin > MaxAmount) || (c.AmountMax != nil && *c.AmountMax > MaxAmount) {
		return in, ErrRuleAmountRange.With("min", c.AmountMin, "max", c.AmountMax)
	}
	if c.Direction != categorize.DirAny && c.Direction != categorize.DirIn && c.Direction != categorize.DirOut {
		return in, ErrRuleDirection.With("direction", string(c.Direction))
	}
	if c.Empty() {
		return in, ErrRuleNoConditions
	}
	a := &in.Actions
	a.TagIDs = uniqueIDs(a.TagIDs)
	if a.Empty() {
		return in, ErrRuleNoActions
	}
	if err := checkRuleCounterpartAlone(*a, c.AccountID); err != nil {
		return in, err
	}

	if c.AccountID != 0 {
		acc, err := db.GetAccount(ctx, q, c.AccountID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !isReal(acc.Type)) {
			return in, ErrRuleAccount.With("account_id", c.AccountID)
		}
		if err != nil {
			return in, err
		}
	}
	refs, err := loadRuleRefs(ctx, q)
	if err != nil {
		return in, err
	}
	for _, p := range []int64{c.PayeeID, a.PayeeID} {
		if p != 0 && !refs.Payees[p] {
			return in, ErrRulePayee.With("payee_id", p)
		}
	}
	if err := checkRuleTargets(*a, refs); err != nil {
		return in, err
	}
	if in.Continue && !categorize.MayContinue(in.Actions, refs) {
		return in, ErrRuleContinue
	}
	return in, nil
}

// checkRuleCounterpartAlone refuses another account together with tags or a payee, or the same as
// the account condition.
func checkRuleCounterpartAlone(a categorize.Actions, conditionAccountID int64) error {
	switch {
	case a.CounterpartID == 0:
		return nil
	case len(a.TagIDs) > 0 || a.PayeeID != 0:
		return ErrRuleCounterpartExclusive
	case a.CounterpartID == conditionAccountID:
		return ErrRuleCounterpartSameAccount.With("account_id", a.CounterpartID)
	}
	return nil
}

// checkRuleTargets validates what the actions point at: the other account takes a transfer, and
// the tags exist with at most one per tree.
func checkRuleTargets(a categorize.Actions, refs categorize.Refs) error {
	if a.CounterpartID != 0 && !refs.Counterparts[a.CounterpartID] {
		return ErrRuleCounterpart.With("account_id", a.CounterpartID)
	}
	byRoot := map[int64]int64{}
	for _, id := range a.TagIDs {
		f, ok := refs.Tags[id]
		if !ok {
			return ErrRuleTag.With("tag_id", id)
		}
		if other, taken := byRoot[f.RootID]; taken {
			return ErrRuleTagSameTree.With("tag_id", id, "other_tag_id", other, "root_tag_id", f.RootID)
		}
		byRoot[f.RootID] = id
	}
	return nil
}

func ruleRow(id int64, priority int, in RuleInput) db.Rule {
	return db.Rule{
		ID: id, Name: in.Name, Priority: priority, Enabled: in.Enabled, Continue: in.Continue,
		DescriptionOp: string(in.DescriptionOp), Description: in.Conditions.Description,
		PayeeID: in.Conditions.PayeeID, AmountMin: in.AmountMin, AmountMax: in.AmountMax,
		Direction: string(in.Direction), AccountID: in.AccountID,
		TagIDs: in.TagIDs, SetPayeeID: in.Actions.PayeeID, SetCounterpartID: in.CounterpartID,
	}
}

func loadRule(ctx context.Context, q db.Querier, id int64) (db.Rule, error) {
	r, err := db.GetRule(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Rule{}, ErrRuleNotFound.With("rule_id", id)
	}
	return r, err
}

func ruleOrder(ctx context.Context, q db.Querier) ([]int64, error) {
	rows, err := db.ListRules(ctx, q)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids, nil
}

// CreateRule adds a rule at the end of the list (lowest priority) and returns it.
func CreateRule(ctx context.Context, conn TxBeginner, in RuleInput) (RuleInfo, error) {
	var (
		id  int64
		out RuleInfo
	)
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		clean, err := checkRule(ctx, tx, in)
		if err != nil {
			return err
		}
		order, err := ruleOrder(ctx, tx)
		if err != nil {
			return err
		}
		if id, err = db.InsertRule(ctx, tx, ruleRow(0, len(order)+1, clean)); err != nil {
			return err
		}
		if err := db.SetRulePriorities(ctx, tx, append(order, id)); err != nil {
			return err
		}
		out, err = GetRule(ctx, tx, id)
		return err
	})
	return out, err
}

// UpdateRule changes a rule, keeping its place in the list.
func UpdateRule(ctx context.Context, conn TxBeginner, id int64, in RuleInput) (RuleInfo, error) {
	var out RuleInfo
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		old, err := loadRule(ctx, tx, id)
		if err != nil {
			return err
		}
		clean, err := checkRule(ctx, tx, in)
		if err != nil {
			return err
		}
		if err := db.UpdateRule(ctx, tx, ruleRow(id, old.Priority, clean)); err != nil {
			return err
		}
		out, err = GetRule(ctx, tx, id)
		return err
	})
	return out, err
}

// DuplicateRule copies a rule (with the given name) right after the original, enabled or not like
// the original. A broken original is copied as is, so the copy can be fixed.
func DuplicateRule(ctx context.Context, conn TxBeginner, id int64, name string) (RuleInfo, error) {
	var (
		newID int64
		out   RuleInfo
	)
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		old, err := loadRule(ctx, tx, id)
		if err != nil {
			return err
		}
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			return ErrRuleNameEmpty
		}
		if utf8.RuneCountInString(name) > MaxRuleNameLength {
			return ErrRuleNameTooLong.With("max", MaxRuleNameLength)
		}
		order, err := ruleOrder(ctx, tx)
		if err != nil {
			return err
		}
		cp := old
		cp.Name = name
		if newID, err = db.InsertRule(ctx, tx, cp); err != nil {
			return err
		}
		next := make([]int64, 0, len(order)+1)
		for _, x := range order {
			next = append(next, x)
			if x == id {
				next = append(next, newID)
			}
		}
		if err := db.SetRulePriorities(ctx, tx, next); err != nil {
			return err
		}
		out, err = GetRule(ctx, tx, newID)
		return err
	})
	return out, err
}

// DeleteRule removes a rule. Transactions keep the tags it gave them.
func DeleteRule(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadRule(ctx, tx, id); err != nil {
			return err
		}
		if err := db.DeleteRule(ctx, tx, id); err != nil {
			return err
		}
		order, err := ruleOrder(ctx, tx)
		if err != nil {
			return err
		}
		return db.SetRulePriorities(ctx, tx, order)
	})
}

func SetRuleEnabled(ctx context.Context, conn TxBeginner, id int64, enabled bool) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadRule(ctx, tx, id); err != nil {
			return err
		}
		return db.SetRuleEnabled(ctx, tx, id, enabled)
	})
}

// MoveRule puts a rule at a position of the list (0 is first, evaluated first) and numbers the
// priorities again 1, 2, 3...
func MoveRule(ctx context.Context, conn TxBeginner, id int64, position int) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadRule(ctx, tx, id); err != nil {
			return err
		}
		order, err := ruleOrder(ctx, tx)
		if err != nil {
			return err
		}
		if position < 0 || position >= len(order) {
			return ErrRuleMove.With("position", position, "count", len(order))
		}
		rest := make([]int64, 0, len(order))
		for _, x := range order {
			if x != id {
				rest = append(rest, x)
			}
		}
		next := append([]int64{}, rest[:position]...)
		next = append(next, id)
		next = append(next, rest[position:]...)
		return db.SetRulePriorities(ctx, tx, next)
	})
}

type RuleMatch struct {
	TransactionID int64
	Date          string
	Description   string
	Amount        int64 // from the real account's perspective
	AccountID     int64 // 0 when not a single real account
}

// RulePreview is how many existing transactions a rule's conditions match, with the newest ones.
type RulePreview struct {
	Count  int
	Recent []RuleMatch // newest first, at most RulePreviewSize
}

const RulePreviewSize = 10

func candidateLine(c db.RuleCandidate, texts Texts) categorize.Line {
	l := categorize.Line{Description: c.Description, PayeeID: c.PayeeID, Amount: c.Amount, AccountID: c.AccountID}
	if c.AccountID != 0 && c.Quantity != 0 {
		q := c.Quantity
		l.Quantity = &q
	}
	if texts != nil {
		l.Texts = texts(c.Description)
	}
	return l
}

// PreviewRule counts the posted transactions (with one Income/Expenses part) that the conditions
// match, whatever their tags, and lists the newest RulePreviewSize. Nothing is validated:
// it runs while the user is still typing, and empty conditions match nothing.
func PreviewRule(ctx context.Context, q db.Querier, c categorize.Conditions, texts Texts) (RulePreview, error) {
	p := RulePreview{Recent: []RuleMatch{}}
	if c.Empty() {
		return p, nil
	}
	cands, err := db.ListRuleCandidates(ctx, q, false, nil)
	if err != nil {
		return RulePreview{}, err
	}
	for _, x := range cands {
		if !categorize.Matches(c, candidateLine(x, texts)) {
			continue
		}
		p.Count++
		if len(p.Recent) < RulePreviewSize {
			p.Recent = append(p.Recent, RuleMatch{TransactionID: x.TransactionID, Date: x.Date,
				Description: x.Description, Amount: x.Amount, AccountID: x.AccountID})
		}
	}
	return p, nil
}

// RuleApplication is what applying the rules does to one untagged transaction.
type RuleApplication struct {
	RuleMatch
	// TagIDs are the tags added to the Income/Expenses part.
	TagIDs []int64
	// PayeeID is set only on transactions that have no payee; 0 when unchanged.
	PayeeID int64
	// RuleIDs are the rules that matched, in order.
	RuleIDs []int64

	splitID int64
	final   []int64
}

// ApplyPreview is what "apply to the untagged" would change.
type ApplyPreview struct {
	// Total is the number of transactions that would change.
	Total int
	// Items are the first ApplyPreviewSize of them, newest first.
	Items []RuleApplication
	// TransactionIDs are all of them, for ApplyRules.
	TransactionIDs []int64
	// Untagged is the number of untagged transactions looked at.
	Untagged int
}

const ApplyPreviewSize = 200

// planApply runs the enabled rules over the untagged candidates (all, or the given ids). A tag of
// a tree that already has one on the split is not added (the candidates have no tags when listed,
// but the rules are evaluated again inside ApplyRules); the payee is set only when the
// transaction has none. Transactions with nothing to change are
// left out.
func planApply(ctx context.Context, q db.Querier, ids []int64, texts Texts) ([]RuleApplication, int, error) {
	book, err := LoadRuleBook(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	cands, err := db.ListRuleCandidates(ctx, q, true, ids)
	if err != nil {
		return nil, 0, err
	}
	txIDs := make([]int64, len(cands))
	for i, c := range cands {
		txIDs[i] = c.TransactionID
	}
	current := map[int64][]int64{}
	if len(txIDs) > 0 {
		rows, err := db.ListBatchSplitTags(ctx, q, txIDs)
		if err != nil {
			return nil, 0, err
		}
		for _, r := range rows {
			current[r.SplitID] = append(current[r.SplitID], r.TagID)
		}
	}
	var out []RuleApplication
	for _, c := range cands {
		res := book.Evaluate(candidateLine(c, texts))
		if res.Empty() {
			continue
		}
		trees := map[int64]bool{}
		final := append([]int64(nil), current[c.SplitID]...)
		for _, id := range final {
			trees[book.Refs.Tags[id].RootID] = true
		}
		app := RuleApplication{
			RuleMatch: RuleMatch{TransactionID: c.TransactionID, Date: c.Date, Description: c.Description,
				Amount: c.Amount, AccountID: c.AccountID},
			RuleIDs: res.RuleIDs, splitID: c.SplitID, TagIDs: []int64{},
		}
		for _, id := range res.TagIDs {
			root := book.Refs.Tags[id].RootID
			if trees[root] {
				continue
			}
			trees[root] = true
			final = append(final, id)
			app.TagIDs = append(app.TagIDs, id)
		}
		if res.PayeeID != 0 && c.PayeeID == 0 {
			app.PayeeID = res.PayeeID
		}
		if len(app.TagIDs) == 0 && app.PayeeID == 0 {
			continue
		}
		app.final = final
		out = append(out, app)
	}
	return out, len(cands), nil
}

// PreviewApplyRules says what ApplyRules would change on the untagged transactions, without
// writing anything.
func PreviewApplyRules(ctx context.Context, q db.Querier, texts Texts) (ApplyPreview, error) {
	apps, looked, err := planApply(ctx, q, nil, texts)
	if err != nil {
		return ApplyPreview{}, err
	}
	p := ApplyPreview{Total: len(apps), Untagged: looked, Items: []RuleApplication{}, TransactionIDs: []int64{}}
	for i, a := range apps {
		if i < ApplyPreviewSize {
			p.Items = append(p.Items, a)
		}
		p.TransactionIDs = append(p.TransactionIDs, a.TransactionID)
	}
	return p, nil
}

// ApplyRules runs the enabled rules over the given transactions (those of a PreviewApplyRules)
// and writes the result, all in one database transaction with one change_counter bump. The rules
// are evaluated again inside the transaction: a transaction that got tags meanwhile, or that
// the rules no longer change, is left alone. It returns the number of transactions changed.
func ApplyRules(ctx context.Context, conn TxBeginner, ids []int64, texts Texts) (int, error) {
	ids, err := checkBatchIDs(ids)
	if err != nil {
		return 0, err
	}
	n := 0
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		apps, _, err := planApply(ctx, tx, ids, texts)
		if err != nil {
			return err
		}
		for _, a := range apps {
			if err := db.ReplaceSplitTags(ctx, tx, a.splitID, a.final); err != nil {
				return err
			}
			if a.PayeeID != 0 {
				p := a.PayeeID
				if err := db.SetTransactionPayee(ctx, tx, a.TransactionID, &p); err != nil {
					return err
				}
			}
		}
		n = len(apps)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// checkLineTags validates the tags an import gives a line: they exist and no tree gets two of
// them (ErrTagSameTree). It returns the ids to write, sorted.
func checkLineTags(tagIDs []int64, meta map[int64]tagMeta) ([]int64, error) {
	return checkTagSet(tagIDs, meta)
}
