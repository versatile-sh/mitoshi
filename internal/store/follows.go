package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/reach"
)

const (
	followsFile    = ".follows.json"
	personKeyLen   = 64
	maxFollowSinks = 64
	maxSinkName    = 512
)

// ErrInvalidFollow reports a follow the store refuses to keep.
var ErrInvalidFollow = errors.New("store: invalid follow")

// FollowsEraser deletes everything one user follows and reports how many runs that were; a dry run only counts.
type FollowsEraser interface {
	EraseFollows(ctx context.Context, user string, dry bool) (int, error)
}

var (
	_ model.FollowStore = (*memory)(nil)
	_ model.FollowStore = (*fileStore)(nil)
	_ model.FollowStore = (*postgres)(nil)
	_ FollowsEraser     = (*memory)(nil)
	_ FollowsEraser     = (*fileStore)(nil)
	_ FollowsEraser     = (*postgres)(nil)
)

func validPerson(key string) error {
	if len(key) != personKeyLen {
		return ErrInvalidUser
	}
	return nil
}

func validFollow(f model.Follow) error {
	if err := validPerson(f.Person); err != nil {
		return err
	}
	if f.ID <= 0 || len(f.Sinks) > maxFollowSinks || slices.ContainsFunc(f.Sinks, func(s string) bool { return s == "" || len(s) > maxSinkName }) {
		return ErrInvalidFollow
	}
	return nil
}

type followBook []model.Follow

func (b followBook) of(person string) []model.Follow {
	return slices.DeleteFunc(slices.Clone(b), func(f model.Follow) bool { return f.Person != person })
}

func (b followBook) put(f model.Follow) (followBook, model.Follow) {
	for i, have := range b {
		if have.Person != f.Person || !have.Is(f.Repo, f.ID) {
			continue
		}
		have.Repo = f.Repo
		have.Choose(f.Sinks)
		b = slices.Clone(b)
		b[i] = have
		return b, have
	}
	f.Sinks, f.Tell = slices.Clone(f.Sinks), slices.Clone(f.Tell)
	return append(slices.Clip(b), f), f
}

func (b followBook) without(match func(model.Follow) bool) (followBook, int) {
	left := slices.DeleteFunc(slices.Clone(b), match)
	return left, len(b) - len(left)
}

func (b followBook) change(repo string, id int64, change func(f *model.Follow) bool) (followBook, bool) {
	next, changed := slices.Clone(b), false
	for i := range next {
		if next[i].Is(repo, id) && change(&next[i]) {
			changed = true
		}
	}
	return next, changed
}

func seenAs(st model.FollowState, again bool) func(*model.Follow) bool {
	return func(f *model.Follow) bool {
		if f.State = st; again {
			f.Tell = slices.Clone(f.Sinks)
		}
		return true
	}
}

func passed(attempt int, sink string, back bool) func(*model.Follow) bool {
	return func(f *model.Follow) bool {
		if f.State.Attempt != attempt || slices.Contains(f.Tell, sink) == back {
			return false
		}
		f.Pass(sink, back)
		return true
	}
}

type localFollows struct {
	edit func(change func(followBook) (followBook, bool)) error
}

func (l localFollows) read(pick func(followBook) []model.Follow) (out []model.Follow, _ error) {
	return out, l.edit(func(b followBook) (followBook, bool) {
		out = pick(b)
		return b, false
	})
}

func (l localFollows) change(ctx context.Context, repo string, id int64, change func(*model.Follow) bool) (changed bool, _ error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return false, err
	}
	err := l.edit(func(b followBook) (followBook, bool) {
		b, changed = b.change(repo, id, change)
		return b, changed
	})
	return changed && err == nil, err
}

func (l localFollows) erase(match func(model.Follow) bool, dry bool) (n int, _ error) {
	return n, l.edit(func(b followBook) (followBook, bool) {
		b, n = b.without(match)
		return b, n > 0 && !dry
	})
}

func (l localFollows) Follows(_ context.Context, person string) ([]model.Follow, error) {
	if err := validPerson(person); err != nil {
		return nil, err
	}
	return l.read(func(b followBook) []model.Follow { return b.of(person) })
}

func (l localFollows) AllFollows(ctx context.Context) ([]model.Follow, error) {
	if err := reach.All(ctx); err != nil {
		return nil, err
	}
	return l.read(func(b followBook) []model.Follow { return slices.Clone(b) })
}

func (l localFollows) PutFollow(ctx context.Context, f model.Follow) (model.Follow, error) {
	if _, err := tenantForRepo(ctx, f.Repo); err != nil {
		return model.Follow{}, err
	}
	if err := validFollow(f); err != nil {
		return model.Follow{}, err
	}
	err := l.edit(func(b followBook) (followBook, bool) {
		b, f = b.put(f)
		return b, true
	})
	return f, err
}

func (l localFollows) DropFollow(_ context.Context, person, repo string, id int64) error {
	if err := validPerson(person); err != nil {
		return err
	}
	_, err := l.erase(func(f model.Follow) bool { return f.Person == person && f.Is(repo, id) }, false)
	return err
}

func (l localFollows) SetFollowState(ctx context.Context, repo string, id int64, st model.FollowState, again bool) error {
	_, err := l.change(ctx, repo, id, seenAs(st, again))
	return err
}

func (l localFollows) TakeTell(ctx context.Context, repo string, id int64, attempt int, sink string) (bool, error) {
	return l.change(ctx, repo, id, passed(attempt, sink, false))
}

