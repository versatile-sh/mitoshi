package uicover

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func guideFile(t *testing.T, first string) string {
	t.Helper()
	guide, err := os.ReadFile("../../docs/guide/28-interface-and-accessibility.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```js\n(" + regexp.QuoteMeta(first) + "\n.*?)```").FindSubmatch(guide)
	if m == nil {
		t.Fatalf("the guide has no file that starts with %s", first)
	}
	return string(m[1])
}

func runNode(t *testing.T, files map[string]string) (dir, out string) {
	t.Helper()
	if os.Getenv("MITOSHI_SKIP_NODE") != "" {
		t.Skip("MITOSHI_SKIP_NODE is set")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("this test runs the files of the guide: install node or set MITOSHI_SKIP_NODE=1: %v", err)
	}
	dir = t.TempDir()
	files["package.json"] = `{"type":"module"}`
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), node, "drive.js")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "GITHUB_RUN_ATTEMPT=2", "SHARD=2", "SHARDS=3", "TOKEN=secret-value")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return dir, string(raw)
}

func written(t *testing.T, dir string) *model.UICoverage {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "mitoshi-interface/2-2-*.jsonl"))
	if len(files) != 1 {
		t.Fatalf("files = %v, want one with the attempt and the shard in its name", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-value") {
		t.Error("the file holds the environment")
	}
	b := NewBuilder()
	if err := b.Read(strings.NewReader(string(raw))); err != nil || len(b.Notes) > 0 {
		t.Fatalf("%v, notes %+v in %s", err, b.Notes, raw)
	}
	return b.Build()
}

const fakePage = `
import { observe, record } from './mitoshi-interface.js'

export const pageAt = (address, options) => {
  const location = new URL(address)
  const none = () => undefined
  const document = { baseURI: address, body: {}, documentElement: { scrollWidth: 10, scrollHeight: 20 }, querySelectorAll: () => [], addEventListener: none }
  const win = { document, location, performance, innerWidth: 10, innerHeight: 10, addEventListener: none }
  win.parent = win
  observe({ views: [], names: {}, shared: '', skip: '', hosts: [], trusted: true, ...options }, win)
  win.__mitoshiInterface?.()
}
export { record }
`

func TestTheGuideFoldsAnAddressAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	addresses := []string{
		"https://shop.example/", "https://shop.example/index.html", "https://shop.example/orders/1042", "https://shop.example/orders/1042/items/7?page=2",
		"https://shop.example/users/3f2b8a10-6c1e-4b52-9d1c-0a1b2c3d4e5f/edit", "https://shop.example/commit/5D41402ABC4B2A76B9719D911017C592AE1F3C08",
		"https://shop.example/d/kB3xV9aQz1LmN0pQ", "https://shop.example/a/ana@example.com", "https://shop.example/a/ana%40example.com", "https://shop.example/report/2026-12-22",
		"https://shop.example/report/2026-12-22T10:00", "https://shop.example/v2/pricing", "https://shop.example/page-12345-old", "https://shop.example/facade/decade",
		"https://shop.example/facade1/x", "https://shop.example/a%20b/c", "https://shop.example/caf%C3%A9/12", "https://shop.example/docs#install", "https://shop.example/a//b/",
		"http://127.0.0.1:7906/?demo#/run/versatile-sh/vtc/50322554217?tab=tests", "http://127.0.0.1:7906/app/#!/settings", "http://127.0.0.1:7906/index.html#/a/77",
		"file:///home/me/project/page.html", "file:///home/me/project/page.html#/orders/1042", "https://shop.example/shop/blue-shirt", "https://shop.example/shop/12",
		"https://shop.example/reports?tab=cost&token=a1b2c3", "https://shop.example/reports?token=a1b2c3", "https://shop.example/orders/8?tab=items&page=2",
	}
	rules := []string{"/shop/:product", "/reports?tab", "/orders/:order?tab", "/orders/:order/items/:item", "#/run/:owner/:repo/:run?tab"}
	in, err := json.Marshal(map[string]any{"addresses": addresses, "rules": rules})
	if err != nil {
		t.Fatal(err)
	}
	_, out := runNode(t, map[string]string{
		"mitoshi-interface.js": guideFile(t, "// mitoshi-interface.js"), "page.js": fakePage, "in.json": string(in),
		"drive.js": `
import { readFileSync } from 'node:fs'
import { pageAt } from './page.js'
const { addresses, rules } = JSON.parse(readFileSync('in.json', 'utf8'))
const viewOf = (address, views) => {
  let view = null
  pageAt(address, { views, send: (part) => { view = part.view } })
  return view
}
console.log(JSON.stringify(addresses.map((a) => [viewOf(a, []), viewOf(a, rules)])))
`,
	})
	var views [][2]string
	if err := json.Unmarshal([]byte(out), &views); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	all := make([]string, 0, len(views))
	for _, v := range views {
		all = append(all, v[1])
	}
	for i, raw := range addresses {
		plain, _, _ := strings.Cut(Address(raw), "?")
		if plain != views[i][0] {
			t.Errorf("%s: the reader says %q, the collector %q", raw, plain, views[i][0])
		}
		if got := Nearest(all, Address(raw)); got != views[i][1] {
			t.Errorf("%s with rules: the reader says %q, the collector %q", raw, got, views[i][1])
		}
	}
}

