package replay

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxPage      = 32 << 20
	maxPageNodes = 400_000
	maxInline    = 16 << 20
	maxPicture   = 6 << 20
	maxNesting   = 5
	maxInner     = 40
	maxAsked     = 2_000
	maxLoaded    = 64 << 20
	maxWork      = 64 << 20
	maxName      = 128
	hiddenValue  = "••••••••"
	liveMark     = "data-replay-"
)

// PagePolicy is the content security policy of a page: nothing runs, nothing is asked for, nothing is sent.
const PagePolicy = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; base-uri 'none'; form-action 'none'"

const guardSheet = `:where([data-replay-scroll]:not(html)){position:relative}` +
	`:where(canvas){display:inline-block;overflow:hidden;width:var(--replay-width);aspect-ratio:var(--replay-ratio)}` +
	`:where([data-replay-modal]){position:fixed;inset-block:0;max-width:calc(100% - 6px - 2em);max-height:calc(100% - 6px - 2em);overflow:auto;z-index:2147483647;box-shadow:0 0 0 100vmax rgb(0 0 0/.1)}` +
	`:where([data-replay-popover]){display:block;z-index:2147483646}` +
	`:where(canvas,video,[data-replay-lost]){background:repeating-linear-gradient(45deg,rgb(128 128 128/.18) 0 6px,rgb(128 128 128/.08) 6px 12px)}` +
	`*,*::before,*::after{animation-duration:1ms!important;animation-delay:0s!important;animation-iteration-count:1!important;animation-play-state:running!important;transition:none!important;scroll-behavior:auto!important}` +
	`:not(textarea){scrollbar-width:none!important}` +
	`a,area,button,input,select,textarea,option,label,summary,audio,video,[contenteditable]{pointer-events:none!important}` +
	`[data-replay-scroll]{scroll-snap-type:both mandatory!important}` +
	`[data-replay-scroll]::after{content:""!important;display:block!important;position:absolute!important;inset:auto!important;top:var(--replay-top)!important;left:var(--replay-left)!important;width:1px!important;height:1px!important;scroll-snap-align:start;animation:replay-free .3s step-end forwards!important}` +
	`@keyframes replay-free{to{scroll-snap-align:none}}` +
	`[data-replay-target]{outline:3px solid #6437db!important;outline-offset:1px!important;box-shadow:0 0 0 1px #fff,0 0 0 9px rgb(100 55 219/.28)!important}`

type pageSource interface {
	follow(n *node) (*node, error)
	inner(d *document, n *node) *document
	load(d *document, address string) ([]byte, bool)
	screen(d *document) []byte
}

type document struct {
	root    *node
	base    string
	doctype bool
	mark    string
	dark    bool
	at      int
	depth   int
	width   int
	height  int
	shares  bool
	hidden  map[string]bool
}

type space int

const (
	inHTML space = iota
	inSVG
	inMath
)

type pageWriter struct {
	src      pageSource
	out      []byte
	nodes    int
	inline   int
	inners   int
	asked    int
	loaded   int
	work     int
	pictures map[string]string
	screen   *string
}

func writePage(src pageSource, d *document) ([]byte, error) {
	w := &pageWriter{src: src, pictures: map[string]string{}}
	if err := w.document(d); err != nil {
		return nil, err
	}
	if w.screen == nil || *w.screen == "" {
		return w.out, nil
	}
	head := len(opening(d))
	return slices.Concat(w.out[:head], []byte(`<style>:root{--replay-screen:url("`+*w.screen+`")}</style>`), w.out[head:]), nil
}

func opening(d *document) string {
	head := `<meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + PagePolicy + `"><style>` + guardSheet + `</style>`
	if d.doctype {
		return "<!DOCTYPE html>" + head
	}
	return head
}

