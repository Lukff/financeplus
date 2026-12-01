package services

import (
	"context"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/categorize"
	"financeplus/internal/db"
	"financeplus/internal/importers"
)

func statementInfo(imp importers.Importer, st importers.Statement) StatementInfo {
	i := st.Info
	return StatementInfo{
		Source: i.SourceID, SourceName: imp.DisplayName(), AccountKind: string(i.AccountKind),
		Currency: i.Currency, PeriodStart: i.PeriodStart, PeriodEnd: i.PeriodEnd,
		Balance: i.Balance, BalanceDate: i.BalanceDate, ExternalAccountID: i.ExternalAccountID,
		LineCount: len(st.Lines), CardInvoice: cardInvoiceDTO(i.CardInvoice),
	}
}

func cardInvoiceDTO(c *importers.CardInvoice) *ImportCardInvoice {
	if c == nil {
		return nil
	}
	out := &ImportCardInvoice{
		ClosingDate: c.ClosingDate, NextClosingDate: c.NextClosingDate, DueDate: c.DueDate,
		Total: c.Total, PreviousTotal: c.PreviousTotal, PaymentsAndCredits: c.PaymentsAndCredits,
		Purchases: c.Purchases, Fees: c.Fees, Interest: c.Interest, LateFees: c.LateFees,
		LimitTotal: c.LimitTotal, LimitUsed: c.LimitUsed, LimitAvailable: c.LimitAvailable,
		Cards: []ImportInvoiceCard{}, SummaryOnlyCharges: []ImportInvoiceCharge{},
	}
	for _, card := range c.Cards {
		out.Cards = append(out.Cards, ImportInvoiceCard{Last4: card.Last4, Total: card.Total, LineCount: card.LineCount})
	}
	for _, ch := range c.SummaryOnlyCharges {
		out.SummaryOnlyCharges = append(out.SummaryOnlyCharges, ImportInvoiceCharge{Kind: ch.Kind, Amount: ch.Amount})
	}
	return out
}

func balanceDTO(b *importers.BalanceCheck) *ImportBalanceCheck {
	if b == nil {
		return nil
	}
	return &ImportBalanceCheck{Date: b.Date, StatementBalance: b.StatementBalance,
		LedgerBalance: b.LedgerBalance, Difference: b.Difference}
}

func planDTO(imp importers.Importer, st importers.Statement, p importers.ImportPlan, ruleNames map[int64]string) ImportPlan {
	out := ImportPlan{
		FileName: p.Input.FileName, FileSHA256: p.Input.FileSHA256, AccountID: p.Input.AccountID,
		AccountCurrency: p.AccountCurrency, MainCurrency: p.MainCurrency,
		Statement: statementInfo(imp, st), KindMismatch: p.KindMismatch,
		PeriodStart: p.PeriodStart, PeriodEnd: p.PeriodEnd,
		Lines: make([]ImportPlanLine, 0, len(p.Lines)),
		Counts: ImportCounts{New: p.Counts.New, Duplicate: p.Counts.Duplicate,
			PossibleDuplicate: p.Counts.PossibleDuplicate, TransferPair: p.Counts.TransferPair},
		Balance: balanceDTO(p.Balance), SameFileBatchID: p.SameFileBatchID,
		OverdueForecasts: overdueDTOs(p.Overdue),
	}
	for _, l := range p.Lines {
		acts := []string{}
		for _, a := range l.AllowedActions() {
			acts = append(acts, string(a))
		}
		sides := make([]ImportTransferSide, len(l.TransferSides))
		for i, s := range l.TransferSides {
			sides[i] = ImportTransferSide{TransactionID: s.TransactionID, AccountID: s.AccountID, Date: s.Date,
				Description: s.Description}
		}
		out.Lines = append(out.Lines, ImportPlanLine{
			Index: l.Index, Date: l.Line.Date, Time: l.Line.Time, Amount: l.Line.Amount,
			MainAmount: l.MainAmount, RateDate: l.RateDate,
			Description: l.Line.Description, ExternalID: l.Line.ExternalID, Status: string(l.Status),
			DefaultAction: string(l.Default), AllowedActions: acts,
			MatchTransactionID: l.MatchTransactionID, MatchAccountID: l.MatchAccountID,
			MatchDate: l.MatchDate, MatchDescription: l.MatchDescription,
			TransferSides: sides,
			Payee: ImportPayeeProposal{
				Source: string(l.Payee.Source), PayeeID: l.Payee.PayeeID, Name: l.Payee.Name,
				AliasID: l.Payee.AliasID, RuleID: l.Payee.RuleID, RuleName: ruleNames[l.Payee.RuleID],
				AliasPattern:   l.Payee.AliasPattern,
				MaskedDocument: l.Payee.Cleaned.MaskedDocument, Bank: l.Payee.Cleaned.Bank,
			},
			Rules:            ruleProposal(l.Rules, ruleNames),
			Suggestion:       suggestionDTO(l.Suggestion, ruleNames),
			Transfer:         transferDTO(l.Transfer, ruleNames),
			CleanedName:      l.Payee.Cleaned.Name,
			Forecast:         forecastMatchDTO(l.Forecast),
			InstallmentOffer: offerDTO(l.PlanOffer),
			Discount:         discountDTO(l.Discount),
		})
	}
	return out
}

func listRuleNames(ctx context.Context, conn db.Querier) (map[int64]string, error) {
	rules, err := bookkeeping.ListRules(ctx, conn)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(rules))
	for _, r := range rules {
		names[r.ID] = r.Name
	}
	return names, nil
}

func suggestionDTO(s categorize.Suggestion, names map[int64]string) ImportSuggestion {
	return ImportSuggestion{
		TagID: s.TagID, Source: string(s.Source), Confidence: string(s.Confidence),
		RuleID: s.RuleID, RuleName: names[s.RuleID], Support: s.Support, Total: s.Total,
	}
}

func transferDTO(t *importers.TransferProposal, names map[int64]string) *ImportTransferProposal {
	if t == nil {
		return nil
	}
	return &ImportTransferProposal{AccountID: t.AccountID, Source: string(t.Source), RuleID: t.RuleID, RuleName: names[t.RuleID]}
}

func ruleProposal(r categorize.Result, names map[int64]string) ImportRuleProposal {
	out := ImportRuleProposal{TagIDs: []int64{}, TagRuleIDs: []int64{}, Rules: []ImportRuleRef{}}
	out.TagIDs = append(out.TagIDs, r.TagIDs...)
	out.TagRuleIDs = append(out.TagRuleIDs, r.TagRuleIDs...)
	for _, id := range r.RuleIDs {
		out.Rules = append(out.Rules, ImportRuleRef{ID: id, Name: names[id]})
	}
	return out
}

func overdueDTOs(in []importers.ForecastCandidate) []ImportForecastCandidate {
	out := make([]ImportForecastCandidate, len(in))
	for i, c := range in {
		out[i] = forecastCandidateDTO(c)
	}
	return out
}
