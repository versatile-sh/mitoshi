package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const pgUniqueViolation = "23505"

type pgDirectory struct{ *postgresState }

func dirErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == pgUniqueViolation {
		return ErrDirExists
	}
	return err
}

const userColumns = `id, user_name, external_id, display_name, given_name, family_name, emails, active, blocked, version, created_at, modified_at`

func scanUser(row pgx.Row) (DirUser, error) {
	var u DirUser
	var emails []byte
	if err := row.Scan(&u.ID, &u.UserName, &u.ExternalID, &u.DisplayName, &u.GivenName, &u.FamilyName, &emails, &u.Active, &u.Blocked, &u.Version, &u.Created, &u.Modified); err != nil {
		return DirUser{}, err
	}
	if err := json.Unmarshal(emails, &u.Emails); err != nil {
		return DirUser{}, err
	}
	return u, nil
}

func (p pgDirectory) CreateUser(ctx context.Context, u DirUser) (DirUser, error) {
	emails, err := json.Marshal(nonNilEmails(u.Emails))
	if err != nil {
		return DirUser{}, err
	}
	u.Version = 1
	err = p.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO scim_users (`+userColumns+`, keys) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			u.ID, u.UserName, u.ExternalID, u.DisplayName, u.GivenName, u.FamilyName, emails, u.Active, nonNilStrings(u.Blocked), u.Version, u.Created, u.Modified, u.Keys())
		return err
	})
	if err != nil {
		return DirUser{}, dirErr(err)
	}
	return u, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilEmails(e []DirEmail) []DirEmail {
	if e == nil {
		return []DirEmail{}
	}
	return e
}

func (p pgDirectory) UpdateUser(ctx context.Context, u DirUser) (DirUser, error) {
	emails, err := json.Marshal(nonNilEmails(u.Emails))
	if err != nil {
		return DirUser{}, err
	}
	var out DirUser
	err = p.tx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `UPDATE scim_users SET user_name=$3, external_id=$4, display_name=$5, given_name=$6, family_name=$7,
			emails=$8, keys=$9, active=$10, blocked=$11, version=version+1, modified_at=$12
			WHERE id=$1 AND version=$2 RETURNING `+userColumns, u.ID, u.Version, u.UserName, u.ExternalID, u.DisplayName, u.GivenName, u.FamilyName,
			emails, u.Keys(), u.Active, nonNilStrings(u.Blocked), u.Modified)
		var err error
		out, err = scanUser(row)
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM scim_users WHERE id=$1)`, u.ID).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return ErrDirStale
			}
			return ErrDirMissing
		}
		return err
	})
	if err != nil {
		return DirUser{}, dirErr(err)
	}
	return out, nil
}

func (p pgDirectory) GetUser(ctx context.Context, id string) (DirUser, bool, error) {
	var u DirUser
	found := true
	err := p.tx(ctx, func(tx pgx.Tx) error {
		var err error
		u, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM scim_users WHERE id=$1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			found = false
			return nil
		}
		return err
	})
	return u, found && err == nil, err
}

func filterSQL(f []DirFilter, columns map[string]string, start int) (string, []any, error) {
	var parts []string
	var args []any
	for _, x := range f {
		col, ok := columns[x.Field]
		if !ok {
			return "", nil, fmt.Errorf("state: directory cannot filter on %q", x.Field)
		}
		args = append(args, strings.ToLower(x.Value))
		parts = append(parts, fmt.Sprintf(col, start+len(args)-1))
	}
	if len(parts) == 0 {
		return "TRUE", nil, nil
	}
	return strings.Join(parts, " AND "), args, nil
}

var userFilterColumns = map[string]string{
	DirFieldID:         "lower(id) = $%d",
	DirFieldUserName:   "lower(user_name) = $%d",
	DirFieldExternalID: "(external_id <> '' AND lower(external_id) = $%d)",
	DirFieldDisplay:    "lower(display_name) = $%d",
	DirFieldEmail:      "EXISTS (SELECT 1 FROM jsonb_array_elements(emails) e WHERE lower(e->>'value') = $%d)",
}

var groupFilterColumns = map[string]string{
	DirFieldID:         "lower(id) = $%d",
	DirFieldExternalID: "(external_id <> '' AND lower(external_id) = $%d)",
	DirFieldDisplay:    "lower(display_name) = $%d",
}

func (p pgDirectory) ListUsers(ctx context.Context, f []DirFilter, offset, limit int) ([]DirUser, int, error) {
	var out []DirUser
	var total int
	err := p.tx(ctx, func(tx pgx.Tx) error {
		where, args, err := filterSQL(f, userFilterColumns, 1)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM scim_users WHERE `+where, args...).Scan(&total); err != nil {
			return err
		}
		args = append(args, max(limit, 0), max(offset, 0))
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT `+userColumns+` FROM scim_users WHERE `+where+` ORDER BY created_at, id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			u, err := scanUser(rows)
			if err != nil {
				return err
			}
			out = append(out, u)
		}
		return rows.Err()
	})
	return out, total, err
}

func (p pgDirectory) DeleteUser(ctx context.Context, id string) (bool, error) {
	var n int64
	err := p.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE scim_groups SET version=version+1, modified_at=now() WHERE id IN (SELECT group_id FROM scim_group_members WHERE user_id=$1)`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM scim_users WHERE id=$1`, id)
		n = tag.RowsAffected()
		return err
	})
	return n > 0, err
}