func (l localFollows) GiveTell(ctx context.Context, repo string, id int64, attempt int, sink string) error {
	_, err := l.change(ctx, repo, id, passed(attempt, sink, true))
	return err
}

func (l localFollows) EraseFollows(_ context.Context, user string, dry bool) (int, error) {
	key, err := UserKey(user)
	if err != nil {
		return 0, err
	}
	return l.erase(func(f model.Follow) bool { return f.Person == key }, dry)
}

func (m *memory) editFollows(change func(followBook) (followBook, bool)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if next, changed := change(m.follows); changed {
		m.follows = next
	}
	return nil
}

func (f *fileStore) editFollows(change func(followBook) (followBook, bool)) error {
	path, err := f.contained(filepath.Join(f.dir, followsFile))
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var b followBook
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

const followColumns = "user_key, name, run_id, sinks, tell, followed_at, state"

func scanFollows(rows pgx.Rows) ([]model.Follow, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (model.Follow, error) {
		var f model.Follow
		return f, row.Scan(&f.Person, &f.Repo, &f.ID, &f.Sinks, &f.Tell, &f.FollowedAt, &f.State)
	})
}

func (p *postgres) Follows(ctx context.Context, person string) (out []model.Follow, _ error) {
	if err := validPerson(person); err != nil {
		return nil, err
	}
	return out, p.withUser(ctx, person, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+followColumns+" FROM run_follows WHERE user_key = $1", person)
		if err == nil {
			out, err = scanFollows(rows)
		}
		return err
	})
}

func (p *postgres) AllFollows(ctx context.Context) (out []model.Follow, _ error) {
	return out, p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+followColumns+" FROM run_follows")
		if err == nil {
			out, err = scanFollows(rows)
		}
		return err
	})
}

func (p *postgres) PutFollow(ctx context.Context, f model.Follow) (model.Follow, error) {
	tenant, err := tenantForRepo(ctx, f.Repo)
	if err != nil {
		return model.Follow{}, err
	}
	if err := validFollow(f); err != nil {
		return model.Follow{}, err
	}
	err = p.withUser(ctx, f.Person, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO run_follows AS have (tenant, user_key, repo, name, run_id, attempt, sinks, tell, followed_at, state)
			VALUES ($1,$2,lower($3),$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (user_key, repo, run_id) DO UPDATE SET name = EXCLUDED.name, sinks = EXCLUDED.sinks, updated_at = now(),
			tell = CASE WHEN have.state->>'status' = 'completed' THEN ARRAY(SELECT s FROM unnest(have.tell) s WHERE s = ANY(EXCLUDED.sinks)) ELSE EXCLUDED.sinks END
			RETURNING tell, followed_at, state`,
			tenant, f.Person, f.Repo, f.ID, f.State.Attempt, nonNil(f.Sinks), nonNil(f.Tell), f.FollowedAt, f.State).Scan(&f.Tell, &f.FollowedAt, &f.State)
	})
	return f, err
}

func (p *postgres) DropFollow(ctx context.Context, person, repo string, id int64) error {
	if err := validPerson(person); err != nil {
		return err
	}
	return p.withUser(ctx, person, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "DELETE FROM run_follows WHERE user_key = $1 AND repo = lower($2) AND run_id = $3", person, repo, id)
		return err
	})
}

func (p *postgres) changeFollows(ctx context.Context, repo string, id int64, set string, args ...any) (bool, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return false, err
	}
	changed := false
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE run_follows SET updated_at = now(), "+set, append([]any{strings.ToLower(repo), id}, args...)...)
		changed = tag.RowsAffected() > 0
		return err
	})
	return changed, err
}

func (p *postgres) SetFollowState(ctx context.Context, repo string, id int64, st model.FollowState, again bool) error {
	_, err := p.changeFollows(ctx, repo, id, "attempt = $3, state = $4, tell = CASE WHEN $5 THEN sinks ELSE tell END WHERE repo = $1 AND run_id = $2", st.Attempt, st, again)
	return err
}

func (p *postgres) TakeTell(ctx context.Context, repo string, id int64, attempt int, sink string) (bool, error) {
	return p.changeFollows(ctx, repo, id, "tell = array_remove(tell, $4::text) WHERE repo = $1 AND run_id = $2 AND attempt = $3 AND $4::text = ANY(tell)", attempt, sink)
}

func (p *postgres) GiveTell(ctx context.Context, repo string, id int64, attempt int, sink string) error {
	_, err := p.changeFollows(ctx, repo, id, "tell = array_append(tell, $4::text) WHERE repo = $1 AND run_id = $2 AND attempt = $3 AND $4::text = ANY(sinks) AND NOT $4::text = ANY(tell)", attempt, sink)
	return err
}

func (p *postgres) EraseFollows(ctx context.Context, user string, dry bool) (int, error) {
	key, err := UserKey(user)
	if err != nil {
		return 0, err
	}
	n := 0
	return n, p.withUser(ctx, key, func(tx pgx.Tx) error {
		if dry {
			return tx.QueryRow(ctx, "SELECT count(*) FROM run_follows WHERE user_key = $1", key).Scan(&n)
		}
		tag, err := tx.Exec(ctx, "DELETE FROM run_follows WHERE user_key = $1", key)
		n = int(tag.RowsAffected())
		return err
	})
}
