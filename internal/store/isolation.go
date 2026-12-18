package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// ErrPrivilegedRole means the database role can bypass row-level security, so tenant isolation would not hold.
var ErrPrivilegedRole = errors.New("store: the postgres role is a superuser or has BYPASSRLS; connect with mitoshi_role=mitoshi_app")

// CheckIsolation fails when st is a Postgres store whose effective role can bypass row-level security; other stores pass.
func CheckIsolation(ctx context.Context, st model.Store) error {
	p, ok := st.(*postgres)
	if !ok {
		return nil
	}
	var bypass bool
	if err := p.pool.QueryRow(ctx, "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&bypass); err != nil {
		return fmt.Errorf("store: cannot read the role privileges: %w", err)
	}
	if bypass {
		return ErrPrivilegedRole
	}
	return nil
}
