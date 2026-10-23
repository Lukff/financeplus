// Package ofx is the generic OFX importer: it reads OFX 1.x (SGML) and 2.x (XML) bank and credit
// card statements. It is stdlib-only: a single tolerant tag scanner serves both syntaxes, so
// files with unclosed tags, mixed line endings, byte-order marks or vendor extensions are read
// the same way. It registers itself as the "ofx" importer.
package ofx

import (
	"bytes"
	"strings"

	"financeplus/internal/errs"
	"financeplus/internal/importers"
)

// SourceID is the importer ID stored in import_batches.source.
const SourceID = "ofx"

// Domain errors of the OFX importer. Params carry the line and/or tag involved.
var (
	// ErrNotOFX: the content is not an OFX document.
	ErrNotOFX = errs.New("ofx_not_ofx")
	// ErrUnsupportedEncoding: the declared encoding or charset is not supported.
	ErrUnsupportedEncoding = errs.New("ofx_unsupported_encoding")
	// ErrNoStatement: no bank or credit card statement with transactions was found.
	ErrNoStatement = errs.New("ofx_no_statement")
	// ErrMultipleStatements: the file holds more than one statement; reading only one would
	// silently drop money.
	ErrMultipleStatements = errs.New("ofx_multiple_statements")
	// ErrInvalidDate: a date value could not be read (params: tag, line, value).
	ErrInvalidDate = errs.New("ofx_invalid_date")
	// ErrInvalidAmount: an amount could not be read (params: tag, line, value).
	ErrInvalidAmount = errs.New("ofx_invalid_amount")
)

func init() { importers.Register(Importer{}) }

// Importer implements importers.Importer for OFX files.
type Importer struct{}

func (Importer) ID() string          { return SourceID }
func (Importer) DisplayName() string { return "OFX" }
func (Importer) AccountKinds() []importers.AccountKind {
	return []importers.AccountKind{importers.KindBank, importers.KindCreditCard}
}

// Extensions: OFX statements usually end in .ofx; some banks use the .qfx variant of the format.
func (Importer) Extensions() []string { return []string{"ofx", "qfx"} }

// Detect looks at the first bytes only, regardless of the file extension: OFX 1.x starts with
// the OFXHEADER line, OFX 2.x with an XML declaration and an <?OFX ...?> instruction.
func (Importer) Detect(data []byte) importers.Confidence {
	data = bytes.TrimPrefix(data, utf8BOM)
	if len(data) > 1024 {
		data = data[:1024]
	}
	s := strings.ToUpper(strings.TrimLeft(string(data), " \t\r\n"))
	switch {
	case strings.HasPrefix(s, "OFXHEADER:"):
		return 95
	case strings.Contains(s, "<?OFX") && strings.HasPrefix(s, "<?XML"):
		return 95
	case strings.Contains(s, "<?OFX"):
		return 90
	case strings.Contains(s, "<OFX>"):
		return 70
	}
	return 0
}

// Parse reads a whole OFX file.
func (Importer) Parse(data []byte) (importers.Statement, error) {
	text, err := decode(data)
	if err != nil {
		return importers.Statement{}, err
	}
	return parseText(text)
}
