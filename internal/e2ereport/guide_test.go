package e2ereport

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const snippetDriver = `
const config = require('./cypress.config.js')
const on = {}
config.e2e.setupNodeEvents((name, fn) => { on[name] = fn })
on['before:run']({ cypressVersion: '16.2.0', browser: { name: 'chrome' }, config: { env: { TOKEN: 'secret-value' } } })
on['after:spec']({ relative: 'cypress/e2e/a.cy.js' }, undefined)
on['after:spec']({ relative: 'cypress/e2e/a.cy.js' }, {
  stats: { startedAt: '2026-12-20T10:00:00.000Z', endedAt: '2026-12-20T10:00:09.000Z' },
  tests: [
    { title: ['Cart', 'adds'], state: 'passed', duration: 900, displayError: null, attempts: [{ state: 'failed' }, { state: 'passed' }] },
    { title: ['Cart', 'pays'], state: 'failed', duration: 50, displayError: 'AssertionError: no', attempts: [{ state: 'failed' }] },
    { title: ['Cart', 'later'], state: 'pending', duration: 0, displayError: null, attempts: [{ state: 'pending' }] },
  ],
  screenshots: [{ path: '/w/cypress/screenshots/a.cy.js/Cart -- pays (failed).png' }], video: '/w/cypress/videos/a.cy.js.mp4', error: null,
})
`

func TestTheGuideSnippetWritesWhatTheDecoderReads(t *testing.T) {
	t.Parallel()
	if os.Getenv("MITOSHI_SKIP_NODE") != "" {
		t.Skip("MITOSHI_SKIP_NODE is set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("this test runs the snippet of the guide: install node or set MITOSHI_SKIP_NODE=1: %v", err)
	}
	guide, err := os.ReadFile("../../docs/guide/27-end-to-end-tests.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```js\n(// cypress.config.js\n.*?)```").FindSubmatch(guide)
	if m == nil {
		t.Fatal("the guide has no Cypress snippet")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{
		"cypress.config.js": string(m[1]), "drive.js": snippetDriver, "node_modules/cypress/index.js": "exports.defineConfig = (c) => c\n",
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
	files, _ := filepath.Glob(filepath.Join(dir, "cypress/results/*.json"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-value") {
		t.Error("the result file holds the configuration")
	}
	r, err := decodeCypress(strings.NewReader(string(raw)), newRoom())
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "16.2.0" || len(r.Tests) != 3 || *r.DurationMS != 9000 || len(r.SpecMedia) != 1 {
		t.Fatalf("report = %+v", r)
	}
	for i, want := range []model.E2EOutcome{model.E2EFlaky, model.E2EFailed, model.E2ESkipped} {
		if got := r.Tests[i].Test; got.Outcome != want || got.Project != "chrome" {
			t.Errorf("%v = %s, want %s", got.TitlePath, got.Outcome, want)
		}
	}
	if len(r.Tests[1].Attempts[0].Media) != 1 {
		t.Error("the screenshot of the failure is not on its attempt")
	}
}
