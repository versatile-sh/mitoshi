// Package figures counts the runs of many repositories for one answer: a page of their list, the options of its filters and the figures over all of them.
package figures

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Values of Ask.Status.
const (
	Running = "running"
	Failed  = "failed"
	Passed  = "success"
)

// List is what is held of the runs of one repository; with Full older ones may be missing.
type List struct {
	Runs []model.RunSummary
	Full bool
}

// Ask says which runs an answer is about; an empty list of names and a zero time leave nothing out. Every list of names is sorted.
type Ask struct {
	Since, Until time.Time
	Workflows    []string
	Branches     []string
	Events       []string
	Actors       []string
	Refs         []string
	Status       string
	Search       string
}

func oneOf(picked []string, value string) bool {
	if len(picked) == 0 {
		return true
	}
	_, found := slices.BinarySearch(picked, value)
	return found && value != ""
}

func refOf(r *model.RunSummary) string {
	if model.ValidRefClass(r.RefClass) {
		return r.RefClass
	}
	return model.RefClass(r.Event, r.Branch, "")
}

func (a *Ask) cuts(l List) bool {
	if !l.Full {
		return false
	}
	for i := range l.Runs {
		if l.Runs[i].CreatedAt.Before(a.Since) {
			return false
		}
	}
	return true
}

func (a *Ask) covers(at time.Time) bool {
	return (a.Since.IsZero() || !at.Before(a.Since)) && (a.Until.IsZero() || !at.After(a.Until))
}

func (a *Ask) picks(r *model.RunSummary) bool {
	return (len(a.Workflows) == 0 || oneOf(a.Workflows, model.WorkflowOf(r.Workflow))) &&
		oneOf(a.Branches, r.Branch) && oneOf(a.Events, r.Event) && oneOf(a.Actors, r.Actor) &&
		(len(a.Refs) == 0 || oneOf(a.Refs, refOf(r)))
}

func isFailed(r *model.RunSummary) bool {
	return r.Status == model.StatusCompleted && (r.Conclusion == model.ConclusionFailure || r.Conclusion == model.ConclusionTimedOut)
}

func isPassed(r *model.RunSummary) bool {
	return r.Status == model.StatusCompleted && r.Conclusion == model.ConclusionSuccess
}

func (a *Ask) ended(r *model.RunSummary) bool {
	switch a.Status {
	case Running:
		return r.Status != model.StatusCompleted
	case Failed:
		return isFailed(r)
	case Passed:
		return isPassed(r)
	}
	return true
}

func nameOf(r *model.RunSummary) string {
	title := strings.TrimSpace(r.Title)
	if update := model.UpdateOf(cmp.Or(title, r.Workflow)); update != "" {
		return update
	}
	if title != "" && title != r.Workflow {
		return title
	}
	workflow := model.WorkflowOf(r.Workflow)
	if r.Number == 0 {
		return workflow
	}
	return workflow + " #" + strconv.Itoa(r.Number)
}

func (a *Ask) search() func(*model.RunSummary) bool {
	q := strings.ToLower(strings.TrimSpace(a.Search))
	if q == "" {
		return func(*model.RunSummary) bool { return true }
	}
	return func(r *model.RunSummary) bool {
		for _, word := range [...]string{r.Title, r.Repo, r.Branch, r.SHA, r.Actor, r.Event, model.WorkflowOf(r.Workflow), nameOf(r)} {
			if strings.Contains(strings.ToLower(word), q) {
				return true
			}
		}
		return r.Number != 0 && strings.Contains("#"+strconv.Itoa(r.Number), q) || strings.Contains(strconv.FormatInt(r.ID, 10), q)
	}
}
