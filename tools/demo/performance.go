package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server"
)

const settings = `
cost:
  budget:
    monthly_usd: 300
    repos:
      versatile-sh/web-shop: 25
      versatile-sh/mobile-app: 120
delivery:
  versatile-sh/orders-api: "workflow:release"
  versatile-sh/mobile-app: "workflow:release"
`

func longHandler(w *world) (http.Handler, error) {
	cfg, err := config.Parse("demo.yml", []byte(settings), nil)
	if err != nil {
		return nil, err
	}
	l, branches := newLongWorld(w), &model.BranchBook{}
	for _, repo := range w.names() {
		branches.Set(repo, "main")
	}
	return server.New(server.Deps{
		Hub: l, Source: l, Samples: l, Workflows: l, Branches: branches, UI: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}, server.Options{Repos: w.names(), Actions: cfg, Scan: everyRun}).Handler(), nil
}

func (g *writer) performance(only string) {
	handler, err := longHandler(g.w)
	if g.fail(err); g.err != nil {
		return
	}
	p := &writer{w: g.w, dir: g.dir, names: g.names, handler: handler}
	for _, path := range []string{"cost/window", "trends/fleet", "delivery", "tuning", "tuning/runners"} {
		p.json(path+".json", p.get(path, "since", window))
		p.put(path+".csv", p.get(path, "since", window, "format", "csv"))
	}
	p.json("cost/month.json", p.get("cost/month"))
	for _, path := range []string{"queue", "queue/plan", "tuning/storage"} {
		p.json(path+".json", p.get(path, "since", window))
	}
	p.spending("all", "")
	for _, workflow := range g.w.workflows() {
		p.json("trends/fleet/all-"+workflow+".json", p.get("trends/fleet", "since", window, "workflow", workflow))
	}
	for _, r := range g.w.repos {
		if only == "" || only == r.spec.name {
			p.performanceOf(r)
		}
	}
	g.fail(p.err)
}

func (g *writer) performanceOf(r *simRepo) {
	over := []string{"since", window, "repo", r.full}
	for _, path := range []string{"tuning/storage", "trends/fleet", "queue", "queue/plan"} {
		g.json(path+"/"+r.spec.name+".json", g.get(path, over...))
	}
	g.deliveries(r, over)
	for _, workflow := range g.w.workflows() {
		g.json("trends/fleet/"+r.spec.name+"-"+workflow+".json", g.get("trends/fleet", append(slices.Clone(over), "workflow", workflow)...))
		g.whatIf(r, workflow)
	}
	g.spending(r.spec.name, r.full)
}

func (g *writer) spending(name, repo string) {
	for _, workflow := range append([]string{""}, g.w.workflows()...) {
		for _, ref := range []string{"", model.RefDefault, model.RefPR, model.RefOther} {
			if repo+workflow+ref == "" {
				continue
			}
			part := name + "-" + cmp.Or(workflow, "all") + "-" + cmp.Or(ref, "all") + ".json"
			of := []string{"repo", repo, "workflow", workflow, "ref", ref}
			g.json("cost/month/"+part, g.get("cost/month", of...))
			g.json("cost/window/"+part, g.get("cost/window", append(of, "since", window)...))
		}
	}
}

func (g *writer) deliveries(r *simRepo, over []string) {
	type deploys struct{ Kind, Name string }
	var told struct {
		Repositories []struct {
			Definition deploys
			Options    []deploys
		}
	}
	body := g.get("delivery", over...)
	g.json("delivery/"+r.spec.name+".json", body)
	if g.read(body, &told); g.err != nil || len(told.Repositories) != 1 {
		return
	}
	for _, o := range told.Repositories[0].Options {
		if o != told.Repositories[0].Definition {
			g.json("delivery/"+r.spec.name+"/"+o.Kind+"-"+o.Name+".json", g.get("delivery", append(slices.Clone(over), "deploy", o.Kind+":"+o.Name)...))
		}
	}
}

type tried struct {
	Edits       []string        `json:"edits"`
	After       json.RawMessage `json:"after"`
	Assumptions json.RawMessage `json:"assumptions"`
}

func (g *writer) whatIf(r *simRepo, workflow string) {
	ask := []string{"since", window, "repo", r.full, "workflow", workflow}
	base := g.get("tuning/whatif", ask...)
	var offered struct{ Ideas []struct{ Edits []string } }
	g.read(base, &offered)
	var sets [][]string
	for _, idea := range offered.Ideas {
		sets = append(sets, idea.Edits)
	}
	if r.spec.name == shopName {
		sets = append(sets, shopChanges()...)
	}
	seen := map[string]bool{}
	answers := []tried{}
	for _, edits := range sets {
		q := slices.Clone(ask)
		for _, e := range edits {
			q = append(q, "edit", e)
		}
		var one tried
		if g.read(g.get("tuning/whatif", q...), &one); g.err != nil {
			return
		}
		if key := strings.Join(one.Edits, " "); !seen[key] {
			seen[key] = true
			answers = append(answers, one)
		}
	}
	rows, err := json.Marshal(answers)
	g.fail(err)
	body := append(bytes.TrimSuffix(bytes.TrimSpace(base), []byte("}")), `,"recorded":`...)
	g.json("tuning/whatif/"+r.spec.name+"-"+workflow+".json", append(append(body, rows...), '}'))
}

func shopChanges() (out [][]string) {
	for _, machines := range []string{"", "shards:browser:2", "shards:browser:3", "shards:browser:4", "shards:browser:5"} {
		for _, runner := range []string{"", "runner:browser:linux-4-cores", "runner:browser:linux-8-cores"} {
			for _, sooner := range []string{"", "undep:browser:build"} {
				edits := slices.DeleteFunc([]string{machines, runner, sooner}, func(e string) bool { return e == "" })
				if len(edits) > 0 {
					out = append(out, edits)
				}
			}
		}
	}
	return append(out, []string{"undep:build:install"}, []string{"drop:browser:Install%20the%20browser"})
}
