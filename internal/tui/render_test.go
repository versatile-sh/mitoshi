package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRenderRunsGolden(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ w, h int }{{80, 14}, {140, 14}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			t.Parallel()
			s := listState()
			out := renderRuns(s, size.w, size.h)
			checkBox(t, out, size.w, size.h)
			golden(t, fmt.Sprintf("runs-%d", size.w), out)
			for _, want := range []string{"fix: Playwright", "✘", "✔", "18/28", "2 high", "4 crit"} {
				if !strings.Contains(out, want) {
					t.Errorf("render lacks %q", want)
				}
			}
		})
	}
}

func TestRenderRunsNarrowDegrades(t *testing.T) {
	t.Parallel()
	for _, w := range []int{20, 40, 60, 79, 80, 100} {
		out := renderRuns(listState(), w, 12)
		checkBox(t, out, w, 12)
		if !strings.Contains(out, "fix:") && w >= 40 {
			t.Errorf("width %d lost the title column", w)
		}
	}
}

func TestRenderRunsEmptyStates(t *testing.T) {
	t.Parallel()
	s := newState(theme{}, []string{"o/r"})
	if out := renderRuns(s, 80, 8); !strings.Contains(out, "loading runs") {
		t.Errorf("unpolled list: %q", out)
	}
	s.setRuns("o/r", nil)
	if out := renderRuns(s, 80, 8); !strings.Contains(out, "no runs yet") {
		t.Errorf("empty list: %q", out)
	}
	s = listState()
	s.query = "zzz-no-match"
	if out := renderRuns(s, 80, 8); !strings.Contains(out, "no runs match the filter") {
		t.Errorf("filtered list: %q", out)
	}
}

func TestRenderRunGolden(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ w, h int }{{80, 40}, {140, 56}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			t.Parallel()
			s := runState(t)
			out := renderRun(s, size.w, size.h)
			checkBox(t, out, size.w, size.h)
			golden(t, fmt.Sprintf("run-%d", size.w), out)
			for _, want := range []string{"fix: Playwright and Jest", "jobs (28)", "steps ·", "findings (", "elapsed"} {
				if !strings.Contains(out, want) {
					t.Errorf("render lacks %q", want)
				}
			}
		})
	}
}

func TestRenderRunShardSetsAndRatios(t *testing.T) {
	t.Parallel()
	s := runState(t)
	out := renderRun(s, 140, 120)
	for _, want := range []string{"split jobs", "portability (windows-latest)", "4 jobs  longest 13m42s  average 5m05s  uneven", "even"} {
		if !strings.Contains(out, want) {
			t.Errorf("the split jobs lack %q", want)
		}
	}
}

func TestRenderRunWithoutSamplesSaysSo(t *testing.T) {
	t.Parallel()
	out := renderRun(runState(t), 100, 100)
	if !strings.Contains(out, "nothing was measured on the machine of this job") {
		t.Errorf("fixture has no samples; the footprint should say so")
	}
}

func TestRenderRunFootprintChartWithSamples(t *testing.T) {
	t.Parallel()
	s := runState(t)
	s.view.HasSample = true
	for i := range s.view.Jobs {
		for j := range s.view.Jobs[i].StepViews {
			s.view.Jobs[i].StepViews[j].Footprint = &model.Footprint{Samples: 4, CPUAvg: float64(10 + 20*(j%5)), MemPeakPct: float64(30 + 10*(j%4))}
		}
	}
	out := renderRun(s, 120, 100)
	if !strings.Contains(out, "cpu  ") || !strings.Contains(out, "mem  ") || !strings.Contains(out, "│") {
		t.Errorf("chart rows missing:\n%s", out)
	}
	checkBox(t, out, 120, 100)
}

func TestRenderRunLoadingAndError(t *testing.T) {
	t.Parallel()
	s := listState()
	s.openRun(model.RunRef{Repo: "versatile-sh/vtc", ID: 9})
	if out := renderRun(s, 80, 10); !strings.Contains(out, "loading run") {
		t.Errorf("loading: %q", out)
	}
	s.err = "rate limited"
	if out := renderRun(s, 80, 10); !strings.Contains(out, "rate limited") {
		t.Errorf("error: %q", out)
	}
}

func TestRenderRunNarrowAndShort(t *testing.T) {
	t.Parallel()
	s := runState(t)
	for _, size := range []struct{ w, h int }{{30, 12}, {60, 20}, {79, 30}, {80, 10}, {200, 70}} {
		checkBox(t, renderRun(s, size.w, size.h), size.w, size.h)
	}
}

