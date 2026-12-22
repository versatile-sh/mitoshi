package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	bom = `{"components":[{"purl":"pkg:golang/golang.org/x/net@v0.41.0"},{"purl":"pkg:golang/stdlib@go1.27.5"},{"purl":"pkg:npm/%40reduxjs/toolkit@2.16.0"}]}`

	notCalled = `{"@context":"https://openvex.dev/ns/v0.2.0","statements":[{"vulnerability":{"@id":"https://pkg.go.dev/vuln/GO-2099-0001","name":"GO-2099-0001","description":"A test.","aliases":["CVE-2099-1"]},
		"products":[{"@id":"Unknown Product","subcomponents":[{"@id":"pkg:golang/golang.org%2Fx%2Fnet@v0.41.0"}]}],"status":"not_affected","justification":"vulnerable_code_not_in_execute_path"}]}`

	inNPM = `{"results":[{"packages":[{"package":{"name":"@reduxjs/toolkit","version":"2.16.0","ecosystem":"npm"},"vulnerabilities":[{"id":"GHSA-test","aliases":["CVE-2099-2"]}]}]}]}`
)

func reviewed(change func(map[string]any)) string {
	a := map[string]any{
		"id": "CVE-2099-1", "url": "https://example.org/advisory", "component": "pkg:golang/golang.org/x/net", "component_versions": []string{"v0.41.0"},
		"status": "not_affected", "justification": "vulnerable_code_cannot_be_controlled_by_adversary", "impact": "The address comes from the configuration.",
		"evidence": "TestAddressesComeFromTheConfiguration.", "reviewed": "2099-01-02",
	}
	change(a)
	body, err := json.Marshal(map[string]any{"assessments": []any{a}})
	if err != nil {
		panic(err)
	}
	return string(body)
}

type release struct {
	t   *testing.T
	dir string
	out string
}

func newRelease(t *testing.T, assessments string, found ...string) (*release, []string) {
	t.Helper()
	r := &release{t: t, dir: t.TempDir(), out: t.TempDir()}
	args := []string{"-version", "1.2.3", "-epoch", "4070908800", "-out", r.out, "-sbom", r.file("bom.json", bom), "-assessments", r.file("assessments.json", assessments)}
	for i, body := range found {
		args = append(args, "-found", r.file(fmt.Sprintf("found-%d.json", i), body))
	}
	return r, args
}

