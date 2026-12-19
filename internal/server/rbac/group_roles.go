package rbac

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/core"
)

// GroupRole gives a role to every member of one SCIM group, optionally limited to repository globs.
type GroupRole struct {
	Group string   `json:"group"`
	Role  string   `json:"role"`
	Repos GlobList `json:"repos,omitempty"`
}

// ValidateGroupRoles checks a SCIM group-to-role mapping against the same limits bindings use.
func ValidateGroupRoles(list []GroupRole) error {
	if len(list) > maxBindings {
		return fmt.Errorf("group role: at most %d mappings", maxBindings)
	}
	for i, g := range list {
		if err := g.validate(); err != nil {
			return fmt.Errorf("group role %d: %w", i+1, err)
		}
	}
	return nil
}

func (g GroupRole) validate() error {
	if strings.TrimSpace(g.Group) == "" || len(g.Group) > core.MaxClaimLen {
		return errors.New("group is required and must be short")
	}
	if _, ok := RoleActions[g.Role]; !ok {
		return fmt.Errorf("unknown role %q", g.Role)
	}
	if len(g.Repos) > maxGlobs {
		return errors.New("too many repos globs")
	}
	for _, p := range g.Repos {
		if p == "" || len(p) > maxBindingGlob {
			return errors.New("repos glob is empty or too long")
		}
		if _, err := path.Match(strings.ToLower(p), "x"); err != nil {
			return fmt.Errorf("bad repos glob %q", p)
		}
	}
	return nil
}

// GroupGrants returns one grant, sourced "scim", for every mapping whose group is one of groups (case-insensitive).
func GroupGrants(roles []GroupRole, groups []string) []Grant {
	var out []Grant
	for _, r := range roles {
		for _, name := range groups {
			if strings.EqualFold(r.Group, name) {
				out = append(out, Grant{Role: r.Role, Repos: append([]string(nil), r.Repos...), Source: "scim: group=" + r.Group})
				break
			}
		}
	}
	return out
}
