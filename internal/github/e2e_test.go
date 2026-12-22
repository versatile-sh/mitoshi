package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const e2eJSON = `{"config":{"rootDir":"/w","version":"1.66.1","shard":{"current":%d,"total":2}},"suites":[{"title":"a.spec.ts","file":"a.spec.ts","specs":[
{"title":"adds %d","tests":[{"expectedStatus":"passed","projectName":"chromium","results":[
{"status":"failed","retry":0,"errors":[{"message":"boom"}],"attachments":[{"name":"screenshot","contentType":"image/png","path":"/w/test-results/a/test-failed-1.png"}]},
{"status":"passed","retry":1,"errors":[],"attachments":[]}]}]}]}],"errors":[],"stats":{"startTime":"2026-12-20T10:00:00.000Z","duration":1000}}`

type artifactServer struct {
	*httptest.Server
	api, storage, leaked atomic.Int32
	expire               atomic.Bool
}

func serveArtifacts(t *testing.T, list string, bodies map[string][]byte, ranges bool) *artifactServer {
	t.Helper()
	s := &artifactServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/artifacts"):
			_, _ = io.WriteString(w, list)
		case strings.HasSuffix(r.URL.Path, "/zip"):
			n := s.api.Add(1)
			parts := strings.Split(r.URL.Path, "/")
			http.Redirect(w, r, fmt.Sprintf("http://%s/storage/%s?sig=secret%d", r.Host, parts[len(parts)-2], n), http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/storage/"):
			s.storage.Add(1)
			if r.Header.Get("Range") != "" && r.Header.Get("Authorization") != "" {
				s.leaked.Add(1)
			}
			if s.expire.CompareAndSwap(true, false) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			body := bodies[strings.TrimPrefix(r.URL.Path, "/storage/")]
			if !ranges {
				_, _ = w.Write(body)
				return
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestE2EReportMergesShardsOfOneAttempt(t *testing.T) {
	t.Parallel()
	old, now := "2026-12-20T09:00:00Z", "2026-12-20T10:05:00Z"
	list := fmt.Sprintf(`{"total_count":5,"artifacts":[
		{"id":1,"name":"playwright-1","size_in_bytes":900,"created_at":%q},
		{"id":2,"name":"playwright-2","size_in_bytes":900,"created_at":%q},
		{"id":3,"name":"playwright-2","size_in_bytes":900,"created_at":%q},
		{"id":4,"name":"playwright-huge","size_in_bytes":9999999999,"created_at":%q},
		{"id":5,"name":"unrelated","size_in_bytes":900,"created_at":%q}]}`, now, old, now, now, now)
	srv := serveArtifacts(t, list, map[string][]byte{
		"1": zipOf(t, map[string]string{"r.json": fmt.Sprintf(e2eJSON, 1, 1), "test-results/a/test-failed-1.png": "png"}),
		"3": zipOf(t, map[string]string{"r.json": fmt.Sprintf(e2eJSON, 2, 2)}),
	}, true)
	c := NewClient("tok", srv.URL)
	c.SetCache(&memCache{m: map[string]model.CacheEntry{}})
	d := NewDiagSource(nopSource{}, c, nil)
	start := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 2}, StartedAt: &start}
	var fresh model.E2ERecord
	for pass := range 2 {
		got, err := d.E2EReport(context.Background(), run, []string{"*playwright*"})
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			fresh = got
		} else if !reflect.DeepEqual(got, fresh) {
			t.Errorf("a cached artifact gives another record: %+v, want %+v", got, fresh)
		}
		if len(got.Runs) != 1 || got.Runs[0].Run.Totals.Tests != 2 || *got.Runs[0].Run.Totals.Flaky != 2 || len(got.Runs[0].Run.Shards.Missing) != 0 {
			t.Fatalf("pass %d: runs = %+v", pass, got.Runs)
		}
		if want := []model.CoverageNote{{Reason: model.SkipTooLarge, Artifact: "playwright-huge", Count: 1}}; !reflect.DeepEqual(got.Coverage, want) {
			t.Errorf("coverage = %+v, want %+v", got.Coverage, want)
		}
		if m := got.Runs[0].Tests[0].Attempts[0].Media[0]; !m.Available || m.Loc.ArtifactID != 1 || m.Loc.Entry != "test-results/a/test-failed-1.png" {
			t.Errorf("media = %+v", m)
		}
	}
	if n := srv.api.Load(); n != 2 {
		t.Errorf("%d downloads, a cached artifact must not be read again", n)
	}
	tests, err := d.RunTests(context.Background(), "o/r", 7, []string{"*playwright*"})
	if err != nil || len(tests.Cases) != 2 || len(tests.Skipped) != 2 {
		t.Fatalf("cases = %+v, %v", tests.Cases, err)
	}
	if !tests.Cases[0].Flaky || tests.Cases[0].Project != "chromium" {
		t.Errorf("case = %+v", tests.Cases[0])
	}
}

