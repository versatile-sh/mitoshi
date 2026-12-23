package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	liveRun        = "run-live.json"
	liveSuite      = "e2e (2, 5)"
	liveBuild      = "Build"
	liveUnit       = "Unit tests"
	liveBrowsers   = "Install the browsers"
	liveBrowserRun = "Browser tests"
	liveUpload     = "Upload the report"
)

type liveTest struct {
	model.E2ETest
	errors []string
}

func (t liveTest) seconds() float64 {
	if t.DurationMS == nil {
		return 0
	}
	return float64(*t.DurationMS) / 1000
}

func (g *writer) live() {
	if g.err != nil {
		return
	}
	var v model.RunView
	g.fail(readJSON(filepath.Join(g.dir, liveRun), &v))
	tests := g.liveTests()
	s := &simRun{run: v.Run, logs: map[int64]string{}, recording: &recording{}}
	for _, j := range v.Jobs {
		for _, step := range j.StepViews {
			j.Steps = append(j.Steps, step.Step)
		}
		s.run.Jobs = append(s.run.Jobs, j.Job)
		if j.Status == model.StatusCompleted {
			s.logs[j.ID] = liveLog(s.run, j.Job, tests)
			g.put("logs/"+strconv.FormatInt(j.ID, 10)+".txt", []byte(s.logs[j.ID]))
		}
	}
	w, err := newWorld([]*simRepo{{full: v.Run.Repo, runs: []*simRun{s}}})
	g.fail(err)
	if g.err != nil {
		return
	}
	ask := newWriter(w, g.dir)
	g.json("diagnosis-live.json", ask.get("run/diagnosis", asking(s.run)...))
	g.fail(ask.err)
}

func (g *writer) liveTests() []liveTest {
	var said model.E2ERunReport
	g.fail(readJSON(filepath.Join(g.dir, "run", "e2e-live.json"), &said))
	var out []liveTest
	for _, r := range said.Runs {
		for _, t := range r.Tests {
			one := liveTest{E2ETest: t}
			if t.Outcome == model.E2EFailed {
				var detail model.E2ETestDetail
				g.fail(readJSON(filepath.Join(g.dir, "run", "e2e", "test", t.ID+".json"), &detail))
				for _, a := range detail.Attempts {
					one.errors = append(one.errors, a.Errors[0].Message+"\n\n"+a.Errors[0].Snippet+"\n\n    at "+a.Errors[0].File+":"+strconv.Itoa(a.Errors[0].Line))
				}
			}
			out = append(out, one)
		}
	}
	return out
}

func liveLog(run model.Run, j model.Job, tests []liveTest) string {
	var b strings.Builder
	write := func(t time.Time, text string) {
		b.WriteString(t.UTC().Format(stamp) + " " + text + "\n")
	}
	for _, step := range j.Steps {
		if step.StartedAt == nil || step.Name == "Complete job" {
			continue
		}
		if step.Name != "Set up job" {
			write(*step.StartedAt, "##[group]Run "+strings.TrimPrefix(step.Name, "Run "))
			write(*step.StartedAt, "##[endgroup]")
		}
		lines := liveSays(run, j, step, tests)
		took := time.Duration(lasted(step) * float64(time.Second))
		for i, l := range lines {
			write(step.StartedAt.Add(took*time.Duration(i+1)/time.Duration(len(lines)+1)), l)
		}
		if step.Conclusion == model.ConclusionFailure {
			write(step.StartedAt.Add(took), "##[error]Process completed with exit code 1.")
		}
	}
	return b.String()
}

func liveSays(run model.Run, j model.Job, step model.Step, tests []liveTest) []string {
	switch step.Name {
	case liveBuild:
		return []string{"go build ./...", fmt.Sprintf("built in %.1fs", lasted(step))}
	case liveUnit:
		return []string{"ok  \tgithub.com/versatile-sh/vtc/internal/cart\t12.418s", "ok  \tgithub.com/versatile-sh/vtc/internal/orders\t31.902s", "214 tests passed"}
	case liveBrowsers:
		return []string{"Downloading Chromium 147.0.7709.4", "Downloading Firefox 146.0.1"}
	case liveBrowserRun:
		if j.Name == liveSuite {
			return playwrightSays(tests, lasted(step))
		}
	case liveUpload:
		return []string{"With the provided path, there will be 1 file uploaded", "Finished uploading artifact content to blob storage!"}
	}
	return body(run.Repo, run, j, step)
}

func playwrightSays(tests []liveTest, seconds float64) []string {
	out := []string{"Running " + strconv.Itoa(len(tests)) + " tests using 2 workers", ""}
	n, count := 0, map[model.E2EOutcome]int{}
	var failed []string
	for _, t := range tests {
		count[t.Outcome]++
		name := fmt.Sprintf("[%s] › %s:%d:3 › %s", t.Project, t.Spec, t.Line, strings.Join(t.TitlePath, " › "))
		switch t.Outcome {
		case model.E2ENotRun:
			continue
		case model.E2EFailed:
			failed = append(failed, name)
			for i := range t.errors {
				n++
				again := ""
				if i > 0 {
					again = fmt.Sprintf(" (retry #%d)", i)
				}
				out = append(out, fmt.Sprintf("  ✘  %d %s%s (%s)", n, name, again, took(t.seconds()/float64(len(t.errors)))))
			}
			continue
		}
		n++
		if t.Outcome == model.E2ESkipped {
			out = append(out, fmt.Sprintf("  -  %d %s", n, name))
			continue
		}
		out = append(out, fmt.Sprintf("  ✓  %d %s (%s)", n, name, took(t.seconds())))
	}
	out = append(out, "", "")
	for i, name := range failed {
		out = append(out, ruled(fmt.Sprintf("  %d) %s", i+1, name)), "")
		k := slices.IndexFunc(tests, func(t liveTest) bool {
			return t.Outcome == model.E2EFailed && strings.Contains(name, t.Spec+":"+strconv.Itoa(t.Line))
		})
		for try, text := range tests[k].errors {
			if try > 0 {
				out = append(out, ruled(fmt.Sprintf("    Retry #%d", try)), "")
			}
			for _, l := range strings.Split(text, "\n") {
				out = append(out, strings.TrimRight("    "+l, " "))
			}
			out = append(out, "")
		}
	}
	out = append(out, fmt.Sprintf("  %d failed", len(failed)))
	for _, name := range failed {
		out = append(out, ruled("    "+name))
	}
	return append(out, fmt.Sprintf("  %d skipped", count[model.E2ESkipped]), fmt.Sprintf("  %d did not run", count[model.E2ENotRun]), fmt.Sprintf("  %d passed (%s)", count[model.E2EPassed], took(seconds-1)))
}
