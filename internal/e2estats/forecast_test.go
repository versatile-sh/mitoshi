package e2estats

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type rig struct {
	run     model.E2ERun
	details []model.E2ETestDetail
	index   map[string]int
	jobs    []model.Job
}

func newRig(shards int) *rig {
	r := &rig{run: model.E2ERun{Framework: "playwright"}, index: map[string]int{}}
	if shards > 0 {
		r.run.Shards = &model.E2EShards{Total: shards}
	}
	return r
}

func seconds(n int) time.Time { return at.Add(time.Duration(n) * time.Second) }

func (r *rig) job(name string, from, to int) *rig {
	r.jobs = append(r.jobs, model.Job{Name: name, StartedAt: ptr(seconds(from)), CompletedAt: ptr(seconds(to))})
	return r
}

func (r *rig) try(shard, slot int, file, test string, from, took int) *rig {
	return r.on(fmt.Sprintf("blob-%d", shard), shard, slot, "chromium", file, test, from, took)
}

func (r *rig) on(machine string, shard, slot int, project, file, test string, from, took int) *rig {
	key := project + "/" + file + "/" + test
	i, ok := r.index[key]
	if !ok {
		i = len(r.details)
		r.index[key] = i
		line, _ := strconv.Atoi(strings.TrimLeft(test, "abcdefghijklmnopqrstuvwxyz- "))
		r.details = append(r.details, model.E2ETestDetail{Framework: "playwright", Test: model.E2ETest{ID: key, Project: project, Spec: file, Line: line, TitlePath: []string{test}}})
	}
	d := &r.details[i]
	d.Attempts = append(d.Attempts, model.E2EAttempt{
		Retry: len(d.Attempts), StartedAt: ptr(seconds(from)), DurationMS: ptr(int64(took) * 1000), Parallel: ptr(slot), Shard: shard, Machine: machine,
	})
	return r
}

func (r *rig) machines() model.E2EMachines {
	return Forecasts(model.E2ERunReport{Runs: []model.E2ERun{r.run}}, r.details, r.jobs)[0]
}

func (r *rig) forecast(t *testing.T) *model.E2EMachineForecast {
	t.Helper()
	got := r.machines()
	if got.Forecast == nil {
		t.Fatalf("no forecast: %s", got.Reason)
	}
	return got.Forecast
}

func curve(f *model.E2EMachineForecast) string {
	var out []string
	for _, c := range f.Choices {
		out = append(out, fmt.Sprintf("%d: %ds of %ds", c.Machines, c.DurationMS/1000, c.MachineMS/1000))
	}
	return strings.Join(out, ", ")
}

func twoMachines() *rig {
	return newRig(2).job("browser (1/2)", 0, 250).job("browser (2/2)", 0, 190).
		try(1, 0, "a", "a1", 60, 100).try(1, 0, "b", "b1", 160, 80).
		try(2, 0, "c", "c1", 60, 60).try(2, 0, "d", "d1", 120, 40).try(2, 0, "e", "e1", 160, 20)
}

func TestMachinesTakeTheLongestFilesFirstAndPayTheirStartUp(t *testing.T) {
	t.Parallel()
	got := twoMachines().forecast(t)
	if want := "1: 370s of 370s, 2: 230s of 440s, 3: 170s of 510s, 4: 170s of 580s"; curve(got) != want {
		t.Errorf("curve = %s, want %s", curve(got), want)
	}
	if got.Machines != 2 || got.Workers != 1 || got.DurationMS != 250_000 || got.MachineMS != 440_000 || got.OverheadMS != 70_000 || got.ModelMS != 250_000 {
		t.Errorf("the run itself = %+v", got)
	}
	if got.Best != 3 {
		t.Errorf("best = %d, want the fewest machines that are about as fast as the fastest", got.Best)
	}
	if l := got.Limit; l == nil || l.Machines != 3 || l.Spec != "a" || l.Title != "" || l.Tests != 1 || l.DurationMS != 100_000 {
		t.Errorf("limit = %+v", l)
	}
}

