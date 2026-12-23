package card

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"strings"
	"testing"
	"time"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const pin = "0123456789abcdef0123456789abcdef01234567"

var began = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func step(name, kind string, from, long float64, end model.Conclusion) model.StepView {
	at := began.Add(time.Duration(from * float64(time.Second)))
	return model.StepView{Step: model.Step{Name: name, Status: model.StatusCompleted, Conclusion: end, StartedAt: &at}, Kind: kind, DurationS: long}
}

func job(name string, wait, from, long float64, end model.Conclusion, steps ...model.StepView) model.JobView {
	at := began.Add(time.Duration(from * float64(time.Second)))
	return model.JobView{Job: model.Job{Name: name, Status: model.StatusCompleted, Conclusion: end, StartedAt: &at}, QueueS: wait, OffsetS: from, DurationS: long, StepViews: steps}
}

func waitingJob(name string, wait float64) model.JobView {
	return model.JobView{Job: model.Job{Name: name, Status: model.StatusQueued}, QueueS: wait}
}

func liveJob(name string, from, long float64) model.JobView {
	j := job(name, 2, from, long, "")
	j.Status = model.StatusInProgress
	return j
}

func run(title string, end model.Conclusion, seconds float64, jobs ...model.JobView) model.RunView {
	v := model.RunView{Jobs: jobs, ElapsedS: seconds}
	v.Run = model.Run{Repo: "octo/shop", Workflow: "ci", Title: title, Branch: "main", Number: 7, Status: model.StatusCompleted, Conclusion: end}
	return v
}

func alive(v model.RunView, status model.Status) model.RunView {
	v.Run.Status, v.Run.Conclusion = status, ""
	return v
}

func many(n int, end model.Conclusion) (jobs []model.JobView) {
	for i := range n {
		jobs = append(jobs, job(fmt.Sprintf("test (%d/%d)", i, n), 3, float64(3+i%50), float64(20+i%70), end))
	}
	return jobs
}