func memberIDs(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	rows, err := tx.Query(ctx, `SELECT group_id, user_id FROM scim_group_members WHERE group_id = ANY($1) ORDER BY user_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g, u string
		if err := rows.Scan(&g, &u); err != nil {
			return nil, err
		}
		out[g] = append(out[g], u)
	}
	return out, rows.Err()
}

func writeMembers(ctx context.Context, tx pgx.Tx, id string, members []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM scim_group_members WHERE group_id=$1`, id); err != nil {
		return err
	}
	if len(members) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO scim_group_members (group_id, user_id) SELECT $1, unnest($2::text[])`, id, members)
	return err
}

func (p pgDirectory) CreateGroup(ctx context.Context, g DirGroup) (DirGroup, error) {
	g.Version = 1
	g.Members = uniqueMembers(g.Members)
	err := p.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO scim_groups (id, display_name, external_id, version, created_at, modified_at) VALUES ($1,$2,$3,$4,$5,$6)`,
			g.ID, g.DisplayName, g.ExternalID, g.Version, g.Created, g.Modified); err != nil {
			return err
		}
		return writeMembers(ctx, tx, g.ID, g.Members)
	})
	if err != nil {
		return DirGroup{}, dirErr(err)
	}
	return g, nil
}

func (p pgDirectory) UpdateGroup(ctx context.Context, g DirGroup) (DirGroup, error) {
	g.Members = uniqueMembers(g.Members)
	var out DirGroup
	err := p.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE scim_groups SET display_name=$3, external_id=$4, version=version+1, modified_at=$5
			WHERE id=$1 AND version=$2 RETURNING id, display_name, external_id, version, created_at, modified_at`,
			g.ID, g.Version, g.DisplayName, g.ExternalID, g.Modified).Scan(&out.ID, &out.DisplayName, &out.ExternalID, &out.Version, &out.Created, &out.Modified)
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM scim_groups WHERE id=$1)`, g.ID).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return ErrDirStale
			}
			return ErrDirMissing
		}
		if err != nil {
			return err
		}
		out.Members = g.Members
		return writeMembers(ctx, tx, g.ID, g.Members)
	})
	if err != nil {
		return DirGroup{}, dirErr(err)
	}
	return out, nil
}

func (p pgDirectory) GetGroup(ctx context.Context, id string) (DirGroup, bool, error) {
	var g DirGroup
	found := true
	err := p.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id, display_name, external_id, version, created_at, modified_at FROM scim_groups WHERE id=$1`, id).
			Scan(&g.ID, &g.DisplayName, &g.ExternalID, &g.Version, &g.Created, &g.Modified)
		if errors.Is(err, pgx.ErrNoRows) {
			found = false
			return nil
		}
		if err != nil {
			return err
		}
		m, err := memberIDs(ctx, tx, []string{id})
		g.Members = m[id]
		return err
	})
	return g, found && err == nil, err
}

func (p pgDirectory) ListGroups(ctx context.Context, f []DirFilter, offset, limit int) ([]DirGroup, int, error) {
	var out []DirGroup
	var total int
	err := p.tx(ctx, func(tx pgx.Tx) error {
		where, args, err := filterSQL(f, groupFilterColumns, 1)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM scim_groups WHERE `+where, args...).Scan(&total); err != nil {
			return err
		}
		args = append(args, max(limit, 0), max(offset, 0))
		rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT id, display_name, external_id, version, created_at, modified_at FROM scim_groups WHERE `+where+` ORDER BY created_at, id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var g DirGroup
			if err := rows.Scan(&g.ID, &g.DisplayName, &g.ExternalID, &g.Version, &g.Created, &g.Modified); err != nil {
				rows.Close()
				return err
			}
			out = append(out, g)
			ids = append(ids, g.ID)
		}
		rows.Close()
		if err := rows.Err(); err != nil || len(ids) == 0 {
			return err
		}
		m, err := memberIDs(ctx, tx, ids)
		for i := range out {
			out[i].Members = m[out[i].ID]
		}
		return err
	})
	return out, total, err
}

func (p pgDirectory) DeleteGroup(ctx context.Context, id string) (bool, error) {
	var n int64
	err := p.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM scim_groups WHERE id=$1`, id)
		n = tag.RowsAffected()
		return err
	})
	return n > 0, err
}

func (p pgDirectory) Mark(ctx context.Context) (uint64, error) {
	var text string
	err := p.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT concat_ws('/',
			(SELECT concat_ws(',', count(*), sum(version), max(modified_at)) FROM scim_users),
			(SELECT concat_ws(',', count(*), sum(version), max(modified_at)) FROM scim_groups),
			(SELECT count(*) FROM scim_group_members))`).Scan(&text)
	})
	h := fnv.New64a()
	_, _ = h.Write([]byte(text))
	return h.Sum64(), err
}

func (p pgDirectory) GroupNamesOf(ctx context.Context, identities []string) ([]string, error) {
	keys := make([]string, 0, len(identities))
	for _, i := range identities {
		if i != "" {
			keys = append(keys, lower(i))
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	var out []string
	err := p.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT g.display_name FROM scim_groups g
			JOIN scim_group_members m ON m.group_id = g.id
			JOIN scim_users u ON u.id = m.user_id
			WHERE u.active AND u.keys && $1::text[] ORDER BY g.display_name`, keys)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return err
			}
			out = append(out, n)
		}
		return rows.Err()
	})
	return out, err
}
