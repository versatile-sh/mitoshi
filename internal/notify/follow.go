package notify

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// EventFollowed is the message about the end of a run that somebody follows. It goes to the sinks this person chose, so no sink can ask for it.
const EventFollowed = "followed"

// FollowedRun is the part of a Payload that says how a followed run ended. FirstFailure names the job that failed first and Page is the run in Mitoshi.
type FollowedRun struct {
	Number       int       `json:"number,omitempty"`
	StartedAt    time.Time `json:"started_at,omitzero"`
	EndedAt      time.Time `json:"ended_at,omitzero"`
	DurationS    int       `json:"duration_s"`
	JobsTotal    int       `json:"jobs_total"`
	JobsFailed   int       `json:"jobs_failed"`
	FirstFailure string    `json:"first_failure,omitempty"`
	Page         string    `json:"page,omitempty"`
}

// TellsEnds reports whether a person can choose the sink to hear how a run ended, which is no incident.
func (s Spec) TellsEnds() bool { return !s.incidentType() }

// SendFollowed tells the sink called name how a followed run ended and waits until it was told.
// ErrNoSink says that there is no such sink, or none that can be chosen for a run of this repository.
func (n *Notifier) SendFollowed(ctx context.Context, name string, run RunInfo, end FollowedRun) error {
	if n == nil {
		return ErrNoSink
	}
	run.Workflow, run.Title = model.WorkflowInWords(run.Workflow), model.TitleOf(run.Title)
	list := n.current()
	i := slices.IndexFunc(list, func(s *sink) bool { return s.name == name && s.spec.TellsEnds() && s.spec.Takes(run.Repo) })
	if i < 0 {
		return ErrNoSink
	}
	return n.send(ctx, list[i], job{
		key:     fmt.Sprintf("%s|%s|%d|%d|%s", list[i].id, run.Repo, run.ID, run.Attempt, EventFollowed),
		kind:    EventFollowed,
		payload: Payload{Schema: Schema, Event: EventFollowed, SentAt: n.opt.Now().UTC(), Run: run, Findings: []FindingInfo{}, Followed: &end},
	})
}

var endWords = map[model.Conclusion]string{
	model.ConclusionSuccess: "passed", model.ConclusionFailure: "failed", model.ConclusionTimedOut: "timed out",
	model.ConclusionCancelled: "was cancelled", model.ConclusionSkipped: "was skipped",
}

func endHeadline(p Payload) string {
	how, ok := endWords[model.Conclusion(p.Run.Conclusion)]
	if !ok {
		how = "ended"
		if p.Run.Conclusion != "" {
			how += " with " + clip(p.Run.Conclusion, 30)
		}
	}
	name := clip(p.Run.Workflow, 100)
	if name == "" {
		name = "A run"
	}
	return name + " " + how + " in " + p.Run.Repo + " after " + tookText(p.Followed.DurationS)
}

func tookText(s int) string {
	switch {
	case s < 60:
		return strconv.Itoa(max(s, 0)) + "s"
	case s < 3600:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %02dm", s/3600, s%3600/60)
}

func endLines(p Payload) []string {
	f := p.Followed
	what := "#" + strconv.FormatInt(p.Run.ID, 10)
	if f.Number > 0 {
		what = "#" + strconv.Itoa(f.Number)
	}
	if p.Run.Title != "" {
		what += " " + clip(p.Run.Title, 200)
	}
	if p.Run.Branch != "" {
		what += ", on " + clip(p.Run.Branch, 100)
	}
	out := []string{what}
	if f.JobsFailed > 0 {
		broke := fmt.Sprintf("%d of %s failed", f.JobsFailed, plural(f.JobsTotal, "job", "jobs"))
		if f.FirstFailure != "" {
			broke += ", first " + clip(f.FirstFailure, 300)
		}
		out = append(out, broke)
	}
	return out
}

type endLink struct{ title, url string }

func endLinks(p Payload) []endLink {
	var out []endLink
	add := func(title, address string, schemes ...string) {
		if slices.ContainsFunc(schemes, func(s string) bool { return strings.HasPrefix(address, s) }) && !strings.ContainsAny(address, "|<>\n ") {
			out = append(out, endLink{title, address})
		}
	}
	add("Open in Mitoshi", p.Followed.Page, "https://", "http://")
	add("Open on GitHub", p.Run.URL, "https://")
	return out
}

func slackEnd(p Payload) string {
	lines := []string{"*" + slackClean(endHeadline(p), 300) + "*"}
	for _, l := range endLines(p) {
		lines = append(lines, slackClean(l, 700))
	}
	var links []string
	for _, l := range endLinks(p) {
		links = append(links, "<"+l.url+"|"+l.title+">")
	}
	if len(links) > 0 {
		lines = append(lines, strings.Join(links, " · "))
	}
	return strings.Join(lines, "\n")
}

func cardEnd(p Payload) (head []cardBlock, actions []cardAction) {
	head = []cardBlock{block("", cardText{Text: endHeadline(p), Size: "medium", Weight: "bolder"})}
	for i, l := range endLines(p) {
		head = append(head, block("none", cardText{Text: l, Subtle: i == 0}))
	}
	for _, l := range endLinks(p) {
		actions = append(actions, cardAction{Type: "Action.OpenUrl", Title: l.title, URL: l.url})
	}
	return head, actions
}