func TestWordsOfARun(t *testing.T) {
	good, bad, cut := model.ConclusionSuccess, model.ConclusionFailure, model.ConclusionCancelled
	dependabot := run("npm_and_yarn in /docs for glob - Update #18", bad, 733, job("Dependabot", 683, 683, 48, bad))
	dependabot.Run.Workflow = dependabot.Run.Title
	untitled := run("ci", good, 60, many(3, good)...)
	for name, c := range map[string]struct {
		view               model.RunView
		title, text, count string
		facts              string
	}{
		"passed":            {run("fix: the cart", good, 1480, many(28, good)...), "fix: the cart", "Passed on main in octo/shop.", "28 jobs passed", "[{Took 24m 40s} {Jobs 28 passed}]"},
		"one failed":        {run("fix: the cart", bad, 61, append(many(2, good), job("lint", 1, 1, 9, bad))...), "fix: the cart", "Failed on main in octo/shop: lint.", "1 of 3 jobs failed", "[{Took 1m 01s} {Jobs 2 passed, 1 failed}]"},
		"three failed":      {run("fix: the cart", bad, 9, many(3, bad)...), "fix: the cart", "Failed on main in octo/shop: test (3 jobs).", "3 jobs failed", "[{Took 9s} {Jobs 3 failed}]"},
		"some of a matrix":  {run("fix: the cart", bad, 9, append(many(2, bad), job("lint", 1, 1, 9, bad), job("deploy (eu)", 1, 1, 9, bad))...), "fix: the cart", "Failed on main in octo/shop: test (2 jobs), lint and deploy (eu).", "4 jobs failed", "[{Took 9s} {Jobs 4 failed}]"},
		"many names failed": {run("fix: the cart", bad, 9, job("a", 1, 1, 9, bad), job("b", 1, 1, 9, bad), job("c", 1, 1, 9, bad), job("d", 1, 1, 9, bad), job("e", 1, 1, 9, bad)), "fix: the cart", "Failed on main in octo/shop: a, b, c and 2 more.", "5 jobs failed", "[{Took 9s} {Jobs 5 failed}]"},
		"many failed":       {run("fix: the cart", bad, 9, many(9, bad)...), "fix: the cart", "Failed on main in octo/shop: test (9 jobs).", "9 jobs failed", "[{Took 9s} {Jobs 9 failed}]"},
		"cancelled":         {run("fix: the cart", cut, 9, append(many(2, good), many(3, cut)...)...), "fix: the cart", "Cancelled on main in octo/shop.", "2 of 5 jobs passed", "[{Took 9s} {Jobs 2 passed, 3 cancelled}]"},
		"stopped by a job":  {run("fix: the cart", cut, 9, append(many(3, cut), job("build", 1, 1, 9, bad))...), "fix: the cart", "Cancelled on main in octo/shop: build.", "stopped after 1 failure", "[{Took 9s} {Jobs 1 failed, 3 cancelled}]"},
		"skipped jobs":      {run("fix: the cart", good, 9, append(many(1, good), many(4, model.ConclusionSkipped)...)...), "fix: the cart", "Passed on main in octo/shop.", "1 job passed", "[{Took 9s} {Jobs 1 passed}]"},
		"timed out":         {run("fix: the cart", model.ConclusionTimedOut, 21600, many(2, good)...), "fix: the cart", "Timed out on main in octo/shop.", "2 jobs passed", "[{Took 6h 00m} {Jobs 2 passed}]"},
		"running":           {alive(run("fix: the cart", "", 30, append(many(2, good), liveJob("e2e", 5, 25), waitingJob("deploy", 4))...), model.StatusInProgress), "fix: the cart", "Running on main in octo/shop.", "2 of 4 jobs done", "[{Running for 30s} {Jobs 2 of 4 done}]"},
		"queued":            {alive(run("fix: the cart", "", 4, waitingJob("build", 4)), model.StatusQueued), "fix: the cart", "Queued on main in octo/shop.", "1 job", "[{Queued for 4s} {Jobs 0 of 1 done}]"},
		"for an approval":   {alive(run("fix: the cart", "", 4), model.StatusWaiting), "fix: the cart", "Waiting on main in octo/shop.", "for an approval", "[{Waiting for 4s}]"},
		"did not start":     {run("fix: the cart", "startup_failure", 1), "fix: the cart", "Failed on main in octo/shop.", "it did not start", "[{Took 1s}]"},
		"without a title":   {untitled, "ci #7", "Passed on main in octo/shop.", "3 jobs passed", "[{Took 1m 00s} {Jobs 3 passed}]"},
		"dependabot":        {dependabot, "Dependabot: npm in /docs for glob", "Failed on main in octo/shop: Dependabot.", "1 job failed", "[{Took 12m 13s} {Jobs 1 failed}]"},
		"with odd spaces":   {run("  fix:\tthe\n\ncart ", good, 1, many(1, good)...), "fix:\tthe\n\ncart", "Passed on main in octo/shop.", "1 job passed", "[{Took 1s} {Jobs 1 passed}]"},
		"in another script": {run("修复购物车", good, 1, many(1, good)...), "修复购物车", "Passed on main in octo/shop.", "1 job passed", "[{Took 1s} {Jobs 1 passed}]"},
	} {
		got := Run(c.view)
		if got.Title != c.title || got.Text != c.text || got.drawn.count != c.count || fmt.Sprint(got.Facts) != c.facts {
			t.Errorf("%s: %q | %q | %q | %v", name, got.Title, got.Text, got.drawn.count, got.Facts)
		}
	}
}

func TestTitleInThePicture(t *testing.T) {
	dependabot := run("npm_and_yarn in /docs for glob - Update #18", "", 1)
	dependabot.Run.Workflow = dependabot.Run.Title
	root := run("", "", 1)
	root.Run.Workflow = "go_modules in /. - Update #18"
	nameless := run("", "", 1)
	nameless.Run.Workflow, nameless.Run.Number = "", 0
	for _, c := range []struct {
		view          model.RunView
		title, detail string
	}{
		{run("  fix:\tthe\n\ncart ", "", 1), "fix: the cart", ""},
		{run("Correção: não apaga a sessão às três", "", 1), "Correção: não apaga a sessão às três", ""},
		{run("Correc\u0327a\u0303o a\u0300s tre\u0302s", "", 1), "Correção às três", ""},
		{run("a\u0489b", "", 1), "ab", ""},
		{run("feat: 🚀 ship it", "", 1), "feat: ship it", ""},
		{run("修复购物车", "", 1), "ci #7", ""},
		{run("🚀", "", 1), "ci #7", ""},
		{run("evil \u202e\u0000title", "", 1), "evil title", ""},
		{dependabot, "Dependabot", "npm in /docs for glob"},
		{root, "Dependabot", "Go modules in /"},
		{nameless, "Workflow run", ""},
	} {
		if got := Run(c.view).drawn; got.title != c.title || got.detail != c.detail {
			t.Errorf("%q in the workflow %q: %q, %q", c.view.Run.Title, c.view.Run.Workflow, got.title, got.detail)
		}
	}
}