// Notice returns a page that only says sentence, for the frame of a page that cannot be shown.
func Notice(sentence string) []byte {
	return escape([]byte(`<!DOCTYPE html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="`+PagePolicy+`"><style>`+
		`html{height:100%}body{display:grid;place-items:center;min-height:100%;margin:0;padding:24px;box-sizing:border-box;`+
		`font:15px/1.5 system-ui,sans-serif;text-align:center;color:#4b4b55;background:#fff}</style><p>`), sentence)
}

func (w *pageWriter) document(d *document) error {
	w.raw(opening(d))
	return w.node(d, d.root, 0, inHTML)
}

func (w *pageWriter) raw(s string) { w.out = append(w.out, s...) }

func (w *pageWriter) node(d *document, n *node, depth int, in space) error {
	if w.nodes++; w.nodes > maxPageNodes || len(w.out) > maxPage || w.work > maxWork || depth > maxDepth {
		return ErrTooLarge
	}
	for hops := 0; n.away; hops++ {
		var err error
		if n, err = w.src.follow(n); err != nil {
			return err
		}
		if n == nil || hops > maxDepth {
			return nil
		}
	}
	if n.tag == "" {
		w.out = escape(w.out, n.text)
		return nil
	}
	return w.element(d, n, depth, in)
}

func (w *pageWriter) kids(d *document, n *node, depth int, in space) error {
	for _, k := range n.kids {
		if err := w.node(d, k, depth+1, in); err != nil {
			return err
		}
	}
	return nil
}

var (
	dropped = setOf(`script noscript object embed applet param portal fencedframe frameset frame base meta title link source track noembed noframes bgsound
		animate animatemotion animatetransform set discard handler listener`)
	voids   = setOf(`area br col hr img input wbr`)
	renamed = map[string]string{"xmp": "pre", "plaintext": "pre", "listing": "pre", "image": "img", "marquee": "div"}
)

func setOf(names string) map[string]bool {
	out := map[string]bool{}
	for name := range strings.FieldsSeq(names) {
		out[name] = true
	}
	return out
}

func (w *pageWriter) element(d *document, n *node, depth int, in space) error {
	tag := strings.ToLower(n.tag)
	switch {
	case tag == "base":
		if at := resolve(d.base, n.attr("href")); at != "" {
			d.base = at
		}
		return nil
	case tag == "link":
		w.linked(d, n)
		return nil
	case tag == "meta" && strings.EqualFold(n.attr("name"), "color-scheme"):
		w.raw("<style>:where(:root){color-scheme:" + palette(n.attr("content"), d.dark) + "}</style>")
		return nil
	case tag == "style":
		if in == inMath {
			return nil
		}
		return w.style(d, n, in)
	case tag == "template":
		return w.template(d, n, depth)
	case dropped[tag] || !validName(n.tag, false):
		return nil
	}
	if in == inHTML && renamed[tag] != "" {
		tag = renamed[tag]
	}
	name, inside := n.tag, in
	switch {
	case tag == "svg":
		inside = inSVG
	case tag == "math" && in == inHTML:
		inside = inMath
	case in == inSVG && (tag == "foreignobject" || tag == "desc"):
		inside = inHTML
	case in == inHTML:
		name = tag
	}
	w.raw("<" + name)
	w.attributes(d, n, tag, in)
	if tag == "iframe" && in == inHTML {
		return w.inner(d, n)
	}
	w.raw(">")
	if in == inHTML && voids[tag] {
		return nil
	}
	if in == inHTML && tag == "canvas" {
		w.raw("</canvas>")
		return nil
	}
	if err := w.content(d, n, tag, depth, inside); err != nil {
		return err
	}
	w.raw("</" + name + ">")
	return nil
}

func (w *pageWriter) content(d *document, n *node, tag string, depth int, in space) error {
	if tag == "textarea" && in == inHTML {
		text := ""
		if n.live().value != nil {
			text = *n.live().value
		} else {
			text = w.textOf(n)
		}
		if d.hidden[text] || secret(n) && text != "" {
			text = hiddenValue
		}
		w.raw("\n")
		w.out = escape(w.out, text)
		return nil
	}
	if tag == "pre" && in == inHTML {
		w.raw("\n")
	}
	return w.kids(d, n, depth, in)
}

