package replay

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

func inBody(kids ...any) []any { return []any{"HTML", append([]any{"BODY"}, kids...)} }

func shown(t *testing.T, tree any, more object) string {
	t.Helper()
	s := newSample().call(1, nil).page(1, "after", tree, more).end(1, "")
	return pageOf(t, opened(t, s.zip(t), ""), 1)
}

func TestHostileDocumentsBecomeStillPictures(t *testing.T) {
	const shop = "https://shop.example"
	for name, c := range map[string]struct {
		tree   any
		has    []string
		hasNot []string
	}{
		"scripts": {
			inBody([]any{"SCRIPT", "alert(1)"}, []any{"NOSCRIPT", "<img src=x>"}, []any{"svg", []any{"script", "alert(2)"}}, []any{"P", "still here"}),
			[]string{"<p>still here</p>"}, []string{"alert"},
		},
		"handlers": {
			inBody([]any{"IMG", object{"src": "x", "onerror": "alert(1)", "ONLOAD": "alert(2)", "OnClick": "alert(3)"}}, []any{"BODY", object{"onload": "alert(4)"}}),
			nil, []string{"alert", "onerror"},
		},
		"names that are markup": {
			inBody([]any{"P", object{`x onload="alert(1)`: "1", "x>y": "2", "a b": "3", "": "4", "=": "5", "\"": "6", "good": "7"}}, []any{"P><SCRIPT>alert(1)</SCRIPT", "gone"}, []any{"x y", "gone"}),
			[]string{`<p good="7"></p>`}, []string{"alert", "gone"},
		},
		"text that is markup": {
			inBody(`</body></html><script>alert(1)</script>`, []any{"P", object{"title": `"><script>alert(2)</script>`}, "&lt;b&gt;"}),
			[]string{"&lt;script&gt;alert(1)", `title="&quot;&gt;&lt;script&gt;`, "&amp;lt;b&amp;gt;"}, []string{"<script>"},
		},
		"raw text elements": {
			inBody([]any{"TEXTAREA", "</textarea><script>alert(1)</script>"}, []any{"XMP", "</xmp><script>x()</script>"}, []any{"PLAINTEXT", "<b>"}, []any{"NOEMBED", "gone"}, []any{"NOFRAMES", "gone"}, []any{"TITLE", "gone"}),
			[]string{"<textarea>\n&lt;/textarea&gt;&lt;script&gt;", "<pre>\n&lt;/xmp&gt;", "<pre>\n&lt;b&gt;</pre>"}, []string{"<script>", "gone", "plaintext"},
		},
		"a style that ends early": {
			[]any{"HTML", []any{"HEAD", []any{"STYLE", `p::after { content: "</style><script>alert(1)</script>" } <!-- </style ><img src=x> --> .a\<b { color: red }`}}, []any{"BODY"}},
			[]string{`content: "\3c /style>\3c script>alert(1)`, `.a\3c b { color: red }`}, []string{"<script>", "</style ><img"},
		},
		"addresses in styles": {
			[]any{"HTML", []any{"HEAD", []any{"STYLE", `@import "https://evil.example/a.css"; @import url(//evil.example/b.css) print; @namespace url(https://evil.example/n);
				a { background: url(https://evil.example/c.png), url( "https://evil.example/d.png" ), URL('https://evil.example/e.png'), u\72l(https://evil.example/f.png) }
				b { background: image-set("https://evil.example/g.png" 1x, url(https://evil.example/h.png) 2x) } @font-face { src: url(https://evil.example/i.woff) format("woff") }
				c { --x: url(https://evil.example/j.png); mask: url("#shape") }`}}, []any{"BODY", object{"style": "background: url(https://evil.example/k.png)"}}},
			[]string{`url("#shape")`, `url("about:invalid")`}, []string{"evil.example"},
		},
		"elements that load or leave": {
			inBody(
				[]any{"META", object{"http-equiv": "refresh", "content": "0;url=https://evil.example"}}, []any{"BASE", object{"href": "https://evil.example/"}},
				[]any{"LINK", object{"rel": "stylesheet", "href": "https://evil.example/a.css"}}, []any{"LINK", object{"rel": "preload", "href": "https://evil.example/b.css"}},
				[]any{"OBJECT", object{"data": "https://evil.example/o"}, "gone"}, []any{"EMBED", object{"src": "https://evil.example/e"}}, []any{"APPLET", object{"code": "x"}},
				[]any{"A", object{"href": "javascript:alert(1)", "target": "_top", "ping": "https://evil.example/p", "download": "x"}, "a link"},
				[]any{"FORM", object{"action": "https://evil.example/f", "method": "post"}, []any{"BUTTON", object{"formaction": "https://evil.example/g"}, "Send"}},
				[]any{"VIDEO", object{"src": "https://evil.example/v", "poster": "https://evil.example/w", "autoplay": ""}, []any{"SOURCE", object{"src": "https://evil.example/s"}}, []any{"TRACK", object{"src": "x"}}},
				[]any{"IMG", object{"srcset": "https://evil.example/i 2x", "src": "https://evil.example/i"}}, []any{"TABLE", object{"background": "https://evil.example/t"}},
				[]any{"INPUT", object{"type": "image", "src": "https://evil.example/n"}}, []any{"PORTAL", object{"src": "https://evil.example"}},
			),
			[]string{`<a href="#">a link</a>`, "<form><button>Send</button></form>", "data-replay-lost"}, []string{"evil.example", "javascript", "gone", "autoplay"},
		},
		"drawings that load": {
			inBody([]any{"svg", object{"xmlns:x": "http://www.w3.org/1999/xlink"},
				[]any{"use", object{"xlink:href": "https://evil.example/s.svg#a"}}, []any{"use", object{"href": "#dot"}}, []any{"image", object{"href": "https://evil.example/i.png"}},
				[]any{"a", object{"xlink:href": "javascript:alert(1)"}, []any{"text", "a drawing"}}, []any{"animate", object{"attributeName": "href", "to": "javascript:alert(1)"}},
				[]any{"set", object{"attributeName": "onload", "to": "alert(1)"}}, []any{"rect", object{"fill": "url(https://evil.example/p.svg#a)", "filter": "url(#blur)"}},
				[]any{"foreignObject", []any{"IFRAME", object{"src": "https://evil.example"}}},
				[]any{"style", "rect { fill: url(https://evil.example/q.svg) } </style><script>alert(1)</script>"},
			}),
			[]string{`<use href="#dot">`, `filter="url(&quot;#blur&quot;)"`, "a drawing"}, []string{"evil.example", "<script", "javascript", "<animate", "<set"},
		},
		"frames": {
			inBody([]any{"IFRAME", object{"src": "https://evil.example", "srcdoc": "<script>alert(1)</script>", "sandbox": "allow-scripts allow-top-navigation", "allow": "camera"}}, []any{"FRAMESET", []any{"FRAME", object{"src": "x"}}}),
			[]string{`<iframe sandbox tabindex="-1" data-replay-lost></iframe>`}, []string{"evil", "alert", "allow"},
		},
		"formulas": {
			inBody([]any{"math", []any{"mtext", []any{"style", "*{background:url(https://evil.example)}"}, []any{"img", object{"src": "x", "onerror": "alert(1)"}}}, []any{"maction", object{"actiontype": "statusline#https://evil.example", "xlink:href": "javascript:alert(1)"}, "x"}}),
			nil, []string{"javascript", "onerror", "background"},
		},
		"marks of the viewer": {
			inBody([]any{"P", object{"data-replay-target": "", "data-replay-modal": "", "DATA-REPLAY-SCROLL": "", "data-kept": "1"}}),
			[]string{`<p data-kept="1"></p>`}, []string{"<p data-replay"},
		},
		"pictures that are something else": {
			inBody([]any{"IMG", object{"src": "data:text/html,<script>alert(1)</script>"}}, []any{"IMG", object{"src": "data:image/svg+xml,<svg/>"}}, []any{"IMG", object{"src": shop + "/page.png"}}),
			[]string{`src="data:image/svg+xml,&lt;svg/&gt;"`}, []string{"text/html", "a page"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSample().call(1, nil).page(1, "after", c.tree, nil).end(1, "").answer(shop+"/page.png", "resources/page.png", "image/png", "<html>a page</html>")
			page := pageOf(t, opened(t, s.zip(t), ""), 1)
			_, page, _ = strings.Cut(page, "</style>")
			for _, want := range c.has {
				if !strings.Contains(page, want) {
					t.Errorf("lacks %q in\n%s", want, page)
				}
			}
			for _, never := range c.hasNot {
				if strings.Contains(page, never) {
					t.Errorf("holds %q in\n%s", never, page)
				}
			}
		})
	}
}

