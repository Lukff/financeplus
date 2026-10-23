package mercadopago

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/ledongthuc/pdf"
)

// This file is the only place that touches the PDF library (github.com/ledongthuc/pdf, chosen by
// the M2-S13 spike, see docs/technical-decisions.md). It turns a PDF into rows of text: the glyphs
// of each page are grouped by baseline and ordered left to right, so a movement whose columns
// (Data | Movimentações | Valor em R$) are drawn as separate blocks still reads as one line
// "DD/MM <description> R$ <value>", whatever order the blocks have in the content stream.

// Reasons of ErrCardUnreadable.
const (
	ReasonNotPDF    = "not_pdf"   // the file does not start with the PDF signature
	ReasonEncrypted = "encrypted" // the file is password-protected
	ReasonCorrupt   = "corrupt"   // the PDF structure could not be read
)

// textRun is one piece of text drawn on a page, in points (Y grows upwards).
type textRun struct {
	X, Y, W, Size float64
	S             string
}

// textRow is one rebuilt line of a page.
type textRow struct {
	Page int // 1-based
	Row  int // 1-based, top to bottom within the page
	Text string
}

// isPDF says whether the data starts with the PDF signature (allowing the few bytes of junk the
// specification tolerates before it).
func isPDF(data []byte) bool {
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	return bytes.Contains(head, []byte("%PDF-"))
}

// pdfRows reads every page of a PDF and returns its rebuilt rows. The library panics on some
// malformed input, so a panic is turned into ErrCardUnreadable.
func pdfRows(data []byte) (rows []textRow, err error) {
	if !isPDF(data) {
		return nil, ErrCardUnreadable.With("reason", ReasonNotPDF)
	}
	defer func() {
		if r := recover(); r != nil {
			rows, err = nil, ErrCardUnreadable.With("reason", ReasonCorrupt)
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		if bytes.Contains(data, []byte("/Encrypt")) {
			return nil, ErrCardUnreadable.With("reason", ReasonEncrypted)
		}
		return nil, ErrCardUnreadable.With("reason", ReasonCorrupt)
	}
	n := r.NumPage()
	if n == 0 {
		return nil, ErrCardUnreadable.With("reason", ReasonCorrupt)
	}
	runs := 0
	for i := 1; i <= n; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		var page []textRun
		for _, t := range p.Content().Text {
			page = append(page, textRun{X: t.X, Y: t.Y, W: t.W, Size: t.FontSize, S: t.S})
		}
		runs += len(page)
		for j, text := range buildRows(page) {
			rows = append(rows, textRow{Page: i, Row: j + 1, Text: text})
		}
	}
	if runs == 0 {
		return nil, ErrCardNoText
	}
	return rows, nil
}

// buildRows groups runs whose baselines are within a fraction of the font size into one row
// (top to bottom), orders each row left to right and joins the runs, adding a space where the gap
// between two runs is wider than a quarter of the font size. U+FFFD (a glyph the font's ToUnicode
// map does not cover; in the real invoice it is the space glyph) is read as a space, and runs of
// whitespace collapse into one space. Empty rows are dropped.
func buildRows(runs []textRun) []string {
	if len(runs) == 0 {
		return nil
	}
	sorted := append([]textRun(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Y > sorted[j].Y })

	var groups [][]textRun
	var anchor float64
	for _, t := range sorted {
		tol := 0.35 * t.Size
		if tol < 1 {
			tol = 1
		}
		if len(groups) == 0 || anchor-t.Y > tol {
			groups = append(groups, nil)
			anchor = t.Y
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], t)
	}

	var out []string
	for _, g := range groups {
		sort.SliceStable(g, func(i, j int) bool { return g[i].X < g[j].X })
		var b strings.Builder
		for i, t := range g {
			if i > 0 {
				prev := g[i-1]
				if t.X-(prev.X+prev.W) > 0.25*t.Size {
					b.WriteByte(' ')
				}
			}
			b.WriteString(t.S)
		}
		text := strings.ReplaceAll(b.String(), "�", " ")
		text = strings.Join(strings.Fields(text), " ")
		if text != "" {
			out = append(out, text)
		}
	}
	return out
}

// String is for test failure messages.
func (r textRow) String() string { return fmt.Sprintf("p%d r%d %q", r.Page, r.Row, r.Text) }
