package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func followStores(t *testing.T, each func(t *testing.T, st model.FollowStore)) {
	t.Helper()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			st, ok := b.open(t).(model.FollowStore)
			if !ok {
				t.Fatalf("the %s store keeps no follows", b.name)
			}
			each(t, st)
		})
	}
}

func personOf(t *testing.T, user string) string {
	t.Helper()
	key, err := UserKey(user)
	must(t, err)
	return key
}

func mkFollow(person, repo string, sinks ...string) model.Follow {
	return model.Follow{
		Person: person, Repo: repo, ID: 7, Sinks: sinks, Tell: sinks, FollowedAt: base,
		State: model.FollowState{Attempt: 1, Status: model.StatusInProgress, Title: "fix: <b>x</b>", StartedAt: base, JobsTotal: 3},
	}
}

func over(attempt int) model.FollowState {
	return model.FollowState{Attempt: attempt, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, EndedAt: base.Add(time.Hour)}
}

func onlyFollow(t *testing.T, st model.FollowStore, person string) model.Follow {
	t.Helper()
	rows, err := st.Follows(context.Background(), person)
	must(t, err)
	if len(rows) != 1 {
		t.Fatalf("%d follows, want one: %+v", len(rows), rows)
	}
	return rows[0]
}

func TestFollowsBelongToOnePerson(t *testing.T) {
	t.Parallel()
	followStores(t, func(t *testing.T, st model.FollowStore) {
		ctx, owner := context.Background(), freshOwner()
		ana, bia, repo := personOf(t, owner+"-ana"), personOf(t, owner+"-bia"), strings.ToUpper(owner)+"/Api"
		kept, err := st.PutFollow(ctx, mkFollow(ana, repo, "team"))
		must(t, err)
		if kept.Repo != repo || !slices.Equal(kept.Tell, []string{"team"}) || !kept.FollowedAt.Equal(base) {
			t.Fatalf("kept %+v", kept)
		}
		got := onlyFollow(t, st, ana)
		if got.Repo != repo || got.ID != 7 || got.State.Title != "fix: <b>x</b>" || !got.State.StartedAt.Equal(base) || got.State.JobsTotal != 3 {
			t.Fatalf("read %+v", got)
		}
		if rows, err := st.Follows(ctx, bia); err != nil || len(rows) != 0 {
			t.Fatalf("somebody else sees %+v %v", rows, err)
		}
		must(t, st.DropFollow(ctx, bia, repo, 7))
		onlyFollow(t, st, ana)
		must(t, st.DropFollow(ctx, ana, strings.ToLower(repo), 7))
		must(t, st.DropFollow(ctx, ana, repo, 7))
		if rows, err := st.Follows(ctx, ana); err != nil || len(rows) != 0 {
			t.Fatalf("after the drop %+v %v", rows, err)
		}
	})
}

func TestTheSameRunIsFollowedOnceInAnySpelling(t *testing.T) {
	t.Parallel()
	followStores(t, func(t *testing.T, st model.FollowStore) {
		ctx, owner := context.Background(), freshOwner()
		ana := personOf(t, owner)
		_, err := st.PutFollow(ctx, mkFollow(ana, owner+"/api"))
		must(t, err)
		again := mkFollow(ana, strings.ToUpper(owner)+"/API", "team")
		again.FollowedAt = base.Add(time.Hour)
		kept, err := st.PutFollow(ctx, again)
		must(t, err)
		if got := onlyFollow(t, st, ana); got.Repo != again.Repo || !got.FollowedAt.Equal(base) || !slices.Equal(got.Tell, []string{"team"}) || !kept.FollowedAt.Equal(base) {
			t.Fatalf("got %+v, kept %+v", got, kept)
		}
	})
}

