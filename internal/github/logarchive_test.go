package github

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	logArchivePath = "/repos/o/r/actions/runs/7/attempts/1/logs"
	logStoragePath = "/storage/7"
)

var (
	jobsBegan = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	jobsEnded = jobsBegan.Add(5 * time.Minute)
)

func logOf(name string, from, to time.Time, said ...string) string {
	at := func(t time.Time) string { return t.Format("2006-01-02T15:04:05.0000000Z") + " " }
	lines := []string{"\ufeff" + at(from) + "Current runner version: '2.335.1'"}
	if name != "" {
		lines = append(lines, at(from)+"Complete job name: "+name)
	}
	for _, s := range said {
		lines = append(lines, at(from)+s)
	}
	return strings.Join(append(lines, at(to)+"Cleaning up orphan processes", ""), "\n")
}

func wholeLogOf(name string) string { return logOf(name, jobsBegan, jobsEnded, "said by "+name) }

func finishedRun(jobs ...string) model.Run {
	run := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 7, Attempt: 1}, Status: model.StatusCompleted, CompletedAt: &jobsEnded}
	for i, name := range jobs {
		run.Jobs = append(run.Jobs, model.Job{ID: int64(i + 1), Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &jobsBegan, CompletedAt: &jobsEnded})
	}
	return run
}

type archivedLogs struct {
	*tellingGitHub
	clock *testClock
	cache *memCache
	d     *DiagSource
}

func newArchivedLogs(t *testing.T, run model.Run, files map[string]string) *archivedLogs {
	t.Helper()
	a := &archivedLogs{tellingGitHub: newTellingGitHub(t), clock: newTestClock(), cache: &memCache{}}
	a.set(logArchivePath, page{to: logStoragePath})
	a.set(logStoragePath, page{body: string(zipOf(t, files))})
	for _, j := range run.Jobs {
		a.set(jobLogPath(j.ID), page{body: "alone " + strconv.FormatInt(j.ID, 10)})
	}
	a.restart()
	return a
}

func jobLogPath(id int64) string {
	return "/repos/o/r/actions/jobs/" + strconv.FormatInt(id, 10) + "/logs"
}

func (a *archivedLogs) restart() {
	c := a.client(a.cache, a.clock)
	a.d = NewDiagSource(NewSource(c.Client), c.Client, nil)
	a.d.now = a.clock.now
}

func (a *archivedLogs) read(ctx context.Context, run model.Run, ids ...int64) ([]string, []error) {
	texts, errs := make([]string, len(ids)), make([]error, len(ids))
	ctx = model.WithLogsWanted(ended(WithHeld(ctx), jobsEnded), model.LogsWanted{Run: run, Jobs: ids})
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			var l model.JobLog
			l, errs[i] = a.d.JobLog(ctx, "o/r", id, true)
			texts[i] = l.Text
		})
	}
	wg.Wait()
	return texts, errs
}

func (a *archivedLogs) requests() (archives, alone int) {
	for _, path := range a.take() {
		switch {
		case path == logArchivePath:
			archives++
		case strings.HasPrefix(path, "/repos/"):
			alone++
		}
	}
	return archives, alone
}

func TestTheLogsOfARunComeInOneRequest(t *testing.T) {
	t.Parallel()
	names := []string{"build", "deps (true)", "call / test: all", "lint"}
	run := finishedRun(names...)
	a := newArchivedLogs(t, run, map[string]string{
		"0_build.txt": wholeLogOf("build"), "1_deps (true).txt": strings.ReplaceAll(wholeLogOf("deps (true)"), "\n", "\r\n"),
		"2_call _ test all.txt": wholeLogOf("call / test: all"), "3_lint.txt": wholeLogOf("lint"),
		"build/system.txt": logOf("build", jobsBegan, jobsEnded, "said by the machine"),
	})
	for _, step := range []string{"first", "again", "after a restart"} {
		texts, errs := a.read(t.Context(), run, 1, 2, 3)
		for i, text := range texts {
			if errs[i] != nil || !strings.Contains(text, "said by "+names[i]) {
				t.Fatalf("%s: log of %q = %q, %v", step, names[i], text, errs[i])
			}
		}
		if archives, alone := a.requests(); alone != 0 || archives != map[string]int{"first": 1}[step] {
			t.Fatalf("%s: asked for %d archives and %d logs", step, archives, alone)
		}
		a.restart()
	}
	if l, err := a.d.JobLog(model.WithCachedLogsOnly(t.Context()), "o/r", 4, true); err != nil || !strings.Contains(l.Text, "said by lint") {
		t.Fatalf("the log that came along = %q, %v, want it kept", l.Text, err)
	}
}

