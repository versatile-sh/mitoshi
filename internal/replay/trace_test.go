package replay

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

var checkoutOutline = []string{
	"hook Before Hooks",
	"  hook beforeEach hook",
	"    group Start with two items in the cart",
	"      action GET | %s/api/cart",
	`      assert Expect "toHaveLength"`,
	"group Open the cart",
	"  action Navigate | %s/cart",
	`  assert Expect "toHaveCount" | getByRole('listitem')`,
	"group Fill the payment form",
	"  action Check | getByLabel('Visa ending in 4242')",
	`  action Fill "•••" | getByLabel('Security code')`,
	`  action Fill "Ring twice" | getByLabel('Delivery note')`,
	"  action Check | getByLabel('Deliver to')",
	"action Click | getByRole('button', { name: 'Pay' })",
	`assert Expect "toHaveText" | getByRole('status') !`,
}

func TestTracesOfEveryVersionTellTheSameSteps(t *testing.T) {
	for name, tool := range map[string]string{"trace-v7": "", "trace-v8": "", "trace-v9": "1.63.0"} {
		t.Run(name, func(t *testing.T) {
			r := opened(t, fixture(t, name+".zip"), "tests/checkout.spec.ts")
			m := r.Replay()
			got := outline(m)
			for i, want := range checkoutOutline {
				if i < len(got) && strings.Contains(want, "%s") {
					before, after, _ := strings.Cut(want, "%s")
					if strings.HasPrefix(got[i], before) && strings.HasSuffix(got[i], after) {
						continue
					}
				}
				if i >= len(got) || got[i] != want {
					t.Fatalf("steps:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(checkoutOutline, "\n"))
				}
			}
			if len(got) != len(checkoutOutline) || m.Failed != 15 || m.Tool != "playwright" || m.Version != tool || m.Browser != "chromium" {
				t.Errorf("failed=%d tool=%q version=%q browser=%q steps=%d", m.Failed, m.Tool, m.Version, m.Browser, len(got))
			}
			last := m.Steps[14]
			if !strings.Contains(last.Error, "toHaveText") || !strings.Contains(last.Error, `Payment accepted`) || len(last.Log) == 0 {
				t.Errorf("error %q with %d lines of log", last.Error, len(last.Log))
			}
			if want := []File{{"tests/checkout.spec.ts", true}}; !slices.Equal(m.Files, want) || last.Source[0] != (Place{1, 33, 44}) {
				t.Errorf("files %v, failed at %v", m.Files, last.Source)
			}
			if source, err := r.Source(1); err != nil || !strings.Contains(source, "Payment accepted") {
				t.Errorf("source %q, %v", clipped(source), err)
			}
			if len(m.Pages) != 16 || len(m.Frames) != 2 || len(m.Requests) != 18 || len(m.Console) == 0 || len(m.Missing)+len(m.Cut) != 0 {
				t.Errorf("pages=%d frames=%d requests=%d console=%d missing=%v cut=%v", len(m.Pages), len(m.Frames), len(m.Requests), len(m.Console), m.Missing, m.Cut)
			}
			if raw, kind, err := r.Frame(2); err != nil || kind != "image/jpeg" || len(raw) == 0 {
				t.Errorf("frame: %d bytes of %q, %v", len(raw), kind, err)
			}
			page := pageOf(t, r, last.After)
			for _, want := range []string{`<p role="status" id="status" data-replay-target>Payment pending</p>`, `--leaf: #1f6b4f`, `value="••••••••"`, `<button type="submit" disabled>Pay</button>`} {
				if !strings.Contains(page, want) {
					t.Errorf("the page after the failure lacks %q:\n%s", want, clipped(page))
				}
			}
			if strings.Contains(page, "737") {
				t.Error("the security code is in the page")
			}
			for n := range m.Pages {
				pageOf(t, r, n+1)
			}
		})
	}
}

func TestATraceKeepsTimesConsoleAndRequests(t *testing.T) {
	r := opened(t, fixture(t, "checkout-2.zip"), "tests/checkout.spec.ts")
	m := r.Replay()
	if at := m.StartedAt.Format("2006-01-02T15:04:05.000Z"); at != "2026-12-18T15:08:00.400Z" || m.DurationMS != 7110 {
		t.Errorf("started at %s and took %d ms", at, m.DurationMS)
	}
	for i, s := range m.Steps {
		if s.EndMS < s.StartMS || i > 0 && s.StartMS < m.Steps[i-1].StartMS || s.EndMS > m.DurationMS {
			t.Errorf("step %d runs from %d to %d", i+1, s.StartMS, s.EndMS)
		}
	}
	click := m.Steps[14]
	if click.Point == nil || click.Point.X < 900 || click.Before == click.After {
		t.Errorf("click at %v with pages %d and %d", click.Point, click.Before, click.After)
	}
	var refused []Request
	for _, q := range m.Requests {
		if q.Status >= 500 {
			refused = append(refused, q)
		}
	}
	if len(refused) != 3 || refused[0].Kind != "fetch" || refused[0].StatusText != "Service Unavailable" || refused[0].Timing.Wait <= 0 || refused[0].Timing.TLS != -1 || refused[0].Size != 27 {
		t.Errorf("requests that failed: %+v", refused)
	}
	uncaught := slices.IndexFunc(m.Console, func(l Line) bool { return strings.HasPrefix(l.Text, "Error: /api/payments/pay_1042 answered 503") })
	if uncaught < 0 || m.Console[uncaught].Level != "error" || m.Console[uncaught].Where != "http://127.0.0.1:4174/shop.js:51" {
		t.Errorf("console: %+v", m.Console)
	}
	if !slices.ContainsFunc(m.Console, func(l Line) bool { return l.Text == "Payment pay_1042 sent" }) {
		t.Errorf("a line with a format is not read as printed: %+v", m.Console)
	}
}

func TestPagesKeepWhatAScriptChanged(t *testing.T) {
	r := opened(t, fixture(t, "gallery.zip"), "tests/gallery.sample.ts")
	m := r.Replay()
	last := pageOf(t, r, m.Steps[m.Failed-1].After)
	for _, want := range []string{
		`<template shadowrootmode="open">`, `:host { display: block`, `b { color: rgb(0, 120, 0)`,
		`#sheeted { color: rgb(120, 0, 120)`, `--replay-top:`, `<textarea id="story">` + "\nnew &lt;/textarea&gt; story</textarea>",
		`value="second"`, `<option selected>Large</option>`, `background:url("data:image/`, `srcdoc="<!DOCTYPE html><meta charset=&quot;utf-8&quot;>`,
		`data-replay-popover`, `type="checkbox" value="on" checked`,
	} {
		if !strings.Contains(last, want) && !strings.Contains(strings.ReplaceAll(last, "var(--replay-screen)", `url("data:image/`), want) {
			t.Errorf("the last page lacks %q", want)
		}
	}
	if strings.Contains(last, "hunter2") {
		t.Error("the password is in the page")
	}
	for n := range m.Pages {
		pageOf(t, r, n+1)
	}
	for _, s := range m.Steps {
		if strings.Contains(s.Name, "hunter2") || strings.Contains(strings.Join(s.Log, "\n"), "hunter2") {
			t.Errorf("the password is in the step %q", s.Name)
		}
	}
}

func TestVersionsOutsideTheRangeAreNamed(t *testing.T) {
	for _, version := range []int{0, 6, 11, 1 << 30} {
		s := newSample().call(1, nil).end(1, "")
		s.events[0].(object)["version"] = version
		_, err := Open(t.Context(), zipfetch.Bytes(s.zip(t)), Options{Dir: t.TempDir()})
		var odd *VersionError
		if !errors.As(err, &odd) || odd.Version != version || odd.Tool != "1.66.1" {
			t.Errorf("version %d: %v", version, err)
		}
	}
}

func TestFilesThatAreNoReplayAreRefused(t *testing.T) {
	deep := strings.Repeat("[", 20_000)
	for name, c := range map[string]struct {
		raw  []byte
		want error
	}{
		"nothing":             {nil, ErrUnknown},
		"text":                {[]byte("hello"), ErrUnknown},
		"a zip of pictures":   {zipped(t, map[string]string{"a.png": "x"}), ErrUnknown},
		"a trace in a folder": {zipped(t, map[string]string{"../0-trace.trace": "x", "a/0-trace.trace": "x"}), ErrUnknown},
		"an empty trace":      {zipped(t, map[string]string{"0-trace.trace": ""}), ErrDamaged},
		"a trace of noise":    {zipped(t, map[string]string{"0-trace.trace": "\x00\xff\xfe{{{"}), ErrDamaged},
		"only its head":       {newSample().zip(t), ErrDamaged},
		"only plumbing":       {newSample().call(1, object{"title": "Create context"}).zip(t), ErrDamaged},
		"deep nonsense":       {zipped(t, map[string]string{"0-trace.trace": deep}), ErrDamaged},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := Open(t.Context(), zipfetch.Bytes(c.raw), Options{Dir: dir}); !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
			if left, _ := os.ReadDir(dir); len(left) > 0 {
				t.Errorf("%v stayed behind", left)
			}
		})
	}
}

