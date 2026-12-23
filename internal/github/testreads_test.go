package github

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type slowUploads struct {
	list   string
	bodies map[string][]byte

	mu    sync.Mutex
	open  int
	most  int
	asked []string
}

func (s *slowUploads) RoundTrip(req *http.Request) (*http.Response, error) {
	reply := func(status int, body []byte) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req}
	}
	dir, last := path.Split(req.URL.Path)
	if last != "zip" {
		return reply(http.StatusOK, []byte(s.list)), nil
	}
	id := path.Base(dir)
	s.mu.Lock()
	s.asked = append(s.asked, id)
	s.open++
	s.most = max(s.most, s.open)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.open--
	}()
	select {
	case <-time.After(time.Second):
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
	if body, ok := s.bodies[id]; ok {
		return reply(http.StatusOK, body), nil
	}
	return reply(http.StatusGone, []byte(`{"message":"Artifact has expired"}`)), nil
}

func uploadsOfJobs(t *testing.T, n int, gone string, sizes ...int) *slowUploads {
	t.Helper()
	s := &slowUploads{bodies: map[string][]byte{}}
	var list []string
	for i := range n {
		id, name := fmt.Sprint(i+1), fmt.Sprintf("junit-%d", i+1)
		if i%2 == 1 {
			name = fmt.Sprintf("mitoshi-samples-test-%d", i+1)
		}
		if id != gone {
			s.bodies[id] = zipOf(t, map[string]string{
				"mitoshi-samples.ndjson": fmt.Sprintf(`{"job_id":%d,"seq":0}`+"\n", 100+i),
				"report.xml":             fmt.Sprintf(`<testsuite name="suite-%[1]d"><testcase name="case-%[1]d" time="1"/></testsuite>`, i+1),
			})
		}
		size := 900
		if i < len(sizes) {
			size = sizes[i]
		}
		list = append(list, fmt.Sprintf(`{"id":%s,"name":%q,"size_in_bytes":%d}`, id, name, size))
	}
	s.list = fmt.Sprintf(`{"total_count":%d,"artifacts":[%s]}`, n, strings.Join(list, ","))
	return s
}

func (s *slowUploads) source() *DiagSource {
	c := NewClient("t", "https://github.test")
	c.hc.Transport = s
	d := NewDiagSource(nopSource{}, c, nil)
	d.slots = make(chan struct{}, testReaders)
	return d
}

func TestTheArtifactsOfARunAreReadTwoAtATimeInTheirOrder(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := uploadsOfJobs(t, 5, "3")
		start := time.Now()
		got, err := s.source().RunTests(t.Context(), "o/r", 7, []string{"junit-*"})
		if err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); s.most != testsAtOnce || took != 3*time.Second {
			t.Errorf("%d artifacts were open at once and all took %v, want %d and 3 s for five of a second", s.most, took, testsAtOnce)
		}
		var names []string
		for _, c := range got.Cases {
			names = append(names, c.Artifact+" "+c.Name)
		}
		if want := []string{"junit-1 case-1", "mitoshi-samples-test-2 case-2", "mitoshi-samples-test-4 case-4", "junit-5 case-5"}; !slices.Equal(names, want) {
			t.Errorf("the tests are %q, want %q", names, want)
		}
		if want := []model.CoverageNote{{Reason: model.SkipExpired, Artifact: "junit-3", Count: 1}}; !reflect.DeepEqual(got.Skipped, want) {
			t.Errorf("left out: %+v, want %+v", got.Skipped, want)
		}
	})
}

