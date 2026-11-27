package ofx

import (
	"html"
	"strings"

	"financeplus/internal/currency"
	"financeplus/internal/importers"
)

type tokenKind int

const (
	tokOpen tokenKind = iota
	tokClose
	tokText
)

type token struct {
	kind tokenKind
	name string // upper-case tag name, for open and close
	text string // for text: entity-decoded and trimmed (never empty)
	line int
}

func isNameByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-' || c == ':'
}

// tokenize splits OFX text (SGML or XML) into open tags, close tags and text. Processing
// instructions, comments and declarations are skipped. Attributes inside a tag are ignored.
func tokenize(s string) []token {
	var toks []token
	line := 1
	i := 0
	textStart := -1
	textLine := 1
	flush := func(end int) {
		if textStart < 0 {
			return
		}
		t := strings.TrimSpace(html.UnescapeString(s[textStart:end]))
		if t != "" {
			toks = append(toks, token{kind: tokText, text: t, line: textLine})
		}
		textStart = -1
	}
	for i < len(s) {
		c := s[i]
		if c == '\n' {
			line++
		}
		if c != '<' {
			if textStart < 0 {
				textStart, textLine = i, line
			}
			i++
			continue
		}
		// A tag only if '<' is followed by a name, '/', '?' or '!' and a '>' exists.
		end := strings.IndexByte(s[i:], '>')
		if end < 0 || i+1 >= len(s) {
			if textStart < 0 {
				textStart, textLine = i, line
			}
			i++
			continue
		}
		body := s[i+1 : i+end]
		switch {
		case body == "":
		case body[0] == '?' || body[0] == '!':
			flush(i)
			line += strings.Count(body, "\n")
			i += end + 1
			continue
		case body[0] == '/' || isNameByte(body[0]):
		default:
			if textStart < 0 {
				textStart, textLine = i, line
			}
			i++
			continue
		}
		if body == "" {
			if textStart < 0 {
				textStart, textLine = i, line
			}
			i++
			continue
		}
		flush(i)
		kind := tokOpen
		if body[0] == '/' {
			kind = tokClose
			body = body[1:]
		}
		n := 0
		for n < len(body) && isNameByte(body[n]) {
			n++
		}
		if n > 0 {
			toks = append(toks, token{kind: kind, name: strings.ToUpper(body[:n]), line: line})
		}
		line += strings.Count(s[i:i+end], "\n")
		i += end + 1
	}
	flush(len(s))
	return toks
}

type builder struct {
	info       importers.StatementInfo
	lines      []importers.StatementLine
	rawAmounts []rawAmt
	hasBalAmt  bool
	rawBalAmt  string
	rawBalLine int
	stmts      int
	stack      []string
	cur        *rawTxn
	stmtSeq    bool
	err        error
}

type rawAmt struct {
	raw        string
	startLine  int
	amountLine int
	hasAmount  bool
}

type rawTxn struct {
	startLine            int
	date, amount, fitid  string
	dateLine, amountLine int
	hasDate, hasAmount   bool
	memo, name           string
	hasMemo              bool
}

func (b *builder) parent() string {
	if len(b.stack) == 0 {
		return ""
	}
	return b.stack[len(b.stack)-1]
}

