package ofx

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// cp1252High maps bytes 0x80-0x9F of Windows-1252 to runes (0 marks the undefined ones, which
// are kept as the matching C1 control, like browsers do).
var cp1252High = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

func decodeCP1252(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		switch {
		case c < 0x80, c >= 0xA0:
			sb.WriteRune(rune(c))
		default:
			sb.WriteRune(cp1252High[c-0x80])
		}
	}
	return sb.String()
}

func decodeLatin1(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

var xmlDecl = regexp.MustCompile(`(?i)^\s*<\?xml[^>]*?encoding\s*=\s*["']([^"']+)["']`)

// decode removes the byte-order mark and converts the bytes to UTF-8 text following the
// encoding the file declares (OFX header for 1.x, XML declaration for 2.x).
func decode(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, utf8BOM)
	// UTF-16 is not supported (and cannot be sniffed by the rest of the pipeline).
	if len(data) >= 2 && ((data[0] == 0xFF && data[1] == 0xFE) || (data[0] == 0xFE && data[1] == 0xFF)) {
		return "", ErrUnsupportedEncoding.With("encoding", "UTF-16")
	}

	head := data
	if len(head) > 2048 {
		head = head[:2048]
	}
	headText := string(head)

	var encoding, charset string
	if m := xmlDecl.FindStringSubmatch(headText); m != nil {
		// OFX 2.x: the XML declaration is authoritative.
		return decodeByName(data, strings.ToUpper(strings.TrimSpace(m[1])), "")
	}
	// OFX 1.x: KEY:VALUE header lines, up to the first tag.
	if i := strings.IndexByte(headText, '<'); i >= 0 {
		headText = headText[:i]
	}
	for _, line := range strings.FieldsFunc(headText, isEOL) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "ENCODING":
			encoding = strings.ToUpper(strings.TrimSpace(v))
		case "CHARSET":
			charset = strings.ToUpper(strings.TrimSpace(v))
		}
	}
	return decodeByName(data, encoding, charset)
}

// decodeByName applies the declared encoding / charset pair.
func decodeByName(data []byte, encoding, charset string) (string, error) {
	switch encoding {
	case "", "NONE", "UTF-8", "UTF8", "USASCII", "US-ASCII", "ASCII":
	case "ISO-8859-1", "LATIN1", "WINDOWS-1252", "CP1252":
		charset = encoding
	default:
		return "", ErrUnsupportedEncoding.With("encoding", encoding, "charset", charset)
	}
	explicitUTF8 := encoding == "UTF-8" || encoding == "UTF8"

	switch charset {
	case "1252", "WINDOWS-1252", "CP1252":
		if explicitUTF8 && utf8.Valid(data) {
			return string(data), nil
		}
		return decodeCP1252(data), nil
	case "ISO-8859-1", "LATIN1", "8859-1":
		if explicitUTF8 && utf8.Valid(data) {
			return string(data), nil
		}
		return decodeLatin1(data), nil
	case "", "NONE", "UTF-8", "UTF8", "USASCII", "US-ASCII", "ASCII":
		if utf8.Valid(data) {
			return string(data), nil
		}
		// Not valid UTF-8 although nothing says otherwise: Brazilian banks export Windows-1252.
		return decodeCP1252(data), nil
	default:
		return "", ErrUnsupportedEncoding.With("encoding", encoding, "charset", charset)
	}
}

func isEOL(r rune) bool { return r == '\n' || r == '\r' }