func TestAFileLongerThanTheRestTogetherIsTheLimit(t *testing.T) {
	t.Parallel()
	got := newRig(4).job("browser (1/4)", 0, 370).job("browser (2/4)", 0, 90).job("browser (3/4)", 0, 100).job("browser (4/4)", 0, 120).
		try(1, 0, "long", "l1", 60, 300).try(2, 0, "a", "a1", 60, 20).try(3, 0, "b", "b1", 60, 30).try(4, 0, "c", "c1", 60, 50).forecast(t)
	if got.Best != 2 || got.Limit == nil || got.Limit.Spec != "long" || got.Limit.Machines != 2 || got.Limit.DurationMS != 300_000 {
		t.Errorf("best %d, limit %+v", got.Best, got.Limit)
	}
	for _, c := range got.Choices[1:] {
		if c.DurationMS != got.DurationMS {
			t.Errorf("%d machines take %d ms, want the %d ms of the long file", c.Machines, c.DurationMS, got.DurationMS)
		}
	}
	if saved := got.MachineMS - got.Choices[1].MachineMS; saved != 140_000 {
		t.Errorf("two machines less save %d ms of machine time, want their start-up", saved)
	}
}

func TestAFileWhoseTestsRanAtTheSameTimeIsDividedByTest(t *testing.T) {
	t.Parallel()
	got := newRig(1).job("browser (1/1)", 0, 130).
		try(1, 0, "a", "a1", 20, 60).try(1, 1, "a", "a2", 20, 40).try(1, 1, "a", "a3", 60, 50).try(1, 0, "a", "a4", 80, 40).forecast(t)
	if want := "1: 130s of 130s, 2: 90s of 170s"; got.Workers != 2 || curve(got) != want {
		t.Errorf("%d workers, curve = %s, want %s", got.Workers, curve(got), want)
	}
	if l := got.Limit; l == nil || l.Machines != 2 || l.Title != "a1" || l.Tests != 1 {
		t.Errorf("limit = %+v, want one test", l)
	}
}

func TestTestsThatRunInOrderStayTogether(t *testing.T) {
	t.Parallel()
	got := newRig(1).job("browser (1/1)", 0, 110).
		try(1, 0, "s", "s20", 10, 30).try(1, 0, "s", "s30", 40, 30).try(1, 0, "s", "s40", 70, 30).
		try(1, 1, "s", "s10", 10, 20).try(1, 1, "z", "z1", 30, 30).try(1, 1, "z", "z2", 60, 10).forecast(t)
	if l := got.Limit; l == nil || l.Title != "s20" || l.Tests != 3 || l.DurationMS != 90_000 {
		t.Errorf("limit = %+v, want the tests that waited for each other while another worker began a later file", l)
	}
	got = newRig(1).job("browser (1/1)", 0, 90).
		try(1, 1, "s", "s10", 10, 20).try(1, 0, "s", "s20", 10, 30).try(1, 1, "s", "s30", 30, 30).try(1, 0, "s", "s40", 40, 30).
		try(1, 1, "z", "z1", 60, 20).forecast(t)
	if want := "1: 90s of 90s, 2: 60s of 110s"; curve(got) != want {
		t.Errorf("curve = %s, want %s: every worker took the next test of the list", curve(got), want)
	}
}

func TestAPauseBelongsToTheFileThatFollowsIt(t *testing.T) {
	t.Parallel()
	got := newRig(1).job("browser (1/1)", 0, 150).try(1, 0, "a", "a1", 10, 50).try(1, 0, "b", "b1", 90, 50).forecast(t)
	if want := "1: 150s of 150s, 2: 100s of 170s"; curve(got) != want {
		t.Errorf("curve = %s, want %s: b needs 30 s before its first test", curve(got), want)
	}
	idle := newRig(1).job("browser (1/1)", 0, 220).
		try(1, 0, "a", "a1", 10, 20).try(1, 1, "b", "b1", 10, 100).try(1, 0, "b", "b1", 110, 100).forecast(t)
	if idle.ModelMS != 220_000 || idle.Limit == nil || idle.Limit.DurationMS != 200_000 {
		t.Errorf("model %d ms, limit %+v: a worker that waited for a retry did not work", idle.ModelMS, idle.Limit)
	}
}

func TestATestOfEveryMachineIsPartOfItsStartUp(t *testing.T) {
	t.Parallel()
	got := newRig(2).job("browser (1/2)", 0, 100).job("browser (2/2)", 0, 100).
		try(1, 0, "login", "sign in", 20, 10).try(2, 0, "login", "sign in", 20, 10).
		try(1, 0, "a", "a1", 30, 60).try(2, 0, "b", "b1", 30, 60).forecast(t)
	if want := "1: 160s of 160s, 2: 100s of 200s, 3: 100s of 240s, 4: 100s of 280s"; got.OverheadMS != 40_000 || curve(got) != want {
		t.Errorf("start-up %d ms, curve = %s, want %s", got.OverheadMS, curve(got), want)
	}
}