func TestSinksChosenAfterTheEndHearNothingOfIt(t *testing.T) {
	t.Parallel()
	followStores(t, func(t *testing.T, st model.FollowStore) {
		ctx, owner := context.Background(), freshOwner()
		ana, repo := personOf(t, owner), owner+"/api"
		_, err := st.PutFollow(ctx, mkFollow(ana, repo, "team", "mail"))
		must(t, err)
		must(t, st.SetFollowState(ctx, repo, 7, over(1), false))
		kept, err := st.PutFollow(ctx, mkFollow(ana, repo, "mail", "late"))
		must(t, err)
		if !slices.Equal(kept.Tell, []string{"mail"}) || !slices.Equal(kept.Sinks, []string{"mail", "late"}) || !kept.State.Over() {
			t.Fatalf("kept %+v", kept)
		}
		must(t, st.SetFollowState(ctx, repo, 7, model.FollowState{Attempt: 2, Status: model.StatusQueued}, true))
		if got := onlyFollow(t, st, ana); !slices.Equal(got.Tell, []string{"mail", "late"}) || got.State.Attempt != 2 {
			t.Fatalf("a new attempt left %+v", got)
		}
	})
}

func TestOneCallerTakesTheTellingOfASink(t *testing.T) {
	t.Parallel()
	followStores(t, func(t *testing.T, st model.FollowStore) {
		ctx, owner := context.Background(), freshOwner()
		ana, bia, repo := personOf(t, owner+"-ana"), personOf(t, owner+"-bia"), owner+"/api"
		for person, sinks := range map[string][]string{ana: {"team", "mail"}, bia: {"team"}} {
			_, err := st.PutFollow(ctx, mkFollow(person, repo, sinks...))
			must(t, err)
		}
		must(t, st.SetFollowState(ctx, repo, 7, over(1), false))
		if mine, err := st.TakeTell(ctx, repo, 7, 2, "team"); err != nil || mine {
			t.Fatalf("another attempt: %v %v", mine, err)
		}
		var taken atomic.Int32
		var all sync.WaitGroup
		for range 8 {
			all.Go(func() {
				if mine, err := st.TakeTell(ctx, repo, 7, 1, "team"); err == nil && mine {
					taken.Add(1)
				}
			})
		}
		all.Wait()
		if n := taken.Load(); n != 1 {
			t.Fatalf("%d callers may tell the sink, want one", n)
		}
		if a, b := onlyFollow(t, st, ana), onlyFollow(t, st, bia); !slices.Equal(a.Tell, []string{"mail"}) || len(b.Tell) != 0 {
			t.Fatalf("left to tell: %v and %v", a.Tell, b.Tell)
		}
		must(t, st.GiveTell(ctx, repo, 7, 1, "mail"))
		must(t, st.GiveTell(ctx, repo, 7, 1, "team"))
		must(t, st.GiveTell(ctx, repo, 7, 2, "mail"))
		if a, b := onlyFollow(t, st, ana), onlyFollow(t, st, bia); !slices.Equal(a.Tell, []string{"mail", "team"}) || !slices.Equal(b.Tell, []string{"team"}) {
			t.Fatalf("put back: %v and %v", a.Tell, b.Tell)
		}
	})
}

func TestAFollowThatCannotBeIsRefused(t *testing.T) {
	t.Parallel()
	followStores(t, func(t *testing.T, st model.FollowStore) {
		ctx, owner := context.Background(), freshOwner()
		ana, repo := personOf(t, owner), owner+"/api"
		if _, err := st.Follows(ctx, "ana"); !errors.Is(err, ErrInvalidUser) {
			t.Errorf("a name instead of a key: %v", err)
		}
		if err := st.DropFollow(ctx, "", repo, 7); !errors.Is(err, ErrInvalidUser) {
			t.Errorf("no key: %v", err)
		}
		many := make([]string, maxFollowSinks+1)
		for i := range many {
			many[i] = strings.Repeat("s", i+1)
		}
		for name, f := range map[string]model.Follow{
			"no person": mkFollow("", repo), "no sink name": mkFollow(ana, repo, ""), "too many sinks": mkFollow(ana, repo, many...),
			"a long sink name": mkFollow(ana, repo, strings.Repeat("s", maxSinkName+1)), "no repository": mkFollow(ana, "../etc"),
			"no run": {Person: ana, Repo: repo},
		} {
			if _, err := st.PutFollow(ctx, f); err == nil {
				t.Errorf("%s was kept", name)
			}
		}
	})
}

