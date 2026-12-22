package uicover

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const axeDoc = `{"testEngine":{"name":"axe-core","version":"4.14.0"},"url":"https://shop.example/cart?token=abcdef123456","violations":[
	{"id":"button-name","impact":"critical","tags":["wcag412"],"help":"Buttons must have discernible text","helpUrl":"https://dequeuniversity.com/rules/axe/4.14/button-name",
	"nodes":[{"html":"<button>Pay</button>","target":[".pay"]}]}],"incomplete":[]}`

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range files {
			if !yield(name) {
				return
			}
		}
	}) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(files[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func collect(t *testing.T, raw []byte) *Artifact {
	t.Helper()
	c := NewCollector()
	if err := e2ereport.Collect(zipfetch.Bytes(raw), &e2ereport.Artifact{Name: "an-artifact", Guest: c}); err != nil {
		t.Fatal(err)
	}
	return c.Artifact("an-artifact")
}

func blob(attachments ...string) string {
	return strings.Join([]string{
		`{"method":"onBlobReportMetadata","params":{"version":2}}`,
		`{"method":"onConfigure","params":{"config":{"version":"1.66.1","rootDir":"/work/tests"}}}`,
		`{"method":"onProject","params":{"project":{"name":"chromium","suites":[{"title":"cart.spec.ts","location":{"file":"/work/tests/cart.spec.ts"},"entries":[{"title":"the cart","entries":[{"testId":"t1","title":"pays","location":{"file":"cart.spec.ts"}}]}]}]}}}`,
		`{"method":"onAttach","params":{"testId":"t1","resultId":"r1","attachments":[` + strings.Join(attachments, ",") + `]}}`,
		`{"method":"onEnd","params":{}}`,
	}, "\n")
}

func TestCollectorFindsTheFilesInAnArtifact(t *testing.T) {
	t.Parallel()
	got := collect(t, zipOf(t, map[string]string{
		"mitoshi-interface/1-77.jsonl": lineOf("/cart", "pays", home, pay),
		"mitoshi-interface/1-78.jsonl": lineOf("/cart", "opens", home, field),
		"axe/cart.json":                axeDoc,
		"package.json":                 `{"name":"shop"}`,
		"notes.txt":                    `"mitoshi.interface/1"`,
		"broken.json":                  `{"testEngine":{"name":"axe-core"},"violations":[`,
	}))
	if got.Coverage == nil || len(got.Coverage.Tests) != 2 || len(got.Checks) != 1 {
		t.Fatalf("artifact = %+v", got)
	}
	if c := got.Checks[0]; c.View != "/cart" || c.Test != nil || strings.Contains(fmt.Sprintf("%+v", got.Checks[0].View), "token") {
		t.Errorf("check = %+v", c)
	}
	if len(got.Notes) != 1 || got.Notes[0].Reason != model.SkipFailed {
		t.Errorf("notes = %+v, want one for the broken file", got.Notes)
	}
}

func TestCollectorKnowsTheTestThatAttachedAResult(t *testing.T) {
	t.Parallel()
	inline := `{"name":"axe","contentType":"application/json","base64":"` + base64.StdEncoding.EncodeToString([]byte(axeDoc)) + `"}`
	file := `{"name":"axe","contentType":"application/json","path":"resources/abc.json"}`
	picture := `{"name":"shot","contentType":"image/png","path":"resources/shot.png"}`
	outside := `{"name":"axe","contentType":"application/json","path":"../../etc/passwd"}`
	inner := map[string]string{e2ereport.BlobEntry: blob(inline, file, picture, outside), "resources/abc.json": axeDoc, "resources/shot.png": "png"}
	for name, raw := range map[string][]byte{
		"a blob report":            zipOf(t, inner),
		"an artifact that has one": zipOf(t, map[string]string{"report-1.zip": string(zipOf(t, inner))}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := collect(t, raw)
			if len(got.Checks) != 2 || len(got.Notes) != 0 {
				t.Fatalf("%d checks, notes %+v", len(got.Checks), got.Notes)
			}
			for _, c := range got.Checks {
				if c.Test == nil || c.Test.Spec != "cart.spec.ts" || c.Test.Project != "chromium" || !slices.Equal(c.Test.TitlePath, []string{"the cart", "pays"}) {
					t.Errorf("test = %+v", c.Test)
				}
			}
			if want := e2ereport.TestID(model.E2EPlaywright, "chromium", "cart.spec.ts", []string{"the cart", "pays"}); got.Checks[0].Test.ID != want {
				t.Errorf("id %s is not the one of the browser report, %s", got.Checks[0].Test.ID, want)
			}
		})
	}
}

func TestCollectorReadsAFileUploadedWithoutAnArchive(t *testing.T) {
	t.Parallel()
	if got := collect(t, []byte(lineOf("/cart", "pays", pay))); got.Coverage == nil {
		t.Errorf("artifact = %+v", got)
	}
	if got := collect(t, []byte(axeDoc)); len(got.Checks) != 1 {
		t.Errorf("artifact = %+v", got)
	}
	if got := collect(t, []byte(`{"name":"shop"}`)); got.Coverage != nil || got.Checks != nil || got.Notes != nil {
		t.Errorf("a file of somebody else gave %+v", got)
	}
}

func TestCollectorStopsAtItsLimits(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for i := range maxFiles + 5 {
		files[fmt.Sprintf("a11y/%d.json", i)] = `{"url":"/","violations":[]}`
	}
	got := collect(t, zipOf(t, files))
	if len(got.Checks) != maxFiles || len(got.Notes) != 1 || got.Notes[0].Reason != model.SkipTruncated || got.Notes[0].Count != 5 {
		t.Errorf("%d checks, notes %+v", len(got.Checks), got.Notes)
	}
	left := int64(100)
	c := NewCollector()
	c.File(strings.NewReader(strings.Repeat(lineOf("/", "x", home)+"\n", 50)), "x.jsonl", &left)
	if n := c.Artifact("x").Notes; len(n) == 0 || left > 0 {
		t.Errorf("a file larger than what is left gave %+v with %d left", n, left)
	}
}

func TestReportPointsAProblemAtItsControl(t *testing.T) {
	t.Parallel()
	one := collect(t, zipOf(t, map[string]string{"a.jsonl": lineOf("/cart", "pays", home, pay, field), "b.json": axeDoc}))
	one.Name = "shard-1"
	none := &Artifact{Name: "traces"}
	r := Report([]*Artifact{one, none})
	if r.Coverage == nil || r.Access == nil || !slices.Equal(r.Sources, []string{"shard-1"}) {
		t.Fatalf("report = %+v", r)
	}
	p := r.Access.Problems[0]
	i := slices.IndexFunc(r.Coverage.Views[0].Controls, func(c model.UIControl) bool { return c.ID == p.Control })
	if p.Control == "" || i < 0 || r.Coverage.Views[0].Controls[i].Name != "Pay" {
		t.Errorf("problem %+v is not about the button Pay", p)
	}
}

func TestMatchesUsesFoldedNames(t *testing.T) {
	t.Parallel()
	control := func(name, at string) model.UIControl {
		return model.UIControl{Role: "button", Name: name, Selector: at}
	}
	problem := func(name, at string) model.A11yProblem {
		return model.A11yProblem{Role: "button", Name: name, Selector: at}
	}
	for name, tc := range map[string]struct {
		c    model.UIControl
		p    model.A11yProblem
		want int
	}{
		"the same name":    {control("Pay", ""), problem("Pay", ".x"), 3},
		"a folded name":    {control("Open … now", ""), problem("Open the cart now", ""), 2},
		"too short a name": {control("Open … now", ""), problem("Open now", ""), 0},
		"no name":          {control("", "main > .icon"), problem("", ".icon"), 1},
		"another selector": {control("", "main > .icon"), problem("", ".ico"), 0},
		"another role":     {control("Pay", ""), model.A11yProblem{Role: "link", Name: "Pay"}, 0},
	} {
		if got := matches(tc.c, tc.p); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
}
