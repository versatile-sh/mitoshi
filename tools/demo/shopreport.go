package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	playwrightVersion = "1.66.1"
	keptDays          = 90
)

type upload struct {
	model.Artifact
	report func() ([]byte, error)
}

type fields map[string]any

var shopSizes = map[string]int64{"shop-build": 40265318, "unit-tests": 21874, "api-tests": 3318, "browser-tests": 3892417}

func shopUploads(s *simRun, dir string) []upload {
	run := s.run
	var out []upload
	for _, u := range []struct{ job, step, saved, name string }{
		{"Build", "", "Save the build", "shop-build"},
		{"Unit tests", unitTests, "Save the report", "unit-tests"},
		{"API tests", apiTests, "Save the report", "api-tests"},
		{"Browser tests", browserTests, "Save the report", "browser-tests"},
	} {
		saved, ok := stepOf(run, u.job, u.saved)
		if !ok {
			continue
		}
		at, gone := *saved.CompletedAt, saved.CompletedAt.AddDate(0, 0, keptDays)
		up := upload{Artifact: model.Artifact{ID: run.ID%1e6*10 + int64(len(out)), Name: u.name, SizeBytes: shopSizes[u.name], CreatedAt: &at, ExpiresAt: &gone}}
		if step, ok := stepOf(run, u.job, u.step); ok {
			up.report = sync.OnceValues(func() ([]byte, error) { return reportOf(run, step, s.cause, dir) })
		}
		out = append(out, up)
	}
	return out
}

func stepOf(run model.Run, job, step string) (model.Step, bool) {
	for _, j := range run.Jobs {
		for _, s := range j.Steps {
			if j.Name == job && s.Name == step && s.CompletedAt != nil {
				return s, true
			}
		}
	}
	return model.Step{}, false
}

func reportOf(run model.Run, step model.Step, cause *causeSpec, dir string) ([]byte, error) {
	begin, seconds := *step.StartedAt, lasted(step)
	switch step.Name {
	case unitTests:
		return zipped("unit-tests.json", func(b *bytes.Buffer) error { return json.NewEncoder(b).Encode(jestReport(unitRun(seconds), begin)) })
	case apiTests:
		return zipped("api-tests.xml", func(b *bytes.Buffer) error { return nodeReport(b, apiRun(seconds)) })
	}
	if step.Conclusion != model.ConclusionFailure {
		cause = nil
	}
	return playwrightReport(browserRun(run, seconds, cause), begin, seconds, step.Conclusion, dir)
}

