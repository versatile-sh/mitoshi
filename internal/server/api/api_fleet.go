package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/fleet/figures"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	fleetRows     = 100
	fleetRowsMost = 1000
	optionsShown  = 100
	optionsMost   = 1000
	picksMost     = 300
)

type fleetAsk struct {
	lists []figures.List
	ask   figures.Ask
}

func picksOf(w http.ResponseWriter, r *http.Request, name string) ([]string, bool) {
	picks := slices.DeleteFunc(r.URL.Query()[name], func(v string) bool { return v == "" })
	if len(picks) > picksMost {
		httpx.WriteProblemCode(w, r, http.StatusBadRequest, model.CodeTooManyValues, fmt.Sprintf("a filter takes at most %d values and %s has %d", picksMost, name, len(picks)))
		return nil, false
	}
	slices.Sort(picks)
	return picks, true
}

func pickedOf(repos, picked []string) []string {
	if len(picked) == 0 {
		return repos
	}
	wanted := make(map[string]struct{}, len(picked))
	for _, one := range picked {
		wanted[strings.ToLower(one)] = struct{}{}
	}
	return slices.DeleteFunc(slices.Clone(repos), func(repo string) bool {
		_, ok := wanted[strings.ToLower(repo)]
		return !ok
	})
}

func (s *Handlers) fleetRepos(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	if !s.requireLinked(w, r) {
		return nil, false
	}
	org, ok := orgParam(w, r)
	if !ok {
		return nil, false
	}
	picked, ok := picksOf(w, r, "repo")
	if !ok {
		return nil, false
	}
	repos := s.readableOf(r, pickedOf(s.candidates(r, org), picked), true)
	s.listed(r.Context(), w, repos...)
	return repos, true
}

func (s *Handlers) fleetAsked(w http.ResponseWriter, r *http.Request) (a fleetAsk, ok bool) {
	q := r.URL.Query()
	a.ask.Search, a.ask.Status = q.Get("q"), q.Get("status")
	if a.ask.Status != "" && !slices.Contains([]string{figures.Running, figures.Failed, figures.Passed}, a.ask.Status) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "status must be running, failed or success")
		return a, false
	}
	pick := func(into *[]string, name string) (ok bool) {
		*into, ok = picksOf(w, r, name)
		return ok
	}
	if !pick(&a.ask.Workflows, "workflow") || !pick(&a.ask.Branches, "branch") || !pick(&a.ask.Events, "event") || !pick(&a.ask.Actors, "actor") || !pick(&a.ask.Refs, "ref") {
		return a, false
	}
	if slices.ContainsFunc(a.ask.Refs, func(ref string) bool { return !model.ValidRefClass(ref) }) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return a, false
	}
	if a.ask.Since, a.ask.Until, ok = timeRange(w, r, s.now()); !ok {
		return a, false
	}
	repos, ok := s.fleetRepos(w, r)
	if ok {
		a.lists = s.lend(r.Context(), repos)
	}
	return a, ok
}

// FleetRuns serves the beginning of the list of runs over every repository the caller may read, with how many the whole list has.
func (s *Handlers) FleetRuns(w http.ResponseWriter, r *http.Request) {
	most, ok := httpx.IntParam(r, "limit", fleetRows, 1, fleetRowsMost)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "limit must be a number")
		return
	}
	if a, ok := s.fleetAsked(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, figures.PageOf(a.lists, a.ask, most))
	}
}

// FleetOptions serves what each filter over the runs of every repository the caller may read can be set to.
func (s *Handlers) FleetOptions(w http.ResponseWriter, r *http.Request) {
	most, ok := httpx.IntParam(r, "limit", optionsShown, 1, optionsMost)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "limit must be a number")
		return
	}
	if repos, ok := s.fleetRepos(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, figures.FiltersOf(s.lend(r.Context(), repos), r.URL.Query().Get("q"), most))
	}
}
