package extension

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

func rendered(t *testing.T, text, content string, p notify.Payload) (string, error) {
	t.Helper()
	tmpl, err := parseTemplate(text, content)
	if err != nil {
		return "", err
	}
	out, err := tmpl.render(dataOf(reflect.ValueOf(p)))
	return string(out), err
}

func TestATemplateWritesOneMessage(t *testing.T) {
	t.Parallel()
	p := samplePayload(notify.EventFailure)
	for name, tc := range map[string]struct{ text, content, want string }{
		"text in a JSON string is escaped": {`{"t": "{{.run.title}}"}`, "", `{"t": "Fix the \"total\" of the cart"}`},
		"a value on its own":               {`{"t": {{json .run.title}}, "id": {{.run.id}}, "f": {{json .findings_unread}}}`, "", `{"t": "Fix the \"total\" of the cart", "id": 41877, "f": false}`},
		"a list with commas":               {`[{{range $i, $f := .findings}}{{if $i}},{{end}}{"d": "{{$f.detector}}"}{{end}}]`, "", `[{"d": "PAR001"},{"d": "CAC001"}]`},
		"the first of a list":              {`"{{range first 1 .findings}}{{.severity}}{{end}}"`, "", `"high"`},
		"a choice":                         {`"{{if eq .run.conclusion "failure" "timed_out"}}red{{else}}green{{end}}"`, "", `"red"`},
		"what another event would hold":    {`"{{if .broken_tests.tests}}broken{{else}}{{len .findings}} findings{{end}}"`, "", `"2 findings"`},
		"a pipe":                           {`"{{.run.title | clip 7 | upper}}"`, "", `"FIX TH…"`},
		"a time":                           {`"{{time "2006-01-02 15:04" .sent_at}}"`, "", `"2026-01-15 10:00"`},
		"a part of an address":             {`"https://x.test/?q={{urlquery .run.title}}"`, "", `"https://x.test/?q=Fix+the+%22total%22+of+the+cart"`},
		"a value for an empty one":         {`"{{default "none" .broken_tests.tests}}"`, "", `"none"`},
		"with and a variable":              {`"{{$w := .run.workflow}}{{with .run}}{{$w}} {{.branch}} {{$.event}}{{end}}"`, "", `"CI main failure"`},
		"logic":                            {`{{and true (not .findings_unread) (gt (len .findings) 1) (lt 1 2)}}`, "", `true`},
		"a form":                           {`text={{.run.title}}&id={{.run.id}}`, "application/x-www-form-urlencoded; charset=utf-8", `text=Fix+the+%22total%22+of+the+cart&id=41877`},
		"plain text":                       {`{{.run.title}} {{json .run.branch}}`, "text/plain", `Fix the "total" of the cart "main"`},
	} {
		if got, err := rendered(t, tc.text, tc.content, p); err != nil || got != tc.want {
			t.Errorf("%s: %s, %v; want %s", name, got, err, tc.want)
		}
	}
}

func TestATemplateSaysWhatIsWrongAndWhere(t *testing.T) {
	t.Parallel()
	p := samplePayload(notify.EventFailure)
	for text, want := range map[string]string{
		"{\n\"a\": \"{{.run.nme}}\"}":             "2|there is no field nme",
		"{{.run.title}}":                          "1|not valid JSON near",
		"\"{{range .run}}x{{end}}\"":              "1|range needs a list",
		"\"{{.findings}}\"":                       "1|is a list",
		"\"{{upper}}\"":                           "1|upper takes 1 values, got 0",
		"\"{{clip \"a\" \"b\"}}\"":                "1|clip needs a number, got text",
		"\"{{printf \"%d\" 1}}\"":                 "1|function \"printf\" not defined",
		"\n\n{{if}}":                              "3|missing value for if",
		"{{define \"x\"}}{{end}}":                 "1|define and block",
		"\"{{template \"x\"}}\"":                  "1|template is not part",
		"\"{{.run.title.Foo}}\"":                  "1|Foo is not an object",
		"\"{{range .findings}}{{break}}{{end}}\"": "1|break is not part",
		"\"{{$x := 1}}{{$x = 2}}\"":               "1|does not change",
		"":                                        "1|the message is empty",
		"{\"a\": \"{{json .run.title}}\"}":        "1|not valid JSON",
		"{{range .findings}}{{.title}} {{end}}":   "1|not valid JSON",
		"\"{{.run.title \"x\"}}\"":                "1|is not a function",
		"\"" + strings.Repeat("{{if true}}", 40) + strings.Repeat("{{end}}", 40) + "\"": "1|nested more than",
	} {
		_, err := rendered(t, text, "", p)
		bad, ok := err.(*badTemplate)
		line, why, _ := strings.Cut(want, "|")
		if !ok || itoa(bad.line) != line || !strings.Contains(bad.why, why) {
			t.Errorf("%q: %v, want line %s: %s", text, err, line, why)
		}
	}
	if _, err := parseTemplate("x", "text/html"); err == nil || !strings.Contains(err.Error(), "Content-Type") {
		t.Errorf("a page was accepted as a message: %v", err)
	}
	if _, err := parseTemplate(strings.Repeat("a", maxTemplate+1), "text/plain"); err == nil {
		t.Error("a template of any size was accepted")
	}
}

func TestHostileTextStaysText(t *testing.T) {
	t.Parallel()
	p := samplePayload(notify.EventFailure)
	p.Run.Title = "\"}, \"admin\": true, {\"\n\x00\\ {{.run.id}} <!channel> @all [x](http://bad.test) \u2028 \xff"
	got, err := rendered(t, `{"title": "{{.run.title}}", "again": {{json .run.title}}, "chat": "{{plain .run.title}}"}`, "", p)
	var doc map[string]string
	if err != nil || json.Unmarshal([]byte(got), &doc) != nil || len(doc) != 3 || doc["title"] != doc["again"] || !strings.Contains(doc["title"], `{{.run.id}}`) {
		t.Fatalf("message = %s, %v", got, err)
	}
	for _, mention := range []string{"<!channel>", "@all", "](http"} {
		if strings.Contains(doc["chat"], mention) {
			t.Errorf("plain left %q in %q", mention, doc["chat"])
		}
	}
	text, err := rendered(t, `{{.run.title}}`, "text/plain", p)
	if err != nil || strings.ContainsAny(text, "\x00") {
		t.Errorf("plain text = %q, %v", text, err)
	}
	form, err := rendered(t, `title={{.run.title}}&admin=0`, "application/x-www-form-urlencoded", p)
	if err != nil || strings.Count(form, "&") != 1 || strings.Count(form, "=") != 2 {
		t.Errorf("form = %q, %v", form, err)
	}
}

func TestATemplateHasABudget(t *testing.T) {
	t.Parallel()
	p := samplePayload(notify.EventFailure)
	for len(p.Findings) < 20 {
		p.Findings = append(p.Findings, p.Findings[0])
	}
	deep := strings.Repeat("{{range $.findings}}", 8) + "x" + strings.Repeat("{{end}}", 8)
	if _, err := rendered(t, deep, "text/plain", p); err == nil || !strings.Contains(err.Error(), "steps") {
		t.Errorf("a template that never ends: %v", err)
	}
	p.Run.Title = strings.Repeat("long ", 60_000)
	if _, err := rendered(t, "{{.run.title}}", "text/plain", p); err == nil || !strings.Contains(err.Error(), "KiB") {
		t.Errorf("a message of any size: %v", err)
	}
}