func rowNames(v model.RunView) (names []string) {
	for _, r := range Run(v).drawn.rows {
		names = append(names, r.name)
	}
	return names
}

func TestRowsOfTheTimeline(t *testing.T) {
	good := model.ConclusionSuccess
	one := job("test", 30, 30, 100, good,
		step("Set up job", "", 30, 0.5, good),
		step("Run actions/checkout@"+pin, "", 31, 3, good),
		step("Run CI=1 FOO=\"a b\" npm ci --no-audit", "", 34, 20, good),
		step("Unit tests", "test", 54, 60, good),
		step("Run npm run build && ls\necho done", "build", 114, 10, good),
		step("upload", "", 124, 0, model.ConclusionSkipped),
		step("Run ./say.sh --loud", "", 124, 2, good))
	if got := rowNames(run("t", good, 130, one)); strings.Join(got, "|") != "Waited for a runner|actions/checkout|npm ci|Unit tests|npm run build" {
		t.Errorf("the steps of one job: %q", got)
	}
	one.StepViews[6].Conclusion = model.ConclusionFailure
	if got := rowNames(run("t", good, 130, one)); strings.Join(got, "|") != "Waited for a runner|npm ci|Unit tests|npm run build|./say.sh" {
		t.Errorf("a step that failed stays: %q", got)
	}
	if got := rowNames(alive(run("t", "", 130, one, waitingJob("deploy", 5)), model.StatusInProgress)); len(got) != mostNamed || got[len(got)-1] != "deploy" {
		t.Errorf("a job that waits stays: %q", got)
	}
	if got := rowNames(run("t", good, 130, many(3, good)...)); strings.Join(got, "|") != "test (0/3)|test (1/3)|test (2/3)" {
		t.Errorf("three jobs: %q", got)
	}
	crowd := Run(run("t", model.ConclusionFailure, 400, append(many(3000, good), job("late", 1, 390, 1, model.ConclusionFailure))...)).drawn
	if n := lanesOf(crowd.rows); n > mostLanes {
		t.Errorf("a crowd has %d lanes", n)
	}
	kept := false
	for _, r := range crowd.rows {
		kept = kept || r.failed
	}
	if !kept {
		t.Error("the job that failed is not in the crowd")
	}
	for name, v := range map[string]model.RunView{"queued": alive(run("t", "", 4), model.StatusQueued), "without jobs": run("t", "startup_failure", 1), "only skipped": run("t", good, 1, many(3, model.ConclusionSkipped)...)} {
		if got := Run(v).drawn.rows; len(got) != 1 {
			t.Errorf("%s: %d rows", name, len(got))
		}
	}
}

func summary(id int64, end model.Conclusion, seconds float64) model.RunSummary {
	r := model.RunSummary{Repo: "octo/shop", ID: id, Workflow: "ci", Title: "fix: the cart", Branch: "main", Number: int(id), Status: model.StatusCompleted, Conclusion: end, DurationS: seconds, JobsTotal: 4, JobsDone: 4}
	r.CreatedAt = began.Add(time.Duration(id) * time.Hour)
	return r
}

func TestRowStandsAmongItsWorkflow(t *testing.T) {
	list := []model.RunSummary{summary(4, "failure", 90), summary(3, "success", 60), summary(2, "success", 50), summary(5, "success", 70)}
	other := summary(1, "success", 9)
	other.Workflow = "docs"
	live := summary(1, "", 9)
	live.Status = model.StatusInProgress
	list = append(list, other, live)
	got := Row(list[0], list)
	if want := "Failed on main in octo/shop."; got.Text != want || got.drawn.count != "4 jobs" || len(got.drawn.columns) != 3 {
		t.Errorf("%q, %q, %d columns", got.Text, got.drawn.count, len(got.drawn.columns))
	}
	if last := got.drawn.columns[2]; last.seconds != 90 || last.dim || last.ink != failed.ink {
		t.Errorf("the run itself: %+v", last)
	}
	if alone := Row(list[2], list); len(alone.drawn.columns) != 0 || len(alone.drawn.rows) != 1 {
		t.Errorf("a run without others before it: %+v", alone.drawn)
	}
	if list[0].ID != 4 {
		t.Error("the list was put in another order")
	}
}

