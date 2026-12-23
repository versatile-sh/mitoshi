package accessapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	maxLinks      = 50
	maxLinkSearch = 200
	maxLinkBody   = 1 << 12
)

type linkView struct {
	Login    string    `json:"login"`
	Provider string    `json:"provider,omitempty"`
	Issuer   string    `json:"issuer"`
	Sub      string    `json:"sub"`
	Since    time.Time `json:"since"`
}

// LinksDoc is the newest links between the people of the sign-in providers and GitHub accounts.
type LinksDoc struct {
	Links []linkView `json:"links"`
	More  bool       `json:"more"`
}

func (s *Handlers) handleLinks(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminAccess(w, r); !ok {
		return
	}
	text := r.URL.Query().Get("q")
	if len(text) > maxLinkSearch {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "the search text is too long")
		return
	}
	list, more, err := s.auth.Links(r.Context(), text, maxLinks)
	if err != nil {
		s.linksAway(w, r, err)
		return
	}
	doc := LinksDoc{Links: make([]linkView, 0, len(list)), More: more}
	for _, l := range list {
		doc.Links = append(doc.Links, linkView{Login: l.Login, Provider: s.auth.ProviderOf(l.Issuer), Issuer: l.Issuer, Sub: l.Subject, Since: l.Since.UTC()})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, doc)
}

func (s *Handlers) linksAway(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Warn("identity links not reached", "err", err.Error())
	httpx.WriteProblem(w, r, http.StatusInternalServerError, "the links could not be reached")
}

func (s *Handlers) handleRelease(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.adminAccess(w, r)
	if !ok {
		return
	}
	if !s.sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	var body struct {
		Login  string `json:"login"`
		Issuer string `json:"issuer"`
		Sub    string `json:"sub"`
	}
	if !httpx.DecodeJSON(w, r, maxLinkBody, true, &body, "invalid body") {
		return
	}
	l := state.Link{Issuer: body.Issuer, Subject: body.Sub, Login: strings.ToLower(strings.TrimSpace(body.Login))}
	if l.Login == "" || l.Subject == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "send the login, the issuer and the sub of the link")
		return
	}
	ctx, done := httpx.Finish(r.Context())
	defer done()
	held, err := s.auth.HasLink(ctx, l)
	if err != nil {
		s.linksAway(w, r, err)
		return
	}
	if !held {
		httpx.WriteProblem(w, r, http.StatusNotFound, "there is no such link any more; load the list again")
		return
	}
	if !s.G.Required(w, r, ctx, auth.ActorOf(s.G.UserOf(sess)), auth.ActionRelease, l.Login, auth.ReleaseDetail(l)) {
		return
	}
	n, _, err := s.auth.Release(ctx, l)
	if err != nil {
		s.linksAway(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"sessions": n})
}