func (w *pageWriter) template(d *document, n *node, depth int) error {
	switch {
	case n.live().sheet != nil:
		w.raw("<style>" + w.css(d, *n.live().sheet, d.base) + "</style>")
	case n.live().shadow:
		w.raw(`<template shadowrootmode="open"><style>` + guardSheet + `</style>`)
		if err := w.kids(d, n, depth, inHTML); err != nil {
			return err
		}
		w.raw("</template>")
	}
	return nil
}

func (w *pageWriter) textOf(n *node) string {
	var b strings.Builder
	for _, k := range n.kids {
		for hops := 0; k != nil && k.away && hops < maxDepth; hops++ {
			k, _ = w.src.follow(k)
		}
		if k != nil && k.tag == "" && b.Len() < maxSheet {
			b.WriteString(k.text)
		}
	}
	w.work += b.Len()
	return b.String()
}

func (w *pageWriter) style(d *document, n *node, in space) error {
	text := w.css(d, w.textOf(n), d.base)
	w.raw("<style")
	if media := n.attr("media"); media != "" {
		w.set("media", rewriteCSS(media, cssLoads{dark: d.dark}))
	}
	if kind := n.attr("type"); kind != "" {
		w.set("type", kind)
	}
	w.raw(">")
	if in == inHTML {
		w.raw(text)
	} else {
		w.out = escape(w.out, text)
	}
	w.raw("</style>")
	if len(w.out) > maxPage {
		return ErrTooLarge
	}
	return nil
}

func (w *pageWriter) linked(d *document, n *node) {
	rel := strings.Fields(strings.ToLower(n.attr("rel")))
	sheet := false
	for _, r := range rel {
		switch r {
		case "stylesheet":
			sheet = true
		case "alternate":
			return
		}
	}
	for _, a := range n.attrs {
		if a.name == "disabled" {
			return
		}
	}
	if !sheet || strings.TrimSpace(n.attr("href")) == "" {
		return
	}
	text, ok := w.sheet(d, resolve(d.base, n.attr("href")), 0)
	if !ok {
		return
	}
	w.raw("<style")
	if media := n.attr("media"); media != "" {
		w.set("media", rewriteCSS(media, cssLoads{dark: d.dark}))
	}
	w.raw(">" + text + "</style>")
}

const maxImports = 8

func (w *pageWriter) sheet(d *document, address string, depth int) (string, bool) {
	if address == "" || len(w.out) > maxPage {
		return "", false
	}
	raw, ok := w.load(d, address)
	if !ok {
		return "", false
	}
	return w.cssAt(d, strings.ToValidUTF8(string(raw), "\uFFFD"), address, depth), true
}

func (w *pageWriter) load(d *document, address string) ([]byte, bool) {
	if w.asked >= maxAsked || w.loaded > maxLoaded {
		return nil, false
	}
	w.asked++
	raw, ok := w.src.load(d, address)
	w.loaded += len(raw)
	return raw, ok
}

func (w *pageWriter) css(d *document, text, base string) string { return w.cssAt(d, text, base, 0) }

func (w *pageWriter) cssAt(d *document, text, base string, depth int) string {
	if w.work += len(text); w.work > maxWork {
		return ""
	}
	return rewriteCSS(text, cssLoads{
		dark:    d.dark,
		picture: func(address string) string { return w.picture(d, base, address) },
		sheet: func(address string) (string, bool) {
			if w.asked >= maxAsked || depth >= maxImports {
				return "", false
			}
			return w.sheet(d, resolve(base, address), depth+1)
		},
	})
}

