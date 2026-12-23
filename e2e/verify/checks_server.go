package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type sinkEvent struct {
	Path        string `json:"path"`
	SignatureOK bool   `json:"signature_ok"`
	Event       string `json:"event"`
	Schema      string `json:"schema"`
	Text        string `json:"text"`
	Delivery    string `json:"delivery"`
}

func serverChecks() []check {
	return []check{
		{"A01", "runs list row", always, func(ctx context.Context, s *suite) (status, string) {
			var rows []runSummary
			q := url.Values{"repo": {s.cfg.repo}, "workflow": {s.cfg.workflow}, "limit": {"100"}}
			if err := s.t.getJSON(ctx, "/api/runs", q, &rows); err != nil {
				return fail, err.Error()
			}
			for _, r := range rows {
				if r.ID != s.cfg.run {
					continue
				}
				if r.Status != "completed" || r.JobsTotal < len(wantJobs) || r.Findings < 5 || r.TopSeverity == "" {
					return fail, fmt.Sprintf("status %s, jobs %d, findings %d, top severity %q", r.Status, r.JobsTotal, r.Findings, r.TopSeverity)
				}
				return pass, fmt.Sprintf("%d jobs, %d findings, top severity %s", r.JobsTotal, r.Findings, r.TopSeverity)
			}
			return fail, fmt.Sprintf("run %d is not among the %d rows", s.cfg.run, len(rows))
		}},
		{"A02", "trends carry the step durations", always, func(ctx context.Context, s *suite) (status, string) {
			var pts []trendPoint
			q := url.Values{"repo": {s.cfg.repo}, "workflow": {s.cfg.workflow}, "limit": {"100"}}
			if err := s.t.getJSON(ctx, "/api/trends", q, &pts); err != nil {
				return fail, err.Error()
			}
			for _, p := range pts {
				if p.RunID == s.cfg.run {
					if d := p.Steps["shards (1)/Run shard 1"]; d < 15 {
						return fail, fmt.Sprintf("Run shard 1 lasts %.0fs in the trend, want about 20s", d)
					}
					return pass, fmt.Sprintf("%d runs in the trend, %d steps for this run", len(pts), len(p.Steps))
				}
			}
			return fail, fmt.Sprintf("run %d is not among the %d trend points", s.cfg.run, len(pts))
		}},
		{"A03", "overview card", always, func(ctx context.Context, s *suite) (status, string) {
			var o overviewDoc
			if err := s.t.getJSON(ctx, "/api/overview", nil, &o); err != nil {
				return fail, err.Error()
			}
			for _, c := range o.Repos {
				if c.Repo == s.cfg.repo {
					if c.LastRun == nil {
						return fail, "card has no last run"
					}
					return pass, fmt.Sprintf("health %s, last run %d, waiting time p50 %.0fs", c.Health, c.LastRun.ID, o.Summary.QueueP50S)
				}
			}
			return fail, "no card for " + s.cfg.repo
		}},
		{"P01", "pull request with checks counts", needFlag("-pr", func(c config) bool { return c.pr > 0 }), func(ctx context.Context, s *suite) (status, string) {
			q := url.Values{"repo": {s.cfg.repo}, "number": {strconv.Itoa(s.cfg.pr)}}
			var d prDetail
			if err := s.t.getJSON(ctx, "/api/pr", q, &d); err != nil {
				return fail, err.Error()
			}
			r := d.PR.Checks
			if r.Total < len(wantJobs)-2 || r.Failure < 1 || r.Success < 1 || r.State != "failure" || len(d.Checks) == 0 {
				return fail, fmt.Sprintf("total %d, success %d, failure %d, state %q, check rows %d", r.Total, r.Success, r.Failure, r.State, len(d.Checks))
			}
			var list []prSummary
			lq := url.Values{"repo": {s.cfg.repo}, "state": {"all"}, "limit": {"100"}}
			if err := s.t.getJSON(ctx, "/api/prs", lq, &list); err != nil {
				return fail, err.Error()
			}
			for _, p := range list {
				if p.Number == s.cfg.pr && p.Checks.Total == r.Total {
					return pass, fmt.Sprintf("%d checks: %d success, %d failure, state %s", r.Total, r.Success, r.Failure, r.State)
				}
			}
			return fail, "the list row of the pull request is missing or disagrees with its detail"
		}},
		{"W01", "webhook counters moved after the replay", always, func(ctx context.Context, s *suite) (status, string) {
			r, err := s.srv.do(ctx, "/metrics", nil, nil)
			if err != nil {
				return fail, err.Error()
			}
			if r.status != 200 {
				return fail, fmt.Sprintf("/metrics answered HTTP %d: point -server at the team server", r.status)
			}
			got := map[string]float64{}
			for _, k := range []string{"accepted", "bad_signature", "duplicate"} {
				got[k] = metricValue(string(r.body), "mitoshi_webhook_deliveries_total", "result", k)
			}
			if got["accepted"] < 2 || got["bad_signature"] < 1 || got["duplicate"] < 1 {
				return skip, fmt.Sprintf("counters %v: run e2e/webhook-replay first", got)
			}
			return pass, fmt.Sprintf("accepted %.0f, bad_signature %.0f, duplicate %.0f", got["accepted"], got["bad_signature"], got["duplicate"])
		}},
		{"K01", "sinks delivered a signed failure event", needFlag("-sink", func(c config) bool { return c.sink != "" }), checkSinks},
		{"C01", "config API: features and masked sinks", always, func(ctx context.Context, s *suite) (status, string) {
			var c configDoc
			if err := s.t.getJSON(ctx, "/api/config", nil, &c); err != nil {
				return fail, err.Error()
			}
			for _, f := range []string{"prs", "logs", "diagnosis", "graph"} {
				if !c.Features[f] {
					return fail, "feature " + f + " is off"
				}
			}
			if !s.cfg.withConfig {
				return pass, fmt.Sprintf("mode %s, all features on, %d sinks", c.Mode, len(c.Sinks))
			}
			if len(c.Sinks) != 3 {
				return fail, fmt.Sprintf("%d sinks, want 3 from e2e/config/mitoshi.e2e.yaml", len(c.Sinks))
			}
			for _, k := range c.Sinks {
				if k.Target != "127.0.0.1" || !k.Enabled {
					return fail, fmt.Sprintf("sink %s: target %q enabled %v, want the host 127.0.0.1 only", k.ID, k.Target, k.Enabled)
				}
			}
			return pass, "3 sinks, hosts only, no path or secret"
		}},
		{"C02", "config rules, thresholds and external detector", needFlag("-config", func(c config) bool { return c.withConfig }), func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			rule := v.byDetector("ORG001")
			if len(rule) == 0 || rule[0].Source != "rule" {
				return fail, "no ORG001 finding with source rule (rule on the Disk write step)"
			}
			ext := v.byDetector("EXT:e2e")
			if len(ext) == 0 || ext[0].Source != "external" {
				return fail, "no EXT:e2e finding with source external"
			}
			for _, f := range v.byDetector("REL003") {
				if strings.Contains(f.Target, "shards") {
					return pass, "ORG001 (rule), EXT:e2e (external) and REL003 (lowered threshold) fired"
				}
			}
			return fail, "no REL003 on a shard job: the lowered timeout ratio did not apply"
		}},
	}
}

