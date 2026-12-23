package cli

import (
	"strings"
	"testing"
)

func TestTheTabKeyIsToldWhatCanComeNext(t *testing.T) {
	t.Parallel()
	c := New("things list", "[<folder>]", "Lists things.")
	c.String("format", "text", "`text|json|md`: the form of the list")
	c.String("file", "", "a `file` to read")
	c.Bool("all", false, "also the hidden ones")
	many := New("things", "new <kind> <name> | near <folder> | list", "Does things.")
	for name, tc := range map[string]struct {
		of    *Command
		typed []string
		want  string
	}{
		"the word after the command": {c, []string{""}, "list\t"},
		"a word that is begun":       {many, []string{"ne"}, "new\t near\t"},
		"every word":                 {many, []string{""}, "new\t near\t list\t"},
		"a name of the person":       {many, []string{"new", ""}, ""},
		"a file":                     {c, []string{"list", ""}, ""},
		"every flag":                 {c, []string{"list", "--"}, "--all\talso the hidden ones --file\ta file to read --format\tthe form of the list"},
		"a flag that is begun":       {c, []string{"list", "--fo"}, "--format\tthe form of the list"},
		"one dash":                   {c, []string{"-a"}, "--all\talso the hidden ones"},
		"the values of a flag":       {c, []string{"list", "--format", ""}, "text\t json\t md\t"},
		"a value that is begun":      {c, []string{"--format", "j"}, "json\t"},
		"bash cuts at the sign":      {c, []string{"--format", "=", "m"}, "md\t"},
		"nothing after the sign":     {c, []string{"--format", "="}, "text\t json\t md\t"},
		"the value of another flag":  {c, []string{"--file", "l"}, ""},
		"after a value":              {c, []string{"--file", "x", "l"}, "list\t"},
		"after a value with a sign":  {c, []string{"--file=x", "l"}, "list\t"},
		"after a switch":             {c, []string{"--all", "l"}, "list\t"},
		"after a flag it has not":    {c, []string{"--nothing", "l"}, "list\t"},
		"no word at all":             {c, nil, ""},
	} {
		var out, errs strings.Builder
		if _, code, ok := tc.of.Read(append([]string{Completing}, tc.typed...), &out, &errs); ok || code != 0 || errs.Len() > 0 {
			t.Errorf("%s: ok %v, exit %d, stderr %q", name, ok, code, errs.String())
		}
		if got := strings.TrimSuffix(strings.ReplaceAll(out.String(), "\n", " "), " "); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