var (
	silent = setOf(`srcdoc srcset sizes src href action formaction method formmethod formtarget formenctype enctype ping target download rel background
		data codebase classid archive code cite longdesc manifest profile lowsrc dynsrc nonce integrity crossorigin referrerpolicy http-equiv
		autofocus autoplay accesskey loading decoding fetchpriority usemap ismap is poster popovertarget popovertargetaction command commandfor
		interestfor shadowrootmode shadowrootdelegatesfocus shadowrootclonable shadowrootserializable sandbox allow allowfullscreen csp
		xml:base value checked selected`)
	secretKinds = setOf(`current-password new-password one-time-code cc-number cc-csc cc-exp cc-exp-month cc-exp-year cc-name`)
)

func (w *pageWriter) attributes(d *document, n *node, tag string, in space) {
	seen := map[string]bool{}
	for _, a := range n.attrs {
		name := strings.ToLower(a.name)
		if seen[name] || !validName(a.name, true) || strings.HasPrefix(name, "on") || strings.HasPrefix(name, liveMark) || strings.HasPrefix(name, "xmlns") {
			continue
		}
		seen[name] = true
		switch {
		case name == "href" || name == "xlink:href":
			w.href(d, a, tag, in)
		case silent[name], name == "style":
		case in != inHTML && strings.Contains(strings.ToLower(a.value), "url("):
			w.set(a.name, w.css(d, a.value, d.base))
		default:
			w.set(a.name, a.value)
		}
	}
	w.picturesOf(d, n, tag, in)
	w.fields(d, n, tag, in)
	w.moment(d, n, tag, seen)
}

func (w *pageWriter) href(d *document, a attr, tag string, in space) {
	switch {
	case tag == "a" || tag == "area":
		w.set("href", "#")
	case in == inSVG && (tag == "image" || tag == "feimage"):
		if data := w.picture(d, d.base, a.value); data != "" {
			w.set("href", data)
		}
	case in == inSVG && strings.HasPrefix(strings.TrimSpace(a.value), "#"):
		w.set("href", strings.TrimSpace(a.value))
	}
}

func (w *pageWriter) picturesOf(d *document, n *node, tag string, in space) {
	if in != inHTML {
		return
	}
	address := ""
	switch {
	case tag == "img" && n.live().source != nil && *n.live().source != "":
		address = *n.live().source
	case tag == "img", tag == "input" && strings.EqualFold(n.attr("type"), "image"):
		address = n.attr("src")
	case tag == "video":
		poster := n.live().picture
		if poster == "" {
			poster = n.attr("poster")
		}
		if data := w.picture(d, d.base, poster); data != "" {
			w.set("poster", data)
		}
		return
	}
	if address == "" {
		return
	}
	if data := w.picture(d, d.base, address); data != "" {
		w.set("src", data)
	} else {
		w.set(liveMark+"lost", "")
	}
}

func (w *pageWriter) fields(d *document, n *node, tag string, in space) {
	if in != inHTML {
		return
	}
	switch tag {
	case "input":
		value := n.attr("value")
		if n.live().value != nil {
			value = *n.live().value
		}
		switch kind := strings.ToLower(n.attr("type")); {
		case kind == "hidden" || kind == "file":
			value = ""
		case value != "" && (secret(n) || d.hidden[value]):
			value = hiddenValue
		}
		if value != "" {
			w.set("value", value)
		}
		w.flag("checked", n, n.live().checked)
	case "option":
		w.flag("selected", n, n.live().selected)
	case "button", "li", "meter", "progress", "data":
		if value := n.attr("value"); value != "" {
			w.set("value", value)
		}
	}
}

func secret(n *node) bool {
	if strings.EqualFold(n.attr("type"), "password") {
		return true
	}
	for kind := range strings.FieldsSeq(strings.ToLower(n.attr("autocomplete"))) {
		if secretKinds[kind] {
			return true
		}
	}
	return false
}

func (w *pageWriter) flag(name string, n *node, live string) {
	on := live == "true"
	if live == "" {
		for _, a := range n.attrs {
			on = on || a.name == name
		}
	}
	if on {
		w.set(name, "")
	}
}

