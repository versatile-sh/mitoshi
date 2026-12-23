package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const everyJob = "every-job"

type shopLine struct {
	at   float64
	text string
}

var shopScripts = sync.OnceValue(func() map[string][]shopLine {
	out := map[string][]shopLine{}
	files := []string{everyJob}
	for _, j := range shopJobs() {
		files = append(files, j.id)
	}
	for _, file := range files {
		for _, section := range strings.Split("\n"+shopText("logs/"+file+".txt"), "\n== ")[1:] {
			step, body, _ := strings.Cut(section, "\n")
			at := 0.0
			for _, line := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
				if stamped, ok := strings.CutPrefix(line, "@"); ok {
					number, text, _ := strings.Cut(stamped, " ")
					if v, err := strconv.ParseFloat(number, 64); err == nil {
						at, line = v, text
					}
				}
				out[file+"/"+step] = append(out[file+"/"+step], shopLine{at, line})
			}
		}
	}
	return out
})

func scriptOf(job, step string) []shopLine {
	all := shopScripts()
	if lines, ok := all[job+"/"+step]; ok {
		return lines
	}
	return all[everyJob+"/"+step]
}

func shopLog(run model.Run, j model.Job, spec jobSpec, cause *causeSpec) string {
	if j.StartedAt == nil {
		return ""
	}
	ref := "refs/heads/" + run.Branch
	if run.Event == "pull_request" {
		ref = "refs/remotes/pull/" + run.Branch
	}
	say := strings.NewReplacer("{job}", j.Name, "{run}", strconv.FormatInt(run.ID, 10), "{sha}", run.SHA, "{sha7}", run.SHA[:7], "{title}", run.Title, "{ref}", ref)
	var b strings.Builder
	for i, step := range j.Steps {
		if step.StartedAt == nil {
			continue
		}
		took := lasted(step)
		pace := took / spec.steps[i].s
		if step.CompletedAt == nil || step.Conclusion == model.ConclusionCancelled {
			pace = 1
		}
		for _, l := range saidBy(run, step, spec, cause, took) {
			at := l.at * pace
			if at > took && pace == 1 {
				break
			}
			b.WriteString(step.StartedAt.Add(time.Duration(min(at, took)*float64(time.Second))).UTC().Format(stamp) + " " + say.Replace(l.text) + "\n")
		}
		if step.Conclusion == model.ConclusionCancelled {
			b.WriteString(step.CompletedAt.UTC().Format(stamp) + " ##[error]The operation was canceled.\n")
		}
	}
	return b.String()
}

func lasted(step model.Step) float64 {
	if step.StartedAt == nil {
		return 0
	}
	end := now
	if step.CompletedAt != nil {
		end = *step.CompletedAt
	}
	return end.Sub(*step.StartedAt).Seconds()
}

func saidBy(run model.Run, step model.Step, spec jobSpec, cause *causeSpec, took float64) []shopLine {
	lines := slices.Clone(scriptOf(spec.id, step.Name))
	broken := step.Conclusion == model.ConclusionFailure
	if !broken {
		cause = nil
	}
	nominal := took
	for _, s := range spec.steps {
		if s.name == step.Name {
			nominal = s.s
		}
	}
	switch step.Name {
	case browserTests:
		lines = append(lines, browserLines(browserRun(run, nominal, cause), nominal)...)
	case unitTests:
		lines = append(lines, unitLines(unitRun(nominal), nominal, cause)...)
	case apiTests:
		lines = append(lines, apiLines(apiRun(nominal), nominal)...)
	case checkOthers:
		for _, j := range run.Jobs {
			if j.Name != spec.name {
				lines = append(lines, shopLine{0.9, shopIDs()[j.Name] + ": " + string(j.Conclusion)})
			}
		}
	default:
		if broken {
			lines = slices.DeleteFunc(lines, func(l shopLine) bool { return l.at > 0 })
			for _, text := range cause.log {
				lines = append(lines, shopLine{nominal - 0.4, text})
			}
		}
	}
	if broken {
		lines = append(lines, shopLine{nominal, "##[error]Process completed with exit code 1."})
	}
	return lines
}

var shopIDs = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, j := range shopJobs() {
		out[j.name] = j.id
	}
	return out
})

