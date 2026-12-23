package state_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var seq atomic.Int64

func uid(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), seq.Add(1))
}

var epoch = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

type backend struct {
	name string
	mk   func(t *testing.T) *state.Stores
}

func backends() []backend {
	return []backend{
		{"memory", func(*testing.T) *state.Stores { return state.NewMemory() }},
		{"postgres", postgresStores},
	}
}

func postgresStores(t *testing.T) *state.Stores {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	pool, ok := store.PostgresPool(st)
	if !ok {
		t.Fatal("not a postgres store")
	}
	seal, err := state.NewSealer(testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return state.NewPostgres(pool, seal, state.NewLocalNotifier())
}

func eachBackend(t *testing.T, fn func(t *testing.T, s *state.Stores)) {
	t.Helper()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) { fn(t, b.mk(t)) })
	}
}

func session(id string) state.Session {
	return state.Session{ID: id, Login: "Alice-" + id, Sub: "sub-" + id, Email: id + "@example.com", Token: "gho_" + id,
		Data: []byte(`{"role":"admin"}`), Exp: epoch.Add(time.Hour), Seen: epoch}
}

func TestSessionsLifecycle(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id := uid("sid")
		if err := s.Sessions.Put(ctx, session(id)); err != nil {
			t.Fatal(err)
		}
		got, ok, err := s.Sessions.Get(ctx, id, epoch)
		if err != nil || !ok || got.Token != "gho_"+id || !strings.Contains(string(got.Data), "role") {
			t.Fatalf("Get = %+v, %v, %v", got, ok, err)
		}
		if _, ok, _ := s.Sessions.Get(ctx, id, epoch.Add(2*time.Hour)); ok {
			t.Fatal("an expired session was served")
		}
		if _, ok, _ := s.Sessions.Get(ctx, uid("missing"), epoch); ok {
			t.Fatal("an unknown session was served")
		}
		upd := session(id)
		upd.Token = "gho_new"
		if ok, err := s.Sessions.Update(ctx, upd); err != nil || !ok {
			t.Fatalf("Update = %v, %v", ok, err)
		}
		if got, _, _ := s.Sessions.Get(ctx, id, epoch); got.Token != "gho_new" {
			t.Fatalf("token after update = %q", got.Token)
		}
		if ok, _ := s.Sessions.Update(ctx, session(uid("ghost"))); ok {
			t.Fatal("Update resurrected a missing session")
		}
		if _, ok, err := s.Sessions.Delete(ctx, id); err != nil || !ok {
			t.Fatalf("Delete = %v, %v", ok, err)
		}
		if _, ok, _ := s.Sessions.Get(ctx, id, epoch); ok {
			t.Fatal("a deleted session is still served")
		}
	})
}

func TestSessionTouchMovesTheLastUse(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id := uid("sid")
		if err := s.Sessions.Put(ctx, session(id)); err != nil {
			t.Fatal(err)
		}
		later := epoch.Add(10 * time.Minute)
		if err := s.Sessions.Touch(ctx, id, later); err != nil {
			t.Fatal(err)
		}
		if got, ok, err := s.Sessions.Get(ctx, id, later); err != nil || !ok || !got.Seen.Equal(later) {
			t.Fatalf("last use = %s, %v, %v", got.Seen, ok, err)
		}
	})
}

func TestSessionRotationKeepsOldCookieForTheGrace(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		oldID, newID := uid("old"), uid("new")
		_ = s.Sessions.Put(ctx, session(oldID))
		next := session(newID)
		next.Login, next.Seen = session(oldID).Login, epoch
		if ok, err := s.Sessions.Rotate(ctx, oldID, next, epoch.Add(2*time.Minute)); err != nil || !ok {
			t.Fatalf("Rotate = %v, %v", ok, err)
		}
		got, ok, err := s.Sessions.Get(ctx, oldID, epoch.Add(time.Minute))
		if err != nil || !ok || got.ID != newID {
			t.Fatalf("old cookie inside the grace = %+v, %v, %v", got, ok, err)
		}
		if _, ok, _ := s.Sessions.Get(ctx, oldID, epoch.Add(3*time.Minute)); ok {
			t.Fatal("old cookie worked after the grace")
		}
		if _, ok, _ := s.Sessions.Get(ctx, newID, epoch.Add(3*time.Minute)); !ok {
			t.Fatal("new session is gone")
		}
		if ok, _ := s.Sessions.Rotate(ctx, uid("none"), session(uid("x")), epoch); ok {
			t.Fatal("rotated a session that does not exist")
		}
	})
}