func TestE2EReportReadsTheTestsOfEveryStackOfARun(t *testing.T) {
	t.Parallel()
	fixture := func(name string) string {
		data, err := os.ReadFile("../e2ereport/testdata/units/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	created := "2026-12-20T10:05:00Z"
	list := fmt.Sprintf(`{"total_count":4,"artifacts":[
		{"id":1,"name":"test-results-go","size_in_bytes":900,"created_at":%q},
		{"id":2,"name":"junit-go","size_in_bytes":900,"created_at":%q},
		{"id":3,"name":"junit-pytest","size_in_bytes":900,"created_at":%q},
		{"id":4,"name":"test.jsonl","size_in_bytes":900,"created_at":%q}]}`, created, created, created, created)
	srv := serveArtifacts(t, list, map[string][]byte{
		"1": zipOf(t, map[string]string{"test.json": fixture("go/test.jsonl")}),
		"2": zipOf(t, map[string]string{"junit.xml": fixture("go/junit.xml")}),
		"3": zipOf(t, map[string]string{"junit.xml": fixture("pytest-failing/0/junit.xml")}),
		"4": []byte(fixture("go/test.jsonl")),
	}, true)
	c := NewClient("tok", srv.URL)
	c.SetCache(&memCache{m: map[string]model.CacheEntry{}})
	d := NewDiagSource(nopSource{}, c, nil)
	start, globs := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), []string{"*junit*", "*test-results*", "test.jsonl"}
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}, StartedAt: &start}
	var fresh model.E2ERecord
	for pass := range 2 {
		got, err := d.E2EReport(context.Background(), run, globs)
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			fresh = got
		} else if !reflect.DeepEqual(got, fresh) {
			t.Error("a cached artifact gives another record")
		}
	}
	if len(fresh.Runs) != 2 || len(fresh.Coverage) != 0 {
		t.Fatalf("%d tools, coverage %+v", len(fresh.Runs), fresh.Coverage)
	}
	golang, py := fresh.Runs[0].Run, fresh.Runs[1].Run
	if golang.Framework != model.StackGo || golang.Source != model.E2ESourceGoJSON || golang.Totals.Tests != 14 || golang.Totals.Failed != 4 {
		t.Errorf("Go = %s from %s, %+v", golang.Framework, golang.Source, golang.Totals)
	}
	if py.Framework != model.StackPytest || py.Totals.Failed == 0 || py.Totals.Flaky != nil {
		t.Errorf("pytest = %s, %+v", py.Framework, py.Totals)
	}
	if n := srv.api.Load(); n != 4 {
		t.Errorf("%d downloads of 4 artifacts", n)
	}
	tests, err := d.RunTests(context.Background(), "o/r", 7, globs)
	if err != nil || len(tests.Cases) == 0 || srv.api.Load() != 4 {
		t.Errorf("the rankings have %d tests, err %v, %d downloads", len(tests.Cases), err, srv.api.Load())
	}
}

