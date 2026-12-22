package progress

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const cypressDriver = `
const config = require('./cypress.config.js')
const on = {}
config.e2e.setupNodeEvents((name, fn) => {
  if (on[name]) throw new Error('two handlers of ' + name)
  on[name] = fn
})
const stats = { startedAt: '2026-12-20T10:00:00.000Z', endedAt: '2026-12-20T10:00:09.000Z', failures: 1 }
const [cart, broken, menu] = ['cart', 'broken', 'menu'].map((n) => ({ relative: 'cypress/e2e/' + n + '.cy.js' }))
on['before:run']({ cypressVersion: '16.2.0', browser: { name: 'chrome' }, specs: [cart, broken, menu], config: { env: { TOKEN: 'secret-value' } } })
on['before:spec'](cart)
on['after:spec'](cart, {
  stats,
  tests: [
    { title: ['Cart', 'adds'], state: 'passed', duration: 900, attempts: [{ state: 'failed' }, { state: 'passed' }] },
    { title: ['Cart', 'pays'], state: 'failed', duration: 50, displayError: 'AssertionError: secret-value', attempts: [{ state: 'failed' }] },
    { title: ['Cart', 'later'], state: 'pending', duration: 0, attempts: [{ state: 'pending' }] },
    { title: ['Cart', 'much later'], state: 'pending', duration: 0, attempts: [{ state: 'pending' }] },
    { title: ['Cart', 'after the hook'], state: 'skipped', duration: 0, attempts: [{ state: 'skipped' }] },
    { title: ['Cart', 'opens'], state: 'passed', duration: 70, attempts: [{ state: 'passed' }] },
  ],
})
on['before:spec'](broken)
on['after:spec'](broken, { stats: { ...stats, failures: 0 }, tests: null, error: 'Webpack Compilation Error' })
on['before:spec'](menu)
on['after:spec'](menu, { stats: { ...stats, failures: 0 }, tests: [{ title: ['Menu', 'opens'], state: 'passed', duration: 70, attempts: [{ state: 'passed' }] }] })
on['after:run']({ totalFailed: 2 })
`

const playwrightDriver = `
import Progress from './mitoshi-progress.mjs'

class Test {
  results = []
  retries = 1
  expectedStatus = 'passed'
  constructor(project, file, ...titles) {
    this.path = ['', project, file, ...titles]
  }
  titlePath() {
    return this.path
  }
  outcome() {
    const good = this.results.some((r) => r.status === 'passed')
    const bad = this.results.some((r) => r.status === 'failed')
    if (good && bad) return 'flaky'
    return good ? 'expected' : bad ? 'unexpected' : 'skipped'
  }
}

const reporter = new Progress()
const run = (test, status) => {
  const result = { status, retry: test.results.length, duration: 100 }
  reporter.onTestBegin(test, result)
  test.results.push(result)
  reporter.onTestEnd(test, result)
}

const [chromium, firefox] = ['chromium', 'firefox'].map((p) => new Test(p, 'cart.spec.ts', 'Cart', 'adds'))
const [opens, pays, receipt] = ['opens', 'pays', 'receipt'].map((t) => new Test('chromium', 'pay.spec.ts', 'Pay', t))
const later = new Test('chromium', 'later.spec.ts', 'waits')
later.expectedStatus = 'skipped'
const never = new Test('chromium', 'never.spec.ts', 'runs')

reporter.onBegin(
  { shard: { current: 2, total: 3 } },
  { allTests: () => [chromium, firefox, opens, pays, receipt, later, never] },
)
run(chromium, 'failed')
run(firefox, 'passed')
run(opens, 'passed')
run(pays, 'failed')
run(receipt, 'skipped')
run(later, 'skipped')
run(chromium, 'failed')
run(opens, 'passed')
run(pays, 'passed')
run(receipt, 'passed')
await reporter.onEnd({ status: 'interrupted' })
`

func guideSnippet(t *testing.T, name string) string {
	t.Helper()
	guide, err := os.ReadFile("../../docs/guide/27-end-to-end-tests.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```js\n(// " + regexp.QuoteMeta(name) + "\n.*?)```").FindSubmatch(guide)
	if m == nil {
		t.Fatalf("the guide has no %s", name)
	}
	return string(m[1])
}

func linesFromGuide(t *testing.T, out, driver string, files map[string]string) []string {
	t.Helper()
	if os.Getenv("MITOSHI_SKIP_NODE") != "" {
		t.Skip("MITOSHI_SKIP_NODE is set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("this test runs a snippet of the guide: install node or set MITOSHI_SKIP_NODE=1: %v", err)
	}
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), node, driver)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "SHARD=2", "SHARDS=3")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, msg)
	}
	raw, err := os.ReadFile(filepath.Join(dir, out))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-value") {
		t.Error("the progress file holds more than names, outcomes and times")
	}
	return strings.SplitAfter(strings.TrimSuffix(string(raw), "\n"), "\n")
}

