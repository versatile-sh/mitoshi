package api

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type syncReader interface {
	Sync(repo string) (model.RepoSync, bool)
}

// Sync serves, per visible repository, when its stored runs were last refreshed from GitHub and whether the first refresh is still pending; it never calls GitHub.
func (s *Handlers) Sync(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	out := []model.RepoSync{}
	reader, ok := s.deps.Hub.(syncReader)
	if ok {
		for _, repo := range s.visibleRepos(r, false, org) {
			if st, found := reader.Sync(repo); found {
				st.Repo = repo
				out = append(out, st)
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
