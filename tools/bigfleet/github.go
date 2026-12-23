package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	account    = "robin-acme"
	perHour    = 5000
	listedMost = 1000
)

type standIn struct {
	c       *company
	now     func() time.Time
	latency time.Duration

	mu    sync.Mutex
	asked map[string]int
	spent int
	hour  time.Time
}

func newStandIn(c *company, now func() time.Time, latency time.Duration) *standIn {
	return &standIn{c: c, now: now, latency: latency, asked: map[string]int{}}
}

func (s *standIn) handler() http.Handler {
	mux := http.NewServeMux()
	on := func(pattern string, answer func(w http.ResponseWriter, r *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			s.count(pattern)
			time.Sleep(s.latency)
			answer(w, r)
		})
	}
	ofRepo := func(pattern string, answer func(w http.ResponseWriter, r *http.Request, of *repo)) {
		on(pattern, func(w http.ResponseWriter, r *http.Request) {
			of := s.c.byName[strings.ToLower(r.PathValue("owner")+"/"+r.PathValue("name"))]
			if of == nil {
				s.missing(w)
				return
			}
			answer(w, r, of)
		})
	}
	on("GET /rate_limit", s.rateLimit)
	on("GET /user", func(w http.ResponseWriter, r *http.Request) { s.write(w, r, map[string]any{"login": account}) })
	on("GET /user/repos", func(w http.ResponseWriter, r *http.Request) { s.repositories(w, r, false) })
	on("GET /installation/repositories", func(w http.ResponseWriter, r *http.Request) { s.repositories(w, r, true) })
	on("POST /graphql", s.graphQL)
	ofRepo("GET /repos/{owner}/{name}", func(w http.ResponseWriter, r *http.Request, of *repo) { s.write(w, r, s.repoDoc(of, true)) })
	ofRepo("GET /repos/{owner}/{name}/pulls", s.pullList)
	ofRepo("GET /repos/{owner}/{name}/actions/workflows", func(w http.ResponseWriter, r *http.Request, of *repo) {
		s.write(w, r, map[string]any{"total_count": len(of.flows), "workflows": []any{}})
	})
	ofRepo("GET /repos/{owner}/{name}/actions/runs", s.runList)
	ofRepo("GET /repos/{owner}/{name}/actions/workflows/{file}/runs", s.runList)
	ofRepo("GET /repos/{owner}/{name}/actions/runs/{id}", s.one(func(of *repo, x run) any { return s.runDoc(of, x) }))
	ofRepo("GET /repos/{owner}/{name}/actions/runs/{id}/attempts/{n}", s.one(func(of *repo, x run) any { return s.runDoc(of, x) }))
	ofRepo("GET /repos/{owner}/{name}/actions/runs/{id}/jobs", s.one(s.jobsDoc))
	ofRepo("GET /repos/{owner}/{name}/actions/runs/{id}/attempts/{n}/jobs", s.one(s.jobsDoc))
	ofRepo("GET /repos/{owner}/{name}/actions/jobs/{job}/logs", s.log)
	mux.HandleFunc("GET /_asked", s.tell)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.count(r.Method + " other")
		s.missing(w)
	})
	return mux
}

func (s *standIn) count(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked[what]++
}

func (s *standIn) tell(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	asked := maps.Clone(s.asked)
	if r.URL.Query().Has("reset") {
		clear(s.asked)
	}
	s.mu.Unlock()
	total := 0
	for _, n := range asked {
		total += n
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"total": total, "by": asked})
}

func (s *standIn) limits(w http.ResponseWriter, cost int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if hour := s.now().Truncate(time.Hour); !hour.Equal(s.hour) {
		s.hour, s.spent = hour, 0
	}
	s.spent = min(s.spent+cost, perHour)
	h := w.Header()
	h.Set("X-RateLimit-Limit", strconv.Itoa(perHour))
	h.Set("X-RateLimit-Remaining", strconv.Itoa(max(perHour-s.spent, 1)))
	h.Set("X-RateLimit-Used", strconv.Itoa(s.spent))
	h.Set("X-RateLimit-Reset", strconv.FormatInt(s.hour.Add(time.Hour).Unix(), 10))
	h.Set("X-RateLimit-Resource", "core")
	h.Set("X-OAuth-Scopes", "repo, read:org, workflow")
}

