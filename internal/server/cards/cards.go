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
// Pull returns what is held of a pull request, and Judge the overview of a repository from its runs; neither may ask GitHub.
type Config struct {
	Hub            core.Hub
	Open           func(repo string) bool
	On             func() bool
	Pull           func(ctx context.Context, repo string, number int) (model.PRSummary, []model.Check, bool)
	Judge          func(repo string, runs []model.RunSummary) model.RepoCard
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

// New returns the handlers; Hub, Open, On and Judge are required.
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
	mux.HandleFunc("GET /card/pr/{owner}/{repo}/{file}", h.Pull)
	mux.HandleFunc("GET /card/repo/{owner}/{file}", h.Repo)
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
	if !s.own {
		return generalPicture()
	}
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

type shown struct {
	card card.Card
	mark string
	own  bool
}

var general = sync.OnceValue(func() shown {
	c := card.General()
	return shown{card: c, mark: c.Mark()}
})

var generalPicture = sync.OnceValues(func() ([]byte, error) { return general().card.PNG() })

func (h *Handlers) at(ctx context.Context, t target) shown {
	if t.repo == "" || !h.cfg.Open(t.repo) {
		return general()
	}
	key := strings.ToLower(t.picture())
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
		s := h.read(own, t)
		h.shown.Put(key, s)
		return s, nil
	})
	if err != nil {
		return general()
	}
	return s
}
