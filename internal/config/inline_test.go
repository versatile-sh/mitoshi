package config

import (
	"reflect"
	"testing"
)

func TestInlineReadsBracketsAsText(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text string
		want any
		open bool
		err  string
	}{
		"a map":               {text: `{ os: linux, go: "1.27", port: 8080, none: null }`, want: map[string]any{"os": "linux", "go": "1.27", "port": "8080", "none": nil}},
		"a list in a map":     {text: `{ branches: [main, "release/**"], tags: [] }`, want: map[string]any{"branches": []any{"main", "release/**"}, "tags": []any{}}},
		"over two lines":      {text: "[a,\n  1.10]", want: []any{"a", "1.10"}},
		"not closed yet":      {text: `{ os: [linux, "a ]}`, err: `:7: unterminated quote`},
		"goes on":             {text: `{ os: [linux,`, open: true},
		"a key alone":         {text: "{ os: linux,\n go }", err: `:8: key "go" has no value (expected ":")`},
		"more after the end":  {text: `[ -f x ] && echo`, err: ":7: unexpected text after the closing bracket"},
		"closed more than so": {text: `[a]]`, err: ":7: unbalanced bracket"},
	} {
		got, open, err := Inline(tc.text, 7)
		said := ""
		if err != nil {
			said = err.Error()
		}
		if !reflect.DeepEqual(got, tc.want) || open != tc.open || said != tc.err {
			t.Errorf("%s: %#v, open %v, %q; want %#v, open %v, %q", name, got, open, said, tc.want, tc.open, tc.err)
		}
	}
}
