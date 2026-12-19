package server

import (
	"errors"
	"slices"
)

const inlinePolicy = "inline"

func (c Config) policySource() (string, error) {
	switch {
	case c.Policy != nil && c.PolicyFile != "":
		return "", errors.New("config: set either policy or policy_file, not both")
	case c.Policy != nil:
		return inlinePolicy, c.Policy.validate()
	}
	return c.PolicyFile, nil
}

// LoadedPolicy returns the inline policy of the config, the one in policy_file, or nil when neither is set.
func (c Config) LoadedPolicy() (*Policy, error) {
	if c.Policy != nil {
		p := *c.Policy
		p.Rules = slices.Clone(c.Policy.Rules)
		p.normalize()
		return &p, nil
	}
	if c.PolicyFile == "" {
		return nil, nil
	}
	return LoadPolicy(c.PolicyFile)
}
