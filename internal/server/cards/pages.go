package cards

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/card"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	siteName  = "Mitoshi"
	longQuery = 1000
)

var (
	loopback     = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	previewRobot = regexp.MustCompile(`(?i)discordbot|slackbot|slack-imgproxy|twitterbot|facebookexternalhit|facebot|whatsapp/|telegrambot|linkedinbot|skypeuripreview|mastodon/|mattermost|cardyb|iframely|embedly|redditbot|pinterestbot|zulipurlpreview|synapse \(bot|google-pagerenderer|rocket\.chat|notionembedder`)
	titleTag     = regexp.MustCompile(`(?is)<title>.*?</title>`)
	wordsTag     = regexp.MustCompile(`(?i)\s*<meta name="description"[^>]*>`)
	colourTag    = regexp.MustCompile(`(?i)\s*<meta name="theme-color"[^>]*>`)
	hostName     = regexp.MustCompile(`^(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9.-]+)(:[0-9]{1,5})?$`)
)

func robot(r *http.Request) bool {
	return r.Header.Get("Sec-Fetch-Mode") == "" && previewRobot.MatchString(r.UserAgent())
}

func browsing(r *http.Request) bool {
	return r.Header.Get("Sec-Fetch-Mode") == "navigate" || r.Header.Get("Sec-Fetch-Dest") == "document"
}

// Pages wraps the handler of the dashboard: a page that no browser asked for gets the words and the picture of what it shows, and its title and colour too when the robot of a link preview reads it.
func (h *Handlers) Pages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if browsing(r) || !maybePage(r) || !h.cfg.On() {
			next.ServeHTTP(w, r)
			return
		}
		plain := r.Clone(r.Context())
		for _, name := range []string{"Accept-Encoding", "If-None-Match", "Range"} {
			plain.Header.Del(name)
		}
		held := &heldPage{ResponseWriter: w}
		next.ServeHTTP(held, plain)
		if held.page {
			h.write(w, r, held.body.Bytes(), pageOf(r.URL.EscapedPath()))
		}
	})
}

func maybePage(r *http.Request) bool {
	at := r.URL.EscapedPath()
	return !strings.HasPrefix(at, "/api/") && (path.Ext(at) == "" || httpx.IsPage(r.URL.Path))
}

type heldPage struct {
	http.ResponseWriter
	decided, page bool
	body          bytes.Buffer
}

func (p *heldPage) WriteHeader(code int) {
	if p.decided {
		return
	}
	p.decided = true
	if p.page = code == http.StatusOK && strings.HasPrefix(p.Header().Get("Content-Type"), "text/html"); !p.page {
		p.ResponseWriter.WriteHeader(code)
	}
}

func (p *heldPage) Write(b []byte) (int, error) {
	p.WriteHeader(http.StatusOK)
	if p.page {
		return p.body.Write(b)
	}
	return p.ResponseWriter.Write(b)
}

func (p *heldPage) Unwrap() http.ResponseWriter { return p.ResponseWriter }

