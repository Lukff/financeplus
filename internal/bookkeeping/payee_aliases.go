package bookkeeping

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"financeplus/internal/db"
	"financeplus/internal/errs"
)

// Domain errors of payee aliases.
var (
	ErrAliasNotFound = errs.New("payee_alias_not_found")
	// ErrAliasPatternEmpty: the pattern has nothing left after normalization.
	ErrAliasPatternEmpty   = errs.New("payee_alias_pattern_empty")
	ErrAliasPatternTooLong = errs.New("payee_alias_pattern_too_long")
	// ErrAliasMatchInvalid (param match_type): not one of equals, starts_with, contains.
	ErrAliasMatchInvalid = errs.New("payee_alias_match_invalid")
	// ErrAliasExists (params pattern, match_type, alias_id): the same pattern and match type already
	// points somewhere.
	ErrAliasExists = errs.New("payee_alias_exists")
)

// MatchType says how an alias pattern is compared with a description.
type MatchType string

const (
	MatchEquals     MatchType = db.AliasEquals
	MatchStartsWith MatchType = db.AliasStartsWith
	MatchContains   MatchType = db.AliasContains
)

// Valid reports whether t is one of the three match types.
func (t MatchType) Valid() bool {
	return t == MatchEquals || t == MatchStartsWith || t == MatchContains
}

// MaxAliasPatternLength bounds an alias pattern, in characters.
const MaxAliasPatternLength = 200

var installmentSuffix = regexp.MustCompile(`\s*-\s*parcela\s+\d+\s*/\s*\d+\s*$`)

// MatchKey is the normal form aliases and descriptions are compared in: the fingerprint
// normalization (trimmed, whitespace collapsed, case-folded, accents kept) plus the removal of an
// installment suffix ("- Parcela 2/6"), so every installment of a purchase matches the same
// alias. It is for matching only; the stored description stays raw.
func MatchKey(s string) string {
	key := strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.TrimSpace(installmentSuffix.ReplaceAllString(key, ""))
}

// AliasInput is the editable part of an alias.
type AliasInput struct {
	Pattern   string // normalized with MatchKey before it is stored
	MatchType MatchType
	PayeeID   int64
}

// AliasInfo is an alias with its payee's name.
type AliasInfo struct {
	ID                 int64
	Pattern            string
	MatchType          MatchType
	PayeeID            int64
	PayeeName          string
	CreatedFromBatchID int64
	CreatedAt          string
}

func checkAlias(in AliasInput) (string, error) {
	if !in.MatchType.Valid() {
		return "", ErrAliasMatchInvalid.With("match_type", string(in.MatchType))
	}
	pattern := MatchKey(in.Pattern)
	if pattern == "" {
		return "", ErrAliasPatternEmpty
	}
	if utf8.RuneCountInString(pattern) > MaxAliasPatternLength {
		return "", ErrAliasPatternTooLong.With("max", MaxAliasPatternLength)
	}
	return pattern, nil
}

func loadAlias(ctx context.Context, q db.Querier, id int64) (db.PayeeAlias, error) {
	a, err := db.GetPayeeAlias(ctx, q, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.PayeeAlias{}, ErrAliasNotFound.With("alias_id", id)
	}
	return a, err
}

// ListAliases returns every alias with its payee's name, oldest first.
func ListAliases(ctx context.Context, q db.Querier) ([]AliasInfo, error) {
	aliases, err := db.ListPayeeAliases(ctx, q)
	if err != nil {
		return nil, err
	}
	payees, err := db.ListPayees(ctx, q)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, p := range payees {
		names[p.ID] = p.Name
	}
	out := make([]AliasInfo, len(aliases))
	for i, a := range aliases {
		out[i] = AliasInfo{
			ID: a.ID, Pattern: a.Pattern, MatchType: MatchType(a.MatchType), PayeeID: a.PayeeID,
			PayeeName: names[a.PayeeID], CreatedFromBatchID: a.CreatedFromBatchID, CreatedAt: a.CreatedAt,
		}
	}
	return out, nil
}

