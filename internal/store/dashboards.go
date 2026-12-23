package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const boardsFile = ".dashboards.json"

var (
	// ErrDashboardChanged reports an edit of a dashboard that somebody changed, removed or made in the meantime.
	ErrDashboardChanged = errors.New("store: the dashboard is not the one that was edited")
	// ErrDashboardsFull reports that the server keeps as many shared dashboards as it may.
	ErrDashboardsFull = errors.New("store: too many shared dashboards")
	// ErrInvalidDashboard reports a dashboard the store refuses to keep.
	ErrInvalidDashboard = errors.New("store: invalid dashboard")
)

// Dashboards keeps the dashboards that everybody on the server sees; Dashboards lists them by name and without their panels.
// An edit needs a request that may touch the rows of the server; it names the version it was made from, 0 for a new dashboard, and is refused when another one is there.
type Dashboards interface {
	Dashboards(ctx context.Context) ([]model.SharedBoard, error)
	Dashboard(ctx context.Context, id string) (model.SharedBoard, bool, error)
	PutDashboard(ctx context.Context, b model.SharedBoard, from int64) (model.SharedBoard, error)
	DropDashboard(ctx context.Context, id string, from int64) error
}

var (
	_ Dashboards = (*memory)(nil)
	_ Dashboards = (*fileStore)(nil)
	_ Dashboards = (*postgres)(nil)
)

func nextBoard(ctx context.Context, b model.SharedBoard, from int64) (model.SharedBoard, []byte, error) {
	if err := guardTenant(ctx, systemTenant); err != nil {
		return b, nil, err
	}
	b.UpdatedAt = b.UpdatedAt.UTC().Truncate(time.Millisecond)
	b.Version = max(from+1, b.UpdatedAt.UnixMilli())
	raw, err := json.Marshal(b.Root)
	if err != nil {
		return b, nil, err
	}
	if b.ID == "" || b.Name == "" || from < 0 || len(raw) > model.MaxSharedBoardBytes {
		return b, nil, ErrInvalidDashboard
	}
	return b, raw, nil
}

type boardBook []model.SharedBoard

func (b boardBook) at(id string) int {
	return slices.IndexFunc(b, func(x model.SharedBoard) bool { return x.ID == id })
}

func (b boardBook) isAt(id string, version int64) bool {
	i := b.at(id)
	if i < 0 {
		return version == 0
	}
	return b[i].Version == version
}

func (b boardBook) put(next model.SharedBoard, from int64) (boardBook, error) {
	switch {
	case !b.isAt(next.ID, from):
		return b, ErrDashboardChanged
	case from == 0 && len(b) >= model.MaxSharedBoards:
		return b, ErrDashboardsFull
	}
	left := slices.DeleteFunc(slices.Clone(b), func(x model.SharedBoard) bool { return x.ID == next.ID })
	return append(left, next), nil
}

func byName(a, b model.SharedBoard) int {
	if n := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); n != 0 {
		return n
	}
	return strings.Compare(a.ID, b.ID)
}

type localBoards struct {
	edit func(change func(boardBook) (boardBook, bool)) error
}

func (l localBoards) Dashboards(context.Context) ([]model.SharedBoard, error) {
	out := []model.SharedBoard{}
	err := l.edit(func(b boardBook) (boardBook, bool) {
		for _, x := range b {
			x.Root = model.BoardNode{}
			out = append(out, x)
		}
		return b, false
	})
	slices.SortFunc(out, byName)
	return out, err
}

func (l localBoards) Dashboard(_ context.Context, id string) (found model.SharedBoard, ok bool, _ error) {
	return found, ok, l.edit(func(b boardBook) (boardBook, bool) {
		if i := b.at(id); i >= 0 {
			found, ok = b[i], true
		}
		return b, false
	})
}