// Guest answers the robot of a link preview that asks for a page without having opened the one-time URL, with page and the general words in it, and reports whether it did.
func (h *Handlers) Guest(w http.ResponseWriter, r *http.Request, page []byte) bool {
	if !robot(r) || !maybePage(r) || r.Method != http.MethodGet && r.Method != http.MethodHead || !h.cfg.On() {
		return false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	h.write(w, r, page, target{})
	return true
}

func pageOf(address string) target {
	part := strings.Split(strings.TrimSuffix(strings.TrimPrefix(address, "/"), "/"), "/")
	var t target
	ok := false
	switch n := len(part); {
	case part[0] == "run" && n == 4:
		t, ok = runOf(part[1], part[2], part[3], "0")
	case part[0] == "run" && n == 5:
		t, ok = runOf(part[1], part[2], part[3], part[4])
	case part[0] == "pr" && n == 4:
		t, ok = pullOf(part[1], part[2], part[3])
	case part[0] == "r" && n == 3:
		t, ok = repoOf(part[1], part[2], "")
	case part[0] == "r" && n == 4:
		t, ok = repoOf(part[1], part[2], part[3])
	}
	if !ok {
		return target{}
	}
	return t
}

func (h *Handlers) write(w http.ResponseWriter, r *http.Request, page []byte, t target) {
	s, base := h.at(r.Context(), t), h.base(r)
	var link, picture string
	switch {
	case base == "":
	case s.own:
		link, picture = base+t.page()+asked(r.URL.RawQuery), base+t.picture()+"?v="+s.mark
	default:
		picture = base + "/card/mitoshi.png?v=" + s.mark
	}
	page = dressed(page, s.card, link, picture, robot(r))
	sum := sha256.Sum256(page)
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	head := w.Header()
	head.Del("Content-Encoding")
	head.Set("ETag", tag)
	head.Set("Cache-Control", "no-cache")
	head.Set("Vary", "User-Agent, Sec-Fetch-Mode")
	for _, held := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimPrefix(strings.TrimSpace(held), "W/") == tag {
			head.Del("Content-Length")
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	head.Set("Content-Length", strconv.Itoa(len(page)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(page)
	}
}

func asked(query string) string {
	if len(query) > longQuery {
		return ""
	}
	q, err := url.ParseQuery(query)
	if err != nil {
		return ""
	}
	if q.Del("access"); len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func dressed(page []byte, c card.Card, link, picture string, robot bool) []byte {
	at := titleTag.FindIndex(page)
	if at == nil {
		return page
	}
	before, title, after := page[:at[0]], page[at[0]:at[1]], page[at[1]:]
	var tags strings.Builder
	add := func(kind, name, value string) {
		if value = said(value); value != "" {
			tags.WriteString("\n    <meta " + kind + `="` + name + `" content="` + html.EscapeString(value) + `" />`)
		}
	}
	before, after = wordsTag.ReplaceAll(before, nil), wordsTag.ReplaceAll(after, nil)
	if robot {
		title = []byte("<title>" + html.EscapeString(said(c.Title)) + " · " + siteName + "</title>")
		before, after = colourTag.ReplaceAll(before, nil), colourTag.ReplaceAll(after, nil)
		add("name", "theme-color", c.Color)
	}
	add("name", "description", c.Text)
	add("property", "og:type", "website")
	add("property", "og:site_name", siteName)
	add("property", "og:title", c.Title)
	add("property", "og:description", c.Text)
	add("property", "og:url", link)
	if picture != "" {
		add("property", "og:image", picture)
		add("property", "og:image:type", "image/png")
		add("property", "og:image:width", strconv.Itoa(card.Width))
		add("property", "og:image:height", strconv.Itoa(card.Height))
		add("property", "og:image:alt", c.Alt)
		add("name", "twitter:card", "summary_large_image")
	}
	for i, fact := range c.Facts {
		add("name", "twitter:label"+strconv.Itoa(i+1), fact.Name)
		add("name", "twitter:data"+strconv.Itoa(i+1), fact.Value)
	}
	return slices.Concat(before, title, []byte(tags.String()), after)
}

func said(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), r == unicode.ReplacementChar, r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
			return -1
		}
		return r
	}, s)), " ")
}

func (h *Handlers) base(r *http.Request) string {
	if h.cfg.PublicURL != "" {
		return strings.TrimRight(h.cfg.PublicURL, "/")
	}
	proto, host := "http", r.Host
	if r.TLS != nil {
		proto = "https"
	}
	if h.trusts(r) {
		if p := first(r, "X-Forwarded-Proto"); p == "http" || p == "https" {
			proto = p
		}
		if f := first(r, "X-Forwarded-Host"); validHost(f) {
			host = f
		}
	}
	if !validHost(host) {
		return ""
	}
	return proto + "://" + host
}

func first(r *http.Request, name string) string {
	v, _, _ := strings.Cut(r.Header.Get(name), ",")
	return strings.TrimSpace(v)
}

func validHost(host string) bool { return len(host) <= 255 && hostName.MatchString(host) }

func (h *Handlers) trusts(r *http.Request) bool {
	return httpx.TrustedPeer(r, h.cfg.TrustedProxies) || h.cfg.Local && httpx.TrustedPeer(r, loopback)
}