func (r *release) file(name, body string) string {
	r.t.Helper()
	path := filepath.Join(r.dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
	return path
}

func (r *release) document() (document, string) {
	r.t.Helper()
	body, err := os.ReadFile(filepath.Join(r.out, "mitoshi_1.2.3.openvex.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	var doc document
	if err := json.Unmarshal(body, &doc); err != nil {
		r.t.Fatal(err)
	}
	return doc, string(body)
}

const none = `{"assessments":[]}`

func TestAFindingThatIsNotCalledBecomesAStatement(t *testing.T) {
	t.Parallel()
	r, args := newRelease(t, none, notCalled)
	var said bytes.Buffer
	if err := run(args, &said); err != nil {
		t.Fatal(err)
	}
	doc, first := r.document()
	if doc.ID != "https://github.com/versatile-sh/mitoshi/releases/download/v1.2.3/mitoshi_1.2.3.openvex.json" || doc.Version != 1 || doc.Timestamp != "2099-01-01T00:00:00Z" || doc.LastUpdated != "" {
		t.Fatalf("document %+v", doc)
	}
	if len(doc.Statements) != 1 {
		t.Fatalf("%d statements", len(doc.Statements))
	}
	s := doc.Statements[0]
	if s.Status != "not_affected" || s.Justification != "vulnerable_code_not_in_execute_path" || s.Vulnerability.Name != "GO-2099-0001" || s.Vulnerability.Aliases[0] != "CVE-2099-1" {
		t.Fatalf("statement %+v", s)
	}
	if p := s.Products[0]; p.ID != "pkg:github/versatile-sh/mitoshi@v1.2.3" || p.Subcomponents[0].ID != "pkg:golang/golang.org/x/net@v0.41.0" {
		t.Fatalf("the product is not named as the inventory names it: %+v", p)
	}
	if err := run(args, &said); err != nil {
		t.Fatal(err)
	}
	if _, second := r.document(); second != first {
		t.Fatal("the same release gave two documents")
	}
}

func TestAFindingThatNobodyAssessedStopsTheRelease(t *testing.T) {
	t.Parallel()
	called := strings.Replace(strings.Replace(notCalled, "not_affected", "affected", 1), `,"justification":"vulnerable_code_not_in_execute_path"`, "", 1)
	for name, c := range map[string]struct{ found, want string }{
		"called code":                         {called, "GO-2099-0001 in pkg:golang/golang.org/x/net@0.41.0"},
		"a package of the dashboard":          {inNPM, "GHSA-test in pkg:npm/@reduxjs/toolkit@2.16.0"},
		"a component the inventories miss":    {strings.ReplaceAll(notCalled, "x%2Fnet", "x%2Fother"), "which the inventories do not list"},
		"a justification that is not a known": {strings.Replace(notCalled, "vulnerable_code_not_in_execute_path", "trust_me", 1), "GO-2099-0001 in"},
		"a file of another kind":              {`{"hello":1}`, "neither an OpenVEX document nor a report of osv-scanner"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, args := newRelease(t, none, c.found)
			err := run(args, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want %q", err, c.want)
			}
			if left, _ := os.ReadDir(r.out); len(left) != 0 {
				t.Fatalf("a document was written: %v", left)
			}
		})
	}
}

func TestAnAssessmentAnswersAFindingOfItsVersionOnly(t *testing.T) {
	t.Parallel()
	called := strings.Replace(notCalled, "not_affected", "affected", 1)
	r, args := newRelease(t, reviewed(func(map[string]any) {}), called)
	if err := run(args, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	doc, _ := r.document()
	if len(doc.Statements) != 1 || doc.Statements[0].Justification != "vulnerable_code_cannot_be_controlled_by_adversary" || !strings.HasSuffix(doc.Statements[0].Notes, "Reviewed 2099-01-02.") {
		t.Fatalf("statements %+v", doc.Statements)
	}

	_, args = newRelease(t, reviewed(func(a map[string]any) { a["component_versions"] = []string{"v0.40.0"} }), called)
	if err := run(args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "1 findings without an assessment") {
		t.Fatalf("an assessment of another version answered: %v", err)
	}
}

func TestAReleaseWithoutFindingsHasNoDocument(t *testing.T) {
	t.Parallel()
	r, args := newRelease(t, reviewed(func(a map[string]any) { a["component"] = "pkg:golang/example.org/gone" }), `{"@context":"https://openvex.dev/ns/v0.2.0"}`, `{"results":[]}`)
	var said bytes.Buffer
	if err := run(args, &said); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(r.out); len(left) != 0 {
		t.Fatalf("a document without a statement was written: %v", left)
	}
	for _, want := range []string{"CVE-2099-1 does not concern 1.2.3", "no document is needed"} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("%q is not in %q", want, said.String())
		}
	}
}

func TestALaterRevisionKeepsTheFirstDate(t *testing.T) {
	t.Parallel()
	r, args := newRelease(t, reviewed(func(a map[string]any) {
		a["status"], a["action"] = "affected", "Turn the feature off until 1.2.4."
		delete(a, "justification")
	}))
	if err := run(append(args, "-revision", "2"), &bytes.Buffer{}); err == nil {
		t.Fatal("a second revision needs the time of the change")
	}
	if err := run(append(args, "-revision", "2", "-updated", "4070995200"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	doc, _ := r.document()
	if doc.Version != 2 || doc.Timestamp != "2099-01-01T00:00:00Z" || doc.LastUpdated != "2099-01-02T00:00:00Z" || doc.Statements[0].Action == "" {
		t.Fatalf("document %+v", doc)
	}
}

func TestAnAssessmentSaysEnough(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(map[string]any){
		"no evidence":                    func(a map[string]any) { a["evidence"] = "" },
		"no date":                        func(a map[string]any) { a["reviewed"] = "yesterday" },
		"no version":                     func(a map[string]any) { a["component_versions"] = []string{} },
		"a component with a version":     func(a map[string]any) { a["component"] = "pkg:golang/golang.org/x/net@v0.41.0" },
		"an address that is not https":   func(a map[string]any) { a["url"] = "http://example.org" },
		"an unknown status":              func(a map[string]any) { a["status"] = "fine" },
		"not affected without a reason":  func(a map[string]any) { a["justification"] = "" },
		"not affected without an impact": func(a map[string]any) { a["impact"] = "" },
		"affected without an action":     func(a map[string]any) { a["status"] = "affected" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, args := newRelease(t, reviewed(change))
			if err := run(args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "assessment 1 (CVE-2099-1)") {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestTheAssessmentsOfTheRepositoryAreComplete(t *testing.T) {
	t.Parallel()
	if _, err := loadAssessments("assessments.json"); err != nil {
		t.Fatal(err)
	}
}