func TestATraceThatEndsEarlyKeepsItsBeginning(t *testing.T) {
	s := newSample().call(1, nil).page(1, "before", []any{"HTML", []any{"BODY", "one"}}, nil).end(1, "").call(2, nil)
	raw := lines(t, s.events)
	r := opened(t, zipped(t, map[string]string{"0-trace.trace": raw + `{"type":"after","callId":"call@2","endTi`}), "")
	m := r.Replay()
	if len(m.Steps) != 2 || !m.Steps[1].Open || m.Steps[0].Open || !slices.Contains(m.Cut, PartSteps) {
		t.Errorf("steps %+v cut %v", m.Steps, m.Cut)
	}
	if m.Steps[1].Before != 1 || !m.Steps[1].Near {
		t.Errorf("the step without a page points at %d, near=%v", m.Steps[1].Before, m.Steps[1].Near)
	}
}

func TestAbsurdCountsAreCut(t *testing.T) {
	s := newSample()
	for i := range maxCalls + 50 {
		s.call(i+1, nil)
	}
	for range maxLines + 50 {
		s.events = append(s.events, object{"type": "console", "messageType": "log", "text": "x", "time": 1})
	}
	m := opened(t, s.zip(t), "").Replay()
	if len(m.Steps) != maxSteps || len(m.Console) != maxLines || !slices.Equal(m.Cut, []string{PartConsole, PartSteps}) {
		t.Errorf("steps=%d console=%d cut=%v", len(m.Steps), len(m.Console), m.Cut)
	}
}

