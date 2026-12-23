package api

import (
	"net/http"
	"strconv"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const (
	maxAnnotationJobs = 40
	annotationLanes   = 4
	runExtrasMaxAge   = "private, max-age=60"
)

// RunArtifacts serves the artifacts a run uploaded, read when the panel opens; downloads stay on the provider.
func (s *Handlers) RunArtifacts(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	if s.opt.LocalRuns && sources.IsLocalRepo(v.Run.Repo) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	d, found := s.diagSource(v.Run.Repo)
	var as model.ArtifactSource
	if found {
		as, _ = d.(model.ArtifactSource)
	}
	if as == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	ctx := model.WithEnded(r.Context(), v.Run.CompletedAt)
	list, truncated, err := as.RunArtifacts(ctx, v.Run.Repo, v.Run.ID)
	if err != nil {
		s.log.Warn("run artifacts failed", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "artifacts unavailable")
		return
	}
	if list == nil {
		list = []model.Artifact{}
	}
	link := ""
	if runHost(v.Run) != "" {
		link = v.Run.URL + "#artifacts"
	}
	out := model.RunArtifacts{URL: link, Artifacts: list, Truncated: truncated}
	out.Freshness = freshness(ctx)
	writeExtras(w, out.Freshness, out)
}

type jobNotes struct {
	notes []model.Annotation
	err   error
}

// RunAnnotations serves the check-run annotations of the jobs of a run, read when the jobs open; jobs and annotations are capped.
func (s *Handlers) RunAnnotations(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	d, found := s.diagSource(v.Run.Repo)
	if !found || (s.opt.LocalRuns && sources.IsLocalRepo(v.Run.Repo)) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	var jobs []model.Job
	for _, j := range v.Run.Jobs {
		if j.Status != model.StatusQueued && j.Status != model.StatusWaiting && j.Status != model.StatusPending {
			jobs = append(jobs, j)
		}
	}
	out := model.RunAnnotations{Jobs: []model.JobAnnotations{}, Truncated: len(jobs) > maxAnnotationJobs}
	if out.Truncated {
		jobs = jobs[:maxAnnotationJobs]
	}
	got := make([]jobNotes, len(jobs))
	ctx := r.Context()
	sem := make(chan struct{}, annotationLanes)
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			notes, err := d.Annotations(model.WithEnded(ctx, j.CompletedAt), v.Run.Repo, j.ID)
			got[i] = jobNotes{notes: notes, err: err}
		}()
	}
	wg.Wait()
	var failed error
	read := 0
	for i, g := range got {
		if g.err != nil {
			s.log.Warn("run annotations failed", "repo", v.Run.Repo, "run", v.Run.ID, "job", jobs[i].ID, "err", g.err.Error())
			failed = g.err
			continue
		}
		read++
		if len(g.notes) == 0 {
			continue
		}
		for k := range g.notes {
			g.notes[k].URL = noteURL(v.Run, g.notes[k])
		}
		out.Jobs = append(out.Jobs, model.JobAnnotations{JobID: jobs[i].ID, Count: len(g.notes), Annotations: g.notes})
	}
	if failed != nil && read == 0 {
		httpx.UpstreamProblem(s.now, w, r, failed, "annotations unavailable")
		return
	}
	if failed != nil {
		out.Truncated = true
	}
	out.Freshness = freshness(ctx)
	writeExtras(w, out.Freshness, out)
}

// writeExtras lets the browser keep v for a minute, unless GitHub is being asked behind it: then it may be outdated in a moment.
func writeExtras(w http.ResponseWriter, f model.Freshness, v any) {
	if f.Reading == 0 {
		w.Header().Set("Cache-Control", runExtrasMaxAge)
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

func noteURL(run model.Run, a model.Annotation) string {
	u := blobURL(run, a.Path)
	if u == "" || a.StartLine <= 0 {
		return u
	}
	u += "#L" + strconv.Itoa(a.StartLine)
	if a.EndLine > a.StartLine {
		u += "-L" + strconv.Itoa(a.EndLine)
	}
	return u
}
