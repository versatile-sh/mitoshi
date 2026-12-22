package a11y

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const axeResult = `{
  "testEngine": {"name": "axe-core", "version": "4.14.0"},
  "testRunner": {"name": "axe"},
  "url": "https://shop.example/orders/1042?tab=items&token=abc123",
  "timestamp": "2026-12-22T10:00:00.000Z",
  "passes": [{"id": "html-has-lang", "impact": null, "nodes": [{"html": "<html lang=\"en\">", "target": ["html"]}]}],
  "violations": [{
    "id": "button-name", "impact": "critical", "tags": ["cat.name-role-value", "wcag2a", "wcag412"],
    "help": "Buttons must have discernible text", "helpUrl": "https://dequeuniversity.com/rules/axe/4.14/button-name?application=playwright",
    "nodes": [
      {"any": [{"id": "x", "message": "y"}], "impact": "critical", "html": "<button class=\"icon\"><svg></svg></button>", "target": ["#order-1042 > .icon:nth-child(3)"], "failureSummary": "Fix any of the following:\n  Element has no title attribute\n  Element is empty"},
      {"html": "<button class=\"icon\" aria-label=\"\"></button>", "target": [["#host", ".icon"]]}
    ]
  }, {
    "id": "color-contrast", "impact": "serious", "tags": ["wcag2aa", "wcag143"], "help": "Elements must meet minimum color contrast ratio thresholds",
    "helpUrl": "https://evil.example/rules/axe/4.14/color-contrast",
    "nodes": [{"html": "<a href=\"/orders/7\" data-x='1'>Order <b>7</b> of ana@example.com</a>", "target": [".link"]}]
  }],
  "incomplete": [{"id": "color-contrast", "impact": "serious", "tags": [], "help": "Elements must meet minimum color contrast ratio thresholds", "nodes": [{"html": "<p>x</p>", "target": ["p"]}]}],
  "inapplicable": []
}`

func decode(t *testing.T, doc string) ([]Check, bool) {
	t.Helper()
	var values int64
	checks, cut, err := Decode(strings.NewReader(doc), &values)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	return checks, cut
}

func TestDecodeReadsAResultOfAxe(t *testing.T) {
	t.Parallel()
	checks, cut := decode(t, axeResult)
	if len(checks) != 1 || cut {
		t.Fatalf("%d checks, cut %v", len(checks), cut)
	}
	got := checks[0]
	if got.Tool != "axe" || got.Version != "4.14.0" || !strings.HasPrefix(got.URL, "https://shop.example/orders/1042") {
		t.Errorf("tool %q %q at %q", got.Tool, got.Version, got.URL)
	}
	want := []Finding{
		{
			Rule: "button-name", Title: "Buttons must have discernible text", Severity: model.A11yCritical, WCAG: []string{"4.1.2"},
			HelpURL: "https://dequeuniversity.com/rules/axe/4.14/button-name",
			Nodes: []Node{
				{Selector: "#order-# > .icon", Role: "button", Message: "Element has no title attribute. Element is empty"},
				{Selector: "#host >>> .icon", Role: "button"},
			},
		},
		{
			Rule: "color-contrast", Title: "Elements must meet minimum color contrast ratio thresholds", Severity: model.A11ySerious, WCAG: []string{"1.4.3"},
			Nodes: []Node{{Selector: ".link", Role: "link", Name: "Order # of …"}},
		},
		{
			Rule: "color-contrast", Title: "Elements must meet minimum color contrast ratio thresholds", Severity: model.A11ySerious, Review: true,
			Nodes: []Node{{Selector: "p"}},
		},
	}
	if !reflect.DeepEqual(got.Found, want) {
		t.Errorf("found\n%+v\nwant\n%+v", got.Found, want)
	}
}

func TestDecodeReadsWhatPeopleSaveOfAxe(t *testing.T) {
	t.Parallel()
	violation := `{"id":"label","impact":"critical","help":"Form elements must have labels","helpUrl":"","nodes":[{"html":"<input type=\"email\" value=\"ana@example.com\">","target":["input"]}]}`
	address := "https://shop.example/orders/1042?tab=items&token=abc123"
	for name, tc := range map[string]struct {
		doc  string
		urls []string
	}{
		"a list of results":              {`[` + axeResult + `,` + axeResult + `]`, []string{address, address}},
		"the violations alone":           {`[` + violation + `]`, []string{""}},
		"the violations and the address": {`{"url":"/cart","violations":[` + violation + `]}`, []string{"/cart"}},
		"no violation at an address":     {`{"url":"/cart","violations":[]}`, []string{"/cart"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checks, _ := decode(t, tc.doc)
			var urls []string
			for _, c := range checks {
				urls = append(urls, c.URL)
				if c.Tool != "axe" {
					t.Errorf("tool = %q", c.Tool)
				}
				for _, f := range c.Found {
					for _, n := range f.Nodes {
						if strings.Contains(n.Name+n.Message+n.Selector, "ana@example.com") {
							t.Errorf("the value of a field was kept: %+v", n)
						}
					}
				}
			}
			if !reflect.DeepEqual(urls, tc.urls) {
				t.Errorf("addresses %q, want %q", urls, tc.urls)
			}
		})
	}
}

