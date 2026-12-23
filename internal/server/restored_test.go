package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/versatile-sh/mitoshi/internal/store"
)

func (c *cluster) restored(t *testing.T, from string, flags ...string) (*cluster, string) {
	t.Helper()
	dsn := freshDatabase(t)
	var out, problems bytes.Buffer
	if code := MainRestore(t.Context(), append([]string{"--from", from, "--store", dsn}, flags...), &out, &problems); code != 0 {
		t.Fatalf("restore ended with %d: %s", code, problems.String())
	}
	db, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("mitoshi_role", "mitoshi_app")
	u.RawQuery = q.Encode()
	next := *c
	next.t, next.store, next.db, next.dir = t, u.String(), db, t.TempDir()
	return &next, out.String()
}

func (v *visitor) token(t *testing.T, r *replica, name string) string {
	t.Helper()
	resp, body := v.ask(r, http.MethodPost, "/api/tokens", `{"name":"`+name+`","scopes":["read"],"expires_in_days":30}`)
	var issued issuedToken
	if err := json.Unmarshal([]byte(body), &issued); err != nil || issued.Secret == "" {
		t.Fatalf("token %s: %d %s", name, resp.StatusCode, body)
	}
	return issued.Secret
}

func tokenStatus(t *testing.T, r *replica, secret string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, r.url+"/api/runs?repo="+replicaRepo, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = replicaHost
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func TestAServerGoesOnWithARestoredDatabase(t *testing.T) {
	c := newCluster(t)
	for _, tool := range []string{"pg_dump", "pg_restore"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not in PATH", tool)
		}
	}
	const page = "/api/runs?repo=" + replicaRepo
	status := func(v *visitor, r *replica) int {
		resp, _ := v.ask(r, http.MethodGet, page, "")
		return resp.StatusCode
	}
	c.github.set(1, "completed", "success")
	c.github.set(2, "in_progress", "")
	lost := c.start("lost")[0]
	alice := c.signIn(t, "alice", lost, lost)
	soon(t, "the server knows the runs", func() bool {
		_, body := alice.ask(lost, http.MethodGet, page, "")
		return strings.Contains(body, `"id":1,`) && strings.Contains(body, `"id":2,`)
	})
	deploy := alice.token(t, lost, "deploy")
	if got := deliver(t, lost, "workflow_run", "delivery-1", c.runHook(2, "in_progress")); got != "accepted" {
		t.Fatalf("a webhook before the backup: %s", got)
	}
	setPolling := func(seconds int) {
		if resp, body := alice.ask(lost, http.MethodPatch, "/api/settings", `{"general":{"polling":{"fast_s":`+strconv.Itoa(seconds)+`,"slow_s":15}}}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("settings: %d %s", resp.StatusCode, body)
		}
	}
	setPolling(7)

	from := filepath.Join(t.TempDir(), "backup")
	var said bytes.Buffer
	if code := MainBackup(t.Context(), []string{"--store", c.owner, "--out", from}, &said, &said); code != 0 {
		t.Fatalf("backup ended with %d: %s", code, said.String())
	}

	bob := c.signIn(t, "bob", lost, lost)
	late := alice.token(t, lost, "late")
	setPolling(9)
	c.github.set(2, "completed", "failure")
	c.github.set(3, "completed", "success")
	deliver(t, lost, "workflow_run", "delivery-2", c.runHook(3, "completed"))
	c.assertAuditArrived(t)
	known := c.count(t, "SELECT max(id) FROM audit")
	lost.end(t, syscall.SIGTERM)

	t.Run("after a loss", func(t *testing.T) {
		c, told := c.restored(t, from)
		for _, words := range []string{"- end every session", "1 session ended", `"deploy" of alice`} {
			if !strings.Contains(told, words) {
				t.Errorf("the command does not say %q:\n%s", words, told)
			}
		}
		r := c.start("next")[0]
		for name, v := range map[string]*visitor{"alice": alice, "bob": bob} {
			if got := status(v, r); got != http.StatusUnauthorized {
				t.Errorf("%s, signed in before the loss: %d, want a new sign-in", name, got)
			}
		}
		if got := tokenStatus(t, r, deploy); got != http.StatusOK {
			t.Errorf("the token that the backup holds: %d", got)
		}
		if got := tokenStatus(t, r, late); got != http.StatusUnauthorized {
			t.Errorf("a token that was made after the backup: %d", got)
		}
		alice := c.signIn(t, "alice", r, r)
		if _, body := alice.ask(r, http.MethodGet, "/api/settings", ""); !strings.Contains(body, `"fast_s":7`) {
			t.Errorf("the settings are not those of the backup: %s", tailOf(body, 400))
		}
		soon(t, "the runs of the gap are there", func() bool {
			_, body := alice.ask(r, http.MethodGet, page, "")
			return strings.Contains(body, `"id":3,`) && strings.Contains(body, `"failure"`)
		})
		if got := deliver(t, r, "workflow_run", "delivery-1", c.runHook(2, "in_progress")); got != "duplicate" {
			t.Errorf("a webhook from before the backup, once more: %s", got)
		}
		if got := deliver(t, r, "workflow_run", "delivery-2", c.runHook(3, "completed")); got != "accepted" {
			t.Errorf("a webhook of the gap, sent again: %s", got)
		}
		if first := c.count(t, "SELECT min(id) FROM audit WHERE action = $1", store.ActionRestore); first <= known {
			t.Errorf("the first new audit row has the number %d, and the other system knows rows up to %d", first, known)
		}
		if resp, body := alice.ask(r, http.MethodGet, "/api/admin/audit/verify", ""); resp.StatusCode != http.StatusOK || !strings.Contains(body, `"ok":true`) {
			t.Errorf("verify: %d %s", resp.StatusCode, body)
		}
		c.assertAuditArrived(t)
	})

	t.Run("brought back by its provider, without a command", func(t *testing.T) {
		c, _ := c.restored(t, from, "--keep-sessions")
		if _, err := c.db.Exec(t.Context(), "UPDATE server_beat SET seen = now() - interval '1 hour'"); err != nil {
			t.Fatal(err)
		}
		one := c.start("one")[0]
		if got := status(alice, one); got != http.StatusUnauthorized {
			t.Errorf("alice, signed in before the loss: %d, want a new sign-in", got)
		}
		if got := tokenStatus(t, one, deploy); got != http.StatusOK {
			t.Errorf("the token that the backup holds: %d", got)
		}
		if text := one.logs.String(); !strings.Contains(text, "as after a restore; every session ended") || !strings.Contains(text, "deploy of alice") {
			t.Errorf("the log does not say it: %s", tailOf(text, 2000))
		}
		if notes, chains := c.count(t, "SELECT count(*) FROM audit WHERE action = $1", store.ActionBehind), c.count(t, "SELECT count(*) FROM audit_head"); notes != chains || notes < 2 {
			t.Errorf("%d of %d chains say it", notes, chains)
		}
		alice := c.signIn(t, "alice", one, one)
		two := c.start("two")[0]
		for _, r := range []*replica{one, two} {
			if got := status(alice, r); got != http.StatusOK {
				t.Errorf("a session that began after it, on %s: %d", r.name, got)
			}
		}
		if _, text := alice.ask(one, http.MethodGet, "/metrics", ""); !strings.Contains(text, "\nmitoshi_database_behind_total 1\n") {
			t.Errorf("the figure is missing: %s", tailOf(text, 400))
		}
	})

	t.Run("a move that was planned", func(t *testing.T) {
		c, _ := c.restored(t, from, "--keep-sessions")
		r := c.start("moved")[0]
		if got := status(alice, r); got != http.StatusOK {
			t.Errorf("alice, signed in before the move: %d", got)
		}
		if got := status(bob, r); got != http.StatusUnauthorized {
			t.Errorf("bob, whose session is not in the backup: %d", got)
		}
	})

	t.Run("with a new session key", func(t *testing.T) {
		c, _ := c.restored(t, from, "--keep-sessions")
		c.session = strings.Repeat("n", 32)
		r := c.start("rekeyed")[0]
		if got := status(alice, r); got != http.StatusUnauthorized {
			t.Errorf("a session under the old key: %d", got)
		}
		if got := tokenStatus(t, r, deploy); got != http.StatusUnauthorized {
			t.Errorf("a personal token whose GitHub access was sealed with the old key: %d", got)
		}
		if got := status(c.signIn(t, "alice", r, r), r); got != http.StatusOK {
			t.Errorf("a new sign-in: %d", got)
		}
	})
}
