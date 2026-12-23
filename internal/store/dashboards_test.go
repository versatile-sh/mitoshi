package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func dashboardStores(t *testing.T, each func(t *testing.T, d Dashboards)) {
	t.Helper()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			d, ok := b.open(t).(Dashboards)
			if !ok {
				t.Fatalf("the %s store keeps no dashboards", b.name)
			}
			all, err := d.Dashboards(context.Background())
			must(t, err)
			for _, x := range all {
				must(t, d.DropDashboard(context.Background(), x.ID, x.Version))
			}
			each(t, d)
		})
	}
}

func mkBoard(id, name string, at time.Time) model.SharedBoard {
	return model.SharedBoard{ID: id, Name: name, UpdatedAt: at, Root: model.BoardNode{Dir: "row", Size: 1, Parts: []model.BoardNode{
		{ID: "a", Panel: "cost", Size: 0.4}, {ID: "b", Panel: "repos", Repo: "acme/web", Folded: true, Size: 0.6},
	}}}
}

func put(t *testing.T, d Dashboards, b model.SharedBoard, from int64) model.SharedBoard {
	t.Helper()
	got, err := d.PutDashboard(context.Background(), b, from)
	must(t, err)
	return got
}

func TestDashboardsAreKeptAsTheyWereShared(t *testing.T) {
	ctx := context.Background()
	dashboardStores(t, func(t *testing.T, d Dashboards) {
		if all, err := d.Dashboards(ctx); err != nil || all == nil || len(all) != 0 {
			t.Fatalf("an empty store lists %v, %v", all, err)
		}
		if _, found, err := d.Dashboard(ctx, "releases"); err != nil || found {
			t.Fatalf("nothing is shared: found=%v err=%v", found, err)
		}
		first := put(t, d, mkBoard("releases", "Releases", base), 0)
		if first.Version != base.UnixMilli() || !first.UpdatedAt.Equal(base) {
			t.Fatalf("shared = %+v", first)
		}
		put(t, d, mkBoard("nightly", "nightly", base), 0)
		got, found, err := d.Dashboard(ctx, "releases")
		must(t, err)
		if !found || !reflect.DeepEqual(got, first) {
			t.Fatalf("read back %+v\nwant      %+v", got, first)
		}
		all, err := d.Dashboards(ctx)
		must(t, err)
		if len(all) != 2 || all[0].ID != "nightly" || all[1].ID != "releases" || all[1].Version != first.Version || all[1].Root.Parts != nil {
			t.Fatalf("list = %+v", all)
		}
	})
}

func TestAnEditOfAnotherVersionOfADashboardIsRefused(t *testing.T) {
	ctx := context.Background()
	dashboardStores(t, func(t *testing.T, d Dashboards) {
		first := put(t, d, mkBoard("releases", "Releases", base), 0)
		second := put(t, d, mkBoard("releases", "Every release", base), first.Version)
		if second.Version != first.Version+1 {
			t.Fatalf("two edits in the same moment: version %d after %d", second.Version, first.Version)
		}
		for name, from := range map[string]int64{"the version before": first.Version, "a new one": 0, "one nobody made": second.Version + 9} {
			if _, err := d.PutDashboard(ctx, mkBoard("releases", "Mine", base.Add(time.Hour)), from); !errors.Is(err, ErrDashboardChanged) {
				t.Errorf("an edit from %s: %v", name, err)
			}
			if err := d.DropDashboard(ctx, "releases", from); !errors.Is(err, ErrDashboardChanged) {
				t.Errorf("a removal from %s: %v", name, err)
			}
		}
		if got, _, _ := d.Dashboard(ctx, "releases"); got.Name != "Every release" || got.Version != second.Version {
			t.Fatalf("a refused edit was kept: %+v", got)
		}
	})
}

func TestADashboardThatIsGoneDoesNotComeBackByAnOldEdit(t *testing.T) {
	ctx := context.Background()
	dashboardStores(t, func(t *testing.T, d Dashboards) {
		old := put(t, d, mkBoard("releases", "Releases", base), 0)
		must(t, d.DropDashboard(ctx, "releases", old.Version))
		if _, found, _ := d.Dashboard(ctx, "releases"); found {
			t.Fatal("it is still there")
		}
		if _, err := d.PutDashboard(ctx, mkBoard("releases", "Old", base), old.Version); !errors.Is(err, ErrDashboardChanged) {
			t.Fatalf("an edit of a dashboard that is gone: %v", err)
		}
		again := put(t, d, mkBoard("releases", "Another", base.Add(time.Minute)), 0)
		if again.Version <= old.Version {
			t.Fatalf("version %d after %d", again.Version, old.Version)
		}
		if _, err := d.PutDashboard(ctx, mkBoard("releases", "Old", base.Add(time.Hour)), old.Version); !errors.Is(err, ErrDashboardChanged) {
			t.Fatalf("an edit of the one before took the place of the new one: %v", err)
		}
	})
}

