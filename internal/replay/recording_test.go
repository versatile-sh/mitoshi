package replay

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

func recorded1(rows ...string) string {
	head := `{"type":"replay","format":"mitoshi.replay/1","started_at":"2026-12-18T15:08:00.400Z","tool":"cypress","version":"16.4.0","browser":"chrome 145"}`
	return head + "\n" + strings.Join(rows, "\n") + "\n"
}

func TestARecordingOfCypressTellsItsSteps(t *testing.T) {
	r := opened(t, fixture(t, "cypress.replay.ndjson"), "cypress/e2e/checkout.cy.js")
	m := r.Replay()
	want := []string{
		"action visit | /cart", "action get | #items li", "assert should have.length 2 | li", `action get | [value="4242"]`, `action check | input[name="card"]`,
		"action get | [name=code]", `action type "••••••••" | input[name="code"]`, "action get | [name=note]", `action type "Ring twice" | input[name="note"]`,
		"action greet", "action contains | button Pay", `action click | button "Pay"`, "action get | #status", `assert should have.text "Payment accepted" | p#status !`,
	}
	if got := outline(m); !slices.Equal(got, want) {
		t.Errorf("steps:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if m.Tool != "cypress" || m.Version != "16.4.0" || m.Failed != 14 || !slices.Equal(m.Missing, []string{PartFrames, PartSource}) || len(m.Cut) != 0 {
		t.Errorf("tool %q %q failed %d missing %v cut %v", m.Tool, m.Version, m.Failed, m.Missing, m.Cut)
	}
	if last := m.Steps[13]; !slices.Equal(last.Source, []Place{{1, 21, 28}}) || !slices.Equal(m.Files, []File{{"cypress/e2e/checkout.cy.js", false}}) {
		t.Errorf("failed at %v in %v", last.Source, m.Files)
	}
	if click := m.Steps[11]; click.Point == nil || click.Before == click.After {
		t.Errorf("click at %v with pages %d and %d", click.Point, click.Before, click.After)
	}
	page := pageOf(t, r, m.Steps[13].After)
	for _, want := range []string{`<p role="status" id="status" data-replay-target>Payment pending</p>`, `--leaf: rgb(31, 107, 79)`, `value="••••••••"`, `value="Ring twice"`, "data:image/svg+xml;base64,", `font-family: "Shop Sans"`} {
		if !strings.Contains(page, want) && !strings.Contains(strings.ReplaceAll(page, "#1f6b4f", "rgb(31, 107, 79)"), want) {
			t.Errorf("the page after the failure lacks %q:\n%s", want, page[strings.Index(page, "</style>"):])
		}
	}
	for n := range m.Pages {
		pageOf(t, r, n+1)
	}
}

func TestARecordingKeepsWhatAScriptChanged(t *testing.T) {
	r := opened(t, fixture(t, "gallery.replay.ndjson"), "")
	m := r.Replay()
	if m.Failed != 7 || !slices.Equal(m.Files, []File{{"test/gallery.test.js", true}}) {
		t.Errorf("failed %d files %v", m.Failed, m.Files)
	}
	page := pageOf(t, r, m.Steps[6].After)
	for _, want := range []string{
		`<template shadowrootmode="open">`, "b { color: rgb(0, 120, 0)", "rgb(120, 0, 120)", "--replay-top:", `<textarea id="story">` + "\nnew &lt;/textarea&gt; story</textarea>",
		`<input id="secret" type="password" value="••••••••">`, `data-replay-modal`, `background:url(&quot;data:image/webp;base64,`, `srcdoc="<!DOCTYPE html>`, `content: "a \3c  b \3c /i>"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the last page lacks %q", want)
		}
	}
	for n := range m.Pages {
		pageOf(t, r, n+1)
	}
}

func TestTheLinesOfARecordingMayComeInAnyOrder(t *testing.T) {
	r := opened(t, []byte(recorded1(
		`{"type":"end","id":2,"at":30,"error":"not there"}`,
		`{"type":"page","step":2,"when":"after","at":29,"url":"https://shop.example/","width":800,"height":600,"x":4,"y":5,"from":1,"root":2,"nodes":[["P",{":target":""},"late"],["HTML",0,1]]}`,
		`{"type":"step","id":2,"parent":1,"at":20,"kind":"assert","name":"see","target":"p"}`,
		`{"type":"step","id":3,"at":40,"name":"never ended"}`,
		`{"type":"picture","at":25,"width":2,"height":2,"data":"/9j/4A=="}`,
		`{"type":"picture","at":5,"width":1,"height":1,"data":"/9j/4AA="}`,
		`{"type":"console","at":21,"level":"warning","text":"careful"}`,
		`{"type":"request","at":2,"duration":3,"method":"get","url":"https://shop.example/a#b","kind":"xhr","status":500}`,
		`{"type":"step","id":1,"at":10,"kind":"group","name":"outer"}`,
		`{"type":"end","id":1,"at":31}`,
		`{"type":"error","text":"the test ended early"}`,
		`{"type":"something new","at":1}`,
		`{"type":"done","at":50}`,
	)), "")
	m := r.Replay()
	if got, want := outline(m), []string{"group outer", "  assert see | p !", "action never ended"}; !slices.Equal(got, want) {
		t.Errorf("steps %q", got)
	}
	if s := m.Steps[1]; s.StartMS != 10 || s.EndMS != 20 || s.Point == nil || s.Point.X != 4 || s.After != 1 || !m.Steps[2].Open {
		t.Errorf("steps %+v", m.Steps)
	}
	if first := m.Frames[0]; first.Width != 1 || m.Frames[1].Width != 2 {
		t.Errorf("frames %+v", m.Frames)
	}
	if raw, _, err := r.Frame(1); err != nil || len(raw) != 5 {
		t.Errorf("the first frame has %d bytes, %v", len(raw), err)
	}
	if q := m.Requests[0]; q.Method != "GET" || q.URL != "https://shop.example/a" || q.Kind != "fetch" || q.Status != 500 || q.Size != -1 || q.Timing != noTiming {
		t.Errorf("request %+v", q)
	}
	if m.Console[0].Level != "warn" || !slices.Equal(m.Errors, []string{"the test ended early"}) || len(m.Cut) != 0 {
		t.Errorf("console %+v errors %v cut %v", m.Console, m.Errors, m.Cut)
	}
	if page := pageOf(t, r, 1); !strings.HasSuffix(page, "<html><p data-replay-target>late</p></html>") {
		t.Errorf("page %s", page)
	}
}

func TestTheExampleOfTheDocumentIsARecording(t *testing.T) {
	doc, err := os.ReadFile("../../docs/REPLAY.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(doc), "```json\n")
	example, _, found := strings.Cut(rest, "```")
	if !found {
		t.Fatal("the document has no example")
	}
	r := opened(t, []byte(example), "")
	m := r.Replay()
	if got, want := outline(m), []string{"action click | #pay !"}; !slices.Equal(got, want) || m.Failed != 1 || len(m.Cut) != 0 || m.Tool != "selenium" || m.Files[0].Path != "test/pay.test.js" {
		t.Errorf("steps %q in %+v", got, m)
	}
	if q := m.Requests; len(q) != 1 || q[0].Status != 503 || len(m.Console) != 1 || !m.Console[0].Uncaught {
		t.Errorf("requests %+v, console %+v", m.Requests, m.Console)
	}
	if page := pageOf(t, r, m.Steps[0].Before); !strings.Contains(page, `<button id="pay" data-replay-target>Pay</button>`) || !strings.Contains(page, "Total 46.50") {
		t.Errorf("page %s", page)
	}
}

func TestARecordingWithoutItsEndSaysSo(t *testing.T) {
	m := opened(t, []byte(recorded1(`{"type":"step","id":1,"at":1,"name":"one"}`, `{"type":"step","id":2,"at`)), "").Replay()
	if !slices.Equal(m.Cut, []string{PartSteps}) || len(m.Steps) != 1 || !m.Steps[0].Open {
		t.Errorf("cut %v steps %+v", m.Cut, m.Steps)
	}
}

func TestOtherFormatsAreNamed(t *testing.T) {
	for format, version := range map[string]int{"mitoshi.replay/2": 2, "mitoshi.replay/x": 0, "other/1": 0, "": 0} {
		raw := fmt.Sprintf(`{"type":"replay","format":%q}`+"\n"+`{"type":"step","id":1,"at":1,"name":"one"}`+"\n", format)
		_, err := Open(t.Context(), zipfetch.Bytes([]byte(raw)), Options{Dir: t.TempDir()})
		var odd *VersionError
		if !errors.As(err, &odd) || odd.Version != version {
			t.Errorf("%q: %v", format, err)
		}
	}
	if _, err := Open(t.Context(), zipfetch.Bytes([]byte(recorded1(`{"type":"done","at":1}`))), Options{Dir: t.TempDir()}); !errors.Is(err, ErrDamaged) {
		t.Errorf("a recording without a step: %v", err)
	}
}

func TestHostileRecordings(t *testing.T) {
	step := `{"type":"step","id":1,"at":1,"name":"one"}`
	page := func(nodes string, more string) string {
		return `{"type":"page","step":1,"when":"after","at":1,"url":"https://shop.example/","width":800,"height":600,"from":1,` + more + `"nodes":` + nodes + `}`
	}
	var doubled strings.Builder
	doubled.WriteString(`[["B",0,"a"]`)
	for i := 1; i < 60; i++ {
		fmt.Fprintf(&doubled, `,["B",0,%d,%d]`, i, i)
	}
	doubled.WriteString("]")
	var chain strings.Builder
	chain.WriteString(`[["B",0]`)
	for i := 1; i < 5000; i++ {
		fmt.Fprintf(&chain, `,["B",0,%d]`, i)
	}
	chain.WriteString("]")
	script := base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))
	for name, c := range map[string]struct {
		rows []string
		want error
		has  string
	}{
		"a node inside itself":     {[]string{step, page(`[["P",0,1,2,99,-1,"text"]]`, `"root":1,`)}, nil, "<p>text</p>"},
		"nodes that double":        {[]string{step, page(doubled.String(), `"root":60,`)}, ErrTooLarge, ""},
		"a chain without end":      {[]string{step, page(chain.String(), `"root":5000,`)}, ErrTooLarge, ""},
		"scripts and handlers":     {[]string{step, page(`[["SCRIPT",0,"alert(1)"],["IMG",{"onerror":"alert(1)","src":"x"}],["HTML",0,1,2]]`, `"root":3,`)}, nil, "<html><img data-replay-lost></html>"},
		"a style that is a script": {[]string{step, `{"type":"resource","url":"https://shop.example/a.css","data":"` + script + `"}`, page(`[["LINK",{"rel":"stylesheet","href":"/a.css"}],["HTML",0,1]]`, `"root":2,`)}, nil, "<style>< script>alert(1)< /script></style>"},
		"a picture that is a page": {[]string{step, `{"type":"resource","url":"https://shop.example/a.png","data":"` + script + `"}`, page(`[["IMG",{":current_src":"/a.png"}],["HTML",0,1]]`, `"root":2,`)}, nil, "<html><img data-replay-lost></html>"},
		"marks that come as text":  {[]string{step, page(`[["P",{"data-replay-target":"","__playwright_target__":"","good":"1"}],["HTML",0,1]]`, `"root":2,`)}, nil, `<html><p __playwright_target__="" good="1"></p></html>`},
		"references without end":   {[]string{step, page(`[["P",0],["P",0`+strings.Repeat(",1", maxTreeNodes)+`]]`, `"root":2,`)}, ErrTooLarge, ""},
		"nodes that are not nodes": {[]string{step, page(`[["P",0,"kept"],7,["DIV"]]`, `"root":1,`)}, nil, "<p>kept</p>"},
	} {
		t.Run(name, func(t *testing.T) {
			r := opened(t, []byte(recorded1(append(c.rows, `{"type":"done","at":2}`)...)), "")
			if c.want != nil {
				if _, err := r.Page(1); !errors.Is(err, c.want) {
					t.Errorf("got %v", err)
				}
				return
			}
			if got := pageOf(t, r, 1); !strings.Contains(strings.ReplaceAll(got, `__playwright_target__ `, `__playwright_target__="" `), c.has) {
				t.Errorf("lacks %q in\n%s", c.has, got[strings.LastIndex(got, "</style>"):])
			}
		})
	}
}

