package cards

import (
	"errors"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/card"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type anyRun struct {
	core.Hub
	reads, now, most atomic.Int32
}

func (a *anyRun) Known(repo string, id int64, _ int) (model.RunView, bool) {
	a.reads.Add(1)
	a.most.Store(max(a.most.Load(), a.now.Add(1)))
	time.Sleep(10 * time.Millisecond)
	a.now.Add(-1)
	v := model.RunView{ElapsedS: float64(id)}
	v.Run = model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: 1}, Title: "fix: the cart", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}
	return v, true
}

func open(hub core.Hub) *Handlers {
	return New(Config{Hub: hub, Open: func(repo string) bool { return repo != "acme/closed" }, On: func() bool { return true }, Judge: func(repo string, _ []model.RunSummary) model.RepoCard { return model.RepoCard{Repo: repo} }, Local: true, Log: slog.New(slog.DiscardHandler), Now: time.Now})
}

func get(h *Handlers, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	h.Mount(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestARunIsReadAndDrawnOnceAndFewAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hub := &anyRun{}
		h := open(hub)
		var drawn, now, most atomic.Int32
		h.draw = func(card.Card) ([]byte, error) {
			drawn.Add(1)
			most.Store(max(most.Load(), now.Add(1)))
			time.Sleep(100 * time.Millisecond)
			now.Add(-1)
			return []byte("png"), nil
		}
		var wg sync.WaitGroup
		for i := range 60 {
			wg.Go(func() {
				if rec := get(h, "/card/run/acme/shop/"+string(rune('1'+i%6))+"/1.png"); rec.Code != http.StatusOK || rec.Body.String() != "png" {
					t.Errorf("%d %s", rec.Code, rec.Body.String())
				}
			})
		}
		wg.Wait()
		if drawn.Load() != 6 || most.Load() != drawAtOnce || hub.reads.Load() != 6 || hub.most.Load() != readAtOnce {
			t.Errorf("6 pictures: %d drawings, %d at once, %d reads, %d at once", drawn.Load(), most.Load(), hub.reads.Load(), hub.most.Load())
		}
		get(h, "/card/run/acme/shop/1/1.png")
		time.Sleep(shownTTL)
		get(h, "/card/run/acme/shop/1/1.png")
		if drawn.Load() != 6 || hub.reads.Load() != 7 {
			t.Errorf("the same picture later: %d drawings, %d reads", drawn.Load(), hub.reads.Load())
		}
	})
}

func TestAPictureThatCannotBeDrawnNowSaysWhenToAskAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		h := open(&anyRun{})
		stuck := make(chan struct{})
		h.draw = func(card.Card) ([]byte, error) {
			<-stuck
			return nil, errors.New("no paper")
		}
		var wg sync.WaitGroup
		for i := range drawAtOnce {
			wg.Go(func() { get(h, "/card/run/acme/shop/"+string(rune('1'+i))+"/1.png") })
		}
		time.Sleep(time.Second)
		synctest.Wait()
		start := time.Now()
		for _, path := range []string{"/card/mitoshi.png", "/card/run/acme/closed/1/1.png"} {
			if rec := get(h, path); rec.Code != http.StatusOK || time.Since(start) != 0 {
				t.Errorf("%s behind two drawings: %d after %s", path, rec.Code, time.Since(start))
			}
		}
		rec := get(h, "/card/run/acme/shop/9/1.png")
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" || strings.Contains(rec.Body.String(), "cart") || time.Since(start) < patience || time.Since(start) > 2*patience {
			t.Errorf("behind two drawings: %d %v %s after %s", rec.Code, rec.Header(), rec.Body.String(), time.Since(start))
		}
		close(stuck)
		wg.Wait()
		if rec := get(h, "/card/run/acme/shop/9/1.png"); rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "paper") {
			t.Errorf("a drawing that fails: %d %s", rec.Code, rec.Body.String())
		}
		h.draw = func(card.Card) ([]byte, error) { return []byte("png"), nil }
		if rec := get(h, "/card/run/acme/shop/9/1.png"); rec.Code != http.StatusOK {
			t.Errorf("the next try: %d", rec.Code)
		}
	})
}

