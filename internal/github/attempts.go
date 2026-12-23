package github

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	uploadGrace = 5 * time.Second
	stepLag     = 5 * time.Second
	clockSlack  = time.Second
	maxJobLists = 10
)

var nameWords = regexp.MustCompile(`e2e|[a-z]+|[0-9]+`)

type upload struct {
	wireRunArtifact
	attempt int
	earlier bool
	makers  []string
	left    string
}

type jobRun struct {
	model.Job
	words []string
}

func wordsOf(name string) []string {
	words := nameWords.FindAllString(strings.ToLower(name), -1)
	slices.Sort(words)
	return slices.Compact(words)
}

func jobRuns(jobs []model.Job) []jobRun {
	out := make([]jobRun, len(jobs))
	for i, j := range jobs {
		out[i] = jobRun{Job: j, words: wordsOf(j.Name)}
	}
	return out
}

func makersOf(a wireRunArtifact, jobs []jobRun) []jobRun {
	first, last := a.CreatedAt.Add(-clockSlack), a.CreatedAt.Add(clockSlack)
	during := func(start, end *time.Time, latest time.Time) bool {
		return start != nil && end != nil && !start.After(last) && !end.Before(first) && !end.After(latest)
	}
	list := slices.DeleteFunc(slices.Clone(jobs), func(j jobRun) bool {
		return !slices.ContainsFunc(j.Steps, func(s model.Step) bool { return during(s.StartedAt, s.CompletedAt, a.CreatedAt.Add(stepLag)) })
	})
	if len(list) == 0 {
		list = slices.DeleteFunc(slices.Clone(jobs), func(j jobRun) bool {
			return j.CompletedAt == nil || !during(j.StartedAt, j.CompletedAt, *j.CompletedAt)
		})
	}
	return closest(a.Name, list)
}

func closest(name string, jobs []jobRun) (out []jobRun) {
	words, most := wordsOf(name), 0
	for _, j := range jobs {
		same := 0
		for _, w := range j.words {
			if slices.Contains(words, w) {
				same++
			}
		}
		if same > most {
			most, out = same, nil
		}
		if same == most {
			out = append(out, j)
		}
	}
	return out
}

func names(jobs []jobRun) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.Name
	}
	return out
}

type jobList struct {
	jobs    []jobRun
	created time.Time
	err     error
}

type attempts struct {
	src   *source
	run   model.Run
	now   []jobRun
	whole bool
	lists map[int]jobList
}

func (h *attempts) list(ctx context.Context, attempt int) jobList {
	if l, ok := h.lists[attempt]; ok {
		return l
	}
	if len(h.lists) == maxJobLists {
		return jobList{err: errTooManyReads}
	}
	if attempt < h.run.Attempt {
		h.src.c.finished(ctx, h.run.Repo, h.run.ID, attempt, nil)
	}
	var l jobList
	raw, err := h.src.jobs(ctx, h.run.Repo, h.run.WorkflowPath, h.run.ID, attempt)
	if err == nil {
		l, err = jobListOf(raw)
	}
	l.err = err
	h.lists[attempt] = l
	return l
}

func jobListOf(raw []byte) (l jobList, err error) {
	var page struct {
		Jobs []wireJob `json:"jobs"`
	}
	if json.Unmarshal(raw, &page) != nil {
		return l, errors.New("github: decoding jobs failed")
	}
	jobs := make([]model.Job, len(page.Jobs))
	for i, j := range page.Jobs {
		if jobs[i] = convertJob(j); l.created.IsZero() || j.CreatedAt.Before(l.created) {
			l.created = j.CreatedAt
		}
	}
	l.jobs = jobRuns(jobs)
	return l, nil
}

func (h *attempts) madeIn(ctx context.Context, at time.Time) (attempt int, err error) {
	attempt = 1 + sort.Search(h.run.Attempt-2, func(i int) bool {
		l := h.list(ctx, i+2)
		if l.err != nil {
			err = l.err
		}
		return l.err != nil || l.created.After(at)
	})
	return attempt, err
}

func (h *attempts) kept(ctx context.Context, j jobRun) (bool, error) {
	if !h.whole && !slices.ContainsFunc(h.now, func(o jobRun) bool { return o.Name == j.Name }) {
		l := h.list(ctx, h.run.Attempt)
		if l.err != nil {
			return false, l.err
		}
		h.now, h.whole = l.jobs, true
	}
	return slices.ContainsFunc(h.now, func(o jobRun) bool {
		return o.Name == j.Name && o.StartedAt != nil && j.StartedAt != nil && o.StartedAt.Equal(*j.StartedAt)
	}), nil
}

