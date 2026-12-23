package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/trail"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

type source struct {
	model.Source
	sources.DiagSource
	calls atomic.Int32
	hold  chan struct{}
	rec   func(run model.Run) (model.E2ERecord, error)

	opened  atomic.Int32
	archive []byte
}

func (s *source) E2EReport(_ context.Context, run model.Run, _ []string) (model.E2ERecord, error) {
	s.calls.Add(1)
	if s.hold != nil {
		<-s.hold
	}
	return s.rec(run)
}

func (s *source) OpenArtifact(context.Context, string, int64, int64) (model.ArtifactFile, error) {
	if s.archive == nil {
		return nil, errors.ErrUnsupported
	}
	s.opened.Add(1)
	<-s.hold
	return zipfetch.Bytes(s.archive), nil
}

func oneTest(notes ...model.CoverageNote) func(model.Run) (model.E2ERecord, error) {
	return func(run model.Run) (model.E2ERecord, error) {
		t := model.E2ETest{ID: "a", Outcome: model.E2EPassed}
		return model.E2ERecord{Ref: run.RunRef, At: run.CreatedAt, Coverage: notes, Runs: []model.E2ERunRecord{{
			Run: model.E2ERun{Framework: "playwright", Tests: []model.E2ETest{t}}, Tests: []model.E2ETestRecord{{Test: t}},
		}}}, nil
	}
}

func setup(t *testing.T, src *source, now func() time.Time) (*Service, model.E2EStore) {
	t.Helper()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{Source: src, Store: st, Branches: &model.BranchBook{}, Globs: func() []string { return nil }, MediaDir: t.TempDir(), Now: now})
	t.Cleanup(s.Close)
	return s, st.(model.E2EStore)
}

func run(status model.Status, at time.Time) model.Run {
	return model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 1}, Branch: "main", Status: status, CreatedAt: at, Jobs: []model.Job{{ID: 1}}}
}