func TestATraceThatUnpacksWithoutEndStopsAtItsLimit(t *testing.T) {
	s := newSample().call(1, nil).end(1, "")
	raw := zipped(t, map[string]string{"0-trace.trace": lines(t, s.events) + strings.Repeat(" ", 4<<20) + "\n" + lines(t, s.call(2, nil).events[3:])})
	kept, err := newKeeper(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer kept.close()
	tr, err := readTrace(t.Context(), zipfetch.Bytes(raw), kept, 1<<20)
	if err != nil || len(tr.calls) != 1 || !tr.cut[PartSteps] || tr.left != 0 {
		t.Errorf("calls=%d cut=%v left=%d err=%v", len(tr.calls), tr.cut, tr.left, err)
	}
}

func TestALineWithoutEndIsLeftOut(t *testing.T) {
	s := newSample().call(1, nil).end(1, "").call(2, nil).end(2, "")
	long := `{"type":"frame-snapshot","snapshot":{"callId":"call@1","html":"` + strings.Repeat("a", maxEventLine) + `"}}` + "\n"
	m := opened(t, zipped(t, map[string]string{"0-trace.trace": lines(t, s.events[:3]) + long + lines(t, s.events[3:])}), "").Replay()
	if len(m.Steps) != 2 || !slices.Equal(m.Cut, []string{PartPages}) {
		t.Errorf("steps=%d cut=%v", len(m.Steps), m.Cut)
	}
}

func TestBrokenTextIsMadeReadable(t *testing.T) {
	s := newSample().call(1, object{"title": "\u202eevil\x1b[31m \x00name\n"}).end(1, "bad \u0007 error")
	raw := strings.Replace(lines(t, s.events), "evil", "ev\xff\xfeil\\ud800", 1)
	m := opened(t, zipped(t, map[string]string{"0-trace.trace": raw}), "").Replay()
	if got := m.Steps[0].Name; got != "ev\uFFFD\uFFFDil\uFFFD name" && got != "ev\uFFFDil\uFFFD name" {
		t.Errorf("name %q", got)
	}
	if got := m.Steps[0].Error; got != "bad  error" {
		t.Errorf("error %q", got)
	}
}

func TestNumbersOutsideAnyRangeDoNotBreakTheTimeLine(t *testing.T) {
	s := newSample().call(1, object{"startTime": 1e300}).call(2, object{"startTime": -1e300}).call(3, nil)
	raw := strings.ReplaceAll(lines(t, s.events), "1e+300", "1e999")
	for _, text := range []string{lines(t, s.events), raw} {
		m := opened(t, zipped(t, map[string]string{"0-trace.trace": text}), "").Replay()
		if m.StartedAt != nil || m.DurationMS < 0 || len(m.Steps) != 3 {
			t.Errorf("started %v took %d with %d steps", m.StartedAt, m.DurationMS, len(m.Steps))
		}
	}
}

func TestPathsInsideATraceNeverLeaveIt(t *testing.T) {
	s := newSample().call(1, object{"stack": []any{object{"file": "/etc/passwd", "line": 1}}})
	s.page(1, "after", []any{"HTML", []any{"BODY", []any{"IMG", object{"src": "https://shop.example/a.png"}}, []any{"IMG", object{"src": "https://shop.example/b.png"}}}}, object{
		"resourceOverrides": []any{object{"url": "https://shop.example/a.png", "file": "../../etc/passwd"}, object{"url": "https://shop.example/b.png", "sha1": "/etc/passwd"}},
	}).end(1, "")
	s.events = append(s.events, object{"type": "screencast-frame", "file": "/etc/passwd", "timestamp": 1010, "width": 1, "height": 1})
	r := opened(t, s.zip(t), "")
	if m := r.Replay(); len(m.Frames) != 0 || m.Files[0].Held {
		t.Errorf("frames %v files %v", m.Frames, m.Files)
	}
	if page := pageOf(t, r, 1); strings.Count(page, "data-replay-lost>") != 2 || strings.Contains(page, "root:") {
		t.Errorf("page: %s", page)
	}
	if _, err := r.Source(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("source: %v", err)
	}
}

func TestAPictureIsServedForWhatItsBytesSay(t *testing.T) {
	s := newSample().call(1, nil).end(1, "")
	for i, name := range []string{"screencast/a.jpeg", "screencast/b.jpeg"} {
		s.events = append(s.events, object{"type": "screencast-frame", "file": name, "timestamp": 1010 + i, "width": 10, "height": 10})
	}
	s.files["screencast/a.jpeg"], s.files["screencast/b.jpeg"] = "\xff\xd8\xff\xe0 jpeg", "<svg onload=alert(1)>"
	r := opened(t, s.zip(t), "")
	if _, kind, err := r.Frame(1); err != nil || kind != "image/jpeg" {
		t.Errorf("a picture: %q, %v", kind, err)
	}
	if _, _, err := r.Frame(2); !errors.Is(err, ErrNotFound) {
		t.Errorf("a document that says it is a picture: %v", err)
	}
	for _, n := range []int{-1, 0, 3} {
		if _, _, err := r.Frame(n); !errors.Is(err, ErrNotFound) {
			t.Errorf("frame %d: %v", n, err)
		}
	}
}

func TestOpenStopsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Open(ctx, zipfetch.Bytes(fixture(t, "trace-v9.zip")), Options{Dir: t.TempDir()}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestAReaderServesManyAtOnceAndNothingOnceClosed(t *testing.T) {
	dir := t.TempDir()
	r, err := Open(t.Context(), zipfetch.Bytes(fixture(t, "checkout-1.zip")), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	want, err := r.Page(16)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			if raw, err := r.Page(i%16 + 1); err != nil || i%16 == 15 && !bytes.Equal(raw, want) {
				t.Errorf("page %d: %v", i%16+1, err)
			}
		})
	}
	wg.Wait()
	_ = r.Close()
	_ = r.Close()
	if _, err := r.Page(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("page of a closed reader: %v", err)
	}
	if left, _ := fs.Glob(os.DirFS(dir), "*"); len(left) > 0 {
		t.Errorf("%v stayed behind", left)
	}
}