func TestDecodeReadsTheReportOfPa11yCI(t *testing.T) {
	t.Parallel()
	doc := `{"total":3,"passes":1,"errors":2,"results":{
		"http://localhost:8080/":[],
		"http://localhost:8080/down":[{"message":"net::ERR_CONNECTION_REFUSED"}],
		"http://localhost:8080/sign-in":[
			{"code":"WCAG2AA.Principle1.Guideline1_4.1_4_3.G18.Fail","type":"error","typeCode":1,"message":"This element has insufficient contrast.","context":"<a href=\"/help\">Help</a>","selector":"#foot > a:nth-child(2)","runner":"htmlcs","runnerExtras":{}},
			{"code":"WCAG2AA.Principle1.Guideline1_4.1_4_3.G18.Fail","type":"error","typeCode":1,"message":"This element has insufficient contrast.","context":"<a href=\"/legal\">Legal</a>","selector":"#foot > a:nth-child(3)","runner":"htmlcs","runnerExtras":{}},
			{"code":"button-name","type":"error","message":"Buttons must have discernible text","context":"<button></button>","selector":"button","runner":"axe","runnerExtras":{"impact":"critical","helpUrl":"https://dequeuniversity.com/rules/axe/4.10/button-name"}}
		]}}`
	checks, _ := decode(t, doc)
	want := []Check{
		{Tool: "pa11y", URL: "http://localhost:8080/"},
		{Tool: "pa11y", URL: "http://localhost:8080/down", Broken: true},
		{Tool: "pa11y", URL: "http://localhost:8080/sign-in", Found: []Finding{
			{
				Rule: "WCAG2AA.Principle1.Guideline1_4.1_4_3.G18.Fail", Title: "Contrast (Minimum), technique G18", Severity: model.A11yError, WCAG: []string{"1.4.3"},
				Nodes: []Node{
					{Selector: "#foot > a", Role: "link", Name: "Help", Message: "This element has insufficient contrast."},
					{Selector: "#foot > a", Role: "link", Name: "Legal", Message: "This element has insufficient contrast."},
				},
			},
			{
				Rule: "button-name", Title: "Buttons must have discernible text", Severity: model.A11yCritical, HelpURL: "https://dequeuniversity.com/rules/axe/4.10/button-name",
				Nodes: []Node{{Selector: "button", Role: "button", Message: "Buttons must have discernible text"}},
			},
		}},
	}
	if !reflect.DeepEqual(checks, want) {
		t.Errorf("checks\n%+v\nwant\n%+v", checks, want)
	}
}

func TestDecodeLeavesOtherJSONAlone(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{
		`{}`, `[]`, `"axe"`, `null`, `42`, `{"violations":"none"}`, `{"violations":[]}`, `{"results":[{"filePath":"a.js"}]}`, `[{"id":1,"name":"x"}]`,
		`{"suites":[],"stats":{"expected":3}}`, `[{"id":"rule","message":"no impact, no nodes"}]`,
	} {
		var values int64
		if checks, _, err := Decode(strings.NewReader(doc), &values); !errors.Is(err, ErrNotAResult) {
			t.Errorf("%s: %+v, %v", doc, checks, err)
		}
	}
}