func TestALogIsReadByItselfUnlessTheArchiveProvesWhoseItIs(t *testing.T) {
	t.Parallel()
	good := wholeLogOf("build")
	for name, tc := range map[string]struct {
		jobs  []string
		files map[string]string
		alone int
	}{
		"two jobs have the name":     {[]string{"test", "test"}, map[string]string{"0_test.txt": wholeLogOf("test"), "1_test (1).txt": wholeLogOf("test")}, 2},
		"two logs claim the job":     {[]string{"build", "test"}, map[string]string{"0_build.txt": good, "1_build.txt": good, "2_test.txt": wholeLogOf("test")}, 1},
		"three logs claim the job":   {[]string{"build", "test"}, map[string]string{"0_a.txt": good, "1_b.txt": good, "2_c.txt": good, "3_test.txt": wholeLogOf("test")}, 1},
		"the log names no job":       {[]string{"build", "test"}, map[string]string{"0_build.txt": logOf("", jobsBegan, jobsEnded), "1_test.txt": wholeLogOf("test")}, 1},
		"the log names another":      {[]string{"build", "test"}, map[string]string{"0_build.txt": wholeLogOf("other"), "1_test.txt": wholeLogOf("test")}, 1},
		"a step says the name later": {[]string{"build", "test"}, map[string]string{"0_x.txt": logOf("other", jobsBegan, jobsEnded, "Complete job name: build"), "1_test.txt": wholeLogOf("test")}, 1},
		"it begins before the job":   {[]string{"build", "test"}, map[string]string{"0_build.txt": logOf("build", jobsBegan.Add(-time.Hour), jobsEnded), "1_test.txt": wholeLogOf("test")}, 1},
		"it is cut off":              {[]string{"build", "test"}, map[string]string{"0_build.txt": logOf("build", jobsBegan, jobsEnded.Add(-3*time.Minute)), "1_test.txt": wholeLogOf("test")}, 1},
		"it goes on after the job":   {[]string{"build", "test"}, map[string]string{"0_build.txt": logOf("build", jobsBegan, jobsEnded.Add(time.Hour)), "1_test.txt": wholeLogOf("test")}, 1},
		"it lies in a folder":        {[]string{"build", "test"}, map[string]string{"build/system.txt": good, "1_test.txt": wholeLogOf("test")}, 1},
		"the archive is empty":       {[]string{"build", "test"}, nil, 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := finishedRun(tc.jobs...)
			a := newArchivedLogs(t, run, tc.files)
			texts, errs := a.read(t.Context(), run, 1, 2)
			if errs[0] != nil || errs[1] != nil || texts[0] != "alone 1" {
				t.Fatalf("logs = %q, %v, want that of the first job read by itself", texts, errs)
			}
			if archives, alone := a.requests(); archives != 1 || alone != tc.alone {
				t.Fatalf("asked for %d archives and %d logs, want 1 and %d", archives, alone, tc.alone)
			}
		})
	}
}