func TestGeneralNamesNoRepository(t *testing.T) {
	g := General()
	if g.drawn.repo != "" || g.drawn.branch != "" || len(g.Facts) != 0 || strings.Contains(g.Title+g.Text+g.Alt, "/") {
		t.Errorf("%+v", g)
	}
}

func hard() map[string]Card {
	good, bad := model.ConclusionSuccess, model.ConclusionFailure
	wide := run(strings.Repeat("W", 400), bad, 4e6, many(300, bad)...)
	wide.Run.Repo, wide.Run.Branch = strings.Repeat("W", 60)+"/"+strings.Repeat("W", 60), strings.Repeat("W", 90)
	longRepo := run("jpqgy "+strings.Repeat("jpqgy/", 60), good, 1, many(5, good)...)
	longRepo.Run.Repo = "an-organisation/" + strings.Repeat("a-rather-long-name-", 5)
	back := run("clocks that run backwards", bad, -5, job("a", -9, -4, -8, bad, step("x", "test", -90, -5, bad)), job("b", 900, 5, 1, bad), job("c", 0, 0, 0, bad))
	odd := run("numbers that are none", bad, math.NaN(), job("a", math.Inf(1), math.NaN(), math.Inf(1), bad), job("b", 0, math.Inf(-1), 5, good), job("c", 0, 1, math.Inf(1), good))
	early := run("a failure at the first moment", bad, 1000, append(many(4, good), job("first", 0, 0, 0.1, bad), job("last", 0, 999.9, 0.1, bad))...)
	named := run("names that are long", good, 100, job(strings.Repeat("Wj", 80), 1, 90, 5, good), job("", 1, 2, 3, good), job("修复", 1, 2, 3, good))
	list := []model.RunSummary{summary(1, good, 0.1), summary(2, bad, 1e9), summary(3, good, -4), summary(4, good, 3)}
	cards := map[string]Card{
		"general": General(), "wide": Run(wide), "long repo": Run(longRepo), "backwards": Run(back), "no numbers": Run(odd), "early": Run(early), "named": Run(named),
		"row": Row(list[3], list), "alone": Row(list[0], list), "endless": Run(run("a very long run", good, math.Inf(1), many(8, good)...)),
	}
	for _, s := range []model.Status{model.StatusQueued, model.StatusInProgress, model.StatusWaiting} {
		cards[string(s)] = Run(alive(run("ÀÇÉ jpqgy", "", 90, many(7, good)...), s))
	}
	for _, end := range []model.Conclusion{good, bad, "timed_out", "cancelled", "skipped", "action_required", "neutral", "stale", "startup_failure"} {
		cards[string(end)] = Run(run("ÀÇÉ jpqgy", end, 90, many(7, end)...))
	}
	maps.Copy(cards, hardPulls())
	return cards
}

func drawn(c Card) *image.RGBA {
	paper := newCanvas()
	paper.clear(ground)
	c.drawn.draw(paper)
	return paper.img
}

func inked(pic *image.RGBA, area image.Rectangle) (box image.Rectangle) {
	bare := bytes.Repeat([]byte{ground.R, ground.G, ground.B, ground.A}, area.Dx())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		line := pic.Pix[pic.PixOffset(area.Min.X, y):][:len(bare)]
		if bytes.Equal(line, bare) {
			continue
		}
		from, to := 0, len(line)
		for line[from] == bare[from] {
			from++
		}
		for line[to-1] == bare[to-1] {
			to--
		}
		box = box.Union(image.Rect(area.Min.X+from/4, y, area.Min.X+(to-1)/4+1, y+1))
	}
	return box
}

