package dto

import (
	"net/url"
	"os"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

type sinkView struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	On      []string `json:"on"`
	Enabled bool     `json:"enabled"`
}

// hostOnly returns the host name of raw, or an empty string when raw does not parse.
func hostOnly(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// MaskSinks converts notification specs to views that show only the host of each target, never its full URL.
func MaskSinks(specs []notify.Spec) []sinkView {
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