func TestAPageCarriesWhatItNeeds(t *testing.T) {
	const shop = "https://shop.example"
	png := "\x89PNG\r\n\x1a\n picture"
	tree := []any{
		"HTML", object{"lang": "en"},
		[]any{"HEAD", []any{"LINK", object{"rel": "stylesheet", "href": "a/one.css", "media": "screen"}}, []any{"LINK", object{"rel": "alternate stylesheet", "href": "a/two.css"}}, []any{"META", object{"name": "color-scheme", "content": "light dark"}}},
		[]any{"BODY", []any{"IMG", object{"src": "small.png", "srcset": "large.png 2x", "__playwright_current_src__": shop + "/large.png"}}, []any{"IMG", object{"src": "../small.png#x"}}},
	}
	s := newSample().call(1, nil).page(1, "after", tree, object{"frameUrl": shop + "/shop/cart?x=1"}).end(1, "")
	s.answer(shop+"/shop/a/one.css", "resources/1.css", "text/css", `@import "deep/three.css" layer(base) supports(display: grid) screen; @font-face { font-family: X; src: url(x.woff2) } @media (prefers-color-scheme: dark) { b { color: red } }`)
	s.answer(shop+"/shop/a/two.css", "resources/2.css", "text/css", `never { color: red }`)
	s.answer(shop+"/shop/a/deep/three.css", "resources/3.css", "text/css", `p { background: url("../../../small.png") }`)
	s.answer(shop+"/shop/a/x.woff2", "resources/x.woff2", "font/woff2", "wOF2 font")
	s.answer(shop+"/small.png", "resources/s.png", "image/png", png)
	s.answer(shop+"/large.png", "resources/l.png", "image/png", png+" large")
	page := pageOf(t, opened(t, s.zip(t), ""), 1)
	for _, want := range []string{
		`<html lang="en">`, `<style media="screen">@layer base{@supports (display: grid){@media screen{p { background: url("data:image/png;base64,iVBORw0KGgogcGljdHVyZQ==") }}}}`,
		`src: url("data:font/woff2;base64,d09GMiBmb250")`, `@media (max-width:0px) { b { color: red } }`, `:where(:root){color-scheme:light}`,
		`<img src="data:image/png;base64,iVBORw0KGgogcGljdHVyZSBsYXJnZQ==">`, `<img src="data:image/png;base64,iVBORw0KGgogcGljdHVyZQ==">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("lacks %q in\n%s", want, clipped(page))
		}
	}
	if strings.Contains(page, "never") {
		t.Error("an alternate style sheet is in use")
	}
}

func TestAPageUsesTheResourcesOfItsMoment(t *testing.T) {
	const sheet = "https://shop.example/a.css"
	tree := []any{"HTML", []any{"HEAD", []any{"LINK", object{"rel": "stylesheet", "href": "/a.css"}}}}
	s := newSample().call(1, nil).page(1, "before", tree, nil)
	s.page(1, "after", tree, object{"resourceOverrides": []any{object{"url": sheet, "file": "resources/2.css"}}}).end(1, "")
	s.call(2, nil).page(2, "after", tree, object{"resourceOverrides": []any{object{"url": sheet, "ref": 1}}}).end(2, "")
	s.answer(sheet, "resources/1.css", "text/css", "one {}")
	s.files["resources/2.css"] = "two {}"
	r := opened(t, s.zip(t), "")
	for n, want := range []string{"<style>one {}</style>", "<style>two {}</style>", "<style>two {}</style>"} {
		if page := pageOf(t, r, n+1); !strings.Contains(page, want) {
			t.Errorf("page %d lacks %q", n+1, want)
		}
	}
}

func TestSecretsStayOutOfPagesAndSteps(t *testing.T) {
	field := func(attrs object) any { return []any{"INPUT", attrs} }
	tree := inBody(
		field(object{"type": "password", "__playwright_value_": "hunter2-secret", "__playwright_target__": "call@1"}),
		field(object{"type": "text", "autocomplete": "section-a cc-number", "value": "4242424242424242"}),
		field(object{"type": "text", "__playwright_value_": "hunter2-secret"}), field(object{"type": "hidden", "value": "csrf-token-value"}),
		[]any{"TEXTAREA", object{"autocomplete": "one-time-code", "__playwright_value_": "998877"}}, field(object{"type": "text", "__playwright_value_": "plain"}),
	)
	s := newSample().call(1, object{"method": "fill", "title": `Fill "hunter2-secret"`, "params": object{"selector": "input", "value": "hunter2-secret"}})
	s.events = append(s.events, object{"type": "log", "callId": "call@1", "message": `  fill("hunter2-secret")`}, object{"type": "console", "messageType": "log", "text": "typed hunter2-secret", "time": 1012})
	s.page(1, "before", tree, nil).end(1, `could not type "hunter2-secret"`)
	r := opened(t, s.zip(t), "")
	model, err := json.Marshal(r.Replay())
	if err != nil {
		t.Fatal(err)
	}
	page := pageOf(t, r, 1)
	for _, secret := range []string{"hunter2", "4242", "csrf-token", "998877"} {
		if strings.Contains(page, secret) || strings.Contains(string(model), secret) {
			t.Errorf("%q is in what a person sees", secret)
		}
	}
	if !strings.Contains(page, `value="plain"`) || r.Replay().Steps[0].Name != `Fill "•••"` {
		t.Errorf("name %q in %s", r.Replay().Steps[0].Name, page)
	}
}

func TestPagesThatGrowWithoutEndAreRefused(t *testing.T) {
	many := make([]any, 0, 3000)
	for range 3000 {
		many = append(many, []any{[]any{1, 1}})
	}
	comment := "/*" + strings.Repeat("a", 1<<20) + "*/"
	for name, s := range map[string]*sample{
		"a tree of itself":              newSample().call(1, nil).page(1, "after", []any{"DIV", []any{"P", []any{[]any{0, 1}}, []any{[]any{0, 1}}}}, nil),
		"an echo of an echo":            echoes(),
		"a style read again and again":  newSample().call(1, nil).page(1, "before", []any{"DIV", []any{"P", object{"style": comment}}}, nil).page(1, "after", []any{"DIV", append([]any{"P"}, many...)}, nil),
		"a depth no page has":           newSample().call(1, nil).page(1, "after", nested(maxDepth+10), nil),
		"a depth no decoder has":        newSample().call(1, nil).page(1, "after", nested(9000), nil),
		"more elements than a page has": newSample().call(1, nil).page(1, "after", []any{"DIV", flat(maxTreeNodes + 10)}, nil),
		"references without end":        newSample().call(1, nil).page(1, "before", []any{"DIV", "a"}, nil).page(1, "after", []any{"DIV", json.RawMessage(`["P"` + strings.Repeat(`,[[1,0]]`, maxTreeNodes+10) + `]`)}, nil),
		"attributes without end":        newSample().call(1, nil).page(1, "after", json.RawMessage(`["DIV"`+strings.Repeat(`,["P",{`+strings.Repeat(`"a":"",`, 999)+`"b":""}]`, maxTreeNamed/1000+1)+`]`), nil),
	} {
		t.Run(name, func(t *testing.T) {
			r, err := Open(t.Context(), zipfetch.Bytes(s.end(1, "").zip(t)), Options{Dir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			if n := len(r.Replay().Pages); n > 0 {
				if _, err = r.Page(n); !errors.Is(err, ErrTooLarge) && !errors.Is(err, ErrDamaged) {
					t.Errorf("got %v", err)
				}
			}
		})
	}
}

func nested(depth int) any {
	var tree any = []any{"B"}
	for range depth {
		tree = []any{"B", tree}
	}
	return tree
}

func flat(n int) any {
	kids := make([]any, 0, n+1)
	kids = append(kids, "DIV")
	for range n {
		kids = append(kids, "a")
	}
	return kids
}

func echoes() *sample {
	s := newSample().call(1, nil).page(1, "before", []any{"P", strings.Repeat("a", 1000), "b"}, nil)
	for i, last := range append([]int{2}, make([]int, 29)...) {
		s.call(i+2, nil).page(i+2, "after", []any{"P", []any{[]any{1, last}}, []any{[]any{1, last}}}, nil).end(i+2, "")
	}
	return s
}

func TestSheetsThatImportEachOtherEnd(t *testing.T) {
	const sheet = "https://shop.example/a.css"
	s := newSample().call(1, nil).page(1, "after", []any{"HTML", []any{"HEAD", []any{"LINK", object{"rel": "stylesheet", "href": sheet}}}}, nil).end(1, "")
	s.answer(sheet, "resources/a.css", "text/css", strings.Repeat(`@import "a.css";`, 1000)+"p { color: red }")
	r := opened(t, s.zip(t), "")
	if page := pageOf(t, r, 1); len(page) > maxPage {
		t.Errorf("%d bytes", len(page))
	}
}

func TestPicturesHaveABudget(t *testing.T) {
	var kids []any
	s := newSample().call(1, nil)
	for i := range 30 {
		at := "https://shop.example/" + string(rune('a'+i)) + ".png"
		kids = append(kids, []any{"IMG", object{"src": at}})
		s.answer(at, "resources/"+string(rune('a'+i)), "image/png", "\x89PNG\r\n\x1a\n"+strings.Repeat("x", 1<<20))
	}
	raw, err := opened(t, s.page(1, "after", inBody(kids...), nil).end(1, "").zip(t), "").Page(1)
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	if shown, lost := strings.Count(page, `src="data:`), strings.Count(page, "<img data-replay-lost>"); shown < 5 || shown+lost != 30 || len(page) > maxInline+(1<<20) {
		t.Errorf("%d pictures shown and %d left out in %d bytes", shown, lost, len(page))
	}
}

