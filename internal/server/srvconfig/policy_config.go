package srvconfig

import (
	"errors"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const inlinePolicy = "inline"

func (c Config) policySource() (string, error) {
	switch {
	case c.Policy != nil && c.PolicyFile != "":
		return "", errors.New("config: set either policy or policy_file, not both")
	case c.Policy != nil:
		return inlinePolicy, c.Policy.Validate()
	}
	return c.PolicyFile, nil
}

// LoadedPolicy returns the inline policy of the config, the one in policy_file, or nil when neither is set.
func (c Config) LoadedPolicy() (*rbac.Policy, error) {
	if c.Policy != nil {
		p := *c.Policy
		p.Rules = slices.Clone(c.Policy.Rules)
		p.Normalize()
		return &p, nil
	}
	if c.PolicyFile == "" {
		return nil, nil
	}
	return rbac.LoadPolicy(c.PolicyFile)
}