// popTo closes the nearest open element called name (and everything opened inside it, which is
// how unclosed SGML tags get closed). Without a match nothing happens.
func (b *builder) popTo(name string) {
	idx := -1
	for i := len(b.stack) - 1; i >= 0; i-- {
		if b.stack[i] == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	for len(b.stack) > idx {
		b.popOne()
	}
}

func (b *builder) popOne() {
	top := b.stack[len(b.stack)-1]
	b.stack = b.stack[:len(b.stack)-1]
	if top == "STMTTRN" {
		b.finishTxn()
	}
}

func (b *builder) finishTxn() {
	t := b.cur
	b.cur = nil
	if t == nil || b.err != nil || !b.stmtSeq {
		return
	}
	var l importers.StatementLine
	date, clock, ok := parseDate(t.date)
	if !t.hasDate || !ok {
		b.err = ErrInvalidDate.With("tag", "DTPOSTED", "line", t.startLine, "value", t.date)
		if t.hasDate {
			b.err = ErrInvalidDate.With("tag", "DTPOSTED", "line", t.dateLine, "value", t.date)
		}
		return
	}
	if !t.hasAmount {
		b.err = ErrInvalidAmount.With("tag", "TRNAMT", "line", t.startLine, "value", t.amount)
		return
	}
	l.Date, l.Time = date, clock
	l.ExternalID = t.fitid
	// MEMO verbatim; NAME only when there is no memo.
	if t.hasMemo {
		l.Description = t.memo
	} else {
		l.Description = t.name
	}
	b.lines = append(b.lines, l)
	b.rawAmounts = append(b.rawAmounts, rawAmt{
		raw:        t.amount,
		startLine:  t.startLine,
		amountLine: t.amountLine,
		hasAmount:  t.hasAmount,
	})
}

func (b *builder) open(tok token) {
	switch tok.name {
	case "STMTRS", "CCSTMTRS":
		b.stmts++
		if b.stmts > 1 {
			b.err = ErrMultipleStatements.With("tag", tok.name, "line", tok.line)
			return
		}
		b.stmtSeq = true
		b.info.AccountKind = importers.KindBank
		if tok.name == "CCSTMTRS" {
			b.info.AccountKind = importers.KindCreditCard
		}
	case "STMTTRN":
		// A new transaction implicitly closes a previous one whose closing tag is missing.
		b.popTo("STMTTRN")
		if b.stmtSeq {
			b.cur = &rawTxn{startLine: tok.line}
		}
	}
	b.stack = append(b.stack, tok.name)
}

func (b *builder) leaf(tok token, val string) {
	if !b.stmtSeq || b.err != nil {
		return
	}
	parent := b.parent()
	if b.cur != nil && parent == "STMTTRN" {
		t := b.cur
		switch tok.name {
		case "DTPOSTED":
			t.date, t.hasDate, t.dateLine = val, true, tok.line
		case "TRNAMT":
			t.amount, t.hasAmount, t.amountLine = val, true, tok.line
		case "FITID":
			t.fitid = val
		case "MEMO":
			t.memo, t.hasMemo = val, true
		case "NAME":
			t.name = val
		}
		return
	}
	switch parent {
	case "STMTRS", "CCSTMTRS":
		if tok.name == "CURDEF" {
			b.info.Currency = val
		}
	case "BANKACCTFROM", "CCACCTFROM":
		switch tok.name {
		case "BANKID":
			b.info.BankID = val
		case "BRANCHID":
			b.info.BranchID = val
		case "ACCTID":
			b.info.ExternalAccountID = val
		case "ACCTTYPE":
			b.info.AccountType = val
		}
	case "BANKTRANLIST":
		switch tok.name {
		case "DTSTART", "DTEND":
			d, _, ok := parseDate(val)
			if !ok {
				b.err = ErrInvalidDate.With("tag", tok.name, "line", tok.line, "value", val)
				return
			}
			if tok.name == "DTSTART" {
				b.info.PeriodStart = d
			} else {
				b.info.PeriodEnd = d
			}
		}
	case "LEDGERBAL":
		switch tok.name {
		case "BALAMT":
			b.hasBalAmt = true
			b.rawBalAmt = val
			b.rawBalLine = tok.line
		case "DTASOF":
			d, _, ok := parseDate(val)
			if !ok {
				b.err = ErrInvalidDate.With("tag", tok.name, "line", tok.line, "value", val)
				return
			}
			b.info.BalanceDate = d
		}
	}
}

func parseText(s string) (importers.Statement, error) {
	toks := tokenize(s)
	hasOFX := false
	for _, t := range toks {
		if t.kind == tokOpen && t.name == "OFX" {
			hasOFX = true
			break
		}
	}
	if !hasOFX {
		return importers.Statement{}, ErrNotOFX
	}

	b := &builder{}
	b.info.SourceID = SourceID
	for i := 0; i < len(toks) && b.err == nil; i++ {
		tok := toks[i]
		switch tok.kind {
		case tokOpen:
			if i+1 < len(toks) && toks[i+1].kind == tokText {
				b.leaf(tok, toks[i+1].text)
				i++
				continue
			}
			b.open(tok)
		case tokClose:
			b.popTo(tok.name)
		case tokText:
			// Stray text between aggregates: ignored.
		}
	}
	if b.err != nil {
		return importers.Statement{}, b.err
	}
	for len(b.stack) > 0 {
		b.popOne()
	}
	if b.err != nil {
		return importers.Statement{}, b.err
	}
	if b.stmts == 0 || len(b.lines) == 0 {
		return importers.Statement{}, ErrNoStatement
	}
	if err := b.resolveAmounts(); err != nil {
		return importers.Statement{}, err
	}
	return importers.Statement{Info: b.info, Lines: b.lines}, nil
}

func (b *builder) resolveAmounts() error {
	decimals := 2
	if b.info.Currency != "" {
		if d, ok := currency.Decimals(b.info.Currency); ok {
			decimals = d
		}
	}
	for i, ra := range b.rawAmounts {
		amt, ok := parseAmount(ra.raw, decimals)
		if !ok {
			return ErrInvalidAmount.With("tag", "TRNAMT", "line", ra.amountLine, "value", ra.raw)
		}
		b.lines[i].Amount = amt
	}
	if b.hasBalAmt {
		n, ok := parseAmount(b.rawBalAmt, decimals)
		if !ok {
			return ErrInvalidAmount.With("tag", "BALAMT", "line", b.rawBalLine, "value", b.rawBalAmt)
		}
		b.info.Balance = &n
	}
	return nil
}