func longTrace(t testing.TB, steps int) []byte {
	s := newSample()
	rows := make([]any, 0, 200)
	for i := range 200 {
		rows = append(rows, []any{"LI", object{"class": "row"}, fmt.Sprintf("Row %d", i)})
	}
	s.answer("https://shop.example/shop.css", "resources/a.css", "text/css", strings.Repeat(".row { color: red }\n", 200))
	head := []any{"HEAD", []any{"LINK", object{"rel": "stylesheet", "href": "/shop.css"}}}
	s.call(1, nil).page(1, "before", []any{"HTML", head, append([]any{"BODY"}, rows...)}, nil).end(1, "")
	for i := 2; i <= steps; i++ {
		tree := []any{"HTML", []any{[]any{i - 1, 1}}, []any{"BODY", []any{"P", fmt.Sprintf("Step %d", i)}}}
		s.call(i, nil).page(i, "after", tree, nil).end(i, "")
	}
	return s.zip(t)
}

func BenchmarkOpenTwoThousandSteps(b *testing.B) {
	raw := longTrace(b, 2000)
	b.ReportAllocs()
	for b.Loop() {
		r, err := Open(b.Context(), zipfetch.Bytes(raw), Options{Dir: b.TempDir()})
		if err != nil {
			b.Fatal(err)
		}
		_ = r.Close()
	}
}

