package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/importers"
	"financeplus/internal/ledgers"
)

// RuleService manages the categorization rules of the open ledger and applies them to the
// untagged transactions.
type RuleService struct {
	session *ledgers.Session
}

// NewRuleService returns the service over a session.
func NewRuleService(session *ledgers.Session) *RuleService {
	return &RuleService{session: session}
}

// RuleConditions are what a line must satisfy (all of them). Empty values mean no condition.
type RuleConditions struct {
	// DescriptionOp is "contains", "starts_with", "equals" or "" for no description condition.
	DescriptionOp string `json:"descriptionOp"`
	Description   string `json:"description"`
	PayeeID       int64  `json:"payeeId"`
	// AmountMin and AmountMax bound the absolute amount in centavos (inclusive); null is open.
	AmountMin *int64 `json:"amountMin"`
	AmountMax *int64 `json:"amountMax"`
	// Direction is "in", "out" or "" for either.
	Direction string `json:"direction"`
	AccountID int64  `json:"accountId"`
}

// RuleActions are what a matching rule gives the line: tags (at most one per tree) and a payee.
type RuleActions struct {
	TagIDs  []int64 `json:"tagIds"`
	PayeeID int64   `json:"payeeId"`
}

// RuleInput is the editable part of a rule.
type RuleInput struct {
	Name       string         `json:"name"`
	Enabled    bool           `json:"enabled"`
	Continue   bool           `json:"continue"`
	Conditions RuleConditions `json:"conditions"`
	Actions    RuleActions    `json:"actions"`
}

// Rule is a rule as listed, in evaluation order.
type Rule struct {
	ID int64 `json:"id"`
	// Position is the place in the list, from 0 (evaluated first).
	Position   int            `json:"position"`
	Name       string         `json:"name"`
	Enabled    bool           `json:"enabled"`
	Continue   bool           `json:"continue"`
	Conditions RuleConditions `json:"conditions"`
	Actions    RuleActions    `json:"actions"`
	// PayeeName and SetPayeeName are the names of the payee condition and action ("" when none or
	// deleted).
	PayeeName    string `json:"payeeName"`
	SetPayeeName string `json:"setPayeeName"`
	// Problems lists what is broken: "tag_missing", "payee_missing",
	// "set_payee_missing", "account_missing". A broken rule is skipped.
	Problems []string `json:"problems"`
}

// RuleMatch is an existing transaction a rule matches.
type RuleMatch struct {
	TransactionID int64  `json:"transactionId"`
	Date          string `json:"date"`
	Description   string `json:"description"`
	// Amount is signed centavos from the real account's perspective.
	Amount    int64 `json:"amount"`
	AccountID int64 `json:"accountId"`
}

// RulePreview is how many transactions the conditions match, with the newest ten.
type RulePreview struct {
	Count  int         `json:"count"`
	Recent []RuleMatch `json:"recent"`
}

// RuleApplication is what applying the rules does to one untagged transaction.
type RuleApplication struct {
	RuleMatch
	TagIDs []int64 `json:"tagIds"`
	// PayeeID is set only on transactions without a payee; 0 when unchanged.
	PayeeID   int64  `json:"payeeId"`
	PayeeName string `json:"payeeName"`
	// RuleNames are the rules that matched, in order.
	RuleNames []string `json:"ruleNames"`
}

// RuleApplyPreview is what ApplyToUntagged would change. Untagged is the number of untagged
// transactions looked at.
type RuleApplyPreview struct {
	Total          int               `json:"total"`
	Items          []RuleApplication `json:"items"`
	TransactionIDs []int64           `json:"transactionIds"`
	Untagged       int               `json:"untagged"`
}

func ruleInput(in RuleInput) bookkeeping.RuleInput {
	c, a := in.Conditions, in.Actions
	return bookkeeping.RuleInput{
		Name: in.Name, Enabled: in.Enabled, Continue: in.Continue,
		Conditions: conditionsOf(c),
		Actions:    categorize.Actions{TagIDs: a.TagIDs, PayeeID: a.PayeeID},
	}
}

func conditionsOf(c RuleConditions) categorize.Conditions {
	return categorize.Conditions{
		DescriptionOp: categorize.DescriptionOp(c.DescriptionOp), Description: c.Description,
		PayeeID: c.PayeeID, AmountMin: c.AmountMin, AmountMax: c.AmountMax,
		Direction: categorize.Direction(c.Direction), AccountID: c.AccountID,
	}
}

func ruleDTO(r bookkeeping.RuleInfo, position int) Rule {
	tags := r.Actions.TagIDs
	if tags == nil {
		tags = []int64{}
	}
	return Rule{
		ID: r.ID, Position: position, Name: r.Name, Enabled: r.Enabled, Continue: r.Continue,
		Conditions: RuleConditions{
			DescriptionOp: string(r.DescriptionOp), Description: r.Conditions.Description,
			PayeeID: r.Conditions.PayeeID, AmountMin: r.AmountMin, AmountMax: r.AmountMax,
			Direction: string(r.Direction), AccountID: r.AccountID,
		},
		Actions:   RuleActions{TagIDs: tags, PayeeID: r.Actions.PayeeID},
		PayeeName: r.PayeeName, SetPayeeName: r.SetPayeeName, Problems: r.Problems,
	}
}