func (l localBoards) PutDashboard(ctx context.Context, b model.SharedBoard, from int64) (model.SharedBoard, error) {
	next, _, err := nextBoard(ctx, b, from)
	if err != nil {
		return model.SharedBoard{}, err
	}
	var refused error
	err = l.edit(func(have boardBook) (boardBook, bool) {
		have, refused = have.put(next, from)
		return have, refused == nil
	})
	return next, errors.Join(refused, err)
}

func (l localBoards) DropDashboard(ctx context.Context, id string, from int64) error {
	err := guardTenant(ctx, systemTenant)
	if err != nil {
		return err
	}
	var refused error
	err = l.edit(func(b boardBook) (boardBook, bool) {
		i := b.at(id)
		if i < 0 || b[i].Version != from {
			refused = ErrDashboardChanged
			return b, false
		}
		return slices.Delete(slices.Clone(b), i, i+1), true
	})
	return errors.Join(refused, err)
}

func (m *memory) editBoards(change func(boardBook) (boardBook, bool)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if next, changed := change(m.boards); changed {
		m.boards = next
	}
	return nil
}

func (f *fileStore) editBoards(change func(boardBook) (boardBook, bool)) error {
	path, err := f.contained(filepath.Join(f.dir, boardsFile))
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var b boardBook
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &b)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	next, changed := change(b)
	switch {
	case !changed:
		return nil
	case len(next) == 0:
		return writeAtomic(path, nil)
	}
	if raw, err = json.Marshal(next); err != nil {
		return err
	}
	return writeAtomic(path, [][]byte{raw})
}

func (p *postgres) Dashboards(ctx context.Context) (out []model.SharedBoard, _ error) {
	return out, p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id, name, version, updated_at FROM shared_dashboards ORDER BY lower(name), id")
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.SharedBoard, error) {
			var b model.SharedBoard
			err := row.Scan(&b.ID, &b.Name, &b.Version, &b.UpdatedAt)
			b.UpdatedAt = b.UpdatedAt.UTC()
			return b, err
		})
		return err
	})
}

func (p *postgres) Dashboard(ctx context.Context, id string) (model.SharedBoard, bool, error) {
	b := model.SharedBoard{ID: id}
	err := p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT name, version, updated_at, root FROM shared_dashboards WHERE id = $1", id).
			Scan(&b.Name, &b.Version, &b.UpdatedAt, &b.Root)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.SharedBoard{}, false, nil
	}
	b.UpdatedAt = b.UpdatedAt.UTC()
	return b, err == nil, err
}

func (p *postgres) PutDashboard(ctx context.Context, b model.SharedBoard, from int64) (model.SharedBoard, error) {
	next, raw, err := nextBoard(ctx, b, from)
	if err != nil {
		return model.SharedBoard{}, err
	}
	err = p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		if from == 0 {
			return addBoard(ctx, tx, next, raw)
		}
		tag, err := tx.Exec(ctx, "UPDATE shared_dashboards SET name = $2, version = $3, updated_at = $4, root = $5 WHERE id = $1 AND version = $6",
			next.ID, next.Name, next.Version, next.UpdatedAt, raw, from)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrDashboardChanged
		}
		return err
	})
	return next, err
}

func addBoard(ctx context.Context, tx pgx.Tx, b model.SharedBoard, raw []byte) error {
	n := 0
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM shared_dashboards WHERE id <> $1", b.ID).Scan(&n); err != nil {
		return err
	}
	if n >= model.MaxSharedBoards {
		return ErrDashboardsFull
	}
	tag, err := tx.Exec(ctx, "INSERT INTO shared_dashboards (id, name, version, updated_at, root) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING",
		b.ID, b.Name, b.Version, b.UpdatedAt, raw)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrDashboardChanged
	}
	return err
}

func (p *postgres) DropDashboard(ctx context.Context, id string, from int64) error {
	if err := guardTenant(ctx, systemTenant); err != nil {
		return err
	}
	return p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM shared_dashboards WHERE id = $1 AND version = $2", id, from)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrDashboardChanged
		}
		return err
	})
}
