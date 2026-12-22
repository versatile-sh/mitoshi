package uicover

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxView  = 300
	variable = ":id"
)

var (
	uuid      = regexp.MustCompile(`(?i)^[\da-f]{8}-[\da-f-]{27}$`)
	hexWord   = regexp.MustCompile(`(?i)^[\da-f]{7,}$`)
	token     = regexp.MustCompile(`^[\w-]{16,}$`)
	date      = regexp.MustCompile(`^\d{4}-\d\d-\d\d`)
	digits    = regexp.MustCompile(`^\d+$`)
	longDigit = regexp.MustCompile(`\d{3,}`)
	plain     = regexp.MustCompile(`^[A-Za-z][A-Za-z_-]{0,23}$`)
	document  = regexp.MustCompile(`(?i)/[^/?#]*\.(avif|csv|docx?|gif|gz|ics|jpe?g|json|log|mov|mp[34]|pdf|png|svg|tar|tgz|txt|webm|webp|xlsx?|xml|ya?ml|zip)(\?|$)`)
	route     = regexp.MustCompile(`^!?/`)
)

func fold(part string) string {
	numbered := strings.ContainsAny(part, "0123456789")
	switch {
	case digits.MatchString(part), uuid.MatchString(part), date.MatchString(part), strings.Contains(part, "@"),
		numbered && (hexWord.MatchString(part) || token.MatchString(part)):
		return variable
	}
	return longDigit.ReplaceAllString(part, variable)
}

func pathOf(u *url.URL) string {
	if at := strings.LastIndexByte(u.Path, '/'); u.Scheme == "file" && at > 0 {
		return u.Path[at:]
	}
	return u.Path
}

// Address returns the view of an address by the usual rule: numbers, ids, hashes, dates and e-mail addresses in its path become :id, and a route
// after # is part of the path. Of the query only plain words stay, so nothing secret is kept.
func Address(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	path, query := pathOf(u), u.RawQuery
	if route.MatchString(u.Fragment) {
		at, search, _ := strings.Cut(u.Fragment, "?")
		if path == "/" || path == "/index.html" {
			path = ""
		}
		path, query = path+"#"+at, search
	}
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = fold(p)
	}
	view, mark := strings.Join(parts, "/"), "?"
	for pair := range strings.SplitSeq(query, "&") {
		if key, value, _ := strings.Cut(pair, "="); plain.MatchString(key) && plain.MatchString(value) {
			view += mark + key + "=" + value
			mark = "&"
		}
	}
	return textx.Clip(e2ereport.Line(view), maxView)
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return textx.Clip(e2ereport.Line(u.Host), maxView)
}

func fits(view, address string) (score int, ok bool) {
	names, keep, _ := strings.Cut(view, "?")
	path, query, _ := strings.Cut(address, "?")
	want, have := strings.Split(names, "/"), strings.Split(path, "/")
	if len(want) != len(have) {
		return 0, false
	}
	for i, w := range want {
		if strings.HasPrefix(w, ":") {
			continue
		}
		if w != have[i] {
			return 0, false
		}
		score += 2
	}
	if keep == "" {
		return score, true
	}
	pairs := strings.Split(query, "&")
	for k := range strings.SplitSeq(keep, "&") {
		if !slices.Contains(pairs, k) {
			return 0, false
		}
		score++
	}
	return score, true
}

func viewAt(views []string, host, address string) string {
	named := func(v string) bool {
		return host != "" && (strings.HasPrefix(v, host+"/") || strings.HasPrefix(v, host+"#"))
	}
	if slices.ContainsFunc(views, named) {
		return Nearest(views, host+address)
	}
	return Nearest(views, address)
}

// Nearest returns the view that an address of Address belongs to: the most exact of those it fits, or its path when it fits none.
func Nearest(views []string, address string) string {
	best, most := "", -1
	for _, v := range views {
		if score, ok := fits(v, address); ok && score > most {
			best, most = v, score
		}
	}
	if most >= 0 {
		return best
	}
	path, _, _ := strings.Cut(address, "?")
	return path
}