func TestE2EReportNamesTheArtifactsOfARunThatHasNoneItReads(t *testing.T) {
	t.Parallel()
	old, now := "2026-12-20T09:00:00Z", "2026-12-20T10:05:00Z"
	srv := serveArtifacts(t, fmt.Sprintf(`{"total_count":5,"artifacts":[
		{"id":1,"name":"plan","size_in_bytes":9,"created_at":%q},
		{"id":2,"name":"e2e-results-1","size_in_bytes":9,"created_at":%q},
		{"id":3,"name":"first-attempt","size_in_bytes":9,"created_at":%q},
		{"id":4,"name":"mitoshi-samples-test-1","size_in_bytes":9,"created_at":%q},
		{"id":5,"name":"dist","size_in_bytes":9,"expired":true,"created_at":%q}]}`, now, now, old, now, now), nil, true)
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	start := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	done := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 2}, Status: model.StatusCompleted, StartedAt: &start}
	live := done
	live.Status = model.StatusInProgress
	globs := []string{"*playwright*", "*cypress*"}
	for name, tc := range map[string]struct {
		run   model.Run
		globs []string
		want  []model.CoverageNote
	}{
		"no name is read":  {done, globs, []model.CoverageNote{{Reason: model.SkipOtherNames, Count: 4, Names: []string{"e2e-results-1", "dist", "first-attempt", "plan"}, Patterns: globs}}},
		"the run goes on":  {live, globs, []model.CoverageNote{}},
		"one name is read": {done, []string{"dist"}, []model.CoverageNote{{Reason: model.SkipExpired, Artifact: "dist", Count: 1}}},
	} {
		got, err := d.E2EReport(context.Background(), tc.run, tc.globs)
		if err != nil || !reflect.DeepEqual(got.Coverage, tc.want) {
			t.Errorf("%s: coverage = %+v, %v, want %+v", name, got.Coverage, err, tc.want)
		}
	}
	many := make([]wireRunArtifact, 25)
	for i := range many {
		many[i].Name = fmt.Sprintf("shard-%d", i)
	}
	if got := otherNames(done, many, globs); len(got) != 1 || got[0].Count != 25 || len(got[0].Names) != maxOtherNames {
		t.Errorf("a long list: %+v", got)
	}
}

func TestTheWholeServerReadsAFewArtifactsAtATime(t *testing.T) {
	const runs, shards = 5, 7
	var reading, most atomic.Int32
	reports := map[string][]byte{}
	for i := range shards {
		reports[strconv.Itoa(i)] = zipOf(t, map[string]string{"r.json": fmt.Sprintf(e2eJSON, 1, i)})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/zip") {
			n := reading.Add(1)
			defer reading.Add(-1)
			for old := most.Load(); n > old && !most.CompareAndSwap(old, n); old = most.Load() {
			}
			time.Sleep(5 * time.Millisecond)
			id := strings.TrimSuffix(r.URL.Path, "/zip")
			_, _ = w.Write(reports[id[len(id)-1:]])
			return
		}
		run := strings.Split(strings.TrimPrefix(r.URL.Path, "/repos/o/r/actions/runs/"), "/")[0]
		var list []string
		for i := range shards {
			list = append(list, fmt.Sprintf(`{"id":%s%d,"name":"playwright-%d","size_in_bytes":900}`, run, i, i))
		}
		_, _ = fmt.Fprintf(w, `{"total_count":%d,"artifacts":[%s]}`, shards, strings.Join(list, ","))
	}))
	t.Cleanup(srv.Close)
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	got := make([]model.E2ERecord, runs)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			var err error
			if got[i], err = d.E2EReport(t.Context(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: int64(i + 1), Attempt: 1}}, []string{"playwright-*"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for i, rec := range got {
		if len(rec.Runs) != 1 || len(rec.Runs[0].Tests) != shards {
			t.Errorf("run %d = %+v, notes %+v", i+1, rec.Runs, rec.Coverage)
		}
	}
	if n := most.Load(); n > e2eReaders || n < 2 {
		t.Errorf("%d artifacts were read at the same time", n)
	}
	if len(e2eSlots)+len(e2eSeats) != 0 || e2eWaiting.Load() != 0 {
		t.Errorf("%d slots, %d seats and %d bytes were never given back", len(e2eSlots), len(e2eSeats), e2eWaiting.Load())
	}
}