func browserLines(files []testFile, seconds float64) []shopLine {
	out := []shopLine{{browserBegin - 0.5, "Running " + strconv.Itoa(countTests(files)) + " tests using 1 worker"}, {browserBegin - 0.5, ""}}
	n, passed := 0, 0
	var failed, flaky []shownTest
	last := 0.0
	for _, f := range files {
		for _, t := range f.tests {
			name := t.shown(f)
			for i, try := range t.tries {
				n++
				sign, again := "✓", ""
				if try.failed {
					sign = "✘"
				}
				if i > 0 {
					again = " (retry #" + strconv.Itoa(i) + ")"
				}
				last = try.at + try.took
				out = append(out, shopLine{last, fmt.Sprintf("  %s  %4d %s%s (%s)", sign, n, name, again, took(try.took))})
			}
			switch {
			case !t.tries[0].failed:
				passed++
			case t.tries[len(t.tries)-1].failed:
				failed = append(failed, shownTest{name, t})
			default:
				flaky = append(flaky, shownTest{name, t})
			}
		}
	}
	at := last + 0.4
	say := func(texts ...string) {
		for _, text := range texts {
			out = append(out, shopLine{at, text})
		}
	}
	say("", "")
	for i, t := range append(slices.Clone(failed), flaky...) {
		say(ruled("  "+strconv.Itoa(i+1)+") "+t.name), "")
		for k, try := range t.test.tries {
			if !try.failed {
				continue
			}
			if k > 0 {
				say(ruled("    Retry #"+strconv.Itoa(k)), "")
			}
			say(t.test.broken.said(k)...)
		}
	}
	for _, group := range []struct {
		word string
		list []shownTest
	}{{"failed", failed}, {"flaky", flaky}} {
		if len(group.list) == 0 {
			continue
		}
		say("  " + strconv.Itoa(len(group.list)) + " " + group.word)
		for _, t := range group.list {
			say(ruled("    " + t.name))
		}
	}
	say(fmt.Sprintf("  %d passed (%.1fm)", passed, (seconds-1)/60))
	return out
}

type shownTest struct {
	name string
	test testCase
}

func ruled(text string) string {
	return text + " " + strings.Repeat("─", max(0, 99-len([]rune(text))))
}

func took(seconds float64) string {
	switch {
	case seconds < 1:
		return fmt.Sprintf("%.0fms", seconds*1000)
	case seconds < 60:
		return fmt.Sprintf("%.1fs", seconds)
	}
	return fmt.Sprintf("%.1fm", seconds/60)
}

func unitLines(files []testFile, seconds float64, cause *causeSpec) []shopLine {
	byEnd := slices.Clone(files)
	slices.SortStableFunc(byEnd, func(a, b testFile) int { return int(1000 * (a.at + a.took - b.at - b.took)) })
	var out []shopLine
	bad := 0
	for _, f := range byEnd {
		if cause != nil && strings.HasPrefix(cause.log[0], "FAIL "+f.path) {
			bad++
			for _, text := range cause.log {
				if strings.HasPrefix(text, "Test Suites:") {
					break
				}
				out = append(out, shopLine{f.at + f.took, text})
			}
			continue
		}
		slow := ""
		if f.took > 5 {
			slow = fmt.Sprintf(" (%.3f s)", f.took)
		}
		out = append(out, shopLine{f.at + f.took, "PASS " + f.path + slow})
	}
	tests := countTests(files)
	suites, results := fmt.Sprintf("%d passed, %d total", len(files), len(files)), fmt.Sprintf("%d passed, %d total", tests, tests)
	if bad > 0 {
		suites, results = fmt.Sprintf("1 failed, %d passed, %d total", len(files)-1, len(files)), fmt.Sprintf("1 failed, %d passed, %d total", tests-1, tests)
	}
	for _, text := range []string{"", "Test Suites: " + suites, "Tests:       " + results, "Snapshots:   0 total", fmt.Sprintf("Time:        %.3f s", seconds-2.1), "Ran all test suites.", "Test results written to: reports/unit-tests.json"} {
		out = append(out, shopLine{seconds - 0.5, text})
	}
	return out
}

func apiLines(files []testFile, seconds float64) []shopLine {
	var out []shopLine
	for _, f := range files {
		end := f.at + f.took
		out = append(out, shopLine{end, "▶ " + f.suite})
		for _, t := range f.tests {
			out = append(out, shopLine{end, fmt.Sprintf("  ✔ %s (%.1fms)", t.title, t.tries[0].took*1000)})
		}
		out = append(out, shopLine{end, fmt.Sprintf("✔ %s (%.1fms)", f.suite, f.took*1000)})
	}
	n := countTests(files)
	for _, text := range []string{fmt.Sprintf("tests %d", n), fmt.Sprintf("suites %d", len(files)), fmt.Sprintf("pass %d", n), "fail 0", "cancelled 0", "skipped 0", "todo 0", fmt.Sprintf("duration_ms %.1f", (seconds-1.2)*1000)} {
		out = append(out, shopLine{seconds - 0.4, "ℹ " + text})
	}
	return out
}
