package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/delivery"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const maxDeployNames = 100

func (s *Handlers) deployNames(w http.ResponseWriter, r *http.Request, one bool) (map[string]delivery.Definition, bool) {
	q := r.URL.Query()
	out := map[string]delivery.Definition{}
	if len(q["deploy"]) > maxDeployNames {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "deploy can be given at most "+strconv.Itoa(maxDeployNames)+" times")
		return nil, false
	}
	for _, text := range q["deploy"] {
		repo := q.Get("repo")
		if !one {
			var ok bool
			if repo, text, ok = strings.Cut(text, "="); !ok || !httpx.ValidRepo(repo) {
				httpx.WriteProblem(w, r, http.StatusBadRequest, "deploy must be owner/name=kind:name when no repo is given")
				return nil, false
			}
		}
		if text == "" {
			continue
		}
		d, ok := delivery.ParseDefinition(text)
		if !ok {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "deploy must be environment:NAME, workflow:NAME or branch:NAME")
			return nil, false
		}
		out[repo] = d
	}
	return out, true
}

// Delivery serves how often the repositories of the caller deploy, how long a change takes to get there, how often a deploy fails and how long it takes to recover.
// What a deploy is comes from the request, else the configuration, else the GitHub deployments; format=csv exports the figures, or with repo the deploys and with table=changes the changes.
func (s *Handlers) Delivery(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, true)
	if !ok {
		return
	}
	one := r.URL.Query().Get("repo") != ""
	named, ok := s.deployNames(w, r, one)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	previous := ask.since.Add(-ask.until.Sub(ask.since))
	for _, repo := range ask.repos[:min(len(ask.repos), historyRepos)] {
		s.tuning.facts.start(ctx, repo, dayFloor(previous))
	}
	p := s.past(ctx, ask.repos, previous)
	facts := s.tuning.facts.gather(ctx, p.repos, dayFloor(previous))
	var reports []delivery.Report
	for _, repo := range p.repos {
		f, ok := facts[repo]
		if !ok || f.err != nil {
			continue
		}
		def, given := named[repo]
		if !given {
			def, _ = s.opt.Actions.DeliveryFor(repo)
		}
		reports = append(reports, delivery.Build(delivery.Input{Repo: repo, Facts: f.val, Runs: p.of[repo].RunHistory, Definition: def, Since: ask.since, Until: ask.until}))
	}
	out := delivery.FleetOf(reports, ask.since, ask.until)
	out.Reads, out.PullReads = p.state, stateOf(p.repos, facts, factsWhat, factsNeeds)
	if ask.csv {
		s.deliveryCSV(w, r, one, out)
		return
	}
	if !one {
		for i := range out.Repositories {
			out.Repositories[i] = out.Repositories[i].Brief()
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) deliveryCSV(w http.ResponseWriter, r *http.Request, one bool, out delivery.Fleet) {
	switch {
	case !one || len(out.Repositories) == 0:
		writeCSV(w, "ci-delivery", deliveryFigureCSV, out.Repositories)
	case r.URL.Query().Get("table") == "changes":
		writeCSV(w, "ci-changes-deployed", deliveryChangeCSV, out.Repositories[0].Changes)
	default:
		writeCSV(w, "ci-deploys", deliveryDeployCSV, out.Repositories[0].Deploys)
	}
}

var deliveryFigureCSV = []csvColumn[delivery.Report]{
	{"repo", func(r delivery.Report) string { return r.Repo }},
	{"deploy", func(r delivery.Report) string { return r.Definition.String() }},
	{"reason", func(r delivery.Report) string { return r.Reason }},
	{"deploys", func(r delivery.Report) string { return strconv.Itoa(r.Now.Deploys) }},
	{"deploys_per_day", func(r delivery.Report) string { return csvKnown(r.Now.PerDay) }},
	{"changes", func(r delivery.Report) string { return strconv.Itoa(r.Now.Changes) }},
	{"lead_p50_s", func(r delivery.Report) string { return csvKnown(r.Now.LeadP50S) }},
	{"lead_p90_s", func(r delivery.Report) string { return csvKnown(r.Now.LeadP90S) }},
	{"failures", func(r delivery.Report) string { return strconv.Itoa(r.Now.Failures) }},
	{"failure_pct", func(r delivery.Report) string { return csvKnown(r.Now.FailurePct) }},
	{"restore_p50_s", func(r delivery.Report) string { return csvKnown(r.Now.RestoreP50S) }},
	{"not_restored", func(r delivery.Report) string { return strconv.Itoa(r.Now.Unrestored) }},
}

var deliveryDeployCSV = []csvColumn[delivery.Deploy]{
	{"id", func(d delivery.Deploy) string { return d.ID }},
	{"at", func(d delivery.Deploy) string { return csvTime(d.At) }},
	{"done_at", func(d delivery.Deploy) string { return csvTime(d.DoneAt) }},
	{"outcome", func(d delivery.Deploy) string { return d.Outcome }},
	{"sha", func(d delivery.Deploy) string { return d.SHA }},
	{"ref", func(d delivery.Deploy) string { return d.Ref }},
	{"changes", func(d delivery.Deploy) string { return strconv.Itoa(d.Changes) }},
	{"restore_s", func(d delivery.Deploy) string { return csvKnown(d.RestoreS) }},
	{"url", func(d delivery.Deploy) string { return d.URL }},
}

var deliveryChangeCSV = []csvColumn[delivery.Change]{
	{"number", func(c delivery.Change) string { return strconv.Itoa(c.Number) }},
	{"title", func(c delivery.Change) string { return c.Title }},
	{"author", func(c delivery.Change) string { return c.Author }},
	{"started_at", func(c delivery.Change) string { return csvTime(c.StartedAt) }},
	{"merged_at", func(c delivery.Change) string { return csvTime(c.MergedAt) }},
	{"deployed_at", func(c delivery.Change) string { return csvTime(c.DeployAt) }},
	{"deploy", func(c delivery.Change) string { return c.Deploy }},
	{"lead_s", func(c delivery.Change) string { return csvSeconds(c.LeadS) }},
	{"merge_s", func(c delivery.Change) string { return csvSeconds(c.MergeS) }},
	{"url", func(c delivery.Change) string { return c.URL }},
}