type replay struct {
	t    *testing.T
	path string
	tl   *Tailer
}

func newReplay(t *testing.T) *replay {
	t.Helper()
	path := filepath.Join(t.TempDir(), "progress.ndjson")
	return &replay{t: t, path: path, tl: NewTailer(Options{Path: path, Now: time.Now})}
}

func (r *replay) until(lines []string, mark string) (*model.TestBatch, []string) {
	r.t.Helper()
	n := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, mark) }) + 1
	if n == 0 {
		r.t.Fatalf("no line with %s in %s", mark, strings.Join(lines, ""))
	}
	f, err := os.OpenFile(r.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.TrimSuffix(strings.Join(lines[:n], ""), "\n") + "\n"); err != nil {
		r.t.Fatal(err)
	}
	r.tl.Poll()
	return r.tl.Tests(), lines[n:]
}

func countsIn(t model.E2ETotals) string {
	return fmt.Sprintf("%d passed %d failed %d flaky %d skipped %d not run", t.Passed, t.Failed, *t.Flaky, t.Skipped, *t.NotRun)
}

func wantSuite(t *testing.T, b *model.TestBatch, counts, trouble string) {
	t.Helper()
	if got := countsIn(b.Suite.Tests); got != counts {
		t.Errorf("tests: %s, want %s", got, counts)
	}
	if got := titlesIn(b.Suite.Trouble); got != trouble {
		t.Errorf("trouble: %s, want %s", got, trouble)
	}
}

func TestTheCypressConfigurationOfTheGuideTellsEachSpec(t *testing.T) {
	t.Parallel()
	lines := linesFromGuide(t, "cypress-progress.ndjson", "drive.js", map[string]string{
		"cypress.config.js": guideSnippet(t, "cypress.config.js"), "drive.js": cypressDriver, "node_modules/cypress/index.js": "exports.defineConfig = (c) => c\n",
	})
	r := newReplay(t)
	b, lines := r.until(lines, `"spec":"cypress/e2e/cart.cy.js","status":"running"`)
	wantCounts(t, b, 0, 3, 0)
	if b.Runner != model.E2ECypress || b.Suite.Shard != 2 || b.Suite.Shards != 3 || len(b.Running) != 1 || b.Running[0].Name != "cypress/e2e/cart.cy.js" {
		t.Fatalf("%+v of %+v", b, b.Suite)
	}
	b, lines = r.until(lines, `"spec":"cypress/e2e/cart.cy.js","status":"failed"`)
	wantCounts(t, b, 1, 3, 1)
	wantSuite(t, b, "1 passed 1 failed 1 flaky 2 skipped 1 not run", "cypress/e2e/cart.cy.js:Cart>adds:flaky cypress/e2e/cart.cy.js:Cart>pays:failed")
	if first := b.Suite.Trouble[0]; *first.Retries != 1 || *first.DurationMS != 900 {
		t.Errorf("%+v", first)
	}
	if spec := b.Finished[len(b.Finished)-1]; spec.Name != "" || spec.DurationS != 9 {
		t.Errorf("the row of the spec is %+v", spec)
	}
	b, _ = r.until(lines, `"type":"end"`)
	wantCounts(t, b, 3, 3, 2)
	wantSuite(t, b, "2 passed 1 failed 1 flaky 2 skipped 1 not run",
		"cypress/e2e/broken.cy.js::failed cypress/e2e/cart.cy.js:Cart>adds:flaky cypress/e2e/cart.cy.js:Cart>pays:failed")
	if !b.Suite.Ended || b.Suite.Status != model.E2EAttemptFailed || len(b.Running) != 0 {
		t.Errorf("%+v", b.Suite)
	}
}

