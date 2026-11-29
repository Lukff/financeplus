package importers

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/textfold"
)

type TransferSource string

const (
	// TransferFromRule: a rule sets the account; the review fills it in.
	TransferFromRule TransferSource = "rule"
	// TransferFromHistory: the same description was last recorded as a transfer to the account; the
	// review only offers it.
	TransferFromHistory TransferSource = "history"
)

// TransferProposal is the other account proposed for a line, which would make it a transfer
// between the user's own accounts.
type TransferProposal struct {
	AccountID int64
	Source    TransferSource
	// RuleID is the rule of a "rule" proposal, else 0.
	RuleID int64
}

type pastKey struct {
	description string // folded
	incoming    bool
}

// transferProposer proposes the other account of the lines imported into one account: from the
// rules first, else from how the account's imports last recorded the same description in the same
// direction. The history is only consulted for a line no rule matches.
type transferProposer struct {
	ctx       context.Context
	q         db.Querier
	accountID int64
	rules     bookkeeping.RuleBook
	last      map[pastKey]int64 // the other account of the last such line, 0 when it was no transfer
}

func loadTransferProposer(ctx context.Context, q db.Querier, accountID int64, rules bookkeeping.RuleBook) (transferProposer, error) {
	past, err := db.ListImportedDescriptions(ctx, q, accountID)
	if err != nil {
		return transferProposer{}, err
	}
	p := transferProposer{ctx: ctx, q: q, accountID: accountID, rules: rules, last: make(map[pastKey]int64, len(past))}
	for _, d := range past {
		p.last[pastKey{textfold.Fold(d.Description), d.Amount > 0}] = d.OtherAccountID
	}
	return p, nil
}

func (p transferProposer) propose(l categorize.Line) (*TransferProposal, error) {
	qty := l.Amount
	if l.Quantity != nil {
		qty = *l.Quantity
	}
	if qty == 0 {
		return nil, nil
	}
	res := p.rules.Match(l)
	if res.CounterpartID != 0 {
		return &TransferProposal{AccountID: res.CounterpartID, Source: TransferFromRule, RuleID: res.CounterpartRuleID}, nil
	}
	if len(res.RuleIDs) > 0 {
		return nil, nil
	}
	other := p.last[pastKey{textfold.Fold(l.Description), qty > 0}]
	if other == p.accountID || !p.rules.Refs.Counterparts[other] {
		return nil, nil
	}
	// The review's picker does not list a hidden account, so the history does not offer one.
	a, err := db.GetAccount(p.ctx, p.q, other)
	if err != nil || a.Hidden {
		return nil, err
	}
	return &TransferProposal{AccountID: other, Source: TransferFromHistory}, nil
}

// proposeTransfers fills PlannedLine.Transfer. Only a new line that matches no forecast takes one:
// the others already have something to be reconciled with.
func proposeTransfers(ctx context.Context, q db.Querier, accountID int64, p *ImportPlan) error {
	proposer, err := loadTransferProposer(ctx, q, accountID, p.cat.Rules)
	if err != nil {
		return err
	}
	for i := range p.Lines {
		l := &p.Lines[i]
		if l.Status != StatusNew || l.Forecast != nil {
			continue
		}
		if l.Transfer, err = proposer.propose(ruleLine(accountID, l.Line, l.Payee.PayeeID, l.MainAmount)); err != nil {
			return err
		}
	}
	return nil
}
