package config

import (
	"errors"
	"strings"
	"testing"
)

type strictDoc struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	Orgs  []string `json:"orgs"`
	Inner struct {
		Flag bool `json:"flag"`
	} `json:"inner"`
	Teams []struct {
		Flag bool `json:"flag"`
	} `json:"teams"`
	Span *span `json:"span"`
}

type span string

func (s *span) UnmarshalJSON(b []byte) error {
	if string(b) != `"short"` {
		return errors.New("no span")
	}
	*s = "short"
	return nil
}

func TestDecodeStrict(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"ok":           {"name: a\ncount: 2\norgs: [x, y]\ninner:\n  flag: true\n", ""},
		"unknown top":  {"name: a\nbogus: 1\n", `s.yaml:2: unknown key "bogus" (allowed: name, count, orgs, inner, teams, span)`},
		"unknown in":   {"name: a\ninner:\n  nope: 1\n", `s.yaml:3: unknown key "nope" (allowed: flag)`},
		"near":         {"cuont: 1\n", `s.yaml:1: unknown key "cuont"; did you mean count?`},
		"all of them":  {"cuont: 1\nteams:\n  - { flga: true }\n  - { flag: 1 }\n", "s.yaml:1: unknown key \"cuont\"; did you mean count?\ns.yaml:3: unknown key \"flga\"; did you mean flag?\ns.yaml:4: teams.flag must be true or false, got \"1\""},
		"wrong type":   {"name: a\ncount: lots\n", `s.yaml:2: count must be a whole number, got "lots"`},
		"with quotes":  {"name: a\ncount: \"2\"\n", `s.yaml:2: count must be a whole number without quotes, got "2"`},
		"a fraction":   {"count: 1.5\n", `s.yaml:1: count must be a whole number, got "1.5"`},
		"text":         {"name: 5\n", `s.yaml:1: name must be text: write "5" with its quotes`},
		"not text":     {"name: [a]\n", "s.yaml:1: name must be text, got a list"},
		"no settings":  {"- a\n", "s.yaml:1: the file must be a group of settings (name, count, orgs, inner, teams, span), got a list"},
		"each type":    {"name: 5\norgs: acme\ncount: lots\nspan: long\n", "s.yaml:1: name must be text: write \"5\" with its quotes\ns.yaml:2: orgs must be a list, got \"acme\"\ns.yaml:3: count must be a whole number, got \"lots\"\ns.yaml:4: span: no span"},
		"reads itself": {"span: short\n", ""},
		"nested type":  {"inner:\n  flag: 3\n", `s.yaml:2: inner.flag must be true or false, got "3"`},
		"group":        {"inner: true\n", `s.yaml:1: inner must be a group of settings (flag), got "true"`},
		"list type":    {"orgs: acme\n", `s.yaml:1: orgs must be a list, got "acme"`},
		"in a list":    {"name: a\norgs: [x, 2]\n", `s.yaml:2: each of orgs must be text: write "2" with its quotes`},
		"syntax":       {"name: a\n\tcount: 1\n", "s.yaml:2: tabs are not allowed"},
		"dup":          {"name: a\nname: b\n", "s.yaml:2: duplicate key"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var d strictDoc
			err := DecodeStrict("s.yaml", []byte(c.src), &d)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}