func TestTheRobotsOfLinkPreviews(t *testing.T) {
	t.Parallel()
	for agent, want := range map[string]bool{
		"Slack-ImgProxy (+https://api.slack.com/robots)":                                  true,
		"Mozilla/5.0 (compatible; Synapse (bot; +https://github.com/matrix-org/synapse))": true,
		"Rocket.Chat/7.0": true,
		"":                false,
		"curl/8.5.0":      false,
		"Mozilla/5.0 (Linux; Android 13; CUBOT P80) AppleWebKit/537.36 Chrome/130 Mobile Safari/537.36": false,
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                        false,
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("User-Agent", agent)
		if robot(r) != want {
			t.Errorf("%q is a robot: %v", agent, !want)
		}
		r.Header.Set("Sec-Fetch-Mode", "navigate")
		if robot(r) || !browsing(r) {
			t.Errorf("%q in a browser is a robot", agent)
		}
	}
}

func TestThePageOfAnAddress(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]target{
		"/run/acme/shop/42/1":        {kind: ofRun, repo: "acme/shop", id: 42, attempt: 1},
		"/run/acme/next.js/42":       {kind: ofRun, repo: "acme/next.js", id: 42},
		"/run/acme/shop/42/0":        {kind: ofRun, repo: "acme/shop", id: 42},
		"/run/acme/shop/42/1/jobs":   {},
		"/run/acme/shop/42/1/":       {kind: ofRun, repo: "acme/shop", id: 42, attempt: 1},
		"/run/acme/shop/42//":        {},
		"/run/acme/shop//1":          {},
		"/run/acme/shop/042x/1":      {},
		"/run/acme/shop/0/1":         {},
		"/run/acme/sh%6Fp/42/1":      {},
		"/runs/acme/shop/42/1":       {},
		"//run/acme/shop/42/1":       {},
		"/run/acme/../42/1":          {},
		"/run/a/b/42/99999999999999": {},
		"/pr/acme/shop/7":            {kind: ofPull, repo: "acme/shop", id: 7},
		"/pr/acme/next.js/7/":        {kind: ofPull, repo: "acme/next.js", id: 7},
		"/pr/acme/shop":              {},
		"/pr/acme/shop/7/files":      {},
		"/pr/acme/shop/-7":           {},
		"/pr/acme/shop/0":            {},
		"/pr/acme/shop/7.5":          {},
		"/pr/acme/shop/99999999999":  {},
		"/r/acme/shop":               {kind: ofRepo, repo: "acme/shop"},
		"/r/acme/next.js":            {kind: ofRepo, repo: "acme/next.js"},
		"/r/acme/shop/runs":          {kind: ofRepo, repo: "acme/shop", tab: "runs"},
		"/r/acme/shop/Runs":          {},
		"/r/acme/shop/runs/x":        {},
		"/r/acme/shop/%22":           {},
		"/r/acme":                    {},
		"/r":                         {},
		"/":                          {},
		"":                           {},
	} {
		if got := pageOf(path); got != want {
			t.Errorf("%s is %+v, want %+v", path, got, want)
		}
	}
}

func FuzzDressed(f *testing.F) {
	page, err := os.ReadFile("../../../web/index.html")
	if err != nil {
		f.Fatal(err)
	}
	for _, s := range []string{"fix: the cart", `"><script>alert(1)</script>`, "</title></head><body>", `$1 ${1} \1`, "\u202e\u2066\x00\xff", "a\nb\tc", "&amp;&#34;", "'\"`", ""} {
		f.Add(s, s)
	}
	scripts := strings.Count(string(page), "<script")
	f.Fuzz(func(t *testing.T, title, text string) {
		c := card.Card{Title: "t" + title, Text: "t" + text, Alt: "t" + text, Color: "#123456", Facts: []card.Fact{{Name: "Took", Value: "t" + title}}}
		out := string(dressed(page, c, "https://ci.example.com/", "https://ci.example.com/card.png", true))
		for tag, times := range map[string]int{"<title>": 1, "</title>": 1, "<head>": 1, "</head>": 1, "<body>": 1, "<script": scripts, `name="theme-color"`: 1, `name="description"`: 1, `property="og:title"`: 1} {
			if n := strings.Count(out, tag); n != times {
				t.Fatalf("%d times %s, want %d, in %s", n, tag, times, out)
			}
		}
		_, shown, _ := strings.Cut(out, `property="og:title" content="`)
		shown, _, _ = strings.Cut(shown, `" />`)
		if html.UnescapeString(shown) != said("t"+title) || strings.ContainsAny(shown, "<>\"\x00\n") {
			t.Fatalf("%q is shown as %q", title, shown)
		}
	})
}