func TestCompletedRunsAreReadInTheBackground(t *testing.T) {
	t.Parallel()
	src := &source{rec: oneTest()}
	s, st := setup(t, src, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Work(ctx)
	seen := false
	s.Completed(func(model.RunView) { seen = true })(model.RunView{Run: run(model.StatusCompleted, time.Now())})
	for range 500 {
		if runs, _, _ := st.E2ERuns(ctx, "o/r", model.E2EWindow{}); len(runs) == 1 {
			if !seen || runs[0].RefClass != model.RefDefault {
				t.Errorf("base called %v, run %+v", seen, runs[0])
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the completed run was never stored")
}

func TestTheCausesAreTheSameFromTheReportAndFromTheStore(t *testing.T) {
	t.Parallel()
	rec := func(run model.Run) (model.E2ERecord, error) {
		broken, fine := model.E2ETest{ID: "a", Spec: "pkg", TitlePath: []string{"TestPay"}, Outcome: model.E2EFailed}, model.E2ETest{ID: "b", Outcome: model.E2EPassed}
		return model.E2ERecord{Ref: run.RunRef, At: run.CreatedAt, Coverage: []model.CoverageNote{}, Runs: []model.E2ERunRecord{{
			Run: model.E2ERun{
				Framework: model.StackGo, Tests: []model.E2ETest{broken, fine},
				FailureGroups: []model.E2EFailureGroup{{ID: "g", Rule: 2, Message: "want <n>, got <n>", Count: 1, Tests: []string{"a"}}},
			},
			Tests: []model.E2ETestRecord{{Test: broken, Attempts: []model.E2EAttempt{{
				Status: model.E2EAttemptFailed, Fingerprint: "g", Errors: []model.E2EError{{Message: "want 3, got 4", File: "pay_test.go", Line: 9}},
			}}}, {Test: fine}},
		}}}, nil
	}
	s, _ := setup(t, &source{rec: rec}, nil)
	for _, status := range []model.Status{model.StatusInProgress, model.StatusCompleted, model.StatusCompleted} {
		got, err := s.Causes(t.Context(), run(status, time.Now()))
		if err != nil || got.Total != 1 || got.Causes[0].Error != (model.E2EError{Message: "want 3, got 4", File: "pay_test.go", Line: 9}) || got.Causes[0].Tests[0].Failure != model.E2EFailureUnknown {
			t.Errorf("%s: %+v, %v", status, got, err)
		}
		if rep, err := s.Report(t.Context(), run(status, time.Now())); err != nil || rep.Runs[0].FailureGroups[0].Message != "want …, got …" {
			t.Errorf("%s: a group of an older rule = %+v, %v", status, rep.Runs, err)
		}
	}
}

func TestAnOpenRunIsNeverStoredAndIsReadAgain(t *testing.T) {
	t.Parallel()
	now := time.Now()
	src := &source{rec: oneTest()}
	s, st := setup(t, src, func() time.Time { return now })
	for range 3 {
		if _, err := s.Report(context.Background(), run(model.StatusInProgress, now)); err != nil {
			t.Fatal(err)
		}
		now = now.Add(liveTTL / 2)
	}
	if runs, _, _ := st.E2ERuns(context.Background(), "o/r", model.E2EWindow{}); len(runs) != 0 || src.calls.Load() != 2 {
		t.Errorf("%d stored, %d reads", len(runs), src.calls.Load())
	}
}

func TestTheFinalResultsReplaceTheOnesOfAnOpenPage(t *testing.T) {
	t.Parallel()
	now := time.Now()
	src := &source{rec: oneTest()}
	s, st := setup(t, src, func() time.Time { return now })
	open, err := s.LiveReport(context.Background(), run(model.StatusInProgress, now), nil)
	if err != nil || open.Machines == nil {
		t.Fatalf("%+v %v", open.Machines, err)
	}
	ended, err := s.LiveReport(context.Background(), run(model.StatusCompleted, now), nil)
	if err != nil || ended.Machines != nil || src.calls.Load() != 2 {
		t.Fatalf("%d reads: the last reports of the run are missing, %+v %v", src.calls.Load(), ended.Machines, err)
	}
	if runs, _, _ := st.E2ERuns(context.Background(), "o/r", model.E2EWindow{}); len(runs) != 1 {
		t.Fatalf("%d stored", len(runs))
	}
}

func TestAPartlyFailedReadIsTriedAgainForADay(t *testing.T) {
	t.Parallel()
	again, once := [4]int32{1, 1, 2, 2}, [4]int32{1, 1, 1, 1}
	for name, tc := range map[string]struct {
		note model.CoverageNote
		want [4]int32
	}{
		"a read that failed": {model.CoverageNote{Reason: model.SkipFailed}, again},
		"a record that left the uploads of other attempts out by name": {model.CoverageNote{Reason: model.SkipOtherAttempt, Artifact: "shard-1"}, again},
		"a record that counts them":                                    {model.CoverageNote{Reason: model.SkipOtherAttempt, Count: 1}, once},
		"a job that ran again":                                         {model.CoverageNote{Reason: model.SkipRanAgain, Artifact: "shard-1"}, once},
	} {
		start := time.Now()
		now := start
		src := &source{rec: oneTest(tc.note)}
		s, _ := setup(t, src, func() time.Time { return now })
		for i, after := range []time.Duration{0, time.Minute, time.Hour, 48 * time.Hour} {
			now = start.Add(after)
			if _, err := s.Report(context.Background(), run(model.StatusCompleted, start)); err != nil || src.calls.Load() != tc.want[i] {
				t.Errorf("%s, after %s: %d reads, want %d, %v", name, after, src.calls.Load(), tc.want[i], err)
			}
		}
	}
}

func TestASlowReadAnswersNotReadyAndIsShared(t *testing.T) {
	t.Parallel()
	src := &source{rec: oneTest(), hold: make(chan struct{})}
	s, _ := setup(t, src, nil)
	r := run(model.StatusCompleted, time.Now())
	for range 3 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		if _, err := s.Report(ctx, r); !errors.Is(err, ErrReading) {
			t.Errorf("err = %v", err)
		}
		cancel()
	}
	close(src.hold)
	if rep, err := s.Report(context.Background(), r); err != nil || len(rep.Runs) != 1 || src.calls.Load() != 1 {
		t.Errorf("report %+v, %v, %d reads", rep, err, src.calls.Load())
	}
}

func TestAPanickingDecoderIsAnError(t *testing.T) {
	t.Parallel()
	s, _ := setup(t, &source{rec: func(model.Run) (model.E2ERecord, error) { panic("boom") }}, nil)
	if _, err := s.Report(context.Background(), run(model.StatusCompleted, time.Now())); err == nil {
		t.Error("want an error")
	}
}

func TestMediaCacheStaysUnderItsBudget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := newMediaCache(dir)
	c.budget = 25
	for _, key := range []string{"a", "b", "a", "c"} {
		if key == "a" && c.items["a"] != nil {
			f := c.held("a")
			_ = f.Close()
			continue
		}
		if err := c.save(key, strings.NewReader("0123456789"), 10); err != nil {
			t.Fatal(err)
		}
	}
	if c.items["b"] != nil || c.items["a"] == nil || c.items["c"] == nil || c.used != 20 {
		t.Errorf("items %v, used %d", c.items, c.used)
	}
	if err := c.save("d", strings.NewReader("0123456789a"), 10); !errors.Is(err, zipfetch.ErrTooLarge) {
		t.Errorf("err = %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*", "*"))
	if len(files) != 2 {
		t.Errorf("files on disk: %v", files)
	}
	c.close()
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left on disk: %v", left)
	}
}

func TestTheMediaOfAKilledServerIsRemoved(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
	for name, age := range map[string]time.Duration{"killed": 2 * staleDir, "another-server": time.Hour} {
		path := filepath.Join(dir, dirPrefix+name)
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, time.Time{}, time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	c := newMediaCache("")
	t.Cleanup(c.close)
	read := func(key string) {
		t.Helper()
		f, err := c.fetch(t.Context(), key, func(context.Context) error { return c.save(key, strings.NewReader(key), 10) })
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if got, err := io.ReadAll(f); err != nil || string(got) != key {
			t.Errorf("read %q, %v", got, err)
		}
	}
	read("a")
	dirs, err := filepath.Glob(filepath.Join(dir, dirPrefix+"*"))
	if err != nil || len(dirs) != 2 || slices.Contains(dirs, filepath.Join(dir, dirPrefix+"killed")) {
		t.Errorf("directories left: %v, %v", dirs, err)
	}
	if err := os.RemoveAll(c.dir); err != nil {
		t.Fatal(err)
	}
	read("a")
	read("b")
}

func TestAFullDiskDropsTheOldestMedia(t *testing.T) {
	t.Parallel()
	const disk = 60
	c := newMediaCache(t.TempDir())
	t.Cleanup(c.close)
	open := func(key string, size int64) error {
		f, err := c.fetch(t.Context(), key, func(context.Context) error {
			if c.used+size > disk {
				return &os.PathError{Op: "write", Path: "part", Err: syscall.ENOSPC}
			}
			return c.save(key, strings.NewReader(strings.Repeat("x", int(size))), disk)
		})
		if err == nil {
			err = f.Close()
		}
		return err
	}
	for i := range 20 {
		if err := open("image "+strconv.Itoa(i), 10); err != nil {
			t.Fatalf("image %d: %v", i, err)
		}
	}
	if n := c.order.Len(); n < 3 || c.items["image 19"] == nil || c.items["image 18"] == nil || c.items["image 0"] != nil {
		t.Errorf("%d images left: %v", n, c.items)
	}
	if err := open("video", 55); err != nil || c.used != 55 {
		t.Errorf("a video that needs the whole disk: %v, %d bytes held", err, c.used)
	}
	if err := open("too long", disk+1); !errors.Is(err, syscall.ENOSPC) || c.used != 0 {
		t.Errorf("a video larger than the disk: %v, %d bytes held", err, c.used)
	}
}

func zipOf(t *testing.T, names []string, body func(string) []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTheContainerOfANestedReportIsFetchedOnce(t *testing.T) {
	t.Parallel()
	var names []string
	for i := range 4 * mediaSlots {
		names = append(names, "resources/"+string(rune('a'+i))+".png")
	}
	blob := zipOf(t, names, func(name string) []byte { return []byte("content of " + name) })
	src := &source{hold: make(chan struct{}), archive: zipOf(t, []string{"report-1.zip"}, func(string) []byte { return blob })}
	c := newMediaCache(t.TempDir())
	t.Cleanup(c.close)
	var started, done sync.WaitGroup
	for _, name := range names {
		started.Add(1)
		done.Go(func() {
			started.Done()
			f, err := c.open(t.Context(), src, "o/r", model.E2EMedia{Kind: model.E2EMediaImage, Loc: model.E2EMediaLoc{ArtifactID: 9, Entry: "report-1.zip", Inner: name}})
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = f.Close() }()
			if got, err := io.ReadAll(f); err != nil || string(got) != "content of "+name {
				t.Errorf("%s = %q, %v", name, got, err)
			}
		})
	}
	started.Wait()
	time.Sleep(20 * time.Millisecond)
	close(src.hold)
	done.Wait()
	if n := src.opened.Load(); n != 1 {
		t.Errorf("the container was fetched %d times", n)
	}
	if len(c.slots) != 0 {
		t.Errorf("%d slots were never given back", len(c.slots))
	}
}

func TestOnlyTheNewestRecordsStayInMemory(t *testing.T) {
	t.Parallel()
	now := time.Now()
	r := newRecent(func() time.Time { return now })
	big := func(steps int) *model.E2ERecord {
		rec, _ := oneTest()(run(model.StatusCompleted, now))
		rec.Runs[0].Tests[0].Attempts = []model.E2EAttempt{{Steps: make([]model.E2EStep, steps)}}
		return &rec
	}
	r.budget = 3 * e2ereport.Weight(*big(1000))
	held := func() (out string) {
		for _, key := range []string{"a", "b", "c", "d", "huge"} {
			if _, ok := r.get(t.Context(), key, ""); ok {
				out += key + " "
			}
		}
		return out
	}
	for _, step := range []struct {
		key   string
		steps int
		want  string
	}{{"a", 1000, "a "}, {"b", 1000, "a b "}, {"a", 1000, "a b "}, {"c", 1000, "a b c "}, {"d", 1000, "a c d "}, {"huge", 9000, "huge "}} {
		if r.put(step.key, "", big(step.steps), time.Minute, trail.Made{}); held() != step.want {
			t.Errorf("after %s: %q, want %q", step.key, held(), step.want)
		}
	}
	if now = now.Add(time.Minute); held() != "" || len(r.items) != 0 {
		t.Errorf("%d expired records stay in memory", len(r.items))
	}
	for i := range 2 * recentRuns {
		r.put(strconv.Itoa(i), "", nil, time.Minute, trail.Made{})
	}
	if len(r.items) != recentRuns {
		t.Errorf("%d entries", len(r.items))
	}
}

func TestAStoredRunIsNotHeldInMemory(t *testing.T) {
	t.Parallel()
	for name, notes := range map[string][]model.CoverageNote{"read": nil, "partly read": {{Reason: model.SkipFailed}}} {
		s, _ := setup(t, &source{rec: oneTest(notes...)}, nil)
		r := run(model.StatusCompleted, time.Now())
		if rep, err := s.Report(t.Context(), r); err != nil || len(rep.Runs) != 1 || len(rep.Runs[0].Tests) != 1 {
			t.Errorf("%s: %+v, %v", name, rep, err)
		}
		if rec, _ := s.recent.get(t.Context(), keyOf(r.RunRef), ""); rec != nil {
			t.Errorf("%s: the whole record stays in memory", name)
		}
	}
}
