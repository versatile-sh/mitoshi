package store

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/reach"
)

var outsideReach = map[string]string{
	"Audit": "a request records what it was refused, in the chain of the target",
	"Ping":  "no data", "Close": "no data",
	"GetCache": "answers of GitHub, named by their address and read behind the source that asks the reach", "PutCache": "the same", "PruneCache": "the same",
	"GetPreferences": "bound to one person by a policy of its own", "PutPreferences": "the same", "ErasePreferences": "the same",
	"Follows": "bound to one person by a policy of its own", "DropFollow": "the same", "EraseFollows": "the same",
	"Dashboards": "names that everybody on the server sees", "Dashboard": "a layout that everybody sees; its route names a repository only to who may read it",
	"AuditMarks": "positions of a stream, no rows", "MarkAudit": "the same",
	"PutToken": "tokens are the server's, and their routes check the person", "GetToken": "the same", "TokenByHash": "the same", "ListTokens": "the same", "RevokeToken": "the same",
	"RevokeTokensOf": "the same", "TouchToken": "the same", "PutServiceAccount": "the same", "GetServiceAccount": "the same", "ListServiceAccounts": "the same", "DeleteServiceAccount": "the same",
	"EnsureSamplePartitions": "names of days, no rows",
}

func reachArgs(ctx context.Context) map[reflect.Type]any {
	run := mkRun("acme/api", 1, 1, base)
	entry := model.QuarantineEntry{Repo: "acme/api", Suite: "s", Name: "n", Actor: "a", At: base}
	args := map[reflect.Type]any{}
	for _, v := range []any{
		"acme/api", run, run.RunRef, base, 1, int64(1), true, time.Hour, entry, []string{"acme/api"}, []int64{1}, []model.Sample{mkSample(1, 1, base)},
		model.Analysis{Run: run.RunRef, At: base}, model.E2ERecord{Ref: run.RunRef, At: base}, model.UIRecord{Ref: run.RunRef}, logs.Put{Ref: run.RunRef, JobID: 1}, logs.Query{Tenant: "acme", Repos: []string{"acme/api"}},
		retrieval.Query{Tenant: "acme", Repos: []string{"acme/api"}, Text: "error"}, retrieval.ModelRef{Model: "m", Dim: 1}, []float32{1},
		[]retrieval.Embedding{{ChunkRef: retrieval.ChunkRef{Repo: "acme/api"}, Vector: []float32{1}}}, model.ActorMatch{Exact: []string{"a"}}, model.Follow{Repo: "acme/api", ID: 1},
	} {
		args[reflect.TypeOf(v)] = v
	}
	args[reflect.TypeFor[context.Context]()] = ctx
	return args
}

func TestEveryMethodOfAStoreAsksTheReachOfTheRequest(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			ctx, held := reach.Bind(context.Background())
			args, v, asked := reachArgs(ctx), reflect.ValueOf(s), 0
			for i := range v.NumMethod() {
				name, m := v.Type().Method(i).Name, v.Method(i)
				if _, ok := outsideReach[name]; ok {
					continue
				}
				in := make([]reflect.Value, m.Type().NumIn())
				for j := range in {
					at := m.Type().In(j)
					if in[j] = reflect.Zero(at); args[at] != nil {
						in[j] = reflect.ValueOf(args[at])
					}
				}
				before, out := held.Refused(), m.Call(in)
				if err, _ := out[len(out)-1].Interface().(error); !errors.Is(err, reach.ErrOutside) || held.Refused() == before {
					t.Errorf("%s answered a request that no check had allowed: %v", name, err)
				}
				asked++
			}
			if asked < 15 {
				t.Errorf("only %d methods were asked", asked)
			}
		})
	}
}

func TestARequestReachesWhatItsChecksAllowedAndNothingElse(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			defer func() { _ = s.Close() }()
			owner, server := freshOwner(), context.Background()
			open, shut := owner+"/api", owner+"/web"
			for _, repo := range []string{open, shut} {
				must(t, s.PutRun(server, mkRun(repo, 1, 1, base)))
			}
			ctx, _ := reach.Bind(server)
			reach.AddRepo(ctx, strings.ToUpper(open))
			if _, found, err := s.GetRun(ctx, mkRun(open, 1, 1, base).RunRef); err != nil || !found {
				t.Fatalf("the repository of the check: %v %v", found, err)
			}
			if _, found, err := s.GetRun(ctx, mkRun(shut, 1, 1, base).RunRef); found || !errors.Is(err, reach.ErrOutside) {
				t.Fatalf("another repository of the same owner: %v %v", found, err)
			}
			must(t, s.Audit(ctx, model.AuditEntry{T: base, Actor: "x", Action: "read_runs", Target: shut, Detail: "deny"}))
			reader, ok := s.(Reader)
			if !ok {
				t.Fatal("the store does not read back")
			}
			if _, err := reader.AuditEntries(ctx, owner); !errors.Is(err, reach.ErrOutside) {
				t.Fatalf("the audit chain before its own check: %v", err)
			}
			reach.AddTenant(ctx, owner)
			if rows, err := reader.AuditEntries(ctx, owner); err != nil || len(rows) != 1 || rows[0].Target != shut {
				t.Fatalf("the audit chain: %+v %v", rows, err)
			}
			if _, err := s.Prune(ctx, base); !errors.Is(err, reach.ErrOutside) {
				t.Fatalf("a sweep across tenants: %v", err)
			}
			reach.AddAll(ctx)
			if _, err := s.Prune(ctx, base.AddDate(-1, 0, 0)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAConversationAsksTheReachOfTheRequest(t *testing.T) {
	p := openAppRoleStore(t)
	defer func() { _ = p.Close() }()
	chats, err := Conversations(p)
	must(t, err)
	tenant := freshOwner()
	ctx, _ := reach.Bind(context.Background())
	if _, err := chats.List(ctx, tenant, "alice", 10); !errors.Is(err, reach.ErrOutside) {
		t.Fatalf("before a check: %v", err)
	}
	reach.AddTenant(ctx, tenant)
	if _, err := chats.List(ctx, tenant, "alice", 10); err != nil {
		t.Fatal(err)
	}
}