func (h *attempts) judge(ctx context.Context, a *upload) error {
	attempt, err := h.madeIn(ctx, *a.CreatedAt)
	if err != nil {
		return err
	}
	a.attempt = attempt
	l := h.list(ctx, attempt)
	if l.err != nil {
		return l.err
	}
	jobs, kept := makersOf(a.wireRunArtifact, l.jobs), 0
	for _, j := range jobs {
		ok, err := h.kept(ctx, j)
		if err != nil {
			return err
		}
		if ok {
			kept++
		}
	}
	switch a.makers = names(jobs); {
	case len(jobs) == 0, kept > 0 && kept < len(jobs):
		a.left = model.SkipMaybeRanAgain
	case kept == 0:
		a.left = model.SkipRanAgain
	}
	return nil
}

func attemptNumbers(old, next string) (from, to int, ok bool) {
	digit := func(c byte) bool { return '0' <= c && c <= '9' }
	short, head, tail := min(len(old), len(next)), 0, 0
	for head < short && old[head] == next[head] {
		head++
	}
	for head > 0 && digit(old[head-1]) {
		head--
	}
	for tail < short-head && old[len(old)-1-tail] == next[len(next)-1-tail] {
		tail++
	}
	for tail > 0 && digit(old[len(old)-tail]) {
		tail--
	}
	from, badFrom := strconv.Atoi(old[head : len(old)-tail])
	to, badTo := strconv.Atoi(next[head : len(next)-tail])
	return from, to, badFrom == nil && badTo == nil
}

func (a upload) replacedBy(b upload) bool {
	from, to, ok := attemptNumbers(a.Name, b.Name)
	if !ok || from >= to || to != b.attempt || (a.attempt > 0 && from != a.attempt) {
		return false
	}
	return len(a.makers) == 0 || len(b.makers) == 0 || slices.ContainsFunc(a.makers, func(name string) bool { return slices.Contains(b.makers, name) })
}

func afterEnd(run model.Run, at *time.Time) bool {
	return at != nil && run.CompletedAt != nil && at.After(run.CompletedAt.Add(uploadGrace))
}

func beforeStart(run model.Run, at *time.Time) bool {
	return at != nil && run.Attempt > 1 && run.StartedAt != nil && at.Before(*run.StartedAt)
}

func newestOf(old, own []upload) (out []upload) {
	seen := map[string]bool{}
	for _, a := range own {
		seen[a.Name] = true
	}
	slices.SortStableFunc(old, func(a, b upload) int { return b.CreatedAt.Compare(*a.CreatedAt) })
	for _, a := range old {
		if !seen[a.Name] {
			seen[a.Name], out = true, append(out, a)
		}
	}
	return out
}

func (d *DiagSource) uploadsOf(ctx context.Context, run model.Run, list []wireRunArtifact) (own []upload, notes []model.CoverageNote, err error) {
	var old []upload
	later := 0
	for _, a := range list {
		switch {
		case afterEnd(run, a.CreatedAt):
			later++
		case beforeStart(run, a.CreatedAt):
			old = append(old, upload{wireRunArtifact: a, earlier: true})
		default:
			own = append(own, upload{wireRunArtifact: a, attempt: run.Attempt})
		}
	}
	if later > 0 {
		notes = append(notes, model.CoverageNote{Reason: model.SkipOtherAttempt, Count: later})
	}
	if old = newestOf(old, own); len(old) == 0 {
		return own, notes, nil
	}
	h := attempts{src: &source{c: d.c}, run: run, now: jobRuns(run.Jobs), lists: map[int]jobList{}}
	for i := range old {
		switch err := h.judge(ctx, &old[i]); {
		case err != nil && aborts(ctx, err):
			return nil, nil, err
		case errors.Is(err, errTooManyReads):
			old[i].left = model.SkipTooManyArtifacts
		case err != nil:
			old[i].left = model.SkipFailed
		}
	}
	for i, a := range own {
		if a.CreatedAt != nil {
			own[i].makers = names(makersOf(a.wireRunArtifact, h.now))
		}
	}
	all := slices.Concat(own, old)
	for _, a := range old {
		unsure := a.left == model.SkipMaybeRanAgain
		if (unsure || a.left == model.SkipRanAgain) && slices.ContainsFunc(all, a.replacedBy) {
			continue
		}
		if a.left != "" {
			notes = append(notes, model.CoverageNote{Reason: a.left, Artifact: a.Name, Count: 1})
		}
		if a.left == "" || unsure {
			own = append(own, a)
		}
	}
	return own, notes, nil
}