func TestLogsAreReadOneByOneWhenTheArchiveIsNoHelp(t *testing.T) {
	t.Parallel()
	goesOn := finishedRun("build", "test")
	goesOn.Status, goesOn.CompletedAt = model.StatusInProgress, nil
	for name, tc := range map[string]struct {
		run      model.Run
		held     []int64
		archive  page
		archives int
		alone    int
	}{
		"the run goes on":                 {run: goesOn, archive: page{to: logStoragePath}, alone: 2},
		"one log is missing":              {run: finishedRun("build", "test"), held: []int64{1}, archive: page{to: logStoragePath}, alone: 1},
		"there is no archive but logs":    {run: finishedRun("build", "test"), archive: page{status: http.StatusNotFound}, archives: 1, alone: 2},
		"the archive is broken":           {run: finishedRun("build", "test"), archive: page{to: "/storage/broken"}, archives: 1, alone: 2},
		"GitHub fails to make an archive": {run: finishedRun("build", "test"), archive: page{status: http.StatusBadGateway}, archives: 1, alone: 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArchivedLogs(t, tc.run, map[string]string{"0_build.txt": wholeLogOf("build"), "1_test.txt": wholeLogOf("test")})
			a.set("/storage/broken", page{body: "PK\x03\x04 and nothing else"})
			a.set(logArchivePath, tc.archive)
			for _, id := range tc.held {
				if _, err := a.d.JobLog(t.Context(), "o/r", id, true); err != nil {
					t.Fatal(err)
				}
			}
			a.take()
			if texts, errs := a.read(t.Context(), tc.run, 1, 2); !slices.Equal(texts, []string{"alone 1", "alone 2"}) {
				t.Fatalf("logs = %q, %v", texts, errs)
			}
			if archives, alone := a.requests(); archives != tc.archives || alone != tc.alone {
				t.Fatalf("asked for %d archives and %d logs, want %d and %d", archives, alone, tc.archives, tc.alone)
			}
		})
	}
}

func TestLogsThatAreGoneCostTwoRequestsForTheWholeRun(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]func(error) bool{
		http.StatusNotFound: func(err error) bool { return errors.Is(err, model.ErrLogGone) },
		http.StatusGone:     func(err error) bool { return errors.Is(err, model.ErrLogGone) },
		http.StatusForbidden: func(err error) bool {
			var api *APIError
			return errors.As(err, &api) && api.Status == http.StatusForbidden
		},
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			run := finishedRun("a", "b", "c", "d")
			a := newArchivedLogs(t, run, nil)
			a.set(logArchivePath, page{status: status})
			for _, j := range run.Jobs {
				a.set(jobLogPath(j.ID), page{status: status})
			}
			for _, step := range []struct {
				name            string
				archives, alone int
			}{{"first", 1, 1}, {"again", 0, 0}, {"after a restart", 1, 0}} {
				if _, errs := a.read(t.Context(), run, 1, 2, 3, 4); slices.ContainsFunc(errs, func(err error) bool { return !want(err) }) {
					t.Fatalf("%s: %v", step.name, errs)
				}
				if archives, alone := a.requests(); archives != step.archives || alone != step.alone {
					t.Fatalf("%s: asked for %d archives and %d logs, want %d and %d", step.name, archives, alone, step.archives, step.alone)
				}
				if step.name == "again" {
					a.restart()
				}
			}
		})
	}
}

func TestTwoReadersOfARunShareTheArchive(t *testing.T) {
	t.Parallel()
	run := finishedRun("a", "b", "c", "d")
	a := newArchivedLogs(t, run, map[string]string{"0_a.txt": wholeLogOf("a"), "1_b.txt": wholeLogOf("b"), "2_c.txt": wholeLogOf("c"), "3_d.txt": wholeLogOf("d")})
	a.hold()
	var wg sync.WaitGroup
	for _, ids := range [][]int64{{1, 2}, {3, 4}} {
		wg.Go(func() {
			if texts, errs := a.read(t.Context(), run, ids...); errs[0] != nil || errs[1] != nil || !strings.Contains(texts[1], "said by "+run.Jobs[ids[1]-1].Name) {
				t.Errorf("logs of %v = %q, %v", ids, texts, errs)
			}
		})
	}
	a.serving(t, 1)
	a.release()
	wg.Wait()
	if archives, alone := a.requests(); archives != 1 || alone != 0 {
		t.Fatalf("asked for %d archives and %d logs, want one archive", archives, alone)
	}
}