// CreateAlias adds an alias. The pattern must not equal another alias with the same match type
// (ErrAliasExists) and the payee must exist.
func CreateAlias(ctx context.Context, conn TxBeginner, in AliasInput) (AliasInfo, error) {
	pattern, err := checkAlias(in)
	if err != nil {
		return AliasInfo{}, err
	}
	var out AliasInfo
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadPayee(ctx, tx, in.PayeeID); err != nil {
			return err
		}
		if dup, ok, err := db.FindPayeeAlias(ctx, tx, pattern, string(in.MatchType)); err != nil {
			return err
		} else if ok {
			return ErrAliasExists.With("pattern", pattern, "match_type", string(in.MatchType), "alias_id", dup.ID)
		}
		id, err := db.InsertPayeeAlias(ctx, tx, db.PayeeAlias{Pattern: pattern, MatchType: string(in.MatchType), PayeeID: in.PayeeID})
		if err != nil {
			return err
		}
		out, err = getAlias(ctx, tx, id)
		return err
	})
	return out, err
}

// UpdateAlias changes an alias's pattern, match type and payee under the rules of CreateAlias.
// Transactions already carrying the payee are not touched.
func UpdateAlias(ctx context.Context, conn TxBeginner, id int64, in AliasInput) (AliasInfo, error) {
	pattern, err := checkAlias(in)
	if err != nil {
		return AliasInfo{}, err
	}
	var out AliasInfo
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadAlias(ctx, tx, id); err != nil {
			return err
		}
		if _, err := loadPayee(ctx, tx, in.PayeeID); err != nil {
			return err
		}
		if dup, ok, err := db.FindPayeeAlias(ctx, tx, pattern, string(in.MatchType)); err != nil {
			return err
		} else if ok && dup.ID != id {
			return ErrAliasExists.With("pattern", pattern, "match_type", string(in.MatchType), "alias_id", dup.ID)
		}
		if err := db.UpdatePayeeAlias(ctx, tx, id, pattern, string(in.MatchType), in.PayeeID); err != nil {
			return err
		}
		out, err = getAlias(ctx, tx, id)
		return err
	})
	return out, err
}

// DeleteAlias removes an alias. Past transactions keep their payee.
func DeleteAlias(ctx context.Context, conn TxBeginner, id int64) error {
	return inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := loadAlias(ctx, tx, id); err != nil {
			return err
		}
		return db.DeletePayeeAlias(ctx, tx, id)
	})
}

func getAlias(ctx context.Context, q db.Querier, id int64) (AliasInfo, error) {
	all, err := ListAliases(ctx, q)
	if err != nil {
		return AliasInfo{}, err
	}
	for _, a := range all {
		if a.ID == id {
			return a, nil
		}
	}
	return AliasInfo{}, ErrAliasNotFound.With("alias_id", id)
}

// ResolvePayee turns a reference into the payee id a line of this import gets: an existing payee by
// ID, else one by name (reused when a payee with that name ignoring case and accents exists,
// created otherwise). It returns nil for a reference with neither.
func (w *ImportWriter) ResolvePayee(ref PayeeRef) (*int64, error) {
	return resolvePayee(w.ctx, w.tx, ref)
}

// RememberAlias records that descriptions matching pattern (compared as MatchKey) belong to the
// payee. An alias with the same pattern and match type is pointed at the payee; otherwise a new one
// is created, remembering the batch. An empty pattern is ignored.
func (w *ImportWriter) RememberAlias(batchID int64, pattern string, matchType MatchType, payeeID int64) error {
	pattern = MatchKey(pattern)
	if pattern == "" || !matchType.Valid() || utf8.RuneCountInString(pattern) > MaxAliasPatternLength {
		return nil
	}
	existing, ok, err := db.FindPayeeAlias(w.ctx, w.tx, pattern, string(matchType))
	if err != nil {
		return err
	}
	if ok {
		if existing.PayeeID == payeeID {
			return nil
		}
		return db.UpdatePayeeAlias(w.ctx, w.tx, existing.ID, pattern, string(matchType), payeeID)
	}
	_, err = db.InsertPayeeAlias(w.ctx, w.tx, db.PayeeAlias{
		Pattern: pattern, MatchType: string(matchType), PayeeID: payeeID, CreatedFromBatchID: batchID,
	})
	return err
}