func TestCountsOfARecordingAreCut(t *testing.T) {
	var rows []string
	for i := range maxCalls + 10 {
		rows = append(rows, fmt.Sprintf(`{"type":"step","id":%d,"at":%d,"name":"s"}`, i+1, i))
	}
	rows = append(rows, `{"type":"page","step":1,"when":"before","from":5,"root":5,"nodes":[["P",0]]}`, `{"type":"page","step":1,"when":"after","from":5,"root":5,"nodes":[["P",0]]}`, `{"type":"resource","url":""}`, `{"type":"done","at":1}`)
	m := opened(t, []byte(recorded1(rows...)), "").Replay()
	if len(m.Steps) != maxSteps || !slices.Equal(m.Cut, []string{PartPages, PartSteps}) {
		t.Errorf("%d steps, cut %v", len(m.Steps), m.Cut)
	}
}

func FuzzRecording(f *testing.F) {
	for _, seed := range []string{
		`{"type":"step","id":1,"at":1,"name":"one"}`, `{"type":"page","step":1,"when":"after","from":1,"root":2,"nodes":[["P",{":value":"x"},"a"],["HTML",0,1]]}`,
		`{"type":"end","id":1,"at":-1,"error":7}`, `{"type":"request","timing":{"dns":[]}}`, `{"type":"picture","data":"!"}`, `{"type":"source","file":"a","data":"AA=="}`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, row string) {
		r, err := Open(t.Context(), zipfetch.Bytes([]byte(recorded1(`{"type":"step","id":9,"at":1,"name":"nine"}`, row))), Options{Dir: t.TempDir()})
		if err != nil {
			return
		}
		defer func() { _ = r.Close() }()
		for n := range r.Replay().Pages {
			if raw, err := r.Page(n + 1); err == nil {
				if fault := unsafe(string(raw), 0); fault != "" {
					t.Errorf("%s in\n%s", fault, clipped(string(raw)))
				}
			}
		}
		for n := range r.Replay().Frames {
			_, _, _ = r.Frame(n + 1)
		}
		for n := range r.Replay().Files {
			_, _ = r.Source(n + 1)
		}
	})
}
