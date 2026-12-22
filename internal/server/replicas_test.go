package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/support"
)

func TestTwoReplicas(t *testing.T) {
	c := newCluster(t)
	c.github.set(1, "completed", "success")
	both := c.start("a", "b")
	a, b := both[0], both[1]
	alice := c.signIn(t, "alice", a, b)

	var lead, follow *replica
	roles := func(first, second *replica) bool {
		switch x, y := alice.leads(first, leader.Poller), alice.leads(second, leader.Poller); {
		case x && !y:
			lead, follow = first, second
		case y && !x:
			lead, follow = second, first
		default:
			return false
		}
		return true
	}
	soon(t, "one replica leads", func() bool { return roles(a, b) })
	var ended *feed

	t.Run("one poller", func(t *testing.T) {
		soon(t, "the leader asks GitHub for the runs", func() bool { return c.github.polls(lead.name) > 0 })
		if n := c.github.polls(follow.name); n != 0 {
			t.Errorf("the replica that does not lead asked GitHub for the runs %d times", n)
		}
		if held := c.held(t, leader.Poller); len(held) != 1 {
			t.Errorf("%d sessions hold the role", len(held))
		}
		soon(t, "the other replica serves what the leader read", func() bool {
			resp, body := alice.ask(follow, http.MethodGet, "/api/runs?repo="+replicaRepo, "")
			return resp.StatusCode == http.StatusOK && strings.Contains(body, `"id":1,`)
		})
	})

	t.Run("no page reads what its check did not allow", func(t *testing.T) {
		const more = "&id=1&run=1&attempt=1&job=10&number=1&sha=0000000000000000000000000000000000000001&q=error&suite=s&name=n&test=t&spec=s&limit=5"
		for _, route := range teamReads(t) {
			if resp, body := alice.ask(follow, http.MethodGet, route+"?repo="+replicaRepo+more, ""); resp.StatusCode >= http.StatusInternalServerError && resp.StatusCode != http.StatusBadGateway && resp.StatusCode != http.StatusServiceUnavailable {
				t.Errorf("%s: %d %s", route, resp.StatusCode, tailOf(body, 200))
			}
			if resp, body := alice.ask(follow, http.MethodGet, route+"?repo=acme/closed"+more, ""); resp.StatusCode == http.StatusOK && strings.Contains(body, "acme/closed") && !strings.HasPrefix(route, "/api/admin/audit") {
				t.Errorf("%s answers for a repository outside the configuration: %s", route, tailOf(body, 200))
			}
		}
		if _, text := alice.ask(follow, http.MethodGet, "/metrics", ""); !strings.Contains(text, "mitoshi_out_of_reach_total 0\n") {
			t.Errorf("a page asked for something that no check had allowed: %s", follow.logs)
		}
	})

	t.Run("a session and its end", func(t *testing.T) {
		bob := c.signIn(t, "bob", b, a)
		status := func(r *replica) int {
			resp, _ := bob.ask(r, http.MethodGet, "/api/runs?repo="+replicaRepo, "")
			return resp.StatusCode
		}
		for _, r := range []*replica{a, b, a} {
			if got := status(r); got != http.StatusOK {
				t.Fatalf("a session that began on b and a, read on %s: %d", r.name, got)
			}
		}
		ended = bob.follow(a)
		if resp, body := alice.ask(a, http.MethodPost, "/api/admin/access/revoke", `{"login":"bob"}`); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"revoked":1`) {
			t.Fatalf("revoke: %d %s", resp.StatusCode, body)
		}
		if got := status(a); got != http.StatusUnauthorized {
			t.Errorf("on the replica that revoked: %d", got)
		}
		if took := soon(t, "the other replica refuses the session", func() bool { return status(b) == http.StatusUnauthorized }); took > 2*time.Second {
			t.Errorf("the other replica took %s", took)
		}
	})

	t.Run("a permission that GitHub took back", func(t *testing.T) {
		carol := c.signIn(t, "carol", a, b)
		status := func(r *replica) int {
			resp, _ := carol.ask(r, http.MethodGet, "/api/runs?repo="+replicaRepo, "")
			return resp.StatusCode
		}
		if status(a) != http.StatusOK || status(b) != http.StatusOK {
			t.Fatal("carol reads the repository on both replicas")
		}
		c.github.shut("carol")
		deliver(t, a, "member", "member-1", map[string]any{"action": "removed", "repository": map[string]any{"full_name": replicaRepo}})
		for _, r := range []*replica{a, b} {
			if took := soon(t, "both replicas ask GitHub again", func() bool { return status(r) == http.StatusNotFound }); took > 2*time.Second {
				t.Errorf("%s took %s", r.name, took)
			}
		}
	})

	t.Run("one webhook handled once, and live on both", func(t *testing.T) {
		onA, onB := alice.follow(a), alice.follow(b)
		c.github.set(2, "in_progress", "")
		hook := c.runHook(2, "in_progress")
		var wg sync.WaitGroup
		var mu sync.Mutex
		got := map[string]int{}
		for i := range 12 {
			at := []*replica{follow, lead}[i%2]
			wg.Go(func() {
				state := deliver(t, at, "workflow_run", "delivery-2", hook)
				mu.Lock()
				defer mu.Unlock()
				got[state]++
			})
		}
		wg.Wait()
		if got["accepted"] != 1 || got["duplicate"] != 11 {
			t.Errorf("twelve deliveries of one webhook = %v", got)
		}
		for name, f := range map[string]*feed{"a": onA, "b": onB} {
			soon(t, "the run is live on "+name, func() bool { return f.has(`"id":2,`, `"in_progress"`) })
		}
		if n := c.count(t, `SELECT count(*) FROM audit WHERE action = 'webhook.workflow_run' AND target = $1`, replicaRepo+"#2"); n != 1 {
			t.Errorf("the audit log has the webhook %d times", n)
		}
		c.github.set(2, "completed", "failure")
		if state := deliver(t, follow, "workflow_run", "delivery-3", c.runHook(2, "completed")); state != "accepted" {
			t.Errorf("a webhook on the replica that does not lead = %q", state)
		}
		for name, f := range map[string]*feed{"a": onA, "b": onB} {
			soon(t, "the end of the run is live on "+name, func() bool { return f.has(`"id":2,`, `"failure"`) })
		}
	})

	t.Run("a stream ends with its session", func(t *testing.T) {
		if took := soon(t, "the stream that was open when the session ended is closed", ended.ended); took > 20*time.Second {
			t.Errorf("it took %s", took)
		}
	})

	t.Run("the leader dies", func(t *testing.T) {
		live := alice.follow(follow)
		before := c.github.polls(follow.name)
		if before != 0 {
			t.Fatalf("the replica that does not lead asked GitHub %d times", before)
		}
		lead.end(t, os.Kill)
		died := time.Now()
		soon(t, "the other replica leads", func() bool { return alice.leads(follow, leader.Poller) && alice.leads(follow, leader.AuditStream) })
		soon(t, "it asks GitHub for the runs", func() bool { return c.github.polls(follow.name) > 0 })
		if took := time.Since(died); took > 10*time.Second {
			t.Errorf("nobody polled for %s", took)
		}
		c.github.set(3, "in_progress", "")
		deliver(t, follow, "workflow_run", "delivery-4", c.runHook(3, "in_progress"))
		soon(t, "a new run is live on the one that is left", func() bool { return live.has(`"id":3,`, `"in_progress"`) })
	})

	t.Run("a new replica does not poll", func(t *testing.T) {
		next := c.start("c")[0]
		if resp, _ := alice.ask(next, http.MethodGet, "/api/runs?repo="+replicaRepo, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("the session on the new replica: %d", resp.StatusCode)
		}
		c.github.set(3, "completed", "success")
		deliver(t, next, "workflow_run", "delivery-5", c.runHook(3, "completed"))
		live := alice.follow(next)
		soon(t, "the run is there", func() bool { return live.has(`"id":3,`, `"success"`) })
		if alice.leads(next, leader.Poller) || c.github.polls("c") != 0 || len(c.held(t, leader.Poller)) != 1 {
			t.Error("two replicas poll")
		}
		lead, follow = follow, next
	})

	t.Run("the leader loses the database", func(t *testing.T) {
		held := c.held(t, leader.Poller)
		if len(held) != 1 {
			t.Fatalf("%d sessions hold the role", len(held))
		}
		c.count(t, `SELECT count(*) FROM (SELECT pg_terminate_backend($1)) AS ended`, held[0])
		soon(t, "one replica holds the role again", func() bool {
			now := c.held(t, leader.Poller)
			return len(now) == 1 && now[0] != held[0] && roles(lead, follow)
		})
	})

	t.Run("a stop hands the role over", func(t *testing.T) {
		lead.end(t, syscall.SIGTERM)
		if code := lead.cmd.ProcessState.ExitCode(); code != 0 {
			t.Errorf("the server ended with %d", code)
		}
		if took := soon(t, "the other replica leads", func() bool { return alice.leads(follow, leader.Poller) }); took > 10*time.Second {
			t.Errorf("it took %s", took)
		}
	})

	t.Run("a support bundle holds no secret and no name", func(t *testing.T) { c.assertBundleIsClean(t, alice, follow) })

	t.Run("no audit row was lost on the way", func(t *testing.T) { c.assertAuditArrived(t) })
}

func (c *cluster) assertBundleIsClean(t *testing.T, admin *visitor, r *replica) {
	t.Helper()
	resp, body := admin.ask(r, http.MethodPost, "/api/tokens", `{"name":"watcher","scopes":["metrics"],"expires_in_days":1}`)
	var issued issuedToken
	if err := json.Unmarshal([]byte(body), &issued); err != nil || issued.Secret == "" {
		t.Fatalf("token: %d %s", resp.StatusCode, body)
	}
	in := supportInput(r.path, r.url)
	in.Environ, in.Token, in.Log = r.cmd.Env, issued.Secret, strings.NewReader(r.logs.String())
	var out bytes.Buffer
	checks, err := support.Write(t.Context(), &out, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range checks {
		if check.State != "ok" && check.Name != "secrets" {
			t.Errorf("%s: %s, %s", check.Name, check.State, check.Found)
		}
	}
	parts := unzip(t, out.Bytes())
	if n := strings.Count(parts["log.jsonl"], "\n"); n < 50 || !strings.Contains(parts["log.jsonl"], `"route":"GET /api/runs"`) {
		t.Errorf("%d lines of the log", n)
	}
	for name, text := range parts {
		for _, word := range []string{issued.Secret, "of-this-test", strings.Repeat("k", 32), "acme", "alice", replicaHost, "127.0.0.1", c.dir, "watcher", "siem"} {
			if i := strings.Index(text, word); i >= 0 {
				t.Errorf("%s holds %q: %q", name, word, text[max(0, i-80):min(len(text), i+40)])
			}
		}
	}
}

func teamReads(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/routes.golden")
	if err != nil {
		t.Fatal(err)
	}
	_, team, _ := strings.Cut(string(raw), "# server-auth-idp\n")
	var out []string
	for line := range strings.Lines(team) {
		path, read := strings.CutPrefix(strings.TrimSpace(line), "GET ")
		if !read || path == "/" || path == "/api/stream" || strings.HasPrefix(path, "/auth/") {
			continue
		}
		path = strings.NewReplacer("{owner}/{file}", replicaRepo+".svg", "{id}", "nobody").Replace(path)
		out = append(out, path)
	}
	if len(out) < 50 {
		t.Fatalf("only %d routes", len(out))
	}
	return out
}

func (c *cluster) assertAuditArrived(t *testing.T) {
	t.Helper()
	type row struct {
		tenant, hash, prev string
		seq                int64
	}
	read := func() []row {
		rows, err := c.db.Query(context.Background(), `SELECT tenant, id, hash, prev_hash FROM audit ORDER BY tenant, id`)
		if err != nil {
			t.Fatal(err)
		}
		all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var one row
			err := r.Scan(&one.tenant, &one.seq, &one.hash, &one.prev)
			return one, err
		})
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	missing := func() string {
		c.siem.mu.Lock()
		defer c.siem.mu.Unlock()
		for _, r := range read() {
			if got, ok := c.siem.rows[r.tenant][r.seq]; !ok || got.Hash != r.hash || got.Prev != r.prev {
				return fmt.Sprintf("row %d of %s", r.seq, r.tenant)
			}
		}
		return ""
	}
	soon(t, "every audit row is in the other system", func() bool { return missing() == "" })
	c.siem.mu.Lock()
	gaps, tenants := c.siem.gaps, len(c.siem.rows)
	c.siem.mu.Unlock()
	if gaps != 0 || tenants < 2 {
		t.Errorf("%d gaps, %d chains", gaps, tenants)
	}
	st, err := store.Open(c.store)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	scanner, ok := st.(store.AuditScanner)
	if !ok {
		t.Fatal("the store does not scan its audit log")
	}
	for _, tenant := range []string{"acme", "_system"} {
		if report, err := store.VerifyAudit(store.WithTenant(t.Context(), tenant), scanner, tenant); err != nil || !report.OK || report.Entries == 0 {
			t.Errorf("the chain of %s that several replicas wrote: %+v %v", tenant, report, err)
		}
	}
}
