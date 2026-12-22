package replay

import (
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/redact"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxWord    = 200
	maxTitle   = 512
	maxText    = 4 << 10
	maxError   = 8 << 10
	maxAddress = 2 << 10
	maxInlined = 80
	maxPrinted = 20
)

func cleanText(s string, limit int, lines bool) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' && lines, r == '\t':
			return r
		case r == '\n':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, diag.StripANSI(textx.Clip(s, 2*limit)))
	return strings.Clone(strings.TrimSpace(textx.Clip(redact.Redact(strings.ToValidUTF8(s, "\uFFFD")), limit)))
}

func title(s string) string { return cleanText(s, maxTitle, false) }

func word(s string) string { return cleanText(s, maxWord, false) }

func message(s string, limit int) string { return cleanText(s, limit, true) }

func address(s string) string {
	if scheme, _, ok := strings.Cut(s, ":"); ok && strings.EqualFold(scheme, "data") {
		return cleanText(s, maxInlined, false)
	}
	return cleanText(s, maxAddress, false)
}

func canonical(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return withoutFragment(s)
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

func withoutFragment(s string) string {
	s, _, _ = strings.Cut(s, "#")
	return s
}

func printed(format string, values []string) string {
	var b strings.Builder
	for {
		before, after, found := strings.Cut(format, "%")
		b.WriteString(before)
		if !found {
			break
		}
		kind, known := byte(0), after != "" && strings.IndexByte("sdifoOc%", after[0]) >= 0
		if known {
			kind, after = after[0], after[1:]
		}
		format = after
		switch {
		case kind == '%', !known:
			b.WriteByte('%')
		case len(values) == 0:
			b.WriteString("%" + string(kind))
		default:
			if kind != 'c' {
				b.WriteString(values[0])
			}
			values = values[1:]
		}
	}
	for _, v := range values {
		b.WriteString(" " + v)
	}
	return b.String()
}

func where(at string, line int) string {
	if at == "" {
		return ""
	}
	if line > 0 {
		at += ":" + strconv.Itoa(line+1)
	}
	return address(at)
}

func level(s string) string {
	switch s {
	case "error", "assert":
		return "error"
	case "warning", "warn":
		return "warn"
	case "info":
		return "info"
	case "debug", "verbose":
		return "debug"
	}
	return "log"
}

func requestKind(kind, mime string) string {
	switch kind {
	case "document", "stylesheet", "script", "image", "font", "media", "fetch", "websocket":
		return kind
	case "xhr", "eventsource":
		return "fetch"
	}
	mime, _, _ = strings.Cut(mime, ";")
	switch {
	case mime == "text/html":
		return "document"
	case mime == "text/css":
		return "stylesheet"
	case strings.Contains(mime, "javascript"):
		return "script"
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "font/"), strings.Contains(mime, "font-"):
		return "font"
	case strings.HasPrefix(mime, "video/"), strings.HasPrefix(mime, "audio/"):
		return "media"
	case strings.Contains(mime, "json"):
		return "fetch"
	}
	return "other"
}

func slashed(p string) string {
	p = strings.ReplaceAll(strings.TrimPrefix(p, "file://"), `\`, "/")
	return path.Clean(cleanText(p, maxAddress, false))
}