func TestAMachineBesideTheOthersEndsWhenItEnds(t *testing.T) {
	t.Parallel()
	got := twoMachines().on("blob-install", 0, 0, "install", "i", "i1", 30, 160).job("playwright install", 0, 200).forecast(t)
	if want := "1: 370s of 570s, 2: 230s of 640s, 3: 200s of 710s, 4: 200s of 780s"; got.Others != 1 || curve(got) != want {
		t.Errorf("%d others, curve = %s, want %s", got.Others, curve(got), want)
	}
	if l := got.Limit; l == nil || l.Job != "playwright install" || l.Machines != 3 || l.DurationMS != 200_000 || l.Spec != "" {
		t.Errorf("limit = %+v, want the job that is not divided", l)
	}
}

func TestSpecsWithOnlyTheirOwnTimesArePackedToo(t *testing.T) {
	t.Parallel()
	spec := func(path, machine string, from, took int) model.E2ESpec {
		return model.E2ESpec{Path: path, Project: "electron", Runs: []model.E2ESpecRun{{Machine: machine, StartedAt: seconds(from), DurationMS: int64(took) * 1000}}}
	}
	run := model.E2ERun{Framework: "cypress", Specs: []model.E2ESpec{spec("a", "out-1", 20, 40), spec("b", "out-1", 60, 40), spec("c", "out-2", 20, 30)}}
	jobs := newRig(0).job("cypress (1)", 0, 110).job("cypress (2)", 0, 60).jobs
	got := Forecasts(model.E2ERunReport{Runs: []model.E2ERun{run}}, nil, jobs)[0]
	if want := "1: 140s of 140s, 2: 100s of 170s, 3: 70s of 200s, 4: 70s of 230s"; got.Forecast == nil || curve(got.Forecast) != want {
		t.Fatalf("got %+v, want %s", got, want)
	}
	if l := got.Forecast.Limit; l == nil || l.Machines != 3 || l.Tests != 0 {
		t.Errorf("limit = %+v", l)
	}
}

func TestMachinesSayWhyThereIsNoForecast(t *testing.T) {
	t.Parallel()
	missing := twoMachines()
	missing.run.Shards.Missing = []int{2}
	silent := twoMachines()
	silent.run.Shards.Total = 3
	untimed := twoMachines().reported(1, 2, 3).in("no-times", model.E2EPassed, 3)
	untimed.run.Shards.Total = 3
	unknown := twoMachines().reported(1, 2, 3).job("deploy", 0, 20)
	unknown.run.Shards.Total = 3
	idle := newRig(1).reported(1)
	idle.details = twoMachines().on("beside", 0, 0, "chromium", "z", "z1", 10, 10).details[5:]
	for name, c := range map[string]struct {
		rig  *rig
		want string
	}{
		"no times":                 {newRig(2), model.E2EMachinesNoTimes},
		"a missing shard":          {missing, model.E2EMachinesPartial},
		"a shard without times":    {silent, model.E2EMachinesPartial},
		"a report without times":   {untimed, model.E2EMachinesPartial},
		"an idle one with no job":  {unknown, model.E2EMachinesNoJobs},
		"nothing but idle ones":    {idle, model.E2EMachinesPartial},
		"only machines beside":     {newRig(1).on("blob", 0, 0, "chromium", "a", "a1", 10, 10).job("browser", 0, 30), model.E2EMachinesPartial},
		"a shard on two machines":  {twoMachines().on("blob-1-mac", 1, 0, "chromium", "f", "f1", 60, 10), model.E2EMachinesUnclear},
		"another list on each":     {newRig(0).on("x", 0, 0, "chromium", "a", "a1", 10, 10).on("y", 0, 0, "firefox", "a", "a1", 10, 10).job("x", 0, 30).job("y", 0, 30), model.E2EMachinesUnclear},
		"the same list on each":    {newRig(0).on("x", 0, 0, "chromium", "a", "a1", 10, 10).on("y", 0, 0, "chromium", "a", "a1", 10, 10).job("x", 0, 30).job("y", 0, 30), model.E2EMachinesUnclear},
		"several machines in one":  {newRig(0).on("merged", 0, 0, "chromium", "a", "a1", 10, 50).on("merged", 0, 0, "chromium", "b", "b1", 12, 50).job("browser", 0, 70), model.E2EMachinesUnclear},
		"no job around the tests":  {newRig(1).try(1, 0, "a", "a1", 10, 50).job("browser (1/1)", 20, 70), model.E2EMachinesNoJobs},
		"a job that has not ended": {&rig{run: twoMachines().run, details: twoMachines().details, jobs: []model.Job{{Name: "browser (1/2)", StartedAt: ptr(at)}}}, model.E2EMachinesNoJobs},
		"two jobs it could be":     {newRig(0).on("x", 0, 0, "chromium", "a", "a1", 10, 50).job("north", 0, 70).job("south", 0, 80), model.E2EMachinesNoJobs},
		"a long wait for one":      {newRig(2).job("browser (1/2)", 0, 100).job("browser (2/2)", 100, 200).try(1, 0, "a", "a1", 10, 80).try(2, 0, "b", "b1", 110, 80), model.E2EMachinesOffTruth},
	} {
		if got := c.rig.machines(); got.Reason != c.want || got.Forecast != nil {
			t.Errorf("%s: %+v, want %s", name, got, c.want)
		}
	}
}

