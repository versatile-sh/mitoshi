package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/github"
)

var (
	errNotFound = errors.New("not found")
	errInvalid  = errors.New("invalid arguments")
	repoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9._-]{1,100}$`)
	urlKeys     = []string{"url", "url_a", "url_b"}
)

// Scope pins a conversation to one tenant and, by default, to the repository it was opened on.
type Scope struct {
	Tenant string
	Repo   string
}

func (s Scope) owns(repo string) bool {
	owner, _, ok := strings.Cut(repo, "/")
	return ok && strings.EqualFold(owner, s.Tenant)
}

// Rewrite checks every repository and run URL in args against the tenant and fills an omitted repo with the context repository; a foreign one is "not found".
func (s Scope) Rewrite(schema, args json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(args)) == 0 {
		args = json.RawMessage("{}")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(args, &m); err != nil || m == nil {
		return nil, errInvalid
	}
	changed := false
	if raw, ok := m["repo"]; ok {
		var repo string
		if err := json.Unmarshal(raw, &repo); err != nil || !repoPattern.MatchString(repo) {
			return nil, errInvalid
		}
		if !s.owns(repo) {
			return nil, errNotFound
		}
	} else if hasProperty(schema, "repo") && s.Repo != "" {
		b, _ := json.Marshal(s.Repo)
		m["repo"] = b
		changed = true
	}
	for _, k := range urlKeys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var u string
		if err := json.Unmarshal(raw, &u); err != nil {
			return nil, errInvalid
		}
		repo, _, _, err := github.ParseRunURL(u)
		if err != nil {
			return nil, errInvalid
		}
		if !s.owns(repo) {
			return nil, errNotFound
		}
	}
	if !changed {
		return args, nil
	}
	return json.Marshal(m)
}

func hasProperty(schema json.RawMessage, name string) bool {
	var sc struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if json.Unmarshal(schema, &sc) != nil {
		return false
	}
	_, ok := sc.Properties[name]
	return ok
}
