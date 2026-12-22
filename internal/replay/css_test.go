package replay

import (
	"strings"
	"testing"
)

func TestRewriteCSS(t *testing.T) {
	loads := cssLoads{
		picture: func(address string) string {
			if address == "held.png" || address == "a(b).png" {
				return "data:image/png;base64,AA=="
			}
			return ""
		},
		sheet: func(address string) (string, bool) { return "imported {}", address == "held.css" },
	}
	for in, want := range map[string]string{
		`a { color: red }`:                                          `a { color: red }`,
		`a { background: url(held.png) }`:                           `a { background: url("data:image/png;base64,AA==") }`,
		`a { background: url( 'held.png' ) no-repeat }`:             `a { background: url("data:image/png;base64,AA==") no-repeat }`,
		`a { background: url(a\28 b\29.png) }`:                      `a { background: url("data:image/png;base64,AA==") }`,
		`a { background: url(other.png) }`:                          `a { background: url("about:invalid") }`,
		`a { background: \75 rl(other.png) }`:                       `a { background: url("about:invalid") }`,
		`a { background: url(held.png`:                              `a { background: url("data:image/png;base64,AA==")`,
		`a { mask: url(#m) }`:                                       `a { mask: url("#m") }`,
		`a { background: image-set("held.png" 1x, "other" 2x) }`:    `a { background: image-set(url("data:image/png;base64,AA==") 1x, url("about:invalid") 2x) }`,
		`a { background: image-set("held.png" type("image/png")) }`: `a { background: image-set(url("data:image/png;base64,AA==") type("image/png")) }`,
		`a::after { content: "url(x) @import" }`:                    `a::after { content: "url(x) @import" }`,
		`a::after { content: "a\"b\\c\a d" }`:                       `a::after { content: "a\"b\\c\a d" }`,
		`a::after { content: "</style>" }`:                          `a::after { content: "\3c /style>" }`,
		`a /* url(x) </style> */ b {}`:                              `a /**/ b {}`,
		`a /* never closed`:                                         `a /**/`,
		`@charset "utf-8"; a {}`:                                    ` a {}`,
		`@import "held.css"; a {}`:                                  `imported {} a {}`,
		`@import url("held.css") layer screen and (width > 10px);`:  `@layer {@media screen and (width > 10px){imported {}}}`,
		`@import "held.css" (prefers-color-scheme: light);`:         `@media (min-width:0px){imported {}}`,
		`@IMPORT "other.css"; a {}`:                                 ` a {}`,
		`a {} @import "held.css"; b {}`:                             `a {}  b {}`,
		`@media (prefers-color-scheme:dark) { a {} }`:               `@media (max-width:0px) { a {} }`,
		`@media not (prefers-color-scheme: light) { a {} }`:         `@media not (min-width:0px) { a {} }`,
		`:root { color-scheme: light dark; a: b }`:                  `:root { color-scheme:light; a: b }`,
		`:root { color-scheme: dark }`:                              `:root { color-scheme:dark}`,
		`dialog:modal { x: y } a:popover-open {}`:                   `dialog[data-replay-modal] { x: y } a[data-replay-popover] {}`,
		`a:not(:defined) {} b:hover {}`:                             `a:not(:is(*)) {} b:hover {}`,
		`a<b {}`:                                                    `a< b {}`,
		`<!-- a {} -->`:                                             ` a {} -->`,
		`@media (width<=10px) and (1px < width) {}`:                 `@media (width<=10px) and (1px <  width) {}`,
		".a\\<b {}": `.a\3c b {}`,
		`a { x: 1.url(held.png) 0url(other) 1e3url(other) }`: `a { x: 1.url("data:image/png;base64,AA==") 0url(other) 1e3url(other) }`,
		"a { x: \\\rurl(held.png) }":                         "a { x: \\\nurl(\"data:image/png;base64,AA==\") }",
		"a { x: 'one\ftwo }":                                 "a { x: \"one\"\ntwo }",
		"a { x: \x00 }":                                      "a { x: \uFFFD }",
		`@supports (background: url(x)) {}`:                  `@supports (background: url("about:invalid")) {}`,
		`a { b: "never closed` + "\n" + `; c: d }`:           `a { b: "never closed"` + "\n" + `; c: d }`,
	} {
		if got := rewriteCSS(in, loads); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
	if got := rewriteCSS(strings.Repeat("a", maxSheet+1), loads); got != "" {
		t.Errorf("a sheet over the limit gave %d bytes", len(got))
	}
}

func TestStylesAreRewrittenInOnePass(t *testing.T) {
	for _, unit := range []string{"color-scheme:", ":modal", "prefers-color-scheme:", "(prefers-color-scheme: ", "@import", "@import'", "/*", "url(", "image-set(", "\\", "-", "'", "@", "<", "1."} {
		if got := rewriteCSS(strings.Repeat(unit, maxSheet/4/len(unit)), cssLoads{}); len(got) > 4*maxSheet {
			t.Errorf("%q grows to %d bytes", unit, len(got))
		}
	}
}

func TestStylesFollowTheSchemeOfTheTest(t *testing.T) {
	const sheet = `@media (prefers-color-scheme: dark) { a {} } :root { color-scheme: light dark }`
	if got, want := rewriteCSS(sheet, cssLoads{dark: true}), `@media (min-width:0px) { a {} } :root { color-scheme:dark}`; got != want {
		t.Errorf("dark: %s", got)
	}
	if got, want := rewriteCSS(sheet, cssLoads{}), `@media (max-width:0px) { a {} } :root { color-scheme:light}`; got != want {
		t.Errorf("light: %s", got)
	}
}

func FuzzRewriteCSS(f *testing.F) {
	for _, seed := range []string{`a{b:url(c)}`, `@import url("x") layer(y);`, `"\`, `/*`, `u\72l(`, `image-set("a" 1x`, `\`, `@`, `url("`, `:modal`, `</style`, `<!--`, `1\<`, `-\-(`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, css string) {
		got := rewriteCSS(css, cssLoads{sheet: func(string) (string, bool) { return "", false }})
		if strings.Contains(got, "</") || strings.Contains(got, "<!--") {
			t.Errorf("%q ends its element in %q", css, got)
		}
		if fault := unsafeCSS(got); fault != "" {
			t.Errorf("%q: %s in %q", css, fault, got)
		}
		if again := rewriteCSS(got, cssLoads{picture: func(at string) string { return at }}); unsafeCSS(again) != "" {
			t.Errorf("%q is not stable: %q then %q", css, got, again)
		}
	})
}