func TestEachMachineFindsItsJob(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		shard         int
		machine       string
		right, others string
	}{
		"the shard and the total":  {3, "blob-3", "e2e (3, 8)", "e2e (8, 8)|unit (3, 4)"},
		"a number inside a word":   {2, "blob-2", "E2E tests 2 / 8", "E2E tests 1 / 8"},
		"only the number":          {2, "blob-2", "browser (2)", "browser (1)"},
		"the number of the report": {0, "cypress-results-2", "ui (2)", "ui (1)|ui"},
		"the words of the report":  {0, "report-linux-arm64", "test linux-arm64", "test linux-x64|test mac-arm64"},
		"the name of the tool":     {0, "out", "playwright", "deploy|lint"},
		"the only one left":        {0, "out", "north", ""},
	} {
		m := &host{shard: c.shard, name: c.machine, first: seconds(10), last: seconds(20)}
		r := newRig(0)
		for _, other := range strings.Split(c.others, "|") {
			if other != "" {
				r.job(other, 0, 22)
			}
		}
		r.job(c.right, 0, 60).job("before "+c.right, 0, 15)
		if !findJobs([]*host{m}, r.jobs, "playwright", 8) || m.job.Name != c.right {
			t.Errorf("%s: %+v", name, m.job)
		}
	}
}

func TestAMatrixThatCountsFromZeroIsReadFromTheTimesOfItsJobs(t *testing.T) {
	t.Parallel()
	for name, jobs := range map[string][3]string{
		"the number alone":      {"browser (0)", "browser (1)", "browser (2)"},
		"the number, the total": {"browser (0, 3)", "browser (1, 3)", "browser (2, 3)"},
	} {
		r := newRig(3)
		for i, job := range jobs {
			r.on("out", i+1, 0, "chromium", "a", fmt.Sprintf("a%d", i), 100-10*i, 30).job(job, 60-10*i, 140-10*i)
		}
		machines := machinesOf("playwright", lanesOf(model.E2ERunReport{Runs: []model.E2ERun{r.run}}, r.details))
		if !findJobs(machines, r.jobs, "playwright", 3) {
			t.Fatalf("%s: no jobs", name)
		}
		for i, m := range machines {
			if m.job.Name != jobs[i] {
				t.Errorf("%s: shard %d ran in %s", name, m.shard, m.job.Name)
			}
		}
	}
}

func (r *rig) reported(shards ...int) *rig {
	r.run.Shards.Reported = shards
	return r
}

func (r *rig) in(test string, o model.E2EOutcome, shard int) *rig {
	r.details = append(r.details, model.E2ETestDetail{Framework: "playwright", Test: model.E2ETest{ID: test, Spec: "z", Outcome: o, Shards: []int{shard}}})
	return r
}

func TestAMachineWithNothingToRunIsCounted(t *testing.T) {
	t.Parallel()
	without := twoMachines().forecast(t)
	idle := twoMachines().job("browser (3/3)", 0, 20).reported(1, 2, 3)
	idle.run.Shards.Total = 3
	got := idle.in("skipped", model.E2ESkipped, 3).forecast(t)
	if got.Machines != 3 || got.Idle != 1 || got.DurationMS != without.DurationMS || got.ModelMS != without.ModelMS || got.OverheadMS != without.OverheadMS {
		t.Errorf("%+v, without the idle one %+v", got, without)
	}
	if got.MachineMS != without.MachineMS+20_000 {
		t.Errorf("paid %d ms", got.MachineMS)
	}
	for i := range without.Choices {
		if got.Choices[i] != without.Choices[i] {
			t.Errorf("%d machines: %+v, want %+v", i+1, got.Choices[i], without.Choices[i])
		}
	}
	late := twoMachines().job("browser (3/3)", 240, 260).reported(1, 2, 3)
	late.run.Shards.Total = 3
	if f := late.forecast(t); f.DurationMS != 260_000 || f.Choices[1].DurationMS != without.Choices[1].DurationMS {
		t.Errorf("an idle machine that ends last: %+v", f)
	}
}

