package settings

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
)

type aiStore struct {
	s     Store
	actor func(context.Context) string
}

// AIPolicy adapts a Store to the policy.Store the assistant reads, keeping each organization's setting under the key "ai" in its own tenant scope; actor names who is editing.
func AIPolicy(s Store, actor func(context.Context) string) policy.Store {
	if actor == nil {
		actor = func(context.Context) string { return "system" }
	}
	return &aiStore{s: s, actor: actor}
}

func versioned(r Record) (policy.Versioned, error) {
	if r.Version == 0 {
		return policy.Versioned{}, nil
	}
	var set policy.Setting
	if err := json.Unmarshal(r.Body, &set); err != nil {
		return policy.Versioned{}, err
	}
	return policy.Versioned{Version: r.Version, Digest: r.Digest, Setting: set}, nil
}

func (a *aiStore) Get(ctx context.Context, tenant string) (policy.Versioned, error) {
	r, _, err := a.s.Get(ctx, strings.ToLower(tenant), KeyAI)
	if err != nil {
		return policy.Versioned{}, err
	}
	return versioned(r)
}

func (a *aiStore) Put(ctx context.Context, tenant string, expected int, next policy.Setting, digest func(policy.Setting) string, record func(before, after policy.Versioned) error) (policy.Versioned, error) {
	body, err := json.Marshal(next)
	if err != nil {
		return policy.Versioned{}, err
	}
	var hook func(before, after Record) error
	if record != nil {
		hook = func(before, after Record) error {
			b, err := versioned(before)
			if err != nil {
				return err
			}
			af, err := versioned(after)
			if err != nil {
				return err
			}
			return record(b, af)
		}
	}
	r, err := a.s.Put(ctx, Write{Scope: strings.ToLower(tenant), Key: KeyAI, Expected: expected, Body: body, Actor: a.actor(ctx), Digest: digest(next), Record: hook})
	if errors.Is(err, ErrConflict) {
		cur, gerr := versioned(r)
		if gerr != nil {
			return policy.Versioned{}, gerr
		}
		return cur, policy.ErrConflict
	}
	if err != nil {
		cur, _ := versioned(r)
		return cur, err
	}
	return versioned(r)
}
