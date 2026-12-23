package report

import (
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

const (
	shownFailures = 5
	shownExcerpt  = 12
	excerptWidth  = 300
	unreadHint    = "Its log was not read here, so the cause is not known. Open the log of the job."
)

type failureRow struct {
	model.Failure
	job  string
	jobs []string
	step string
	url  string
}

type failureDoc struct {
	Job    string `json:"job"`
	Step   string `json:"step,omitempty"`
	JobURL string `json:"job_url,omitempty"`
	model.Failure
}

func diagnosed(v model.RunView) []model.Failure {
	if v.Diagnosis == nil {
		return nil
	}
	return v.Diagnosis.Failures
}

func unread(j model.JobView) failureRow {
	row := failureRow{job: j.Name, url: j.URL, Failure: model.Failure{
		JobID: j.ID, Kind: model.FailUnknown, Title: "The job failed", Hint: unreadHint,
	}}
	if j.Conclusion == model.ConclusionTimedOut {
		row.Kind, row.Title = model.FailTimeout, "The job ran into its time limit"
	}
	for _, s := range j.StepViews {
		if s.Conclusion.Failed() {
			row.step, row.StepNumber = s.Name, s.Number
			break
		}
	}
	return row
}

func failureList(v model.RunView, failures []model.Failure) []failureRow {
	jobs := map[int64]model.JobView{}
	steps := map[[2]int64]string{}
	for _, j := range v.Jobs {
		jobs[j.ID] = j
		for _, s := range j.StepViews {
			steps[[2]int64{j.ID, int64(s.Number)}] = s.Name
		}
	}
	var rows []failureRow
	covered := map[int64]bool{}
	for _, f := range failures {
		covered[f.JobID] = true
		row := failureRow{Failure: f, job: jobs[f.JobID].Name, url: jobs[f.JobID].URL, step: steps[[2]int64{f.JobID, int64(f.StepNumber)}]}
		for _, id := range f.JobIDs {
			covered[id] = true
			if n := jobs[id].Name; n != "" {
				row.jobs = append(row.jobs, n)
			}
		}
		rows = append(rows, row)
	}
	for _, j := range v.Jobs {
		if !covered[j.ID] && j.Conclusion.Failed() {
			rows = append(rows, unread(j))
		}
	}
	return rows
}

func failureDocs(v model.RunView) []failureDoc {
	docs := []failureDoc{}
	for _, row := range failureList(v, diagnosed(v)) {
		f := row.Failure
		f.Title, f.Message = redact.Redact(f.Title), redact.Redact(f.Message)
		f.Excerpt = excerptOf(f, len(f.Excerpt))
		docs = append(docs, failureDoc{Job: row.job, Step: row.step, JobURL: row.url, Failure: f})
	}
	return docs
}

func excerptOf(f model.Failure, lines int) []string {
	shown := f.Excerpt[:min(len(f.Excerpt), lines)]
	if len(shown) == 0 {
		return []string{}
	}
	return strings.Split(redact.Redact(strings.Join(shown, "\n")), "\n")
}

func place(f model.Failure) string {
	if f.File == "" || f.Line <= 0 {
		return f.File
	}
	return f.File + ":" + strconv.Itoa(f.Line)
}

func toldBy(tests *testResults) func(failureRow) bool {
	var rows []pickedTest
	if tests != nil {
		for _, list := range []func(model.E2EToolComparison) *model.E2EDelta{newFailures, unknownFailures, knownFailures, asideFailures} {
			rows = append(rows, pick(tests.E2EComparison, list).rows...)
		}
	}
	return func(f failureRow) bool {
		return slices.ContainsFunc(rows, func(t pickedTest) bool { return sameTest(f, t) })
	}
}

func sameTest(f failureRow, t pickedTest) bool {
	if f.Kind != model.FailTest || len(t.TitlePath) == 0 {
		return false
	}
	name := t.TitlePath[len(t.TitlePath)-1]
	return name != "" && (strings.Contains(f.Test, name) || strings.Contains(f.Title, name))
}

func writeWhy(b *strings.Builder, v model.RunView, told func(failureRow) bool) {
	rows := slices.DeleteFunc(failureList(v, diagnosed(v)), told)
	if len(rows) == 0 {
		return
	}
	b.WriteString("#### Why it failed\n\n")
	for _, f := range rows[:min(len(rows), shownFailures)] {
		writeReason(b, f)
	}
	if more := len(rows) - shownFailures; more > 0 {
		b.WriteString("And " + plural(more, "more failure", "more failures") + ". `mitoshi analyze` lists them all.\n\n")
	}
}

func writeReason(b *strings.Builder, f failureRow) {
	b.WriteString("**" + esc(f.job, nameCap) + "**")
	if f.step != "" {
		b.WriteString(", step " + esc(f.step, nameCap))
	}
	if others := len(f.jobs) - 1; others > 0 {
		b.WriteString(", and the same in " + plural(others, "other job", "other jobs"))
	}
	b.WriteString(": " + esc(redact.Redact(f.Title), 2*cellCap))
	if at := place(f.Failure); at != "" && !strings.Contains(f.Title, at) {
		b.WriteString(" in " + code(at, testCap))
	}
	b.WriteString("\n\n")
	if lines := excerptOf(f.Failure, shownExcerpt); len(lines) > 0 {
		b.WriteString("```text\n")
		for _, l := range lines {
			b.WriteString(line(l, excerptWidth) + "\n")
		}
		b.WriteString("```\n\n")
	}
	if f.Hint != "" {
		b.WriteString(esc(f.Hint, 2*errorCap) + "\n\n")
	}
}