func TestDeleteByLoginAndSubject(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		a, b, c := uid("a"), uid("b"), uid("c")
		for _, id := range []string{a, b, c} {
			_ = s.Sessions.Put(ctx, session(id))
		}
		out, err := s.Sessions.DeleteBy(ctx, state.Selector{Login: strings.ToUpper(session(a).Login)})
		if err != nil || len(out) != 1 || out[0].ID != state.HashID(a) {
			t.Fatalf("by login = %+v, %v", out, err)
		}
		out, _ = s.Sessions.DeleteBy(ctx, state.Selector{Subject: session(b).Email})
		if len(out) != 1 || out[0].Sub != session(b).Sub {
			t.Fatalf("by email = %+v", out)
		}
		if _, ok, _ := s.Sessions.Get(ctx, c, epoch); !ok {
			t.Fatal("an unrelated session was removed")
		}
		if out, _ := s.Sessions.DeleteBy(ctx, state.Selector{}); len(out) != 0 {
			t.Fatal("an empty selector removed sessions")
		}
	})
}

func TestLoginStatesAreTakenOnce(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id := uid("state")
		st := state.LoginState{Kind: "github", Verifier: "v-secret", Nonce: "n", SID: "s", Provider: "github"}
		_ = s.Logins.Put(ctx, id, st, epoch.Add(time.Minute))
		got, ok, err := s.Logins.Take(ctx, id, epoch)
		if err != nil || !ok || got != st {
			t.Fatalf("Take = %+v, %v, %v", got, ok, err)
		}
		if _, ok, _ := s.Logins.Take(ctx, id, epoch); ok {
			t.Fatal("a login state was taken twice")
		}
		late := uid("late")
		_ = s.Logins.Put(ctx, late, st, epoch.Add(time.Minute))
		if _, ok, _ := s.Logins.Take(ctx, late, epoch.Add(2*time.Minute)); ok {
			t.Fatal("an expired login state was taken")
		}
	})
}

func link(issuer, sub, login string) state.Link {
	return state.Link{Issuer: issuer, Subject: sub, Login: login, Since: epoch}
}

func TestLinksArePairwiseUnique(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		sub, login := uid("sub"), uid("Login")
		if err := s.Links.Bind(ctx, link("company", sub, login)); err != nil {
			t.Fatal(err)
		}
		if err := s.Links.Bind(ctx, link("company", sub, strings.ToLower(login))); err != nil {
			t.Fatalf("rebinding the same pair: %v", err)
		}
		if err := s.Links.Bind(ctx, link("company", sub, uid("other"))); !errors.Is(err, state.ErrSubjectLinked) || !errors.Is(err, state.ErrLinkConflict) {
			t.Fatalf("subject to a second login: %v", err)
		}
		if err := s.Links.Bind(ctx, link("company", uid("sub"), login)); !errors.Is(err, state.ErrLoginTaken) || !errors.Is(err, state.ErrLinkConflict) {
			t.Fatalf("login to a second subject: %v", err)
		}
	})
}

func TestTheSameSubjectAtTwoProvidersIsTwoPeople(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		sub, mine, theirs := uid("42"), uid("mine"), uid("theirs")
		if err := s.Links.Bind(ctx, link("company", sub, mine)); err != nil {
			t.Fatal(err)
		}
		if err := s.Links.Bind(ctx, link("partner", sub, theirs)); err != nil {
			t.Fatalf("a person of another provider could not link: %v", err)
		}
		if err := s.Links.Bind(ctx, link("partner", uid("43"), mine)); !errors.Is(err, state.ErrLoginTaken) {
			t.Fatalf("one GitHub account went to a person of each provider: %v", err)
		}
		if ok, err := s.Links.Release(ctx, link("partner", sub, theirs)); err != nil || !ok {
			t.Fatalf("release = %v %v", ok, err)
		}
		if err := s.Links.Bind(ctx, link("company", sub, uid("else"))); !errors.Is(err, state.ErrSubjectLinked) {
			t.Fatalf("the release at one provider took the link at the other: %v", err)
		}
	})
}

func TestAReleasedLinkIsFreeForBothSides(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		old, made, login, bystander := uid("sub"), uid("sub"), uid("Login"), uid("bystander")
		for _, l := range []state.Link{link("company", old, login), link("company", bystander, bystander)} {
			if err := s.Links.Bind(ctx, l); err != nil {
				t.Fatal(err)
			}
		}
		for why, other := range map[string]state.Link{"of another provider": link("partner", old, login), "that changed since": link("company", old, bystander), "of somebody else": link("company", made, login)} {
			if ok, err := s.Links.Release(ctx, other); err != nil || ok {
				t.Fatalf("a link %s was released: %v %v", why, ok, err)
			}
		}
		if ok, err := s.Links.Release(ctx, link("company", old, login)); err != nil || !ok {
			t.Fatalf("release = %v %v", ok, err)
		}
		if ok, err := s.Links.Release(ctx, link("company", old, login)); err != nil || ok {
			t.Fatalf("a link was released twice: %v %v", ok, err)
		}
		if err := s.Links.Bind(ctx, link("company", made, login)); err != nil {
			t.Fatalf("the GitHub account is still taken: %v", err)
		}
		if err := s.Links.Bind(ctx, link("company", old, uid("other"))); err != nil {
			t.Fatalf("the person is still linked: %v", err)
		}
		if err := s.Links.Bind(ctx, link("company", bystander, uid("other"))); !errors.Is(err, state.ErrSubjectLinked) {
			t.Fatalf("the link of a bystander was released: %v", err)
		}
	})
}