func TestRenderRunLiveClockAndAnimation(t *testing.T) {
	t.Parallel()
	s := runState(t)
	s.view.Run.Status = model.StatusInProgress
	s.view.Run.Conclusion = ""
	s.view.ElapsedS = 100
	s.view.ETAS = 60
	s.view.At = fixedNow
	s.now = fixedNow.Add(10 * time.Second)
	if got := elapsed(s); got != 110 {
		t.Errorf("elapsed = %v, want 110", got)
	}
	if got := etaText(s); got != "~"+fmtDur(50) {
		t.Errorf("eta = %q", got)
	}
	out := renderRun(s, 100, 40)
	checkBox(t, out, 100, 40)
	if !strings.Contains(out, "┃") {
		t.Errorf("running run has no now marker")
	}
}

func TestNoColorHasNoEscapeCodes(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	th := newTheme(os.Getenv)
	if th.color {
		t.Fatal("NO_COLOR must disable color")
	}
	s := runState(t)
	s.th = th
	s.help = false
	for name, out := range map[string]string{
		"runs": renderRuns(s, 100, 20),
		"run":  renderRun(s, 100, 50),
	} {
		if strings.Contains(out, "\x1b") {
			t.Errorf("%s render has an escape code", name)
		}
	}
	s.help = true
	if strings.Contains(renderRun(s, 100, 20), "\x1b") {
		t.Errorf("help has an escape code")
	}
}

func TestTermDumbDisablesColor(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if newTheme(os.Getenv).color {
		t.Error("TERM=dumb must disable color")
	}
}

func TestCIStringsAreNeutralized(t *testing.T) {
	t.Parallel()
	hostile := "title\x1b]52;c;ZXZpbA==\x07\x1b[2Jend\u202e"
	s := listState()
	rows := fixtureSummaries()
	rows[0].Title, rows[0].Workflow, rows[0].Branch = hostile, hostile, hostile
	s.setRuns("versatile-sh/vtc", rows)
	if out := renderRuns(s, 140, 12); strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Errorf("runs list leaked a control sequence: %q", out)
	}
	rs := runState(t)
	rs.view.Run.Title = hostile
	rs.view.Jobs[0].Name = hostile
	rs.view.Jobs[0].StepViews[0].Name = hostile
	if out := renderRun(rs, 140, 60); strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Errorf("run screen leaked a control sequence")
	}
}

func TestFmtDur(t *testing.T) {
	t.Parallel()
	cases := map[float64]string{0: "0s", 0.4: "0s", 59: "59s", 61: "1m01s", 3599: "59m59s", 3600: "1h00m", 7384: "2h03m"}
	for in, want := range cases {
		if got := fmtDur(in); got != want {
			t.Errorf("fmtDur(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestSegmentWidthsFillTotal(t *testing.T) {
	t.Parallel()
	steps := []model.StepView{{DurationS: 1}, {DurationS: 50}, {DurationS: 3}, {DurationS: 46}}
	for _, total := range []int{4, 10, 37, 100} {
		sum := 0
		for _, w := range segmentWidths(steps, total) {
			if w < 1 {
				t.Errorf("total %d: zero-width segment", total)
			}
			sum += w
		}
		if sum != total {
			t.Errorf("total %d: widths sum to %d", total, sum)
		}
	}
}

func TestLevelGlyphBounds(t *testing.T) {
	t.Parallel()
	if levelGlyph(-5) != "▁" || levelGlyph(0) != "▁" || levelGlyph(100) != "█" || levelGlyph(400) != "█" {
		t.Error("level glyph out of range")
	}
}

func TestAnUpdateOfDependabotReadsAsOne(t *testing.T) {
	t.Parallel()
	const update = "npm_and_yarn in /web for vite - Update #12"
	s := listState()
	s.setRuns("versatile-sh/vtc", []model.RunSummary{{RunRef: model.RunRef{Repo: "versatile-sh/vtc", ID: 7}, Workflow: update, Title: update, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: fixedNow}})
	if out := renderRuns(s, 100, 12); !strings.Contains(out, "npm in /web for vite") || !strings.Contains(out, "Dependabot") || strings.Contains(out, "npm_and_yarn") {
		t.Errorf("the list of runs:\n%s", out)
	}
	for _, words := range []string{"dependabot", "npm in /web"} {
		s.query = words
		if len(s.visible()) != 1 {
			t.Errorf("a search for %q finds %d runs", words, len(s.visible()))
		}
	}
}