func (s *standIn) missing(w http.ResponseWriter) {
	s.limits(w, 1)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"message":"Not Found","status":"404"}`))
}

func (s *standIn) write(w http.ResponseWriter, r *http.Request, doc any) {
	body, err := json.Marshal(doc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		s.limits(w, 0)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	s.limits(w, 1)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (s *standIn) rateLimit(w http.ResponseWriter, _ *http.Request) {
	s.limits(w, 0)
	s.mu.Lock()
	core := map[string]any{"limit": perHour, "remaining": perHour - s.spent, "reset": s.hour.Add(time.Hour).Unix()}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"resources": map[string]any{"core": core}})
}

func pageOf(r *http.Request, usual int) (page, size int) {
	q := r.URL.Query()
	page, _ = strconv.Atoi(q.Get("page"))
	size, _ = strconv.Atoi(q.Get("per_page"))
	return max(page, 1), min(cmp.Or(size, usual), 100)
}

func slice[T any](w http.ResponseWriter, r *http.Request, all []T, usual int) []T {
	page, size := pageOf(r, usual)
	from := min((page-1)*size, len(all))
	to := min(from+size, len(all))
	if to < len(all) {
		next := url.URL{Scheme: "http", Host: r.Host, Path: r.URL.Path}
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(page+1))
		next.RawQuery = q.Encode()
		w.Header().Set("Link", "<"+next.String()+`>; rel="next"`)
	}
	return all[from:to]
}

func (s *standIn) repoDoc(r *repo, properties bool) map[string]any {
	topics := []string{r.language}
	doc := map[string]any{
		"id": 700_000_000 + r.index, "name": r.name, "full_name": r.full(), "private": r.private, "visibility": map[bool]string{true: "private", false: "public"}[r.private],
		"archived": false, "disabled": false, "default_branch": r.branch, "pushed_at": r.pushedAt(s.now()).Format(time.RFC3339),
		"html_url": "https://github.com/" + r.full(), "owner": map[string]any{"login": r.org},
		"permissions": map[string]bool{"admin": false, "maintain": false, "push": true, "triage": true, "pull": true},
	}
	owned := map[string]string{}
	if r.team != "" {
		topics = append(topics, "team-"+r.team)
		owned["team"] = r.team
	}
	doc["topics"] = topics
	if properties {
		doc["custom_properties"] = owned
	}
	return doc
}

func (s *standIn) repositories(w http.ResponseWriter, r *http.Request, installed bool) {
	all := s.c.byPush(s.now())
	if installed {
		all = s.c.repos
	}
	docs := []any{}
	for _, of := range slice(w, r, all, 30) {
		docs = append(docs, s.repoDoc(of, installed))
	}
	if installed {
		s.write(w, r, map[string]any{"total_count": len(all), "repositories": docs})
		return
	}
	s.write(w, r, docs)
}

func (s *standIn) runDoc(of *repo, x run) map[string]any {
	now := s.now()
	status, end := of.statusOf(x, now)
	updated := x.start.Add(x.queue + of.took(x))
	if status != model.StatusCompleted {
		updated = now.Truncate(5 * time.Second)
	}
	var conclusion any
	if end != "" {
		conclusion = end
	}
	f := of.flows[x.flow]
	return map[string]any{
		"id": x.id, "name": f.name, "head_branch": x.branch, "head_sha": of.sha(x.push), "path": ".github/workflows/" + f.file,
		"display_title": x.title, "event": x.event, "status": status, "conclusion": conclusion, "workflow_id": 9_000_000 + of.index*8 + x.flow,
		"html_url": fmt.Sprintf("https://github.com/%s/actions/runs/%d", of.full(), x.id), "created_at": x.start, "updated_at": updated,
		"run_started_at": x.start, "run_attempt": x.attempt, "run_number": x.number,
		"actor": map[string]any{"login": x.actor}, "repository": map[string]any{"full_name": of.full()},
	}
}

func (s *standIn) runList(w http.ResponseWriter, r *http.Request, of *repo) {
	q, now := r.URL.Query(), s.now()
	since, _ := time.Parse(time.RFC3339, strings.TrimPrefix(q.Get("created"), ">="))
	file := r.PathValue("file")
	known := of.known(now)
	var found []run
	for i := len(known) - 1; i >= 0; i-- {
		x := known[i]
		status, end := of.statusOf(x, now)
		want := q.Get("status")
		switch {
		case x.start.Before(since):
			continue
		case file != "" && of.flows[x.flow].file != file:
			continue
		case q.Get("branch") != "" && x.branch != q.Get("branch"):
			continue
		case want != "" && want != string(status) && want != string(end):
			continue
		}
		found = append(found, x)
	}
	docs := []any{}
	total := len(found)
	for _, x := range slice(w, r, found[:min(total, listedMost)], 30) {
		docs = append(docs, s.runDoc(of, x))
	}
	s.write(w, r, map[string]any{"total_count": total, "workflow_runs": docs})
}

func (s *standIn) one(doc func(of *repo, x run) any) func(w http.ResponseWriter, r *http.Request, of *repo) {
	return func(w http.ResponseWriter, r *http.Request, of *repo) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		x, ok := of.find(id, s.now())
		if !ok {
			s.missing(w)
			return
		}
		n, _ := strconv.Atoi(r.PathValue("n"))
		s.write(w, r, doc(of, of.attemptOf(x, n)))
	}
}

func (r *repo) find(id int64, now time.Time) (run, bool) {
	known := r.known(now)
	i := slices.IndexFunc(known, func(x run) bool { return x.id == id })
	if i < 0 {
		return run{}, false
	}
	return known[i], true
}

func (s *standIn) jobsDoc(of *repo, x run) any {
	jobs := of.jobsOf(x, s.now())
	docs := make([]any, len(jobs))
	for i, j := range jobs {
		steps := make([]any, len(j.Steps))
		for n, st := range j.Steps {
			steps[n] = map[string]any{"number": st.Number, "name": st.Name, "status": st.Status, "conclusion": orNull(st.Conclusion), "started_at": st.StartedAt, "completed_at": st.CompletedAt}
		}
		docs[i] = map[string]any{
			"id": j.ID, "run_id": x.id, "run_attempt": x.attempt, "head_sha": of.sha(x.push), "name": j.Name, "status": j.Status, "conclusion": orNull(j.Conclusion), "labels": j.Labels,
			"runner_name": j.RunnerName, "runner_group_name": j.RunnerGroup, "created_at": j.CreatedAt, "started_at": j.StartedAt, "completed_at": j.CompletedAt,
			"html_url": j.URL, "steps": steps,
		}
	}
	return map[string]any{"total_count": len(docs), "jobs": docs}
}

func orNull(c model.Conclusion) any {
	if c == "" {
		return nil
	}
	return c
}

func (s *standIn) log(w http.ResponseWriter, r *http.Request, of *repo) {
	id, _ := strconv.ParseInt(r.PathValue("job"), 10, 64)
	now := s.now()
	x, ok := of.find(id/jobSlots, now)
	if !ok {
		s.missing(w)
		return
	}
	for _, j := range of.jobsOf(x, now) {
		if text := of.logOf(x, j, now); j.ID == id && text != "" {
			s.limits(w, 1)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(text))
			return
		}
	}
	s.missing(w)
}

func (s *standIn) pullList(w http.ResponseWriter, r *http.Request, of *repo) {
	docs := []any{}
	for _, ch := range slice(w, r, of.pulls(s.now(), r.URL.Query().Get("state") != "closed"), 30) {
		docs = append(docs, s.pullDoc(of, ch, false))
	}
	s.write(w, r, docs)
}

func (s *standIn) pullDoc(of *repo, ch change, graph bool) map[string]any {
	now := s.now()
	state, updated := "open", ch.opened
	var merged *time.Time
	if !ch.closed.IsZero() && !ch.closed.After(now) {
		state, updated = "closed", ch.closed
		if ch.merged {
			merged = &ch.closed
		}
	}
	link := fmt.Sprintf("https://github.com/%s/pull/%d", of.full(), ch.number)
	if !graph {
		return map[string]any{
			"number": ch.number, "title": ch.title, "state": state, "draft": ch.number%11 == 0, "merged_at": merged, "html_url": link, "updated_at": updated,
			"user": map[string]any{"login": ch.actor}, "head": map[string]any{"ref": ch.branch, "sha": of.sha(ch.push), "repo": map[string]any{"full_name": of.full()}}, "base": map[string]any{"ref": of.branch},
		}
	}
	big := strings.ToUpper(state)
	if merged != nil {
		big = "MERGED"
	}
	checks := []any{}
	for _, x := range of.known(now) {
		if x.push != ch.push || x.event != "pull_request" {
			continue
		}
		for _, j := range of.jobsOf(x, now) {
			checks = append(checks, map[string]any{
				"__typename": "CheckRun", "databaseId": j.ID, "name": j.Name, "status": strings.ToUpper(string(j.Status)), "conclusion": strings.ToUpper(string(j.Conclusion)),
				"startedAt": j.StartedAt, "completedAt": j.CompletedAt, "detailsUrl": j.URL, "permalink": j.URL,
				"checkSuite": map[string]any{"app": map[string]any{"name": "GitHub Actions", "slug": "github-actions"}}, "annotations": map[string]any{"totalCount": 0},
			})
		}
	}
	rollup := map[string]any{"contexts": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": checks}}
	return map[string]any{
		"number": ch.number, "title": ch.title, "state": big, "isDraft": ch.number%11 == 0, "mergedAt": merged, "url": link, "updatedAt": updated,
		"author": map[string]any{"login": ch.actor}, "headRefName": ch.branch, "headRefOid": of.sha(ch.push), "baseRefName": of.branch,
		"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"statusCheckRollup": rollup}}}},
	}
}

func (s *standIn) graphQL(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	text := func(name string) string { v, _ := ask.Variables[name].(string); return v }
	find := func(suffix string) *repo { return s.c.byName[strings.ToLower(text("o"+suffix)+"/"+text("n"+suffix))] }
	now := s.now()
	data := map[string]any{"rateLimit": map[string]any{"cost": 1, "remaining": perHour, "resetAt": now.Add(time.Hour)}}
	total := func(n int) map[string]any { return map[string]any{"totalCount": n} }
	switch {
	case strings.Contains(ask.Query, "open: pullRequests"):
		if of := find(""); of != nil {
			open, closed := len(of.pulls(now, true)), len(of.pulls(now, false))
			data["repository"] = map[string]any{"open": total(open), "closed": total(closed), "all": total(open + closed)}
		}
	case strings.Contains(ask.Query, "pullRequests(states: OPEN) { totalCount }"):
		if of := find(""); of != nil {
			data["repository"] = map[string]any{"pullRequests": total(len(of.pulls(now, true)))}
		}
	case strings.Contains(ask.Query, "...prs"):
		s.pullBatch(ask.Variables, find, data)
	default:
		s.write(w, r, map[string]any{"errors": []any{map[string]any{"message": "the stand-in does not know this question"}}})
		return
	}
	s.write(w, r, map[string]any{"data": data})
}

func (s *standIn) pullBatch(vars map[string]any, find func(suffix string) *repo, data map[string]any) {
	limit, _ := vars["limit"].(float64)
	after, _ := vars["after"].(string)
	from, _ := strconv.Atoi(after)
	states, _ := vars["states"].([]any)
	for i := 0; ; i++ {
		suffix := strconv.Itoa(i)
		if _, more := vars["o"+suffix]; !more {
			return
		}
		of := find(suffix)
		if of == nil {
			data["r"+suffix] = nil
			continue
		}
		var all []change
		if slices.Contains(states, any("OPEN")) {
			all = append(all, of.pulls(s.now(), true)...)
		}
		if slices.Contains(states, any("CLOSED")) {
			all = append(all, of.pulls(s.now(), false)...)
		}
		begin := min(from, len(all))
		end := min(begin+int(limit), len(all))
		nodes := []any{}
		for _, ch := range all[begin:end] {
			nodes = append(nodes, s.pullDoc(of, ch, true))
		}
		data["r"+suffix] = map[string]any{"pullRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": end < len(all), "endCursor": strconv.Itoa(end)}, "nodes": nodes}}
	}
}