func TestAReaderWhoLeavesDoesNotStopTheArchive(t *testing.T) {
	t.Parallel()
	run := finishedRun("a", "b")
	a := newArchivedLogs(t, run, map[string]string{"0_a.txt": wholeLogOf("a"), "1_b.txt": wholeLogOf("b")})
	a.hold()
	ctx, leave := context.WithCancel(t.Context())
	left := make(chan []error)
	go func() {
		_, errs := a.read(ctx, run, 1, 2)
		left <- errs
	}()
	a.serving(t, 1)
	leave()
	if errs := <-left; errs[0] == nil || errs[1] == nil {
		t.Fatalf("a reader who left got %v", errs)
	}
	a.release()
	if texts, errs := a.read(t.Context(), run, 1, 2); errs[0] != nil || errs[1] != nil || !strings.Contains(texts[0], "said by a") {
		t.Fatalf("logs = %q, %v", texts, errs)
	}
	if archives, alone := a.requests(); archives != 1 || alone != 0 {
		t.Fatalf("asked for %d archives and %d logs, want the one that was under way", archives, alone)
	}
}

func TestAnArchiveIsReadAgainOnlyForLogsItWasNotAskedFor(t *testing.T) {
	t.Parallel()
	clock, reads := newTestClock(), 0
	var a logArchives
	ref := model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}
	start := func(ref model.RunRef, holds time.Duration, job int64, jobs ...int64) {
		t.Helper()
		<-a.start(model.LogsWanted{Run: model.Run{RunRef: ref}, Jobs: jobs}, job, clock.now, func() time.Duration { reads++; return holds }).done
	}
	for _, step := range []struct {
		name  string
		after time.Duration
		holds time.Duration
		job   int64
		jobs  []int64
		reads int
	}{
		{"first", 0, archiveRetry, 1, []int64{1, 2}, 1},
		{"it was asked for this log", archiveRetry - time.Second, archiveRetry, 2, []int64{1, 2}, 1},
		{"a failure is tried again after a minute", time.Second, archiveAgain, 2, []int64{1, 2}, 2},
		{"what it had is known for an hour", archiveAgain - time.Second, archiveAgain, 1, []int64{1, 2}, 2},
		{"nobody asked it for this log", 0, archiveAgain, 3, []int64{3, 4}, 3},
		{"an hour later", archiveAgain, archiveAgain, 3, []int64{3, 4}, 4},
	} {
		clock.add(step.after)
		if start(ref, step.holds, step.job, step.jobs...); reads != step.reads {
			t.Fatalf("%s: read %d times, want %d", step.name, reads, step.reads)
		}
	}
	for i := range int64(archivesKnown) {
		clock.add(time.Second)
		start(model.RunRef{Repo: "o/r", ID: 100 + i, Attempt: 1}, archiveAgain, 1, 1)
	}
	if _, known := a.reads[ref]; known || len(a.reads) != archivesKnown {
		t.Fatalf("%d archives known, the oldest among them: %v, want at most %d", len(a.reads), known, archivesKnown)
	}
}

func TestTheTextReadFromOneArchiveIsLimited(t *testing.T) {
	t.Parallel()
	body := wholeLogOf("build")
	f, err := zipfetch.Spool(strings.NewReader(string(zipOf(t, map[string]string{"0_build.txt": body}))), maxLogArchive)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	x, err := zipfetch.NewIndex(f)
	if err != nil {
		t.Fatal(err)
	}
	a := &logArchive{Index: x, left: int64(len(body)) + 1}
	if l, err := a.log("0_build.txt"); err != nil || l.Text != body {
		t.Fatalf("within the limit: %v", err)
	}
	if l, err := a.log("0_build.txt"); err == nil {
		t.Fatalf("above the limit: %d bytes, want an error", len(l.Text))
	}
	if name := a.jobName("0_build.txt"); name != "" {
		t.Fatalf("above the limit the log names %q", name)
	}
}