func TestEverythingHasItsPlace(t *testing.T) {
	t.Parallel()
	room := image.Rect(56, 56, Width-56, Height-56)
	for name, c := range hard() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pic := drawn(c)
			if box := inked(pic, pic.Rect); !box.In(room) || box.Dx() < 900 || box.Dy() < 400 {
				t.Errorf("the drawing covers %v", box)
			}
			if c.drawn.repo == "" {
				return
			}
			top := 0
			for pic.RGBAAt(finish+2, top) != c.drawn.state.ink && top < Height {
				top++
			}
			if gap := inked(pic, image.Rect(finish+7, top, finish+36, Height)); !gap.Empty() {
				t.Errorf("something stands between the finish line and the verdict: %v", gap)
			}
			if top < 200 || Height-margin-top < 200 {
				t.Errorf("the finish line starts at %d", top)
			}
		})
	}
}

func TestThePictureIsAPNG(t *testing.T) {
	t.Parallel()
	b, err := General().PNG()
	if err != nil {
		t.Fatal(err)
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	pic, want := m.(*image.RGBA), drawn(General())
	if pic.Rect != image.Rect(0, 0, 1200, 630) || !bytes.Equal(pic.Pix, want.Pix) || len(b) > 200_000 {
		t.Errorf("%v in %d bytes", pic.Rect, len(b))
	}
}

func TestNoSignIsClipped(t *testing.T) {
	t.Parallel()
	var buf sfnt.Buffer
	for name, f := range map[string]face{"display": display(), "strong": strong(), "plain": plain()} {
		signs := 0
		for r := rune(' '); r < 0x3000; r++ {
			g, err := f.font.GlyphIndex(&buf, r)
			if err != nil || g == 0 || unicode.IsMark(r) {
				continue
			}
			b, advance, err := f.font.GlyphBounds(&buf, g, f.em, font.HintingNone)
			if err != nil {
				t.Fatal(err)
			}
			em := float64(f.em)
			if up, down := float64(-b.Min.Y)/em, float64(b.Max.Y)/em; up > 1.3 || down > 0.5 {
				t.Errorf("%s: %q reaches from %.2f above the line to %.2f below it", name, r, up, down)
			}
			if left, right := float64(-b.Min.X)/em, float64(b.Max.X-advance)/em; left > 0.25 && advance > 0 || right > 0.25 {
				t.Errorf("%s: %q reaches %.2f to the left and %.2f to the right", name, r, left, right)
			}
			signs++
		}
		if signs < 200 {
			t.Errorf("%s has %d signs", name, signs)
		}
	}
}

func TestLettersAreKerned(t *testing.T) {
	for name, f := range map[string]face{"display": display(), "strong": strong(), "plain": plain()} {
		for _, pair := range []string{"AV", "To", "Ya"} {
			if whole, parts := f.width(pair, 100), f.width(pair[:1], 100)+f.width(pair[1:], 100); whole > parts-1 {
				t.Errorf("%s: %s is %.1f wide, its letters are %.1f", name, pair, whole, parts)
			}
		}
	}
}

func TestTitleTakesTwoLines(t *testing.T) {
	const room = Width - 2*margin
	for _, s := range []string{
		"fix: Playwright and Jest false passes and failures (patches 38 to 50)",
		"feat/a-branch-name-that-has-no-space-at-all-and-goes-on-for-quite-a-while-after-that",
		strings.Repeat("word ", 90), strings.Repeat("W", 300),
	} {
		s = clean(s)
		f := headline(s)
		size, lines := f.fit(s, room, 62, 58, 54, 50, 46)
		if len(lines) > 2 {
			t.Errorf("%.20q has %d lines", s, len(lines))
		}
		for _, line := range lines {
			if w := f.width(line, size); w > room || line == "" || line != strings.TrimSpace(line) {
				t.Errorf("the line %q is %.0f wide", line, w)
			}
		}
		if whole := strings.ReplaceAll(strings.Join(lines, ""), " ", "") == strings.ReplaceAll(s, " ", ""); whole == strings.HasSuffix(lines[len(lines)-1], ellipsis) {
			t.Errorf("%q does not say that it was cut", lines)
		}
	}
}

func TestMarkFollowsThePicture(t *testing.T) {
	t.Parallel()
	view := run("fix: the cart", model.ConclusionSuccess, 60, many(4, model.ConclusionSuccess)...)
	one, same := Run(view), Run(view)
	if one.Mark() != same.Mark() || !bytes.Equal(drawn(one).Pix, drawn(same).Pix) || len(one.Mark()) != 16 {
		t.Error("one run has two pictures")
	}
	seen := map[string]string{one.Mark(): "the same"}
	for name, change := range map[string]func(*model.RunView){
		"title":   func(v *model.RunView) { v.Run.Title = "fix: the shelf" },
		"branch":  func(v *model.RunView) { v.Run.Branch = "next" },
		"result":  func(v *model.RunView) { v.Run.Conclusion = model.ConclusionFailure },
		"seconds": func(v *model.RunView) { v.ElapsedS = 61 },
		"job":     func(v *model.RunView) { v.Jobs = many(5, model.ConclusionSuccess) },
	} {
		other := view
		change(&other)
		mark := Run(other).Mark()
		if was, ok := seen[mark]; ok {
			t.Errorf("another %s has the mark of %s", name, was)
		}
		seen[mark] = name
	}
}

func FuzzPicture(f *testing.F) {
	f.Add("fix: the cart", "octo/shop", "main", "test (1/3)", "success", "completed", 60.0, 3.0, uint8(3), uint8(0))
	f.Add("Correção às três \u202e", "o/r", "", "", "failure", "in_progress", -1.0, math.Inf(1), uint8(90), uint8(4))
	f.Add(strings.Repeat("jW/", 99), strings.Repeat("a", 400), "\x00\xff", "Run A=\"", "cancelled", "queued", math.NaN(), 1e300, uint8(1), uint8(1))
	f.Add("fix: the cart", "octo/shop", "main", "octocat", model.PRStateMerged, "completed", 60.0, 3.0, uint8(0), uint8(2))
	f.Add("fix: the cart", "octo/shop", "main", "octocat", model.HealthWarn, "completed", 81.0, 3.0, uint8(2), uint8(3))
	f.Fuzz(func(t *testing.T, title, repo, branch, name, end, status string, seconds, wait float64, jobs, kind uint8) {
		v := run(title, model.Conclusion(end), seconds)
		v.Run.Repo, v.Run.Branch, v.Run.Status, v.Run.Workflow = "o/"+repo, branch, model.Status(status), name
		for i := range int(jobs) {
			j := job(name, wait, seconds/2+float64(i), seconds, model.Conclusion(end), step(name, "test", seconds, wait, model.Conclusion(end)), step(title, "", wait, seconds, ""))
			if i%3 == 2 {
				j.Status, j.StartedAt, j.StepViews = model.Status(status), nil, nil
			}
			v.Jobs = append(v.Jobs, j)
		}
		row := summary(9, model.Conclusion(end), seconds)
		row.Title, row.Repo, row.Branch, row.Workflow = title, "o/"+repo, branch, name
		pr := model.PRSummary{Repo: "o/" + repo, Number: int(jobs), Title: title, Author: name, Branch: branch, Base: name, State: end}
		whole := model.RepoCard{Repo: "o/" + repo, DefaultBranch: branch, Health: end, SuccessRate7d: &seconds, P50DurationS: &wait, Sparkline: []model.SparkPoint{{DurationS: seconds, Conclusion: model.Conclusion(end)}, {DurationS: wait}}}
		cards := []Card{Run(v), Row(row, []model.RunSummary{row, summary(1, "success", wait), summary(2, "success", seconds)}), Pull(pr, nil), Repo(whole)}
		if len(v.Jobs) > 0 {
			pr.State = status
			cards = append(cards, Pull(pr, checksOf(v.Jobs)))
		}
		c := cards[int(kind)%len(cards)]
		pic := drawn(c)
		if box := inked(pic, pic.Rect); !box.In(image.Rect(56, 56, Width-56, Height-56)) {
			t.Errorf("the drawing covers %v", box)
		}
		c.Mark()
	})
}

func checksOf(jobs []model.JobView) (checks []model.Check) {
	for _, j := range jobs {
		checks = append(checks, model.Check{Name: j.Name, Status: j.Status, Conclusion: j.Conclusion, StartedAt: j.StartedAt, DurationS: j.DurationS})
	}
	return checks
}

func BenchmarkPNG(b *testing.B) {
	c := Run(run("fix: Playwright and Jest false passes and failures (patches 38 to 50)", model.ConclusionSuccess, 1480, many(28, model.ConclusionSuccess)...))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.PNG(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRun(b *testing.B) {
	v := run("fix: Playwright and Jest false passes and failures (patches 38 to 50)", model.ConclusionSuccess, 1480, many(28, model.ConclusionSuccess)...)
	b.ReportAllocs()
	for b.Loop() {
		c := Run(v)
		c.Mark()
	}
}