func (w *pageWriter) moment(d *document, n *node, tag string, seen map[string]bool) {
	style := ""
	if raw := n.attr("style"); raw != "" {
		style = w.css(d, raw, d.base)
	}
	if n.live().top > 0 || n.live().left > 0 {
		w.set(liveMark+"scroll", "")
		style = strings.TrimRight(style, "; \n\t") + ";--replay-top:" + strconv.Itoa(n.live().top) + "px;--replay-left:" + strconv.Itoa(n.live().left) + "px"
		style = strings.TrimPrefix(style, ";")
	}
	if tag == "canvas" {
		style = w.canvas(d, n) + style
	}
	if style != "" {
		w.set("style", style)
	}
	if n.live().target != nil && (*n.live().target == "" || *n.live().target == d.mark) {
		w.set(liveMark+"target", "")
	}
	if n.live().open && !seen["open"] {
		w.set("open", "")
	}
	if n.live().modal {
		w.set(liveMark+"modal", "")
	}
	if n.live().popover {
		w.set(liveMark+"popover", "")
	}
}

func (w *pageWriter) canvas(d *document, n *node) string {
	width, height := side(n.attr("width"), 300), side(n.attr("height"), 150)
	style := "--replay-width:" + strconv.Itoa(width) + "px;--replay-ratio:" + strconv.Itoa(width) + "/" + strconv.Itoa(height) + ";"
	if n.live().picture != "" {
		if data := w.picture(d, d.base, n.live().picture); data != "" {
			style += `background:url("` + data + `") 0 0/100% 100% no-repeat;`
		}
		return style
	}
	if n.live().box == nil || d.depth > 0 || d.width <= 0 || d.height <= 0 {
		return style
	}
	if w.screen == nil {
		screen := ""
		if raw := w.src.screen(d); len(raw) > 0 && len(raw) <= maxPicture {
			if kind := pictureKind(raw); kind == "image/jpeg" || kind == "image/png" || kind == "image/webp" {
				screen = w.spend("data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw))
			}
		}
		w.screen = &screen
	}
	b := *n.live().box
	if !d.shares {
		b = box{b.Left / float64(d.width), b.Top / float64(d.height), b.Right / float64(d.width), b.Bottom / float64(d.height)}
	}
	x, across := cutout(b.Left, b.Right)
	y, down := cutout(b.Top, b.Bottom)
	if *w.screen == "" || across == "" || down == "" {
		return style
	}
	return style + "background:var(--replay-screen) " + x + " " + y + "/" + across + " " + down + " no-repeat;"
}

func side(s string, or int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 1 || v > 1<<15 {
		return or
	}
	return v
}

func cutout(from, to float64) (position, size string) {
	share := to - from
	if !(share > 1e-4 && share < 1e4 && from > -1e4 && from < 1e4) {
		return "", ""
	}
	at := 0.0
	if share != 1 {
		at = from / (1 - share)
	}
	return percent(at), percent(1 / share)
}

func percent(v float64) string { return strconv.FormatFloat(v*100, 'f', 3, 64) + "%" }

func (w *pageWriter) inner(d *document, n *node) error {
	w.set("sandbox", "")
	w.set("tabindex", "-1")
	if sub := w.src.inner(d, n); sub != nil && d.depth < maxNesting && w.inners < maxInner {
		w.inners++
		sub.depth = d.depth + 1
		outer := w.out
		w.out = nil
		err := w.document(sub)
		text := w.out
		w.out = outer
		if err != nil {
			return err
		}
		w.raw(` srcdoc="`)
		for _, c := range text {
			switch c {
			case '&':
				w.raw("&amp;")
			case '"':
				w.raw("&quot;")
			default:
				w.out = append(w.out, c)
			}
			if len(w.out) > maxPage {
				return ErrTooLarge
			}
		}
		w.raw(`"`)
	} else {
		w.set(liveMark+"lost", "")
	}
	w.raw("></iframe>")
	return nil
}

func (w *pageWriter) set(name, value string) {
	w.raw(" " + name)
	if value != "" {
		w.raw(`="`)
		w.out = escape(w.out, value)
		w.raw(`"`)
	}
}

func (w *pageWriter) picture(d *document, base, address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return ""
	}
	if len(address) > 5 && strings.EqualFold(address[:5], "data:") {
		return w.spend(ownData(address))
	}
	full := resolve(base, address)
	held, ok := w.pictures[full]
	if !ok {
		if raw, found := w.load(d, full); found && len(raw) <= maxPicture && w.inline+base64.StdEncoding.EncodedLen(len(raw)) <= maxInline {
			if kind := pictureKind(raw); kind != "" {
				held = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw)
			}
		}
		w.pictures[full] = held
	}
	return w.spend(held)
}

