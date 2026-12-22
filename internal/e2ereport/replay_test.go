package e2ereport

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const replayDriver = `
const { readFileSync } = require('node:fs')
const config = require('./cypress.config.js')
const on = {}
config.e2e.setupNodeEvents((name, fn) => { on[name] = fn })
const recording = readFileSync('recording.ndjson', 'utf8')
const title = ['Checkout', 'pays with a saved card']
const spec = { relative: 'cypress/e2e/checkout.cy.js' }
const keep = on.task['mitoshi:replay']
for (const text of [recording.slice(0, 5000), recording]) {
  for (let from = 0; from < text.length; from += 4000) {
    const piece = text.slice(from, from + 4000)
    const answer = keep({ spec: spec.relative, title, retry: 0, from, text: piece, last: from + 4000 >= text.length })
    if (answer !== null) throw new Error('a task has to answer null')
  }
}
on['before:run']({ cypressVersion: '16.4.0', browser: { name: 'chrome' } })
on['after:spec'](spec, {
  stats: { startedAt: '2026-12-22T17:26:41.000Z', endedAt: '2026-12-22T17:26:49.000Z' },
  tests: [{ title, state: 'passed', duration: 900, attempts: [{ state: 'failed' }, { state: 'passed' }] }],
})
`

const replaySpec = "describe('Checkout', () => {\n  it('pays with a saved card', () => {})\n})\n"

func recordedByTheGuide(t *testing.T) map[string]string {
	t.Helper()
	if os.Getenv("MITOSHI_SKIP_NODE") != "" {
		t.Skip("MITOSHI_SKIP_NODE is set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("this test runs the snippet of the guide: install node or set MITOSHI_SKIP_NODE=1: %v", err)
	}
	read := func(name string) string {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	m := regexp.MustCompile("(?s)```js\n(// cypress.config.js\n.*?)```").FindStringSubmatch(read("../../docs/guide/27-end-to-end-tests.md"))
	if m == nil {
		t.Fatal("the guide has no Cypress snippet")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{
		"cypress.config.js": m[1], "drive.js": replayDriver, "node_modules/cypress/index.js": "exports.defineConfig = (c) => c\n",
		"recording.ndjson": read("../replay/testdata/cypress.replay.ndjson"), "cypress/e2e/checkout.cy.js": replaySpec,
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), node, "drive.js")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	files := map[string]string{}
	root := filepath.Join(dir, "cypress")
	err = filepath.WalkDir(filepath.Join(root, "results"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(root, p)
		files[filepath.ToSlash(name)] = read(p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTheGuideKeepsTheRecordingOfAnAttemptBesideItsResult(t *testing.T) {
	t.Parallel()
	files := recordedByTheGuide(t)
	r, notes := run(t, collect(t, 7, "cypress-1", archive(t, files)))
	if len(files) != 2 || len(notes) != 0 {
		t.Fatalf("%d files, notes %v", len(files), notes)
	}
	pays := find(t, r, "chrome", "pays with a saved card")
	if len(pays.Attempts) != 2 || len(pays.Attempts[1].Media) != 0 || len(pays.Attempts[0].Media) != 1 {
		t.Fatalf("attempts = %+v", pays.Attempts)
	}
	m := pays.Attempts[0].Media[0]
	if m.Kind != model.E2EMediaReplay || !m.Available || m.Inline || m.Loc.ArtifactID != 7 || !strings.HasSuffix(m.Loc.Entry, ".replay.ndjson") {
		t.Fatalf("media = %+v at %+v", m, m.Loc)
	}
	kept, err := replay.Open(t.Context(), zipfetch.Bytes([]byte(files[m.Loc.Entry])), replay.Options{Dir: t.TempDir(), Spec: pays.Test.Spec})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = kept.Close() }()
	doc := kept.Replay()
	if len(doc.Steps) != 14 || doc.Failed != 14 || len(doc.Cut) != 0 || doc.Files[0] != (replay.File{Path: "cypress/e2e/checkout.cy.js", Held: true}) {
		t.Errorf("%d steps, failed %d, cut %v, files %+v", len(doc.Steps), doc.Failed, doc.Cut, doc.Files)
	}
	if text, err := kept.Source(1); err != nil || text != strings.TrimSpace(replaySpec) {
		t.Errorf("source = %q, %v", text, err)
	}
}

func TestWhatCanBeSteppedThroughIsKnownByItsName(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"results/a.replay.ndjson":         model.E2EMediaReplay,
		`C:\work\results\A.REPLAY.NDJSON`: model.E2EMediaReplay,
		"../test-results/a/trace.zip":     model.E2EMediaTrace,
		"results/a.ndjson":                model.E2EMediaOther,
		"results/replay.ndjson":           model.E2EMediaOther,
		"results/data.zip":                model.E2EMediaOther,
	} {
		if m := newMedia("", "", file, false); m.Kind != want || m.Inline {
			t.Errorf("%s: %+v, want %s", file, m, want)
		}
	}
	junit := strings.Replace(playwrightJUnit, "[[ATTACHMENT|../test-results/b/test-failed-1.png]]",
		"[[ATTACHMENT|results/b.replay.ndjson]]\n[[ATTACHMENT|../test-results/b/trace.zip]]", 1)
	r, _ := run(t, collect(t, 1, "junit", archive(t, map[string]string{"junit.xml": junit, "results/b.replay.ndjson": "{}", "test-results/b/trace.zip": "PK"})))
	media := find(t, r, "chromium", "only here").Attempts[0].Media
	if len(media) != 2 || media[0].Kind != model.E2EMediaReplay || !media[0].Available || media[1].Kind != model.E2EMediaTrace || !media[1].Available {
		t.Errorf("attachments of a JUnit file = %+v", media)
	}
}

func TestARecordingIsListedAndNeverReadAsAReport(t *testing.T) {
	t.Parallel()
	a := collect(t, 1, "blob-of-cypress", archive(t, map[string]string{"results/a.json": cypressResult, "results/b.replay.ndjson": cypressResult}))
	if len(a.Reports) != 1 || len(a.Files) != 2 || len(a.Notes) != 0 {
		t.Errorf("%d reports, files %+v, notes %+v", len(a.Reports), a.Files, a.Notes)
	}
}