func zipped(name string, write func(*bytes.Buffer) error) ([]byte, error) {
	var body, out bytes.Buffer
	if err := write(&body); err != nil {
		return nil, err
	}
	z := zip.NewWriter(&out)
	w, err := z.Create(name)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(body.Bytes()); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func since(begin time.Time, seconds float64) int64 {
	return begin.UnixMilli() + int64(seconds*1000)
}

func jestReport(files []testFile, begin time.Time) fields {
	suites := make([]fields, 0, len(files))
	for _, f := range files {
		results := make([]fields, 0, len(f.tests))
		for _, t := range f.tests {
			results = append(results, fields{
				"ancestorTitles": []string{f.suite}, "fullName": f.suite + " " + t.title, "title": t.title, "status": "passed",
				"duration": int64(t.tries[0].took * 1000), "location": fields{"line": t.line, "column": 3}, "failureMessages": []string{}, "invocations": 1, "retryReasons": []string{},
			})
		}
		suites = append(suites, fields{"name": checkout + f.path, "status": "passed", "message": "", "startTime": since(begin, f.at), "endTime": since(begin, f.at+f.took), "assertionResults": results})
	}
	return fields{"numRuntimeErrorTestSuites": 0, "numTotalTestSuites": len(files), "numTotalTests": countTests(files), "startTime": since(begin, unitBegin), "success": true, "wasInterrupted": false, "testResults": suites}
}

type nodeSuites struct {
	XMLName xml.Name    `xml:"testsuites"`
	Suites  []nodeSuite `xml:"testsuite"`
}

type nodeSuite struct {
	Name  string     `xml:"name,attr"`
	Time  string     `xml:"time,attr"`
	Tests int        `xml:"tests,attr"`
	Fails int        `xml:"failures,attr"`
	Cases []nodeCase `xml:"testcase"`
}

type nodeCase struct {
	Name  string `xml:"name,attr"`
	Time  string `xml:"time,attr"`
	Class string `xml:"classname,attr"`
	File  string `xml:"file,attr"`
}

func nodeReport(b *bytes.Buffer, files []testFile) error {
	seconds := func(s float64) string { return strconv.FormatFloat(s, 'f', 6, 64) }
	var out nodeSuites
	for _, f := range files {
		s := nodeSuite{Name: f.suite, Time: seconds(f.took), Tests: len(f.tests)}
		for _, t := range f.tests {
			s.Cases = append(s.Cases, nodeCase{Name: t.title, Time: seconds(t.tries[0].took), Class: "test", File: checkout + f.path})
		}
		out.Suites = append(out.Suites, s)
	}
	b.WriteString(xml.Header)
	return xml.NewEncoder(b).Encode(out)
}

func playwrightReport(files []testFile, begin time.Time, seconds float64, ended model.Conclusion, dir string) ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	w, err := z.Create(e2ereport.BlobEntry)
	if err != nil {
		return nil, err
	}
	events := json.NewEncoder(w)
	say := func(method string, params any) {
		if err == nil {
			err = events.Encode(fields{"method": method, "params": params})
		}
	}
	say("onBlobReportMetadata", fields{"version": 2, "userAgent": "Playwright/" + playwrightVersion, "pathSeparator": "/"})
	say("onConfigure", fields{"config": fields{"rootDir": strings.TrimSuffix(checkout, "/"), "version": playwrightVersion, "workers": 1}})
	say("onProject", fields{"project": fields{"name": "", "use": fields{"browserName": "chromium"}, "suites": suitesOf(files)}})
	say("onBegin", nil)
	worker := 0
	media := map[string]bool{}
	for _, f := range files {
		for _, t := range f.tests {
			for i, try := range t.tries {
				id := shaOf(f.path, t.title, strconv.Itoa(i))
				at := since(begin, try.at)
				say("onTestBegin", fields{"testId": testID(f, t), "result": fields{"id": id, "retry": i, "workerIndex": worker, "parallelIndex": 0, "startTime": at}})
				for _, s := range stepsOf(f, t, try) {
					key := shaOf(id, s.title)
					begun := fields{"id": key, "title": s.title, "category": s.kind, "startTime": at + int64(s.at*1000)}
					done := fields{"id": key, "duration": int64(s.took * 1000)}
					if s.fault != nil {
						done["error"] = fields{"message": s.fault.text}
					}
					say("onStepBegin", fields{"testId": testID(f, t), "resultId": id, "step": begun})
					say("onStepEnd", fields{"testId": testID(f, t), "resultId": id, "step": done})
				}
				result := fields{"id": id, "duration": int64(try.took * 1000), "status": "passed", "errors": []any{}}
				if try.failed {
					worker++
					result["status"], result["errors"] = "failed", faultsOf(t.broken)
					say("onAttach", fields{"testId": testID(f, t), "resultId": id, "attachments": attached(t.broken, media)})
				}
				say("onTestEnd", fields{"test": fields{"testId": testID(f, t), "expectedStatus": "passed"}, "result": result})
			}
		}
	}
	status := "passed"
	if ended == model.ConclusionFailure {
		status = "failed"
	}
	say("onEnd", fields{"result": fields{"status": status, "startTime": since(begin, browserBegin-0.6), "duration": (seconds - browserBegin - 0.4) * 1000}})
	for _, name := range sortedNames(media) {
		if err != nil {
			break
		}
		err = stored(z, dir, name)
	}
	if err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func stored(z *zip.Writer, dir, name string) error {
	file := strings.TrimSuffix(name, ".png")
	if file != name {
		file += ".webp"
	}
	data, err := os.ReadFile(filepath.Join(dir, "media", "shop", file))
	if err != nil {
		return err
	}
	w, err := z.Create("resources/" + name)
	if err == nil {
		_, err = w.Write(data)
	}
	return err
}

func sortedNames(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func testID(f testFile, t testCase) string {
	return shaOf(f.path)[:20] + "-" + shaOf(f.suite, t.title)[:20]
}

func suitesOf(files []testFile) []fields {
	place := func(f testFile, line, column int) fields {
		return fields{"file": f.path, "line": line, "column": column}
	}
	out := make([]fields, 0, len(files))
	for _, f := range files {
		tests := make([]fields, 0, len(f.tests))
		for _, t := range f.tests {
			tests = append(tests, fields{"testId": testID(f, t), "title": t.title, "location": place(f, t.line, 3), "retries": 1, "tags": []string{}, "repeatEachIndex": 0})
		}
		out = append(out, fields{"title": f.path, "location": place(f, 0, 0), "entries": []fields{{"title": f.suite, "location": place(f, 5, 6), "entries": tests}}})
	}
	return out
}

func faultsOf(b *brokenTest) []fields {
	out := make([]fields, 0, len(b.faults))
	for _, f := range b.faults {
		out = append(out, fields{"message": f.text, "stack": f.text + "\n    at " + checkout + f.where, "snippet": f.code, "location": fields{"file": checkout + f.file, "line": f.line, "column": f.col}})
	}
	return out
}

func attached(b *brokenTest, media map[string]bool) []fields {
	out := make([]fields, 0, len(b.media))
	for _, m := range b.media {
		media[m.file] = true
		kind := "image/png"
		if strings.HasSuffix(m.file, ".webm") {
			kind = "video/webm"
		}
		out = append(out, fields{"name": m.name, "path": "resources/" + m.file, "contentType": kind})
	}
	return out
}

type testStep struct {
	title string
	kind  string
	at    float64
	took  float64
	fault *testFault
}

var pages = map[string]string{
	"account": "/account", "address": "/account/addresses", "basket": "/basket", "cards": "/account/cards", "catalogue": "/category/coats", "checkout": "/checkout",
	"orders": "/orders", "product": "/product/214", "reviews": "/product/214", "search": "/search", "sign-in": "/sign-in", "stores": "/stores", "wish-list": "/wish-list",
}

func stepsOf(f testFile, t testCase, try testTry) []testStep {
	name := strings.TrimSuffix(filepath.Base(f.path), ".spec.ts")
	page := pages[name]
	if page == "" {
		page = "/"
	}
	steps := []testStep{{title: "Before Hooks", kind: "hook", took: 0.21}, {title: "Navigate to " + strconv.Quote(page), kind: "pw:api", took: 0.74}}
	if t.broken == declinedCard {
		steps = append(steps,
			testStep{title: "Check getByRole('radio', { name: 'Card ending in 4242' })", kind: "pw:api", took: 0.12},
			testStep{title: `Fill "123" getByLabel('Security code')`, kind: "pw:api", took: 0.08},
			testStep{title: "Click getByRole('button', { name: 'Pay now' })", kind: "pw:api", took: 0.19},
			testStep{title: `Expect "soft toHaveText" getByRole('heading', { level: 1 })`, kind: "expect", took: 5.01, fault: &t.broken.faults[0]},
			testStep{title: `Expect "toHaveScreenshot(order-confirmed.png)"`, kind: "expect", took: 5.03, fault: &t.broken.faults[1]},
		)
	} else {
		last := testStep{title: fmt.Sprintf("Expect %q", "toBeVisible"), kind: "expect", took: max(0.05, try.took-1.4)}
		if try.failed {
			last.took, last.fault = 5.01, &t.broken.faults[0]
		}
		steps = append(steps, last)
	}
	steps = append(steps, testStep{title: "After Hooks", kind: "hook", took: 0.16})
	used := 0.0
	for _, s := range steps {
		used += s.took
	}
	gap, at := max(0, try.took-used)/float64(len(steps)+1), 0.0
	for i := range steps {
		at += gap
		steps[i].at = milli(at)
		at += steps[i].took
	}
	return steps
}

type memoryFile struct{ *bytes.Reader }

func (memoryFile) Close() error { return nil }

func (w *world) reports(run int64) ([]*e2ereport.Artifact, error) {
	var held []*e2ereport.Artifact
	for _, u := range w.uploads[run] {
		if u.report == nil {
			continue
		}
		data, err := u.report()
		if err != nil {
			return nil, err
		}
		a := &e2ereport.Artifact{ID: u.ID, Name: u.Name, Size: u.SizeBytes, CreatedAt: u.CreatedAt, ExpiresAt: u.ExpiresAt, Attempt: 1}
		if err := e2ereport.Collect(memoryFile{bytes.NewReader(data)}, a); err != nil {
			return nil, err
		}
		held = append(held, a)
	}
	return held, nil
}

func (w *world) E2EReport(_ context.Context, run model.Run, _ []string) (model.E2ERecord, error) {
	rec := model.E2ERecord{Ref: run.RunRef, Runs: []model.E2ERunRecord{}, Coverage: []model.CoverageNote{}}
	if len(w.uploads[run.ID]) == 0 {
		return rec, nil
	}
	rec.RunNumber, rec.Workflow, rec.Branch, rec.SHA, rec.At, rec.Artifacts = run.Number, run.Workflow, run.Branch, run.SHA, *run.StartedAt, len(w.uploads[run.ID])
	held, err := w.reports(run.ID)
	if err != nil {
		return model.E2ERecord{}, err
	}
	rec.Runs, rec.Coverage = e2ereport.Build(run.Repo+"#"+strconv.FormatInt(run.ID, 10)+"#1", held)
	if rec.Coverage == nil {
		rec.Coverage = []model.CoverageNote{}
	}
	return rec, nil
}

func (w *world) RunTests(_ context.Context, _ string, run int64, _ []string) (model.RunTests, error) {
	held, err := w.reports(run)
	out := model.RunTests{Cases: []model.TestCase{}, Artifacts: len(held)}
	for _, a := range held {
		out.Cases = append(out.Cases, e2ereport.Cases(a, true)...)
	}
	return out, err
}

func (w *world) OpenArtifact(_ context.Context, _ string, id, _ int64) (model.ArtifactFile, error) {
	for _, list := range w.uploads {
		for _, u := range list {
			if u.ID == id && u.report != nil {
				data, err := u.report()
				return memoryFile{bytes.NewReader(data)}, err
			}
		}
	}
	return nil, errUnknown
}