func TestThePlaywrightReporterOfTheGuideTellsEachSpec(t *testing.T) {
	t.Parallel()
	lines := linesFromGuide(t, "playwright-progress.ndjson", "drive.mjs", map[string]string{
		"mitoshi-progress.mjs": guideSnippet(t, "mitoshi-progress.mjs"), "drive.mjs": playwrightDriver,
	})
	if n := strings.Count(strings.Join(lines, ""), `"status":"running"`); n != 3 {
		t.Errorf("%d lines say that a spec runs, want one for each of the 3 that began", n)
	}
	r := newReplay(t)
	b, lines := r.until(lines, `"spec":"pay.spec.ts","status":"running"`)
	wantCounts(t, b, 0, 4, 0)
	if b.Runner != model.E2EPlaywright || b.Suite.Shard != 2 || b.Suite.Shards != 3 || len(b.Running) != 2 {
		t.Fatalf("%+v of %+v", b, b.Suite)
	}
	b, lines = r.until(lines, `"spec":"cart.spec.ts","status":"failed"`)
	wantCounts(t, b, 2, 4, 1)
	wantSuite(t, b, "1 passed 1 failed 0 flaky 1 skipped 0 not run", "cart.spec.ts:Cart>adds:failed")
	if x := b.Suite.Trouble[0]; x.Project != "chromium" || *x.Retries != 1 || *x.DurationMS != 200 {
		t.Errorf("%+v", x)
	}
	if len(b.Running) != 1 || b.Running[0].Name != "pay.spec.ts" {
		t.Errorf("a spec whose tests run again has not ended: %+v", b.Running)
	}
	b, _ = r.until(lines, `"type":"end"`)
	wantCounts(t, b, 4, 4, 1)
	wantSuite(t, b, "3 passed 1 failed 1 flaky 1 skipped 1 not run", "pay.spec.ts:Pay>pays:flaky cart.spec.ts:Cart>adds:failed")
	if b.Suite.NotRun != 1 || !b.Suite.Ended || b.Suite.Status != model.E2EAttemptFailed {
		t.Errorf("%+v", b.Suite)
	}
}

func recorded(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func packed(t *testing.T, dir string, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(recorded(t, dir+"/"+name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTheProgressFileOfARealSuiteAgreesWithItsReport(t *testing.T) {
	t.Parallel()
	t.Run("playwright", func(t *testing.T) {
		t.Parallel()
		wantTheSame(t, "playwright", recorded(t, "playwright/report.zip"), 7, 3, 10)
	})
	for dir, failed := range map[string]int{"vtc-attempt-1": 1, "vtc-attempt-2": 0} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			wantTheSame(t, dir, packed(t, dir, "record.json", "results.json", "progress.ndjson"), 2, failed, failed)
		})
	}
}

func wantTheSame(t *testing.T, dir string, raw []byte, specs, failed, trouble int) {
	t.Helper()
	a := &e2ereport.Artifact{ID: 1, Name: "report-1", Size: int64(len(raw))}
	if err := e2ereport.Collect(zipfetch.NewRemote(t.Context(), a.Size, func(_ context.Context, from, to int64) ([]byte, error) { return raw[from : to+1], nil }), a); err != nil {
		t.Fatal(err)
	}
	runs, notes := e2ereport.Build("run", []*e2ereport.Artifact{a})
	if len(runs) != 1 {
		t.Fatalf("%d runs, %+v", len(runs), notes)
	}
	var want []string
	for _, r := range runs[0].Tests {
		if x := r.Test; x.Outcome == model.E2EFailed || x.Outcome == model.E2EFlaky {
			want = append(want, fmt.Sprintln(x.Spec, x.Project, x.TitlePath, x.Outcome, *x.Retries, *x.DurationMS))
		}
	}
	b, _ := newReplay(t).until([]string{string(recorded(t, dir+"/progress.ndjson"))}, `"type":"end"`)
	var got []string
	for _, x := range b.Suite.Trouble {
		if len(x.Title) == 0 {
			t.Errorf("%s has a failed test, yet it failed as a whole", x.Spec)
			continue
		}
		got = append(got, fmt.Sprintln(x.Spec, cmp.Or(x.Project, "electron"), x.Title, x.Outcome, *x.Retries, *x.DurationMS))
	}
	slices.Sort(got)
	slices.Sort(want)
	if len(want) != trouble || !slices.Equal(got, want) {
		t.Errorf("live:\n%s\nreport:\n%s", strings.Join(got, ""), strings.Join(want, ""))
	}
	if live, told := countsIn(b.Suite.Tests), countsIn(runs[0].Run.Totals); live != told {
		t.Errorf("live %s, report %s", live, told)
	}
	wantCounts(t, b, specs, specs, failed)
	list := e2estats.Machines(model.E2ERecord{Runs: runs}, []model.JobTests{{JobID: 5, Runner: b.Runner, Finished: b.Finished, Suite: b.Suite}})
	if len(list) != 1 || len(list[0].Jobs) != 1 || list[0].Jobs[0].Specs != specs || list[0].Jobs[0].Totals.Tests != b.Suite.Tests.Tests {
		t.Errorf("the report covers %+v of %d specs that came live", list, specs)
	}
}
