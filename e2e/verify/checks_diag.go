package main

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var tokenShape = regexp.MustCompile(`(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}`)

const maskedValue = "mitoshi-e2e-secret"

func diagChecks() []check {
	var cs []check
	for _, dc := range diagCases {
		cs = append(cs, check{dc.id, dc.name, always, func(ctx context.Context, s *suite) (status, string) {
			return s.checkDiagCase(ctx, dc)
		}})
	}
	cs = append(cs,
		check{"D07", "diagnosis: gate failure points upstream", always, checkGate},
		check{"D08", "diagnosis: flaky retry", needFlag("-rerun after re-running the failed jobs", func(c config) bool { return c.rerun }), checkFlaky},
		check{"D09", "findings: FAIL001 to FAIL005", always, checkFailFindings},
		check{"D10", "diagnosis: cancelled by concurrency", needRun("-cancel-run", func(c config) int64 { return c.cancelRun }), checkConcurrency},
		check{"D11", "diagnosis: runner never picked the job up", needRun("-offline-run", func(c config) int64 { return c.offlineRun }), checkOffline},
	)
	return cs
}

func (s *suite) checkDiagCase(ctx context.Context, dc diagCase) (status, string) {
	v, err := s.mainView(ctx)
	if err != nil {
		return fail, err.Error()
	}
	j := v.job(dc.job)
	if j == nil {
		return fail, "no job " + dc.job
	}
	d, err := s.diag(ctx, s.cfg.run, s.cfg.attempt)
	if err != nil {
		return fail, err.Error()
	}
	var seen []string
	for _, f := range d.Failures {
		if !f.onJob(j.ID) {
			continue
		}
		seen = append(seen, f.Kind+"/"+f.Tool)
		if f.Kind != dc.kind || (dc.tool != "" && f.Tool != dc.tool) {
			continue
		}
		if strings.Contains(f.text(), strings.ToLower(dc.in)) {
			return pass, fmt.Sprintf("%s: %s", f.Kind, f.Title)
		}
	}
	return fail, fmt.Sprintf("no %s failure containing %q on %s; saw %v", dc.kind, dc.in, dc.job, seen)
}

func checkGate(ctx context.Context, s *suite) (status, string) {
	v, err := s.mainView(ctx)
	if err != nil {
		return fail, err.Error()
	}
	g := v.job("ci-ok")
	if g == nil {
		return fail, "no ci-ok job"
	}
	d, err := s.diag(ctx, s.cfg.run, s.cfg.attempt)
	if err != nil {
		return fail, err.Error()
	}
	for _, f := range d.Failures {
		if f.onJob(g.ID) && f.Kind == "gate" {
			if len(f.Upstream) < 3 {
				return fail, fmt.Sprintf("gate failure lists %d upstream failures, want at least 3", len(f.Upstream))
			}
			return pass, fmt.Sprintf("%s, %d upstream failures", f.Title, len(f.Upstream))
		}
	}
	return fail, "no failure of kind gate on ci-ok"
}

func checkFlaky(ctx context.Context, s *suite) (status, string) {
	v, err := s.mainView(ctx)
	if err != nil {
		return fail, err.Error()
	}
	j := v.job("flaky")
	if j == nil {
		return fail, "no flaky job"
	}
	d, err := s.diag(ctx, s.cfg.run, s.cfg.attempt)
	if err != nil {
		return fail, err.Error()
	}
	for _, f := range d.Failures {
		if f.onJob(j.ID) {
			if !f.Flaky {
				return fail, "failure of flaky is not marked flaky although attempt 2 passed"
			}
			if len(v.byDetector("FAIL007")) == 0 {
				return fail, "failure is marked flaky but there is no FAIL007 finding"
			}
			return pass, "marked flaky, FAIL007 raised"
		}
	}
	return fail, "no failure on the flaky job in attempt " + fmt.Sprint(s.cfg.attempt)
}