const partOfAPage = `
export const part = {
  view: '/cart', viewport: [1280, 720], size: [1280, 1400],
  elements: [
    { role: 'button', name: 'Pay', count: 1, off: false, box: [10, 20, 90, 30], used: true },
    { role: 'link', to: '/help', in: 'navigation', count: 2, off: false, box: [10, 60, 90, 30], used: false },
  ],
}
`

func checkCart(t *testing.T, got *model.UICoverage, tests []model.UITest) {
	t.Helper()
	if got == nil || len(got.Views) != 1 || got.Views[0].View != "/cart" || got.Count() != (model.UICount{Controls: 2, Used: 1}) {
		t.Fatalf("coverage = %+v", got)
	}
	if s := got.Shards; s == nil || s.Total != 3 || !slices.Equal(s.Reported, []int{2}) {
		t.Errorf("shards = %+v", got.Shards)
	}
	if len(got.Tests) != len(tests) {
		t.Fatalf("tests = %+v", got.Tests)
	}
	for i, want := range tests {
		if got.Tests[i].ID != want.ID {
			t.Errorf("test = %+v, want the id that the test report has, %+v", got.Tests[i], want)
		}
	}
	if pay := got.Views[0].Controls[0]; pay.Name != "Pay" || len(pay.Tests) != len(tests) || pay.Places[0].Box != (model.UIBox{10, 20, 90, 30}) {
		t.Errorf("control = %+v", pay)
	}
}

func TestThePlaywrightFixtureOfTheGuideWritesWhatTheReaderReads(t *testing.T) {
	t.Parallel()
	dir, out := runNode(t, map[string]string{
		"mitoshi-interface.js": guideFile(t, "// mitoshi-interface.js"), "part.js": partOfAPage,
		"interface-fixture.js":                       strings.ReplaceAll(guideFile(t, "// interface-fixture.js"), "'./mitoshi-interface'", "'./mitoshi-interface.js'"),
		"node_modules/@playwright/test/index.js":     "export const expect = 1\nexport const test = { extend: (fixtures) => fixtures }\n",
		"node_modules/@playwright/test/package.json": `{"type":"module","exports":"./index.js"}`,
		"drive.js": `
import { test, interfaceCoverage } from './interface-fixture.js'
import { part } from './part.js'
const info = { file: '/w/tests/cart.spec.ts', titlePath: ['tests/cart.spec.ts', 'Cart', 'pays'], project: { name: 'chromium' }, config: { rootDir: '/w/tests', shard: { current: 2, total: 3 } } }
let options, send
const context = {
  exposeBinding: async (name, run) => { send = run },
  addInitScript: async (run, given) => { options = given },
  pages: () => [{ evaluate: () => new Promise(() => {}) }],
}
await test.context({ context, baseURL: 'http://localhost:3000/shop' }, async (given) => { if (given !== context) throw new Error('another context'); send({}, part) }, info)
const broken = { exposeBinding: () => { throw new Error('no') }, pages: () => { throw new Error('no') } }
let ran = false
await interfaceCoverage.context({ context: broken }, async () => { ran = true }, { ...info, titlePath: ['x', 'later'] })
console.log(JSON.stringify({ hosts: options.hosts, ran, same: test === interfaceCoverage }))
`,
	})
	if want := `{"hosts":["localhost:3000"],"ran":true,"same":true}`; strings.TrimSpace(out) != want {
		t.Errorf("the fixture says %s, want %s", out, want)
	}
	checkCart(t, written(t, dir), []model.UITest{e2ereport.Named(model.E2EPlaywright, "chromium", "cart.spec.ts", []string{"Cart", "pays"})})
}