func TestInnerDocumentsAreShownInsideTheirFrame(t *testing.T) {
	inner := []any{"HTML", []any{"BODY", []any{"P", object{"__playwright_target__": "call@1"}, `an "inner" page`}, []any{"IFRAME", object{"src": "/snapshot/frame@1"}}}}
	s := newSample().call(1, nil)
	s.page(1, "after", inner, object{"frameId": "frame@2", "isMainFrame": false}).page(1, "after", inBody([]any{"IFRAME", object{"src": "/snapshot/frame@2"}}), nil).end(1, "")
	page := pageOf(t, opened(t, s.zip(t), ""), 1)
	if !strings.Contains(page, `&lt;p data-replay-target&gt;an &quot;inner&quot; page`) && !strings.Contains(page, `<p data-replay-target>an &amp;quot;inner&amp;quot; page</p>`) {
		t.Errorf("the inner page is not there:\n%s", page)
	}
	if n := strings.Count(page, "srcdoc="); n > maxNesting {
		t.Errorf("%d documents inside one another", n)
	}
}

func TestACanvasShowsTheScreenAroundIt(t *testing.T) {
	s := newSample().call(1, nil).page(1, "after", inBody([]any{"CANVAS", object{"width": "80", "height": "40", "__playwright_bounding_rect__": `{"left":80,"top":60,"right":160,"bottom":120}`}}), nil).end(1, "")
	s.events = append(s.events, object{"type": "screencast-frame", "file": "screencast/a.jpeg", "timestamp": 1005, "width": 800, "height": 600})
	s.files["screencast/a.jpeg"] = "\xff\xd8\xff jpeg"
	page := pageOf(t, opened(t, s.zip(t), ""), 1)
	for _, want := range []string{`:root{--replay-screen:url("data:image/jpeg;base64,`, `background:var(--replay-screen) 11.111% 11.111%/1000.000% 1000.000% no-repeat;`} {
		if !strings.Contains(page, want) {
			t.Errorf("lacks %q in\n%s", want, page)
		}
	}
}

