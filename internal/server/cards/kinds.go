package cards

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/card"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type kind int

const (
	ofNothing kind = iota
	ofRun
	ofPull
	ofRepo
)

type target struct {
	kind    kind
	repo    string
	id      int64
	attempt int
	tab     string
}

func (t target) page() string {
	switch t.kind {
	case ofRun:
		return "/run/" + t.repo + "/" + strconv.FormatInt(t.id, 10) + "/" + strconv.Itoa(t.attempt)
	case ofPull:
		return "/pr/" + t.repo + "/" + strconv.FormatInt(t.id, 10)
	case ofRepo:
		return strings.TrimSuffix("/r/"+t.repo+"/"+t.tab, "/")
	}
	return "/"
}

func (t target) picture() string {
	switch t.kind {
	case ofRun, ofPull:
		return "/card" + t.page() + ".png"
	case ofRepo:
		return "/card/repo/" + t.repo + ".png"
	}
	return "/card/mitoshi.png"
}

func number(s string, bits int) (int64, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, bits)
	return n, err == nil
}

func runOf(owner, name, id, attempt string) (target, bool) {
	n, whole := number(id, 64)
	a, counted := number(attempt, 32)
	t := target{kind: ofRun, repo: owner + "/" + name, id: n, attempt: int(a)}
	return t, whole && counted && n > 0 && httpx.ValidRepo(t.repo)
}

func pullOf(owner, name, id string) (target, bool) {
	n, whole := number(id, 32)
	t := target{kind: ofPull, repo: owner + "/" + name, id: n}
	return t, whole && n > 0 && httpx.ValidRepo(t.repo)
}

func repoOf(owner, name, tab string) (target, bool) {
	t := target{kind: ofRepo, repo: owner + "/" + name, tab: tab}
	return t, strings.Trim(tab, "abcdefghijklmnopqrstuvwxyz") == "" && httpx.ValidRepo(t.repo)
}

func (h *Handlers) serve(w http.ResponseWriter, r *http.Request, parse func(name string) (target, bool)) {
	name, picture := strings.CutSuffix(r.PathValue("file"), ".png")
	t, ok := parse(name)
	if !picture || !ok {
		nothing(w, r)
		return
	}
	h.picture(w, r, t)
}

// Run serves the picture of one attempt of a run. One that not everybody may read, or that is not known, has the general picture.
func (h *Handlers) Run(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, func(attempt string) (target, bool) {
		return runOf(r.PathValue("owner"), r.PathValue("repo"), r.PathValue("id"), attempt)
	})
}

// Pull serves the picture of a pull request, or the general one as Run does.
func (h *Handlers) Pull(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, func(id string) (target, bool) { return pullOf(r.PathValue("owner"), r.PathValue("repo"), id) })
}

// Repo serves the picture of a repository, or the general one as Run does.
func (h *Handlers) Repo(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, func(name string) (target, bool) { return repoOf(r.PathValue("owner"), name, "") })
}

func (h *Handlers) read(ctx context.Context, t target) shown {
	var c card.Card
	ok := false
	switch t.kind {
	case ofRun:
		c, ok = h.runCard(t)
	case ofPull:
		c, ok = h.pullCard(ctx, t)
	case ofRepo:
		if runs := h.listed(t.repo); len(runs) > 0 {
			c, ok = card.Repo(h.cfg.Judge(runs[0].Repo, runs)), true
		}
	}
	if !ok {
		return general()
	}
	return shown{card: c, mark: c.Mark(), own: true}
}

type knower interface {
	Known(repo string, id int64, attempt int) (model.RunView, bool)
}

type syncer interface {
	Sync(repo string) (model.RepoSync, bool)
}

func (h *Handlers) known(repo string, id int64, attempt int) (model.RunView, bool) {
	if k, ok := h.cfg.Hub.(knower); ok {
		return k.Known(repo, id, attempt)
	}
	return model.RunView{}, false
}

func (h *Handlers) listed(repo string) []model.RunSummary {
	if s, ok := h.cfg.Hub.(syncer); ok {
		if state, followed := s.Sync(repo); !followed || state.Stored == 0 {
			return nil
		}
	}
	return h.cfg.Hub.Runs(repo)
}

func (h *Handlers) runCard(t target) (card.Card, bool) {
	v, known := h.known(t.repo, t.id, t.attempt)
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