func TestTheCypressFilesOfTheGuideWriteWhatTheReaderReads(t *testing.T) {
	t.Parallel()
	dir, out := runNode(t, map[string]string{
		"mitoshi-interface.js": guideFile(t, "// mitoshi-interface.js"), "part.js": partOfAPage,
		"support.js":                    strings.ReplaceAll(guideFile(t, "// cypress/support/e2e.js\n// @ts-nocheck"), "'./mitoshi-interface'", "'./mitoshi-interface.js'"),
		"cypress.config.cjs":            guideFile(t, "// cypress.config.js"),
		"node_modules/cypress/index.js": "exports.defineConfig = (config) => config\n", "node_modules/cypress/package.json": `{"main":"index.js"}`,
		"drive.js": `
import { createRequire } from 'node:module'
import { part } from './part.js'
const config = createRequire(import.meta.url)('./cypress.config.cjs')
const tasks = {}
config.e2e.setupNodeEvents((name, given) => Object.assign(tasks, given))
const events = {}, before = [], after = [], answers = []
globalThis.beforeEach = (run) => before.push(run)
globalThis.afterEach = (run) => after.push(run)
globalThis.cy = { task: (name, lines, options) => { answers.push(tasks[name](lines), options.log) } }
globalThis.Cypress = {
  testingType: 'e2e', expose: () => undefined, config: () => 'http://localhost:3000', on: (name, run) => { events[name] = run },
  spec: { relative: 'cypress/e2e/cart.cy.js' }, browser: { name: 'chrome' }, currentTest: { titlePath: ['Cart', 'pays'] },
}
await import('./support.js?off')
const silent = before.length + after.length + Object.keys(events).length
Cypress.expose = (key) => config.expose[key]
await import('./support.js?on')
const body = {}
const page = () => {
  const location = new URL('http://localhost:3000/cart')
  const document = { baseURI: location.href, body, documentElement: { scrollWidth: 1280, scrollHeight: 1400 }, querySelectorAll: () => [], addEventListener() {} }
  const win = { document, location, performance, innerWidth: 1280, innerHeight: 720, addEventListener() {} }
  win.parent = win
  return win
}
for (const run of before) run()
events['window:before:load']({ get location() { throw new Error('no') } })
events['window:before:load'](page())
for (const run of after) run()
Cypress.currentTest = { titlePath: ['Cart', 'pays'] }
for (const run of before) run()
for (const run of after) run()
tasks['mitoshi:interface'](JSON.stringify({ format: 'mitoshi.interface/1', tool: 'cypress', spec: Cypress.spec.relative, project: 'chrome', title: ['Cart', 'pays'], shard: [2, 3], ...part }) + '\n')
console.log(JSON.stringify({ silent, answers }))
`,
	})
	if want := `{"silent":0,"answers":[null,false]}`; strings.TrimSpace(out) != want {
		t.Errorf("the support file says %s, want %s", out, want)
	}
	checkCart(t, written(t, dir), []model.UITest{e2ereport.Named(model.E2ECypress, "chrome", "cypress/e2e/cart.cy.js", []string{"Cart", "pays"})})
}