func TestSharedDashboardsHaveALimit(t *testing.T) {
	ctx := context.Background()
	dashboardStores(t, func(t *testing.T, d Dashboards) {
		var last model.SharedBoard
		for i := range model.MaxSharedBoards {
			last = put(t, d, mkBoard(fmt.Sprintf("b%d", i), "Board", base), 0)
		}
		if _, err := d.PutDashboard(ctx, mkBoard("more", "More", base), 0); !errors.Is(err, ErrDashboardsFull) {
			t.Fatalf("one more: %v", err)
		}
		put(t, d, mkBoard(last.ID, "Another name", base), last.Version)
		must(t, d.DropDashboard(ctx, "b0", base.UnixMilli()))
		put(t, d, mkBoard("more", "More", base), 0)
	})
}

func TestDashboardsThatCannotBeKeptAreRefused(t *testing.T) {
	ctx := context.Background()
	dashboardStores(t, func(t *testing.T, d Dashboards) {
		large := mkBoard("large", "Large", base)
		large.Root.Parts[0].Panel = strings.Repeat("x", model.MaxSharedBoardBytes)
		for name, b := range map[string]model.SharedBoard{"no id": mkBoard("", "A", base), "no name": mkBoard("a", "", base), "too large": large} {
			if _, err := d.PutDashboard(ctx, b, 0); !errors.Is(err, ErrInvalidDashboard) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if _, err := d.PutDashboard(ctx, mkBoard("a", "A", base), -1); !errors.Is(err, ErrInvalidDashboard) {
			t.Errorf("a version below zero: %v", err)
		}
	})
}

func TestSharedDashboardsOutliveTheServer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	open := func() (model.Store, Dashboards) {
		st := mustOpen(t, "file:"+dir)
		d, ok := st.(Dashboards)
		if !ok {
			t.Fatal("the file store keeps no dashboards")
		}
		return st, d
	}
	st, d := open()
	kept := put(t, d, mkBoard("releases", "Releases", base), 0)
	must(t, st.Close())
	again, d := open()
	got, found, err := d.Dashboard(context.Background(), "releases")
	if err != nil || !found || !reflect.DeepEqual(got, kept) {
		t.Fatalf("after a restart: %+v found=%v err=%v", got, found, err)
	}
	if n, err := again.Prune(context.Background(), base.Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("prune = %d, %v", n, err)
	}
	must(t, d.DropDashboard(context.Background(), "releases", kept.Version))
	if _, err := os.Stat(filepath.Join(dir, boardsFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a file without a dashboard stays: %v", err)
	}
}

func TestPostgresKeepsSharedDashboardsOutOfATenant(t *testing.T) {
	p := openAppRoleStore(t)
	ctx := context.Background()
	id := "own-" + strings.ToLower(freshOwner())
	b := put(t, p, mkBoard(id, "Releases", base), 0)
	t.Cleanup(func() { must(t, p.DropDashboard(ctx, id, b.Version)) })
	n := -1
	must(t, p.withTenant(ctx, "acme", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM shared_dashboards").Scan(&n)
	}))
	if n != 0 {
		t.Fatalf("a tenant sees %d dashboards of the server", n)
	}
	must(t, p.pool.QueryRow(ctx, "SELECT count(*) FROM shared_dashboards").Scan(&n))
	if n != 0 {
		t.Fatalf("a session without a tenant sees %d dashboards", n)
	}
	err := p.withTenant(ctx, "acme", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO shared_dashboards (id, name, version, updated_at, root) VALUES ('x', 'x', 1, now(), '{}')")
		return err
	})
	if err == nil {
		t.Fatal("a tenant wrote a dashboard of the server")
	}
}

func TestASharedDashboardOutlivesThePersonWhoSharedIt(t *testing.T) {
	su, app := openSuperStore(t), openAppRoleStore(t)
	ctx := context.Background()
	id := "kept-" + strings.ToLower(freshOwner())
	sub := "sub-" + id
	system := WithTenant(ctx, systemTenant)
	kept := put(t, app, mkBoard(id, "Releases", base), 0)
	t.Cleanup(func() { must(t, app.DropDashboard(ctx, id, kept.Version)) })
	must(t, app.Audit(system, model.AuditEntry{T: base, Actor: sub + "/Ines", Action: "dashboard.share", Target: id, Detail: "panels=2"}))

	_, err := app.EraseActors(ctx, model.ActorsOf("ines", sub), false)
	must(t, err)
	got, found, err := app.Dashboard(ctx, id)
	must(t, err)
	if !found || !reflect.DeepEqual(got, kept) {
		t.Fatalf("after the erasure: %+v found=%v\nwant %+v", got, found, kept)
	}
	actor, columns := "", ""
	must(t, su.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT actor FROM audit WHERE tenant = $1 AND target = $2", systemTenant, id).Scan(&actor); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT string_agg(column_name, ' ' ORDER BY ordinal_position)
			FROM information_schema.columns WHERE table_name = 'shared_dashboards'`).Scan(&columns)
	}))
	if !strings.HasPrefix(actor, erasedActorPrefix) {
		t.Errorf("the audit log still says that %q shared it", actor)
	}
	if want := "id name version updated_at root"; columns != want {
		t.Errorf("shared_dashboards has the columns %q, want %q: one that names a person must be erased with the person", columns, want)
	}
}