func openAll(t *testing.T, srv *artifactServer, size int) ([]byte, error) {
	t.Helper()
	f, err := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil).OpenArtifact(context.Background(), "o/r", 1, int64(size))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.NewSectionReader(f, 0, f.Size()))
}

func TestOpenArtifactReadsRangesAndFallsBackToOneDownload(t *testing.T) {
	t.Parallel()
	body := bytes.Repeat([]byte("0123456789abcdef"), 60000)
	for name, ranges := range map[string]bool{"ranges": true, "no ranges": false} {
		srv := serveArtifacts(t, "", map[string][]byte{"1": body}, ranges)
		got, err := openAll(t, srv, len(body))
		if err != nil || !bytes.Equal(got, body) {
			t.Fatalf("%s: %d bytes, %v", name, len(got), err)
		}
		if srv.leaked.Load() != 0 {
			t.Errorf("%s: the token was sent to the storage", name)
		}
		if srv.api.Load() != 1 {
			t.Errorf("%s: %d API calls for one artifact", name, srv.api.Load())
		}
	}
}

func TestOpenArtifactRenewsAnExpiredURLOnce(t *testing.T) {
	t.Parallel()
	srv := serveArtifacts(t, "", map[string][]byte{"1": []byte("hello")}, true)
	srv.expire.Store(true)
	if got, err := openAll(t, srv, 5); err != nil || string(got) != "hello" || srv.api.Load() != 2 {
		t.Fatalf("got %q, %v after %d API calls", got, err, srv.api.Load())
	}
}

func TestOpenArtifactRefusesUnsafeStorage(t *testing.T) {
	t.Parallel()
	for _, loc := range []string{"http://storage.example.com/x?sig=secret", "https://user:pw@storage.example.com/x", "/relative", "file:///etc/passwd"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", loc)
			w.WriteHeader(http.StatusFound)
		}))
		_, err := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil).OpenArtifact(context.Background(), "o/r", 1, 10)
		srv.Close()
		if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "example") {
			t.Errorf("%s: err = %v", loc, err)
		}
	}
	for addr, ok := range map[string]bool{
		"140.82.112.3:443": true, "10.0.0.1:443": false, "127.0.0.1:443": false, "169.254.169.254:80": false,
		"[::1]:443": false, "[::ffff:10.0.0.1]:443": false, "100.64.0.1:443": false, "[fd00::1]:443": false,
	} {
		if err := refusePrivate("tcp", addr, nil); (err == nil) != ok {
			t.Errorf("%s: err = %v", addr, err)
		}
	}
	d := NewDiagSource(nopSource{}, NewClient("tok", "http://127.0.0.1:1"), nil)
	if _, err := d.OpenArtifact(context.Background(), "o/r", 1, MaxE2EArtifact+1); !errors.Is(err, zipfetch.ErrTooLarge) {
		t.Errorf("err = %v", err)
	}
}

func TestCachedArtifactKeysCanBeErasedByRepository(t *testing.T) {
	t.Parallel()
	d := NewDiagSource(NewSource(NewClient("t", "")), NewClient("t", ""), nil)
	if got := d.testsKey("Acme/web", 9); got != "https://api.github.com/Acme/web#9" {
		t.Errorf("key = %q; erasure finds a repository by /owner/name", got)
	}
}