func TestLinksAreFoundByIssuerAccountOrPartOfAName(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		mark := uid("find")
		for i, l := range []state.Link{link("company", "a-"+mark, "vera-"+mark), link("partner", "B-"+mark, "tess-"+mark), link("company", uid("c"), uid("dora"))} {
			l.Since = epoch.Add(time.Duration(i) * time.Hour)
			if err := s.Links.Bind(ctx, l); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []struct {
			q    state.LinkQuery
			want string
		}{
			{state.LinkQuery{Text: mark}, "partner/tess company/vera"},
			{state.LinkQuery{Text: mark, Limit: 1}, "partner/tess"},
			{state.LinkQuery{Text: " VERA-" + strings.ToUpper(mark) + " "}, "company/vera"},
			{state.LinkQuery{Text: "b-" + mark}, "partner/tess"},
			{state.LinkQuery{Text: mark + "%"}, ""},
			{state.LinkQuery{Text: mark, Issuer: "company"}, "company/vera"},
			{state.LinkQuery{Text: mark, Issuer: "compan"}, ""},
			{state.LinkQuery{Login: " Tess-" + mark}, "partner/tess"},
			{state.LinkQuery{Login: mark}, ""},
			{state.LinkQuery{Login: "tess-" + mark, Issuer: "company"}, ""},
		} {
			list, err := s.Links.Find(ctx, c.q)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, l := range list {
				got = append(got, l.Issuer+"/"+strings.TrimSuffix(l.Login, "-"+mark))
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("Find(%+v) = %q, want %q", c.q, got, c.want)
			}
		}
		if list, err := s.Links.Find(ctx, state.LinkQuery{Text: mark, Limit: 1}); err != nil || !list[0].Since.Equal(epoch.Add(time.Hour)) || list[0].Subject != "B-"+mark {
			t.Errorf("link = %+v %v", list, err)
		}
	})
}

func TestRevocationsExpire(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		sub := uid("Sub")
		_ = s.Revocations.Revoke(ctx, sub, epoch.Add(time.Hour))
		if hit, _ := s.Revocations.Revoked(ctx, []string{"x", strings.ToLower(sub)}, epoch); !hit {
			t.Fatal("revocation not found")
		}
		if hit, _ := s.Revocations.Revoked(ctx, []string{sub}, epoch.Add(2*time.Hour)); hit {
			t.Fatal("revocation outlived its window")
		}
	})
}

func TestMCPSessionCapAndOwner(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		owner := uid("owner")
		first := uid("m")
		open := func(id string, at time.Time) bool {
			ok, err := s.MCP.Open(ctx, state.MCPSession{ID: id, Owner: owner, Client: "c", ConnectedAt: at, Seen: at}, 1<<20, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			return ok
		}
		if !open(first, epoch) {
			t.Fatal("open refused")
		}
		got, ok, err := s.MCP.Touch(ctx, first, owner, []string{"list_runs", "get_run"}, epoch.Add(time.Minute), time.Hour)
		if err != nil || !ok || got.Calls != 2 || got.LastTool != "get_run" {
			t.Fatalf("Touch = %+v, %v, %v", got, ok, err)
		}
		if _, ok, _ := s.MCP.Touch(ctx, first, "someone-else", nil, epoch.Add(time.Minute), time.Hour); ok {
			t.Fatal("another owner touched the session")
		}
		if _, ok, _ := s.MCP.Close(ctx, first, owner); ok {
			t.Fatal("a session removed by the wrong-owner touch was still closable")
		}
		second := uid("m")
		open(second, epoch)
		if _, ok, _ := s.MCP.Close(ctx, second, owner); !ok {
			t.Fatal("Close failed")
		}
	})
}

func TestMemoryMCPSessionCap(t *testing.T) {
	t.Parallel()
	s := state.NewMemory()
	ctx := context.Background()
	const limit = 3
	opened := 0
	for i := 0; i < limit+2; i++ {
		if ok, _ := s.MCP.Open(ctx, state.MCPSession{ID: uid("m"), Owner: "o", ConnectedAt: epoch, Seen: epoch}, limit, time.Hour); ok {
			opened++
		}
	}
	if opened != limit {
		t.Fatalf("opened %d sessions, want %d", opened, limit)
	}
}