func TestTheArithmeticGivesTheDurationThatRealRunsHad(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]struct{ machines, workers, others int }{"eight-machines-one-worker": {8, 1, 1}, "eight-machines-four-workers": {8, 4, 0}} {
		got := measured(t, file).forecast(t)
		if off := float64(got.ModelMS)/float64(got.DurationMS) - 1; math.Abs(off) > 0.03 {
			t.Errorf("%s: %d ms for a run that took %d ms, %.1f%% off", file, got.ModelMS, got.DurationMS, 100*off)
		}
		if got.Machines != want.machines || got.Workers != want.workers || got.Others != want.others {
			t.Errorf("%s: %d machines with %d workers and %d others", file, got.Machines, got.Workers, got.Others)
		}
		for i, c := range got.Choices[1:] {
			if c.DurationMS > got.Choices[i].DurationMS {
				t.Errorf("%s: %d machines are slower than %d", file, c.Machines, c.Machines-1)
			}
		}
	}
}

func measured(t *testing.T, file string) *rig {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", file+".csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in := csv.NewReader(f)
	in.FieldsPerRecord = -1
	rows, err := in.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	r, ms := newRig(8), func(n int) *time.Time { return ptr(at.Add(time.Duration(n) * time.Millisecond)) }
	for _, row := range rows {
		n := make([]int, len(row))
		for i := range row {
			n[i], _ = strconv.Atoi(row[i])
		}
		switch {
		case len(row) == 4 && row[1] != "shard":
			r.jobs = append(r.jobs, model.Job{Name: fmt.Sprintf("browser tests (%d/8)", n[1]), StartedAt: ms(n[2]), CompletedAt: ms(n[3])})
		case len(row) == 10 && row[1] != "test":
			if len(r.details) == 0 || r.details[len(r.details)-1].Test.ID != row[1] {
				r.details = append(r.details, model.E2ETestDetail{Framework: "playwright", Test: model.E2ETest{
					ID: row[1], Project: row[2], Spec: fmt.Sprintf("%04d", n[3]), Line: n[4], TitlePath: []string{row[1]},
				}})
			}
			d := &r.details[len(r.details)-1]
			d.Attempts = append(d.Attempts, model.E2EAttempt{
				Shard: n[5], Machine: "blob-" + row[5], Parallel: &n[6], Retry: n[7], StartedAt: ms(n[8]), DurationMS: ptr(int64(n[9])),
			})
		}
	}
	return r
}

func TestAHugeRunIsWeighedInBoundedSteps(t *testing.T) {
	t.Parallel()
	r := newRig(1000)
	for i := range 1000 {
		r.job(fmt.Sprintf("browser (%d/1000)", i+1), 0, 90)
	}
	if got := r.machines(); got.Reason != model.E2EMachinesNoTimes {
		t.Fatalf("reason = %s", got.Reason)
	}
	fleet, pieces := make([]*host, 1000), 20
	for i := range fleet {
		m := &host{shard: i + 1, slots: maxWorkers, from: seconds(20), to: seconds(80), job: &r.jobs[i]}
		for j := range pieces {
			m.pieces = append(m.pieces, piece{unit: unit{spec: strconv.Itoa(i*pieces + j)}, cost: time.Minute, busy: time.Minute})
		}
		fleet[i] = m
	}
	begin := time.Now()
	got, reason := weigh(fleet, nil)
	if got == nil {
		t.Fatal(reason)
	}
	shown := make([]int, len(got.Choices))
	for i, c := range got.Choices {
		shown[i] = c.Machines
	}
	if len(shown) > 50 || !slices.Contains(shown, 1) || !slices.Contains(shown, 1000) || !slices.Contains(shown, 2000) || !slices.IsSorted(shown) {
		t.Errorf("choices = %v", shown)
	}
	if took := time.Since(begin); took > 5*time.Second {
		t.Errorf("took %s", took)
	}
}