func FuzzPage(f *testing.F) {
	for _, seed := range []string{
		`["HTML",["BODY",["P",{"onclick":"x","style":"a:url(b)"},"text"]]]`, `["svg",["style","</style>"],["use",{"href":"x"}]]`, `[[0,0]]`,
		`["IFRAME",{"src":"/snapshot/frame@1"}]`, `["TEXTAREA",{"__playwright_value_":"</textarea>"}]`, `["TEMPLATE",{"__playwright_shadow_root_":"open"},["STYLE","@import 'a'"]]`,
		`["A\u0000B",{"x\"":"y"}]`, `["math",["mtext",["style","a{}"]]]`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, tree string) {
		if !json.Valid([]byte(tree)) || len(tree) > 1<<16 {
			return
		}
		s := newSample().call(1, nil).page(1, "after", json.RawMessage(tree), nil).end(1, "")
		r, err := Open(t.Context(), zipfetch.Bytes(s.zip(t)), Options{Dir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Close() }()
		if len(r.Replay().Pages) == 0 {
			return
		}
		raw, err := r.Page(1)
		if err != nil {
			return
		}
		if fault := unsafe(string(raw), 0); fault != "" {
			t.Errorf("%s in\n%s", fault, clipped(string(raw)))
		}
	})
}

func TestThePagesOfTheSampleHoldNoCode(t *testing.T) {
	t.Parallel()
	pages, err := filepath.Glob(filepath.Join("..", "..", "web", "public", "demo", "run", "e2e", "replay", "*", "page-*.html"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("%d pages, %v", len(pages), err)
	}
	for _, path := range pages {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if fault := unsafe(string(raw), 0); fault != "" {
			t.Errorf("%s: %s", path, fault)
		}
	}
}

func TestTheCheckOfTheseTestsFindsWhatItShould(t *testing.T) {
	head := opening(&document{doctype: true})
	var kept []string
	for _, bad := range []string{
		`<script>x</script>`, `<p onclick="x">`, `<img src="https://a.example">`, `<a href="javascript:x">`, `<style>@import "x"</style>`, `<style>a{background:url(x)}</style>`,
		`<iframe src="x"></iframe>`, `<iframe sandbox tabindex="-1" srcdoc="x"></iframe>`, `<p title='x'>`, `a < b`, `<meta charset="utf-8">`, `<!-- x -->`, `<form action="x">`,
	} {
		if unsafe(head+bad, 0) == "" {
			kept = append(kept, bad)
		}
	}
	if len(kept) > 0 || unsafe(head+`<p title="x">y</p>`, 0) != "" || !slices.Contains([]string{"the policy is not the first thing of the document"}, unsafe("<p>", 0)) {
		t.Errorf("passed as safe: %q", kept)
	}
}