func TestDeliveriesAreClaimedOnce(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id := uid("delivery")
		var fresh atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if ok, err := s.Deliveries.Claim(ctx, id, epoch); err == nil && ok {
					fresh.Add(1)
				}
			}()
		}
		wg.Wait()
		if fresh.Load() != 1 {
			t.Fatalf("%d claims won, want 1", fresh.Load())
		}
	})
}

func TestDeviceFlowGateAndSettle(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		h := uid("handle")
		step := 5 * time.Second
		_ = s.Devices.Put(ctx, h, state.DeviceFlow{Code: "dev-code", Interval: step, Expires: epoch.Add(10 * time.Minute), Next: epoch.Add(step)}, epoch)
		f, gate, err := s.Devices.Gate(ctx, h, epoch, step)
		if err != nil || gate != state.DeviceSlow || f.Interval != 2*step {
			t.Fatalf("early poll = %+v, %v, %v", f, gate, err)
		}
		f, gate, _ = s.Devices.Gate(ctx, h, epoch.Add(time.Minute), step)
		if gate != state.DeviceOpen || f.Code != "dev-code" {
			t.Fatalf("due poll = %+v, %v", f, gate)
		}
		if _, gate, _ := s.Devices.Gate(ctx, h, epoch.Add(time.Minute), step); gate != state.DeviceSlow {
			t.Fatal("a second poll in the same window was not slowed")
		}
		_ = s.Devices.Settle(ctx, h, step, epoch.Add(time.Minute), true)
		if _, gate, _ := s.Devices.Gate(ctx, h, epoch.Add(2*time.Minute), step); gate != state.DeviceGone {
			t.Fatal("a settled flow is still open")
		}
		if _, gate, _ := s.Devices.Gate(ctx, uid("nope"), epoch, step); gate != state.DeviceGone {
			t.Fatal("an unknown handle was open")
		}
	})
}

func TestSweepDropsExpiredRows(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		id := uid("sweep")
		_ = s.Sessions.Put(ctx, session(id))
		if err := s.Sweep(ctx, epoch.Add(24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		list, _ := s.Sessions.List(ctx, epoch)
		for _, x := range list {
			if x.Login == session(id).Login {
				t.Fatal("an expired session survived the sweep")
			}
		}
	})
}

func TestForgetLinkAndCloseOwnersHonourDryRun(t *testing.T) {
	eachBackend(t, func(t *testing.T, s *state.Stores) {
		ctx := context.Background()
		sub, login, other := uid("sub"), uid("login"), uid("other")
		ttl := time.Hour * 24 * 365 * 20
		if err := s.Links.Bind(ctx, link("company", sub, login)); err != nil {
			t.Fatal(err)
		}
		if err := s.Links.Bind(ctx, link("company", other, other+"-l")); err != nil {
			t.Fatal(err)
		}
		if n, err := s.Links.Forget(ctx, sub, login, true); err != nil || n < 1 {
			t.Fatalf("dry forget = %d %v", n, err)
		}
		if err := s.Links.Bind(ctx, link("company", sub, "another")); !errors.Is(err, state.ErrLinkConflict) {
			t.Fatalf("a dry run removed the link: %v", err)
		}
		if n, err := s.Links.Forget(ctx, sub, "", false); err != nil || n < 1 {
			t.Fatalf("forget = %d %v", n, err)
		}
		if err := s.Links.Bind(ctx, link("company", sub, "another-"+login)); err != nil {
			t.Fatalf("link survived: %v", err)
		}
		if err := s.Links.Bind(ctx, link("company", other, "x")); !errors.Is(err, state.ErrLinkConflict) {
			t.Fatalf("an unrelated link was forgotten: %v", err)
		}

		mine, theirs := uid("mcp"), uid("mcp")
		for _, m := range []state.MCPSession{{ID: mine, Owner: sub + "/" + login, Seen: epoch}, {ID: theirs, Owner: other + "/x", Seen: epoch}} {
			if ok, err := s.MCP.Open(ctx, m, 100000, ttl); err != nil || !ok {
				t.Fatalf("open: %v %v", ok, err)
			}
		}
		who := model.ActorsOf(login, "")
		if n, err := s.MCP.CloseOwners(ctx, who, true); err != nil || n != 1 {
			t.Fatalf("dry close = %d %v", n, err)
		}
		if n, err := s.MCP.CloseOwners(ctx, who, false); err != nil || n != 1 {
			t.Fatalf("close = %d %v", n, err)
		}
		if _, ok, _ := s.MCP.Close(ctx, mine, sub+"/"+login); ok {
			t.Fatal("the session survived")
		}
		if _, ok, _ := s.MCP.Close(ctx, theirs, other+"/x"); !ok {
			t.Fatal("another owner's session was closed")
		}
	})
}