func (w *pageWriter) spend(data string) string {
	if w.inline+len(data) > maxInline {
		return ""
	}
	w.inline += len(data)
	return data
}

func ownData(address string) string {
	head, _, ok := strings.Cut(address[5:], ",")
	kind, _, _ := strings.Cut(strings.ToLower(head), ";")
	switch {
	case !ok || len(address) > maxPicture:
		return ""
	case strings.HasPrefix(kind, "image/"), strings.HasPrefix(kind, "font/"), strings.HasPrefix(kind, "application/font"), strings.HasPrefix(kind, "application/x-font"),
		kind == "application/octet-stream":
		return "data:" + address[5:]
	}
	return ""
}

func pictureKind(raw []byte) string {
	is := func(at int, magic string) bool { return len(raw) > at && bytes.HasPrefix(raw[at:], []byte(magic)) }
	switch {
	case is(0, "\x89PNG\r\n\x1a\n"):
		return "image/png"
	case is(0, "\xff\xd8\xff"):
		return "image/jpeg"
	case is(0, "GIF87a"), is(0, "GIF89a"):
		return "image/gif"
	case is(0, "RIFF") && is(8, "WEBP"):
		return "image/webp"
	case is(4, "ftypavif"), is(4, "ftypavis"):
		return "image/avif"
	case is(0, "BM"):
		return "image/bmp"
	case is(0, "\x00\x00\x01\x00"):
		return "image/x-icon"
	case is(0, "wOF2"):
		return "font/woff2"
	case is(0, "wOFF"):
		return "font/woff"
	case is(0, "OTTO"):
		return "font/otf"
	case is(0, "\x00\x01\x00\x00"), is(0, "true"):
		return "font/ttf"
	case drawing(raw):
		return "image/svg+xml"
	}
	return ""
}

func drawing(raw []byte) bool {
	head := bytes.TrimLeft(bytes.TrimPrefix(raw[:min(len(raw), 4<<10)], []byte("\xef\xbb\xbf")), " \t\r\n")
	return bytes.HasPrefix(head, []byte("<")) && bytes.Contains(head, []byte("<svg"))
}

func resolve(base, address string) string {
	at, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	from, err := url.Parse(base)
	if err != nil {
		return ""
	}
	at = from.ResolveReference(at)
	at.Fragment, at.RawFragment = "", ""
	return at.String()
}

func validName(name string, attribute bool) bool {
	if name == "" || len(name) > maxName {
		return false
	}
	for i := range len(name) {
		c := name[i]
		letter := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		more := '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || attribute && c == ':'
		if !letter && (!more || i == 0 && !(attribute && c == '_')) {
			return false
		}
	}
	return true
}

func escape(out []byte, s string) []byte {
	for _, c := range s {
		switch c {
		case '&':
			out = append(out, "&amp;"...)
		case '<':
			out = append(out, "&lt;"...)
		case '>':
			out = append(out, "&gt;"...)
		case '"':
			out = append(out, "&quot;"...)
		case '\r':
			out = append(out, "&#13;"...)
		case 0:
			out = utf8.AppendRune(out, utf8.RuneError)
		default:
			out = utf8.AppendRune(out, c)
		}
	}
	return out
}