func checkFailFindings(ctx context.Context, s *suite) (status, string) {
	v, err := s.mainView(ctx)
	if err != nil {
		return fail, err.Error()
	}
	var missing []string
	for _, id := range []string{"FAIL001", "FAIL002", "FAIL003", "FAIL004", "FAIL005"} {
		if len(v.byDetector(id)) == 0 {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return fail, "no finding for " + strings.Join(missing, ", ")
	}
	return pass, "FAIL001 to FAIL005 present"
}

func checkConcurrency(ctx context.Context, s *suite) (status, string) {
	d, err := s.diag(ctx, s.cfg.cancelRun, 1)
	if err != nil {
		return fail, err.Error()
	}
	for _, f := range d.Failures {
		if f.Kind == "cancelled" && strings.Contains(f.text(), "concurrency") {
			return pass, f.Message
		}
	}
	return fail, fmt.Sprintf("%d failures, none cancelled by a concurrency group", len(d.Failures))
}

func checkOffline(ctx context.Context, s *suite) (status, string) {
	d, err := s.diag(ctx, s.cfg.offlineRun, 1)
	if err != nil {
		return fail, err.Error()
	}
	for _, i := range d.Delivery {
		if i.Kind == "runner_offline" || i.Kind == "queued_too_long" {
			v, err := s.view(ctx, s.cfg.offlineRun, 1)
			if err != nil {
				return fail, err.Error()
			}
			if len(v.byDetector("OPS002")) == 0 {
				return fail, i.Kind + " reported but no OPS002 finding"
			}
			return pass, fmt.Sprintf("%s (inferred %v), OPS002 raised", i.Kind, i.Inferred)
		}
	}
	return fail, "no runner_offline or queued_too_long issue; the job must have waited more than 10 minutes"
}

func graphAndLogChecks() []check {
	return []check{
		{"G01", "pipeline graph with needs", always, func(ctx context.Context, s *suite) (status, string) {
			var g graphDoc
			if err := s.t.getJSON(ctx, "/api/run/graph", s.runQuery(s.cfg.run, s.cfg.attempt), &g); err != nil {
				return fail, err.Error()
			}
			has := func(from, to string) bool {
				for _, e := range g.Edges {
					if strings.HasPrefix(e.From, from) && strings.HasPrefix(e.To, to) {
						return true
					}
				}
				return false
			}
			for _, e := range [][2]string{{"prepare", "shards"}, {"prepare", "burn"}, {"prepare", "go-test-fail"}, {"shards", "ci-ok"}, {"go-test-fail", "ci-ok"}} {
				if !has(e[0], e[1]) {
					return fail, fmt.Sprintf("no edge %s -> %s among %d edges", e[0], e[1], len(g.Edges))
				}
			}
			if len(g.Lanes) < 3 {
				return fail, fmt.Sprintf("%d lanes, want at least 3", len(g.Lanes))
			}
			return pass, fmt.Sprintf("%d nodes, %d edges, %d lanes", len(g.Nodes), len(g.Edges), len(g.Lanes))
		}},
		{"X01", "logs explorer: job, step and range", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			j, st, err := v.step("go-test-fail", "Unit tests")
			if err != nil {
				return fail, err.Error()
			}
			q := s.runQuery(s.cfg.run, s.cfg.attempt)
			q.Set("job", fmt.Sprint(j.ID))
			full, err := s.t.do(ctx, "/api/run/logs", q, nil)
			if err != nil {
				return fail, err.Error()
			}
			if full.status != http.StatusOK || !strings.HasPrefix(full.header.Get("Content-Type"), "text/plain") {
				return fail, fmt.Sprintf("job log: HTTP %d %s", full.status, full.header.Get("Content-Type"))
			}
			if !strings.Contains(string(full.body), "--- FAIL: TestE2EFail") {
				return fail, "job log lacks the failing test line"
			}
			q.Set("step", fmt.Sprint(st.Number))
			one, err := s.t.do(ctx, "/api/run/logs", q, nil)
			if err != nil {
				return fail, err.Error()
			}
			if one.status != http.StatusOK || len(one.body) == 0 || len(one.body) >= len(full.body) {
				return fail, fmt.Sprintf("step log: HTTP %d, %d bytes against %d for the job", one.status, len(one.body), len(full.body))
			}
			q.Del("step")
			part, err := s.t.do(ctx, "/api/run/logs", q, map[string]string{"Range": "bytes=0-99"})
			if err != nil {
				return fail, err.Error()
			}
			if part.status != http.StatusPartialContent || len(part.body) > 100 {
				return fail, fmt.Sprintf("range request: HTTP %d, %d bytes", part.status, len(part.body))
			}
			return pass, fmt.Sprintf("job %d bytes, step %d bytes, range 206 with %d bytes", len(full.body), len(one.body), len(part.body))
		}},
		{"X02", "logs explorer: masked secret stays masked", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			j := v.job("go-test-fail")
			if j == nil {
				return fail, "no go-test-fail job"
			}
			q := s.runQuery(s.cfg.run, s.cfg.attempt)
			q.Set("job", fmt.Sprint(j.ID))
			r, err := s.t.do(ctx, "/api/run/logs", q, nil)
			if err != nil {
				return fail, err.Error()
			}
			body := string(r.body)
			if strings.Contains(body, maskedValue) {
				return fail, "the masked value appears in the log"
			}
			if tokenShape.MatchString(body) {
				return fail, "a token-shaped string appears in the log"
			}
			if !strings.Contains(body, "value ***") {
				return fail, "the masked line `value ***` is missing, so the check proves nothing"
			}
			return pass, "value *** present, no secret, no token-shaped string"
		}},
		{"X03", "AI fix prompt", always, func(ctx context.Context, s *suite) (status, string) {
			q := s.runQuery(s.cfg.run, s.cfg.attempt)
			q.Set("format", "prompt")
			r, err := s.t.do(ctx, "/api/run/analysis", q, nil)
			if err != nil {
				return fail, err.Error()
			}
			text := string(r.body)
			switch {
			case r.status != http.StatusOK:
				return fail, fmt.Sprintf("HTTP %d %s", r.status, problemCode(r.body))
			case !strings.Contains(text, "TestE2EFail") || !strings.Contains(text, "lint-fail"):
				return fail, "prompt lacks the failing test or the failing job"
			case len(text) > 60000:
				return fail, fmt.Sprintf("prompt has %d characters, over the cap", len(text))
			case tokenShape.MatchString(text) || strings.Contains(text, maskedValue):
				return fail, "prompt contains a secret-shaped string"
			}
			q.Set("format", "md")
			md, err := s.t.do(ctx, "/api/run/analysis", q, nil)
			if err != nil || md.status != http.StatusOK || !strings.Contains(string(md.body), "PAR001") {
				return fail, "markdown export is missing or lacks PAR001"
			}
			return pass, fmt.Sprintf("prompt %d characters, markdown %d characters", len(text), len(md.body))
		}},
	}
}
