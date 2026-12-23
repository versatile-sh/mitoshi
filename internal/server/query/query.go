// Package query holds the parameters of every read of the API and refuses a request with another one, so that a mistyped name is not taken for an answer.
package query

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	apiPrefix  = "/api/"
	typeNumber = "number"
	shownName  = 64
)

//go:embed reads.json
var table []byte

type param struct {
	Type string `json:"type"`
	Min  *int64 `json:"min"`
	Max  *int64 `json:"max"`
	Many bool   `json:"many"`
	Text string `json:"text"`
}

func (p param) with(own param) param {
	return param{Type: cmp.Or(own.Type, p.Type), Min: cmp.Or(own.Min, p.Min), Max: cmp.Or(own.Max, p.Max), Many: own.Many || p.Many, Text: cmp.Or(own.Text, p.Text)}
}

type read struct {
	path    string
	names   []string
	params  map[string]param
	ignores []string
	frame   bool
}

type known struct {
	reads map[string]read
	alike map[string][]string
}

var load = sync.OnceValues(func() (known, error) { return parse(table) })

func parse(file []byte) (known, error) {
	var of struct {
		Params map[string]param    `json:"params"`
		Alike  map[string][]string `json:"alike"`
		Reads  map[string]struct {
			Takes   []string         `json:"takes"`
			Own     map[string]param `json:"own"`
			Ignores []string         `json:"ignores"`
			Frame   bool             `json:"frame"`
		} `json:"reads"`
	}
	d := json.NewDecoder(bytes.NewReader(file))
	d.DisallowUnknownFields()
	if err := d.Decode(&of); err != nil {
		return known{}, fmt.Errorf("the table of the reads: %w", err)
	}
	k := known{reads: map[string]read{}, alike: of.Alike}
	for path, r := range of.Reads {
		one := read{path: path, names: r.Takes, params: map[string]param{}, ignores: r.Ignores, frame: r.Frame}
		for _, name := range r.Takes {
			one.params[name] = of.Params[name].with(r.Own[name])
		}
		for name := range r.Own {
			if _, ok := one.params[name]; !ok {
				return known{}, fmt.Errorf("the table of the reads: %s does not take %s", path, name)
			}
		}
		k.reads[path] = one
	}
	return k, nil
}

type router struct {
	next  httpx.Router
	known known
}

// Router returns a router on next whose reads under /api answer 400 to a parameter that they do not take and to a number out of its range.
func Router(next httpx.Router) httpx.Router {
	k, err := load()
	if err != nil {
		panic(err)
	}
	return router{next: next, known: k}
}

func (m router) Handle(pattern string, h http.Handler) {
	if path, ok := strings.CutPrefix(pattern, "GET "); ok {
		if r, ok := m.known.reads[path]; ok && !r.frame {
			h = m.checked(r, h)
		}
	}
	m.next.Handle(pattern, h)
}

func (m router) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(h))
}

func (m router) checked(of read, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wrong := m.known.wrong(of, r.URL.RawQuery); wrong != "" {
			httpx.WriteProblem(w, r, http.StatusBadRequest, wrong)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (k known) wrong(of read, raw string) string {
	if raw == "" {
		return ""
	}
	asked, err := url.ParseQuery(raw)
	if err != nil {
		return "the parameters cannot be read: " + err.Error()
	}
	for _, name := range slices.Sorted(maps.Keys(asked)) {
		p, ok := of.params[name]
		if !ok {
			return k.unknown(of, name)
		}
		if text := p.wrong(name, asked[name]); text != "" {
			return text
		}
	}
	return ""
}

func (k known) unknown(of read, name string) string {
	text := fmt.Sprintf("unknown parameter %q", textx.Clip(name, shownName))
	if near := k.near(of, strings.ToLower(name)); near != "" {
		return fmt.Sprintf("%s, did you mean %q?", text, near)
	}
	switch last := len(of.names) - 1; last {
	case -1:
		return text + "; " + of.path + " takes none"
	case 0:
		return text + "; " + of.path + " takes only " + of.names[0]
	default:
		return text + "; " + of.path + " takes " + strings.Join(of.names[:last], ", ") + " and " + of.names[last]
	}
}

func (k known) near(of read, name string) string {
	for _, other := range k.alike[name] {
		if _, ok := of.params[other]; ok {
			return other
		}
	}
	return cli.Closest(name, of.names)
}

func (p param) wrong(name string, values []string) string {
	if len(values) > 1 && !p.Many {
		return name + " can be given once"
	}
	if p.Type != typeNumber {
		return ""
	}
	for _, v := range values {
		n, err := strconv.ParseInt(v, 10, 64)
		if v == "" || err == nil && (p.Min == nil || n >= *p.Min) && (p.Max == nil || n <= *p.Max) {
			continue
		}
		return fmt.Sprintf("%s must be a whole number%s, not %q", name, p.between(), textx.Clip(v, shownName))
	}
	return ""
}

func (p param) between() string {
	switch {
	case p.Min != nil && p.Max != nil:
		return fmt.Sprintf(" from %d to %d", *p.Min, *p.Max)
	case p.Max != nil:
		return fmt.Sprintf(" of at most %d", *p.Max)
	case p.Min != nil:
		return fmt.Sprintf(" of at least %d", *p.Min)
	}
	return ""
}