func TestDecodeSurvivesHostileInput(t *testing.T) {
	t.Parallel()
	deep := strings.Repeat(`[`, 5000) + strings.Repeat(`]`, 5000)
	long := strings.Repeat("A", 1<<20)
	many := strings.TrimSuffix(strings.Repeat(`{"html":"<b>","target":["b"]},`, maxNodes+50), ",")
	for name, doc := range map[string]string{
		"nested too deep": `{"url":"/","violations":` + deep + `}`,
		"cut in half":     axeResult[:len(axeResult)/2],
		"a long text":     `{"url":"/","violations":[{"id":"` + long + `","help":"` + long + `","nodes":[{"html":"` + long + `","target":["` + long + `"]}]}]}`,
		"many elements":   `{"url":"/","violations":[{"id":"x","nodes":[` + many + `]}]}`,
		"control codes":   `{"url":"/","violations":[{"id":"x","help":"\u001b[31mred\u001b[0m\u202e","nodes":[{"html":"<a href=x>\u0000\u202e</a>","target":["\u001b[2J"]}]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var values int64
			checks, cut, err := Decode(strings.NewReader(doc), &values)
			if name == "many elements" && (err != nil || !cut || len(checks[0].Found[0].Nodes) != maxNodes) {
				t.Errorf("cut %v with %v", cut, err)
			}
			for _, c := range checks {
				for _, f := range c.Found {
					all := f.Rule + f.Title
					for _, n := range f.Nodes[:1] {
						all += n.Selector + n.Name + n.Message
						if len(n.Selector) > 400 || len(n.Name) > 200 {
							t.Errorf("a text of %d and %d bytes was kept", len(n.Selector), len(n.Name))
						}
					}
					if strings.ContainsAny(all, "\x1b\x00\u202e") {
						t.Errorf("control codes were kept: %q", all)
					}
				}
			}
		})
	}
	values := int64(30_000_000)
	if _, _, err := Decode(strings.NewReader(`{"url":"/","violations":[{"id":"x","nodes":[`+many+`]}]}`), &values); err == nil {
		t.Error("documents that share a budget of values went past it")
	}
}

func TestSniffKnowsAResultByItsBeginning(t *testing.T) {
	t.Parallel()
	for head, want := range map[string]bool{
		axeResult[:200]:                                  true,
		`{"url":"/cart","violations":[]`:                 true,
		`[{"code":"WCAG2AA","type":"error","typeCode":1`: true,
		`{"total":2,"passes":2,"errors":0,"results":{`:   true,
		`{"suites":[],"config":{"version":"1.66.1"}}`:    false,
		`{"name":"my-app","version":"1.0.0"}`:            false,
	} {
		if got := Sniff([]byte(head)); got != want {
			t.Errorf("%.60s: %v, want %v", head, got, want)
		}
	}
}

func TestHelpAddressKeepsOnlyTheDomainOfTheVendor(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"https://dequeuniversity.com/rules/axe/4.14/label?application=x#y": "https://dequeuniversity.com/rules/axe/4.14/label",
		"http://dequeuniversity.com/rules/axe/4.14/label":                  "",
		"https://dequeuniversity.com.evil.example/rules/axe/4.14/label":    "",
		"https://me@dequeuniversity.com/rules/axe/4.14/label":              "",
		"https://dequeuniversity.com/login":                                "",
		"https://dequeuniversity.com/rules/../login":                       "",
		"javascript:alert(1)":                                              "",
		"":                                                                 "",
	} {
		if got := helpAddress(raw); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}

func TestSelectorsForgetWhatAFrameworkMadeUp(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		`#ui-sdk-_r_t_-trigger`:                "#ui-sdk-#-trigger",
		`button[aria-describedby="_r_1d_-d"]`:  `button[aria-describedby="#-d"]`,
		`#radix-\:r1a\:`:                       "#radix-#",
		`#radix-«r7»`:                          "#radix-#",
		`li:nth-child(12) > a:nth-of-type(3)`:  "li > a",
		`.col-3 > .order_row`:                  ".col-# > .order_row",
		`a:root > .user:read-only`:             "a:root > .user:read-only",
		`#order-1042 > .icon:nth-child(3) > b`: "#order-# > .icon > b",
		`#e2e-list > h2.title-2`:               "#e2e-list > h2.title-#",
		`[data-build="1.24.3"] > th`:           `[data-build="#"] > th`,
	} {
		if got := selector([]string{raw}); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}

func TestNodeOfNamesControlsAndNeverTheirValues(t *testing.T) {
	t.Parallel()
	for markup, want := range map[string]Node{
		`<button type="button" aria-label="Close dialog"><svg/></button>`:     {Role: "button", Name: "Close dialog"},
		`<button>Pay <b>12.50</b> now</button>`:                               {Role: "button", Name: "Pay # now"},
		`<input type="password" name="p" value="hunter2">`:                    {Role: "textbox"},
		`<input type="search" placeholder="Find an order" value="ana">`:       {Role: "searchbox", Name: "Find an order"},
		`<textarea>my private note</textarea>`:                                {Role: "textbox"},
		`<select><option>Brazil</option></select>`:                            {Role: "combobox"},
		`<div role="tab" title="Details">Details</div>`:                       {Role: "tab", Name: "Details"},
		`<div role="presentation">text</div>`:                                 {},
		`<a>no address</a>`:                                                   {},
		`<a href="/x" title="Run 4f1e2d3c4b">`:                                {Role: "link", Name: "Run #"},
		`<p>some text</p>`:                                                    {},
		`<input type="hidden" value="x">`:                                     {},
		`not markup`:                                                          {},
		`<button title='it&#39;s "fine"'></button>`:                           {Role: "button", Name: `it's "fine"`},
		`<button data-x="` + strings.Repeat("a=b ", 500) + `">Go</button>`:    {Role: "button", Name: "Go"},
		`<` + strings.Repeat("a ", 5000) + `=">`:                              {},
		`<button ` + strings.Repeat(`a="`, 2000) + `>`:                        {},
		`<button>Open <b>cart</b>, 3 items</button>`:                          {Role: "button", Name: "Open cart, # items"},
		`<button aria-label="` + strconv.Itoa(1<<40) + ` items">x</button>`:   {Role: "button", Name: "# items"},
		`<a href="/run/1" aria-label="Run 1,204 by ana@example.com">1204</a>`: {Role: "link", Name: "Run # by …"},
	} {
		if got := nodeOf(markup); got != want {
			t.Errorf("%.60s: %+v, want %+v", markup, got, want)
		}
	}
}
