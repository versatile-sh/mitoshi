package api

import (
	"net/http"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/dto"
)

func (s *Handlers) sinksFor(r *http.Request, specs []notify.Spec) func(repo string) bool {
	var visible []string
	if slices.ContainsFunc(specs, func(sp notify.Spec) bool { return len(sp.Repos) > 0 }) {
		visible = s.visibleRepos(r, false, "")
	}
	return s.sinkReader(visible)
}

// EndSinks lists the sinks that the caller can choose to tell how a run ended, under the names the page shows them with.
// One that is not ready, or that takes only repositories this caller may not read, is left out.
func (s *Handlers) EndSinks(r *http.Request) []notify.Spec {
	ac := s.actions()
	if ac == nil {
		return nil
	}
	var out []notify.Spec
	specs := ac.SinkSpecs()
	for _, v := range dto.MaskSinks(specs, s.sinksFor(r, specs)) {
		if v.Problem == "" && v.Spec.TellsEnds() {
			v.Spec.Name = v.ID
			out = append(out, v.Spec)
		}
	}
	return out
}
