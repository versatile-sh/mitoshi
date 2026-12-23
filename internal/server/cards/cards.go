// Package cards shows what a shared link leads to: it writes the words of a page into its head for the robots that make link previews, and serves the picture beside them.
// A card is public, so it only says what anybody who reaches the server may read; every other address has the general card.
package cards

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/card"
	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

const (
	shownTTL    = 5 * time.Second
	shownMost   = 64
	pictureTTL  = time.Hour
	pictureRoom = 16 << 20
	drawAtOnce  = 2
	readAtOnce  = 4
	patience    = 5 * time.Second
	pictureCSP  = "default-src 'none'; sandbox"
)

var errBusy = errors.New("too many cards at once")

type turns chan struct{}

func (t turns) take(ctx context.Context) error {
	select {
	case t <- struct{}{}:
		return nil
	case <-ctx.Done():
		return errBusy
	}
}

func (t turns) give() { <-t }

// Config wires the cards to a server. Open says whether anybody who reaches the server may read the runs of a repository, and On whether there are cards at all.
type Config struct {
	Hub            core.Hub
	Open           func(repo string) bool
	On             func() bool
	Local          bool
	PublicURL      string
	TrustedProxies []netip.Prefix
	Log            *slog.Logger
	Now            func() time.Time
}

// Handlers answer for the pictures and for the pages that robots read.
type Handlers struct {
	cfg      Config
	shown    *memo.Cache[shown]
	reading  flight.Group[shown]
	reads    turns
	pictures *memo.Cache[[]byte]
	drawing  flight.Group[[]byte]
	drawings turns
	draw     func(card.Card) ([]byte, error)
}

// New returns the handlers; Hub, Open and On are required.
func New(c Config) *Handlers {
	return &Handlers{
		cfg: c, reads: make(turns, readAtOnce), drawings: make(turns, drawAtOnce), draw: card.Card.PNG,
		shown:    memo.NewCache[shown](shownTTL, c.Now).Within(shownMost, func(shown) int { return 1 }),
		pictures: memo.NewCache[[]byte](pictureTTL, c.Now).Within(pictureRoom, func(b []byte) int { return len(b) }),
	}
}

// Mount registers the pictures.
func (h *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /card/mitoshi.png", h.General)
	mux.HandleFunc("GET /card/run/{owner}/{repo}/{id}/{file}", h.Run)
	mux.HandleFunc("GET /card/", nothing)
}

func nothing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
}

// General serves the picture that names no repository.
func (h *Handlers) General(w http.ResponseWriter, r *http.Request) {
	h.picture(w, r, target{})
}

// Run serves the picture of one attempt of a run. Any run that not everybody may read, or that is not known, has the general one.
func (h *Handlers) Run(w http.ResponseWriter, r *http.Request) {
	attempt, picture := strings.CutSuffix(r.PathValue("file"), ".png")
	t, ok := runOf(r.PathValue("owner"), r.PathValue("repo"), r.PathValue("id"), attempt)
	if !picture || !ok {
		nothing(w, r)
		return
	}
	h.picture(w, r, t)
}

func (h *Handlers) picture(w http.ResponseWriter, r *http.Request, t target) {
	if !h.cfg.On() {
		nothing(w, r)
		return
	}
	s := h.at(r.Context(), t)
	png, err := h.drawn(r.Context(), s)
	if err != nil {
		h.cfg.Log.WarnContext(r.Context(), "a card without its picture", "err", err.Error())
		w.Header().Set("Retry-After", "2")
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "try again")
		return
	}
	head := w.Header()
	head.Set("Content-Type", "image/png")
	head.Set("Cache-Control", "no-cache")
	head.Set("Content-Security-Policy", pictureCSP)
	head.Set("Cross-Origin-Resource-Policy", "cross-origin")
	head.Set("ETag", `"`+s.mark+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(png))
}

func (h *Handlers) drawn(ctx context.Context, s shown) ([]byte, error) {
	if png, ok := h.pictures.Get(s.mark); ok {
		return png, nil
	}
	own, stop := context.WithTimeout(context.WithoutCancel(ctx), patience)
	defer stop()
	return h.drawing.Do(own, s.mark, func() ([]byte, error) {
		if png, ok := h.pictures.Get(s.mark); ok {
			return png, nil
		}
		if err := h.drawings.take(own); err != nil {
			return nil, err
		}
		defer h.drawings.give()
		png, err := h.draw(s.card)
		if err == nil {
			h.pictures.Put(s.mark, png)
		}
		return png, err
	})
}

type target struct {
	repo    string
	id      int64
	attempt int
}

func (t target) path() string {
	return "/run/" + t.repo + "/" + strconv.FormatInt(t.id, 10) + "/" + strconv.Itoa(t.attempt)
}

func number(s string, bits int) (int64, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, bits)
	return n, err == nil
}

func runOf(owner, name, id, attempt string) (target, bool) {
	t := target{repo: owner + "/" + name}
	n, whole := number(id, 64)
	a, counted := number(attempt, 32)
	t.id, t.attempt = n, int(a)
	return t, whole && counted && n > 0 && httpx.ValidRepo(t.repo)
}

type shown struct {
	card card.Card
	mark string
	own  bool
}

var general = sync.OnceValue(func() shown {
	c := card.General()
	return shown{card: c, mark: c.Mark()}
})

func (h *Handlers) at(ctx context.Context, t target) shown {
	if t.repo == "" || !h.cfg.Open(t.repo) {
		return general()
	}
	key := strings.ToLower(t.path())
	if s, ok := h.shown.Get(key); ok {
		return s
	}
	own, stop := context.WithTimeout(context.WithoutCancel(ctx), patience)
	defer stop()
	s, err := h.reading.Do(own, key, func() (shown, error) {
		if s, ok := h.shown.Get(key); ok {
			return s, nil
		}
		if err := h.reads.take(own); err != nil {
			return shown{}, err
		}
		defer h.reads.give()
		s := h.read(t)
		h.shown.Put(key, s)
		return s, nil
	})
	if err != nil {
		return general()
	}
	return s
}

type knower interface {
	Known(repo string, id int64, attempt int) (model.RunView, bool)
}

type syncer interface {
	Sync(repo string) (model.RepoSync, bool)
}

func (h *Handlers) read(t target) shown {
	c, ok := h.runCard(t)
	if !ok {
		return general()
	}
	return shown{card: c, mark: c.Mark(), own: true}
}

func (h *Handlers) runCard(t target) (card.Card, bool) {
	var v model.RunView
	known := false
	if k, ok := h.cfg.Hub.(knower); ok {
		v, known = k.Known(t.repo, t.id, t.attempt)
	}
	if known && v.Run.Over() {
		return card.Run(v), true
	}
	list := h.listed(t.repo)
	for _, r := range list {
		if r.ID != t.id || t.attempt > 0 && r.Attempt != t.attempt || known && (r.Attempt < v.Run.Attempt || r.Status != model.StatusCompleted) {
			continue
		}
		return card.Row(r, list), true
	}
	if !known {
		return card.Card{}, false
	}
	return card.Run(v), true
}

func (h *Handlers) listed(repo string) []model.RunSummary {
	if s, ok := h.cfg.Hub.(syncer); ok {
		if state, followed := s.Sync(repo); !followed || state.Stored == 0 {
			return nil
		}
	}
	return h.cfg.Hub.Runs(repo)
}
