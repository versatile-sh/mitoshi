package dto

import (
	"net/url"
	"os"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

type sinkView struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	On      []string `json:"on"`
	Repos   []string `json:"repos"`
	Hidden  int      `json:"repos_hidden,omitempty"`
	Enabled bool     `json:"enabled"`
	Problem string   `json:"problem,omitempty"`

	Spec notify.Spec `json:"-"`
}

// hostOnly returns the host name of raw, or an empty string when raw does not parse.
func hostOnly(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// AllSinks tells MaskSinks to show every sink with the repositories it lists.
func AllSinks(string) bool { return true }

// MaskSinks shows of a target only its host, and leaves out the repositories, and the sinks with no other one, that readable refuses.
func MaskSinks(specs []notify.Spec, readable func(repo string) bool) []sinkView {
	out := make([]sinkView, 0, len(specs))
	for i, sp := range specs {
		repos := slices.DeleteFunc(append([]string{}, sp.Repos...), func(repo string) bool { return !readable(repo) })
		if len(repos) == 0 && len(sp.Repos) > 0 {
			continue
		}
		on := sp.On
		if on == nil {
			on = []string{notify.EventFailure}
		}
		v := sinkView{ID: sp.Label(i), Kind: sp.Type, Target: hostOnly(sp.Endpoint(os.Getenv)), On: on, Repos: repos, Hidden: len(sp.Repos) - len(repos), Enabled: true, Spec: sp}
		if err := sp.Ready(os.Getenv); err != nil {
			v.Problem = err.Error()
		}
		out = append(out, v)
	}
	return out
}
