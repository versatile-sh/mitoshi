package server

import (
	"net/url"
	"os"
	"strconv"

	"github.com/versatile-sh/versatile-actions/internal/notify"
)

type sinkView struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	On      []string `json:"on"`
	Enabled bool     `json:"enabled"`
}

func hostOnly(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func maskSinks(specs []notify.Spec) []sinkView {
	out := make([]sinkView, 0, len(specs))
	for i, sp := range specs {
		id := sp.Name
		if id == "" {
			id = sp.Type + "-" + strconv.Itoa(i+1)
		}
		on := sp.On
		if on == nil {
			on = []string{notify.EventFailure}
		}
		out = append(out, sinkView{ID: id, Kind: sp.Type, Target: hostOnly(os.Getenv(sp.URLEnv)), On: on, Enabled: true})
	}
	return out
}