func (s *RuleService) find(id int64) (Rule, error) {
	all, err := s.List()
	if err != nil {
		return Rule{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return Rule{}, bookkeeping.ErrRuleNotFound.With("rule_id", id)
}

// List returns every rule in evaluation order, with what is broken in each.
func (s *RuleService) List() ([]Rule, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	all, err := bookkeeping.ListRules(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]Rule, len(all))
	for i, r := range all {
		out[i] = ruleDTO(r, i)
	}
	return out, nil
}

// Create adds a rule at the end of the list. Fails with "rule_name_empty", "rule_name_too_long",
// "rule_no_conditions", "rule_no_actions", "rule_description_op_invalid", "rule_description_empty",
// "rule_description_too_long", "rule_amount_range_invalid", "rule_direction_invalid",
// "rule_account_invalid", "rule_tag_invalid", "rule_tag_same_tree",
// "rule_payee_invalid" or "rule_continue_not_allowed".
func (s *RuleService) Create(in RuleInput) (Rule, error) {
	conn, err := s.session.DB()
	if err != nil {
		return Rule{}, err
	}
	r, err := bookkeeping.CreateRule(context.Background(), conn, ruleInput(in))
	if err != nil {
		return Rule{}, err
	}
	return s.find(r.ID)
}

// Update changes a rule, keeping its place. Fails like Create, or with "rule_not_found".
func (s *RuleService) Update(id int64, in RuleInput) (Rule, error) {
	conn, err := s.session.DB()
	if err != nil {
		return Rule{}, err
	}
	if _, err := bookkeeping.UpdateRule(context.Background(), conn, id, ruleInput(in)); err != nil {
		return Rule{}, err
	}
	return s.find(id)
}

// Duplicate copies a rule, with the given name, right after the original.
func (s *RuleService) Duplicate(id int64, name string) (Rule, error) {
	conn, err := s.session.DB()
	if err != nil {
		return Rule{}, err
	}
	r, err := bookkeeping.DuplicateRule(context.Background(), conn, id, name)
	if err != nil {
		return Rule{}, err
	}
	return s.find(r.ID)
}

// Delete removes a rule. Transactions keep the tags it gave them.
func (s *RuleService) Delete(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.DeleteRule(context.Background(), conn, id)
}

// SetEnabled turns a rule on or off.
func (s *RuleService) SetEnabled(id int64, enabled bool) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.SetRuleEnabled(context.Background(), conn, id, enabled)
}

// Move puts a rule at a position of the list (0 is first). Fails with "rule_move_invalid".
func (s *RuleService) Move(id int64, position int) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return bookkeeping.MoveRule(context.Background(), conn, id, position)
}

// Preview counts the existing transactions the conditions match and lists the newest ten.
// Nothing is validated or written.
func (s *RuleService) Preview(c RuleConditions) (RulePreview, error) {
	conn, err := s.session.DB()
	if err != nil {
		return RulePreview{}, err
	}
	p, err := bookkeeping.PreviewRule(context.Background(), conn, conditionsOf(c), importers.RuleTexts)
	if err != nil {
		return RulePreview{}, err
	}
	out := RulePreview{Count: p.Count, Recent: make([]RuleMatch, len(p.Recent))}
	for i, m := range p.Recent {
		out.Recent[i] = matchDTO(m)
	}
	return out, nil
}

func matchDTO(m bookkeeping.RuleMatch) RuleMatch {
	return RuleMatch{TransactionID: m.TransactionID, Date: m.Date, Description: m.Description, Amount: m.Amount, AccountID: m.AccountID}
}

// PreviewApply says what running the enabled rules over the untagged transactions would
// change, without writing anything.
func (s *RuleService) PreviewApply() (RuleApplyPreview, error) {
	conn, err := s.session.DB()
	if err != nil {
		return RuleApplyPreview{}, err
	}
	ctx := context.Background()
	p, err := bookkeeping.PreviewApplyRules(ctx, conn, importers.RuleTexts)
	if err != nil {
		return RuleApplyPreview{}, err
	}
	rules, err := bookkeeping.ListRules(ctx, conn)
	if err != nil {
		return RuleApplyPreview{}, err
	}
	ruleNames := map[int64]string{}
	for _, r := range rules {
		ruleNames[r.ID] = r.Name
	}
	payees, err := bookkeeping.ListPayees(ctx, conn)
	if err != nil {
		return RuleApplyPreview{}, err
	}
	payeeNames := map[int64]string{}
	for _, x := range payees {
		payeeNames[x.ID] = x.Name
	}
	out := RuleApplyPreview{Total: p.Total, Untagged: p.Untagged, TransactionIDs: p.TransactionIDs,
		Items: make([]RuleApplication, len(p.Items))}
	for i, a := range p.Items {
		names := make([]string, len(a.RuleIDs))
		for j, id := range a.RuleIDs {
			names[j] = ruleNames[id]
		}
		out.Items[i] = RuleApplication{RuleMatch: matchDTO(a.RuleMatch),
			TagIDs: a.TagIDs, PayeeID: a.PayeeID, PayeeName: payeeNames[a.PayeeID], RuleNames: names}
	}
	return out, nil
}

// ApplyToUntagged runs the enabled rules over the given transactions (from PreviewApply) in one
// step and returns how many changed. Transactions tagged meanwhile are left alone.
func (s *RuleService) ApplyToUntagged(ids []int64) (int, error) {
	conn, err := s.session.DB()
	if err != nil {
		return 0, err
	}
	return bookkeeping.ApplyRules(context.Background(), conn, ids, importers.RuleTexts)
}