func TestLargeArtifactsAreReadOneAfterTheOther(t *testing.T) {
	t.Parallel()
	const half = maxTestsAtOnce / 2
	for name, tc := range map[string]struct {
		sizes []int
		most  int
		takes time.Duration
	}{
		"two that fit together":           {[]int{half, half, half, half}, 2, 2 * time.Second},
		"two that are too large together": {[]int{half, half + 1, half, half + 1}, 1, 4 * time.Second},
		"a large one between small ones":  {[]int{900, maxTestsAtOnce, 900, 900}, 2, 3 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				s := uploadsOfJobs(t, len(tc.sizes), "", tc.sizes...)
				start := time.Now()
				got, err := s.source().RunTests(t.Context(), "o/r", 7, []string{"junit-*"})
				if took := time.Since(start); err != nil || got.Artifacts != len(tc.sizes) || s.most != tc.most || took != tc.takes {
					t.Errorf("%d artifacts, %d open at once, in %v, err %v, want %d open and %v", got.Artifacts, s.most, took, err, tc.most, tc.takes)
				}
			})
		})
	}
}

func TestAnArtifactThatIsNotReadHoldsNothingBack(t *testing.T) {
	t.Parallel()
	for name, other := range map[string]string{
		"no tests in it": `{"id":90,"name":"binaries","size_in_bytes":90000000}`,
		"expired":        `{"id":90,"name":"junit-90","size_in_bytes":9000000,"expired":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				s := uploadsOfJobs(t, 2, "")
				s.list = strings.Replace(s.list, "},{", "},"+other+",{", 1)
				start := time.Now()
				got, err := s.source().RunTests(t.Context(), "o/r", 7, []string{"junit-*"})
				if took := time.Since(start); err != nil || got.Artifacts != 2 || took != time.Second || !strings.Contains(s.list, other) {
					t.Errorf("%d artifacts in %v, err %v, want 2 in a second", got.Artifacts, took, err)
				}
			})
		})
	}
}

func TestTheLimitOfArtifactsCountsInTheOrderOfTheList(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := uploadsOfJobs(t, maxArtifactReads+3, "")
		got, err := s.source().RunTests(t.Context(), "o/r", 7, []string{"junit-*"})
		if err != nil || len(s.asked) != maxArtifactReads || got.Artifacts != maxArtifactReads {
			t.Fatalf("%d downloads for %d artifacts, err %v, want %d", len(s.asked), got.Artifacts, err, maxArtifactReads)
		}
		if want := []model.CoverageNote{
			{Reason: model.SkipTooManyArtifacts, Artifact: "junit-9", Count: 1}, {Reason: model.SkipTooManyArtifacts, Artifact: "junit-11", Count: 1},
		}; !reflect.DeepEqual(got.Skipped, want) {
			t.Errorf("left out: %+v, want %+v", got.Skipped, want)
		}
	})
}

func TestAStoppedReadOfArtifactsLeavesNothingOpen(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := uploadsOfJobs(t, 6, "")
		ctx, stop := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		defer stop()
		if _, err := s.source().RunTests(ctx, "o/r", 7, []string{"junit-*"}); err == nil {
			t.Error("a read that was stopped answers without an error")
		}
		if s.open != 0 || len(s.asked) != 4 {
			t.Errorf("%d artifacts are still open and %d were asked for, want none and 4", s.open, len(s.asked))
		}
	})
}

func TestArtifactsAreParsedOneAtATime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		parsing, slots := make(chan struct{}, 1), make(chan struct{}, testReaders)
		read := func() *testRead { return &testRead{slot: turn{slots: slots}, parse: turn{slots: parsing}} }
		one, two := read(), read()
		if one.ask(t.Context(), 900) != nil || two.ask(t.Context(), 900) != nil || one.decode(t.Context()) != nil {
			t.Fatal("two small artifacts are not read at once")
		}
		second := make(chan error, 1)
		go func() { second <- two.decode(t.Context()) }()
		synctest.Wait()
		if len(second) != 0 {
			t.Error("two artifacts are parsed at once")
		}
		one.free()
		if err := <-second; err != nil || len(slots) != 1 {
			t.Errorf("err %v, %d slots held, want one", err, len(slots))
		}
		if two.free(); len(slots)+len(parsing) != 0 {
			t.Error("a turn was never given back")
		}
	})
}