func TestFollowsOfTheFileStoreOutliveTheProcess(t *testing.T) {
	t.Parallel()
	dir, ana := t.TempDir(), personOf(t, "ana")
	first := mustOpen(t, "file:"+dir)
	_, err := first.(model.FollowStore).PutFollow(context.Background(), mkFollow(ana, "o/api", "team"))
	must(t, err)
	must(t, first.Close())
	next := mustOpen(t, "file:"+dir)
	if got := onlyFollow(t, next.(model.FollowStore), ana); got.State.JobsTotal != 3 || !slices.Equal(got.Tell, []string{"team"}) {
		t.Fatalf("read back %+v", got)
	}
	if n, err := next.Prune(context.Background(), base.AddDate(-1, 0, 0)); err != nil || n != 0 {
		t.Fatalf("the file of the follows counts as data to prune: %d %v", n, err)
	}
}

func TestErasingRemovesFollows(t *testing.T) {
	t.Parallel()
	followStores(t, func(t *testing.T, st model.FollowStore) {
		ctx, owner := context.Background(), freshOwner()
		eraser, ok := st.(Eraser)
		if !ok {
			t.Fatal("not an Eraser")
		}
		people := st.(FollowsEraser)
		ana, bia := owner+"-ana", owner+"-bia"
		for _, repo := range []string{strings.ToUpper(owner) + "/Api", owner + "/web", owner + "/cli"} {
			for _, user := range []string{ana, bia} {
				_, err := st.PutFollow(ctx, mkFollow(personOf(t, user), repo))
				must(t, err)
			}
		}
		left := func(want int) {
			t.Helper()
			for _, user := range []string{ana, bia} {
				if rows, err := st.Follows(ctx, personOf(t, user)); err != nil || len(rows) != want {
					t.Fatalf("%d follows of %s, want %d (%v)", len(rows), user, want, err)
				}
			}
		}
		if rep, err := eraser.EraseRepo(ctx, owner+"/api", true); err != nil || rep.Rows["run_follows"] != 2 {
			t.Fatalf("dry run: %+v %v", rep, err)
		}
		left(3)
		if rep, err := eraser.EraseRepo(ctx, owner+"/api", false); err != nil || rep.Rows["run_follows"] != 2 {
			t.Fatalf("repository: %+v %v", rep, err)
		}
		left(2)
		for _, dry := range []bool{true, false} {
			if n, err := people.EraseFollows(ctx, ana, dry); err != nil || n != 2 {
				t.Fatalf("person, dry %v: %d %v", dry, n, err)
			}
		}
		if rep, err := eraser.EraseTenant(ctx, owner, false); err != nil || rep.Rows["run_follows"] != 2 {
			t.Fatalf("owner: %+v %v", rep, err)
		}
		left(0)
	})
}

func TestPostgresPersonSeesNoFollowOfAnother(t *testing.T) {
	p := openAppRoleStore(t)
	ctx, owner := context.Background(), freshOwner()
	ana, bia := personOf(t, owner+"-ana"), personOf(t, owner+"-bia")
	for _, person := range []string{ana, bia} {
		_, err := p.PutFollow(ctx, mkFollow(person, owner+"/api"))
		must(t, err)
	}
	count := func(in func(context.Context, string, func(pgx.Tx) error) error, scope string) (n int) {
		t.Helper()
		must(t, in(ctx, scope, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM run_follows WHERE repo = $1", owner+"/api").Scan(&n)
		}))
		return n
	}
	if n := count(p.withUser, ana); n != 1 {
		t.Fatalf("one person sees %d rows, want their own", n)
	}
	if n := count(p.withTenant, freshOwner()); n != 0 {
		t.Fatalf("another owner sees %d rows", n)
	}
	err := p.withUser(ctx, ana, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO run_follows (tenant, user_key, repo, name, run_id, state) VALUES ($1, $2, $3, $3, 9, '{}')`, owner, bia, owner+"/api")
		return err
	})
	if err == nil {
		t.Fatal("one person wrote a follow for another")
	}
}
