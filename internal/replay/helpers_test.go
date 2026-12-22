package replay

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func opened(t testing.TB, raw []byte, spec string) *Reader {
	t.Helper()
	r, err := Open(t.Context(), zipfetch.Bytes(raw), Options{Dir: t.TempDir(), Spec: spec})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func pageOf(t testing.TB, r *Reader, n int) string {
	t.Helper()
	raw, err := r.Page(n)
	if err != nil {
		t.Fatalf("page %d: %v", n, err)
	}
	if fault := unsafe(string(raw), 0); fault != "" {
		t.Fatalf("page %d is not safe: %s\n%s", n, fault, clipped(string(raw)))
	}
	return string(raw)
}

func clipped(s string) string { return s[:min(len(s), 4000)] }

func outline(r *Replay) []string {
	depth := make([]int, len(r.Steps)+1)
	var out []string
	for i, s := range r.Steps {
		if s.Parent > 0 {
			depth[i+1] = depth[s.Parent] + 1
		}
		line := strings.Repeat("  ", depth[i+1]) + s.Kind + " " + s.Name
		if s.Target != "" {
			line += " | " + s.Target
		}
		if s.Error != "" {
			line += " !"
		}
		out = append(out, line)
	}
	return out
}

type object = map[string]any

type sample struct {
	events  []any
	network []any
	files   map[string]string
}

const sampleWall = 1_766_070_480_000

func newSample() *sample {
	return &sample{
		events: []any{object{
			"version": 10, "type": "context-options", "origin": "library", "browserName": "chromium", "playwrightVersion": "1.66.1",
			"options": object{"viewport": object{"width": 800, "height": 600}}, "wallTime": sampleWall, "monotonicTime": 1000, "sdkLanguage": "javascript",
		}},
		files: map[string]string{},
	}
}

func (s *sample) call(n int, fields object) *sample {
	id := fmt.Sprintf("call@%d", n)
	before := object{"type": "before", "callId": id, "startTime": 1000 + 10*n, "class": "Frame", "method": "click", "title": "Click", "params": object{"selector": "button"}}
	for name, v := range fields {
		before[name] = v
	}
	s.events = append(s.events, before)
	return s
}

func (s *sample) end(n int, fault string) *sample {
	after := object{"type": "after", "callId": fmt.Sprintf("call@%d", n), "endTime": 1005 + 10*n}
	if fault != "" {
		after["error"] = object{"message": fault}
	}
	s.events = append(s.events, after)
	return s
}

func (s *sample) page(n int, phase string, tree any, more object) *sample {
	snapshot := object{
		"callId": fmt.Sprintf("call@%d", n), "phase": phase, "frameId": "frame@1", "frameUrl": "https://shop.example/cart", "doctype": "html", "html": tree,
		"viewport": object{"width": 800, "height": 600}, "timestamp": 1001 + 10*n, "resourceOverrides": []any{}, "isMainFrame": true,
	}
	for name, v := range more {
		snapshot[name] = v
	}
	s.events = append(s.events, struct {
		Type     string `json:"type"`
		Snapshot object `json:"snapshot"`
	}{"frame-snapshot", snapshot})
	return s
}

func (s *sample) answer(url, name, mime, body string) *sample {
	s.files[name] = body
	s.network = append(s.network, object{"type": "resource-snapshot", "snapshot": object{
		"_monotonicTime": 1000.5, "_frameref": "frame@1", "time": 3, "request": object{"method": "GET", "url": url},
		"response": object{"status": 200, "content": object{"size": len(body), "mimeType": mime, "_file": name}},
	}})
	return s
}

func lines(t testing.TB, list []any) string {
	t.Helper()
	var b strings.Builder
	for _, v := range list {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

func (s *sample) zip(t testing.TB) []byte {
	t.Helper()
	files := map[string]string{"0-trace.trace": lines(t, s.events), "0-trace.network": lines(t, s.network)}
	for name, body := range s.files {
		files[name] = body
	}
	return zipped(t, files)
}

func zipped(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(files[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

var (
	tagToken  = regexp.MustCompile(`^<([a-zA-Z][a-zA-Z0-9._-]*)((?: [a-zA-Z_][a-zA-Z0-9._:-]*(?:="[^"<>]*")?)*)>`)
	endToken  = regexp.MustCompile(`^</([a-zA-Z][a-zA-Z0-9._-]*)>`)
	srcdocTag = regexp.MustCompile(`^<iframe((?: [a-zA-Z_][a-zA-Z0-9._:-]*(?:="[^"]*")?)*)></iframe>`)
	oneAttr   = regexp.MustCompile(` ([a-zA-Z_][a-zA-Z0-9._:-]*)(?:="([^"]*)")?`)
	cssString = regexp.MustCompile(`"(?:\\[\s\S]|[^"\\])*"`)
	cssEscape = regexp.MustCompile(`\\(?:([0-9a-fA-F]{1,6})\s?|([\s\S]))`)
	cssLoad   = regexp.MustCompile(`(?i)(?:^|[^@a-z0-9_\x{80}-\x{10ffff}-])(?:(?:url|src)\(\s*(?:[^"\s]|"no"|$)|(?:image-set|image)\((?:[^()]|\([^()]*\))*"no")|@import(?:[^a-z0-9_\x{80}-\x{10ffff}-]|$)`)
	switches  = setOf(`svg foreignobject`)
	neverTags = setOf(`script noscript object embed applet base link title frame frameset portal source track noembed noframes plaintext xmp marquee animate set`)
	neverAttr = setOf(`action formaction ping srcset http-equiv target download background data manifest xml:base autofocus nonce`)
)

func unsafe(page string, depth int) string {
	if depth > maxNesting+1 {
		return "too many documents inside one another"
	}
	head := `<meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + PagePolicy + `">`
	rest, ok := strings.CutPrefix(strings.TrimPrefix(page, "<!DOCTYPE html>"), head)
	if !ok {
		return "the policy is not the first thing of the document"
	}
	var foreign []bool
	for {
		i := strings.IndexByte(rest, '<')
		if i < 0 {
			return ""
		}
		rest = rest[i:]
		if m := endToken.FindStringSubmatch(rest); m != nil {
			if switches[strings.ToLower(m[1])] && len(foreign) > 0 {
				foreign = foreign[:len(foreign)-1]
			}
			rest = rest[len(m[0]):]
			continue
		}
		if m := srcdocTag.FindStringSubmatch(rest); m != nil {
			if fault := unsafeFrame(m[1], depth); fault != "" {
				return fault
			}
			rest = rest[len(m[0]):]
			continue
		}
		m := tagToken.FindStringSubmatch(rest)
		if m == nil {
			return "a tag that this package does not write: " + clipped(rest[:min(len(rest), 80)])
		}
		rest = rest[len(m[0]):]
		name := strings.ToLower(m[1])
		if neverTags[name] || name == "meta" || name == "iframe" {
			return "the element " + name
		}
		if fault := unsafeAttrs(name, m[2]); fault != "" {
			return fault
		}
		if name == "style" {
			css, after, ok := strings.Cut(rest, "</style>")
			if !ok || strings.Contains(css, "</") || strings.Contains(css, "<!--") || strings.Contains(strings.ToLower(css), "@import") {
				return "a style sheet that ends early or loads another"
			}
			if len(foreign) > 0 && foreign[len(foreign)-1] {
				css = html.UnescapeString(css)
			}
			if fault := unsafeCSS(css); fault != "" {
				return fault
			}
			rest = after
		}
		if switches[name] {
			foreign = append(foreign, name == "svg")
		}
	}
}

func unsafeFrame(attrs string, depth int) string {
	if !strings.Contains(attrs, " sandbox tabindex=\"-1\"") {
		return "a frame without its sandbox"
	}
	for _, m := range oneAttr.FindAllStringSubmatch(attrs, -1) {
		switch name := strings.ToLower(m[1]); {
		case name == "srcdoc":
			if fault := unsafe(html.UnescapeString(m[2]), depth+1); fault != "" {
				return "in a frame: " + fault
			}
		case name == "src", strings.HasPrefix(name, "on"), neverAttr[name], name == "allow":
			return "the attribute " + name + " of a frame"
		}
	}
	return ""
}

func unsafeAttrs(tag, attrs string) string {
	seen := map[string]bool{}
	for _, m := range oneAttr.FindAllStringSubmatch(attrs, -1) {
		name, value := strings.ToLower(m[1]), html.UnescapeString(m[2])
		switch {
		case seen[name]:
			return "the attribute " + name + " twice"
		case strings.HasPrefix(name, "on"), neverAttr[name]:
			return "the attribute " + name
		case name == "src", name == "poster", name == "srcdoc":
			if !strings.HasPrefix(value, "data:") {
				return "the address " + value + " of " + tag
			}
		case name == "href", name == "xlink:href":
			if !strings.HasPrefix(value, "#") && !strings.HasPrefix(value, "data:image/") {
				return "the address " + value + " of " + tag
			}
		}
		if fault := unsafeCSS(value); fault != "" && (name == "style" || name == "fill" || name == "filter" || name == "mask") {
			return fault
		}
		seen[name] = true
	}
	return ""
}

func unsafeCSS(css string) string {
	plain := cssString.ReplaceAllStringFunc(css, func(text string) string {
		if strings.HasPrefix(text, `"data:`) || strings.HasPrefix(text, `"#`) || text == `"`+lostAddress+`"` {
			return `"ok"`
		}
		return `"no"`
	})
	plain = cssEscape.ReplaceAllStringFunc(plain, func(text string) string {
		if v, err := strconv.ParseUint(strings.TrimSpace(text[1:]), 16, 32); err == nil && v < 0x80 {
			return string(rune(v))
		}
		return "x"
	})
	if bad := cssLoad.FindString(plain); bad != "" {
		return "a style that loads: " + bad
	}
	return ""
}