func checkSinks(ctx context.Context, s *suite) (status, string) {
	r, err := s.srv.doURL(ctx, strings.TrimRight(s.cfg.sink, "/")+"/events")
	if err != nil {
		return fail, err.Error()
	}
	var evs []sinkEvent
	if err := json.Unmarshal(r, &evs); err != nil {
		return fail, "receiver answered invalid JSON: " + err.Error()
	}
	var hook, slack, generic int
	seen := map[string]bool{}
	for _, e := range evs {
		switch e.Path {
		case "/hook":
			if !e.SignatureOK {
				return fail, "a webhook delivery had a bad signature"
			}
			if e.Schema != "mitoshi/notify/1" {
				return fail, "webhook schema is " + e.Schema
			}
			if e.Delivery == "" {
				return fail, "webhook delivery has no X-Versatile-Delivery"
			}
			hook++
		case "/slack":
			if e.Text == "" {
				return fail, "slack delivery has no text"
			}
			slack++
		case "/generic":
			generic++
		}
		if e.Delivery != "" {
			if seen[e.Delivery+e.Path] {
				return fail, "delivery " + e.Delivery + " was received twice on " + e.Path
			}
			seen[e.Delivery+e.Path] = true
		}
	}
	if hook == 0 || slack == 0 || generic == 0 {
		return fail, fmt.Sprintf("hook %d, slack %d, generic %d deliveries; start serve before the run so it notifies on completion", hook, slack, generic)
	}
	return pass, fmt.Sprintf("hook %d (signed), slack %d, generic %d", hook, slack, generic)
}

func metricValue(body, name, label, value string) float64 {
	want := fmt.Sprintf("%s{%s=%q}", name, label, value)
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		rest, ok := strings.CutPrefix(sc.Text(), want+" ")
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
		if err == nil {
			return v
		}
	}
	return 0
}