func BenchmarkPage(b *testing.B) {
	r := opened(b, fixture(b, "checkout-1.zip"), "")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := r.Page(16); err != nil {
			b.Fatal(err)
		}
	}
}

type storage struct {
	zipfetch.File
	fault error
}

func (s *storage) ReadAt(p []byte, off int64) (int, error) {
	if s.fault != nil {
		return 0, s.fault
	}
	return s.File.ReadAt(p, off)
}

func TestAStorageThatFailsIsNotAPageWithoutItsStyles(t *testing.T) {
	t.Parallel()
	down := errors.New("the storage is down")
	f := &storage{File: zipfetch.Bytes(fixture(t, "checkout-1.zip")), fault: down}
	if _, err := Open(t.Context(), f, Options{Dir: t.TempDir()}); !errors.Is(err, down) {
		t.Fatalf("Open: %v", err)
	}
	f.fault = nil
	r, err := Open(t.Context(), f, Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	f.fault = down
	last := len(r.Replay().Pages)
	if raw, err := r.Page(last); !errors.Is(err, down) || raw != nil {
		t.Fatalf("%d bytes, %v", len(raw), err)
	}
	if _, _, err := r.Frame(1); !errors.Is(err, down) {
		t.Fatalf("Frame: %v", err)
	}
	f.fault = nil
	if doc := pageOf(t, r, last); !strings.Contains(doc, "--brand") && !strings.Contains(doc, "font-family") {
		t.Errorf("the page came back without its styles:\n%s", clipped(doc))
	}
}
