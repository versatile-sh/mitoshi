package github

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	interfaceLine = `{"format":"mitoshi.interface/1","tool":"playwright","spec":"a.spec.ts","project":"chromium","title":["%s"],"view":"/cart","viewport":[1280,720],"size":[1280,900],"elements":[{"role":"button","name":"Pay","box":[1,2,30,40],"used":%v}]}`
	axeFile       = `{"testEngine":{"name":"axe-core","version":"4.14.0"},"url":"https://shop.example/cart","violations":[{"id":"button-name","impact":"critical","help":"Buttons must have discernible text","nodes":[{"html":"<button>Pay</button>","target":["button"]}]}]}`
)

func TestUIReportJoinsTheArtifactsOfARunAndReadsEachOnce(t *testing.T) {
	t.Parallel()
	now := "2026-12-20T10:05:00Z"
	list := fmt.Sprintf(`{"total_count":7,"artifacts":[
		{"id":1,"name":"playwright-1","size_in_bytes":900,"created_at":%[1]q},
		{"id":2,"name":"mitoshi-interface-2","size_in_bytes":900,"created_at":%[1]q},
		{"id":3,"name":"axe-results","size_in_bytes":900,"created_at":%[1]q},
		{"id":4,"name":"unrelated","size_in_bytes":900,"created_at":%[1]q},
		{"id":5,"name":"playwright-videos","size_in_bytes":900,"expired":true,"created_at":%[1]q},
		{"id":6,"name":"a11y-old","size_in_bytes":900,"expired":true,"created_at":%[1]q},
		{"id":7,"name":"playwright-7","size_in_bytes":900,"expired":true,"created_at":%[1]q}]}`, now)
	srv := serveArtifacts(t, list, map[string][]byte{
		"1": zipOf(t, map[string]string{"r.json": fmt.Sprintf(e2eJSON, 1, 1), "mitoshi-interface/1.jsonl": fmt.Sprintf(interfaceLine, "pays", true)}),
		"2": zipOf(t, map[string]string{"mitoshi-interface/2.jsonl": fmt.Sprintf(interfaceLine, "opens", false)}),
		"3": zipOf(t, map[string]string{"cart.json": axeFile}),
		"4": zipOf(t, map[string]string{"cart.json": axeFile}),
	}, true)
	cache := &memCache{m: map[string]model.CacheEntry{}}
	c := NewClient("tok", srv.URL)
	c.SetCache(cache)
	d := NewDiagSource(nopSource{}, c, nil)
	start := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}, Status: model.StatusCompleted, StartedAt: &start}
	globs := []string{"*playwright*"}
	if _, err := d.E2EReport(context.Background(), run, globs); err != nil {
		t.Fatal(err)
	}
	var fresh model.UIReport
	for pass := range 2 {
		got, err := d.UIReport(context.Background(), run, globs)
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			fresh = got
		} else if !reflect.DeepEqual(got, fresh) {
			t.Errorf("a cached artifact gives another report\n%+v\n%+v", got, fresh)
		}
		if got.Coverage == nil || got.Coverage.Count() != (model.UICount{Controls: 1, Used: 1}) || len(got.Coverage.Tests) != 2 {
			t.Fatalf("coverage = %+v", got.Coverage)
		}
		if got.Access == nil || len(got.Access.Problems) != 1 || got.Access.Problems[0].Control != got.Coverage.Views[0].Controls[0].ID {
			t.Fatalf("accessibility = %+v", got.Access)
		}
		if want := []model.CoverageNote{{Reason: model.SkipExpired, Artifact: "a11y-old", Count: 1}, {Reason: model.SkipExpired, Artifact: "playwright-7", Count: 1}}; !reflect.DeepEqual(got.Notes, want) {
			t.Errorf("notes = %+v, want %+v: an artifact is missed when it says what it holds, or when one like it held something", got.Notes, want)
		}
		if want := []string{"axe-results", "mitoshi-interface-2", "playwright-1"}; !slices.Equal(slices.Sorted(slices.Values(got.Sources)), want) {
			t.Errorf("sources = %v, want %v", got.Sources, want)
		}
	}
	if n := srv.api.Load(); n != 3 {
		t.Errorf("%d downloads for 3 artifacts that two questions share", n)
	}
	for key := range cache.m {
		if e := cache.m[key]; len(e.Body) > maxSavedArtifact {
			t.Errorf("%s takes %d bytes", key, len(e.Body))
		}
	}
}

func TestAnArtifactThatCannotBeReadMayHoldMoreOfTheInterface(t *testing.T) {
	t.Parallel()
	one := func(id int, name string) string {
		return fmt.Sprintf(`{"id":%d,"name":%q,"size_in_bytes":900,"created_at":"2026-12-20T10:05:00Z"}`, id, name)
	}
	lines := zipOf(t, map[string]string{"1.jsonl": fmt.Sprintf(interfaceLine, "pays", true)})
	for _, tc := range []struct {
		name  string
		files map[string][]byte
		notes int
	}{
		{"beside files that were read", map[string][]byte{"1": lines, "2": []byte("no archive")}, 1},
		{"when no other artifact has such files", map[string][]byte{"1": zipOf(t, map[string]string{"a.json": "{}"}), "2": []byte("no archive")}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := serveArtifacts(t, `{"total_count":2,"artifacts":[`+one(1, "playwright")+","+one(2, "playwright-report")+`]}`, tc.files, true)
			d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
			got, err := d.UIReport(context.Background(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}}, []string{"*playwright*"})
			if err != nil || len(got.Notes) != tc.notes || tc.notes > 0 && got.Notes[0].Reason != model.SkipFailed {
				t.Errorf("notes = %+v, %v", got.Notes, err)
			}
		})
	}
}

func TestUIReportOfARunWithoutSuchFilesIsEmpty(t *testing.T) {
	t.Parallel()
	srv := serveArtifacts(t, `{"total_count":1,"artifacts":[{"id":1,"name":"dist","size_in_bytes":9,"created_at":"2026-12-20T10:05:00Z"}]}`, nil, true)
	d := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
	got, err := d.UIReport(context.Background(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}}, []string{"*playwright*"})
	if err != nil || !got.Empty() || len(got.Notes) != 0 || srv.api.Load() != 0 {
		t.Errorf("report = %+v, %v, after %d downloads", got, err, srv.api.Load())
	}
	if _, err := d.UIReport(context.Background(), model.Run{RunRef: model.RunRef{Repo: "o/r/../x", ID: 7}}, nil); err == nil {
		t.Error("a repository that is none was accepted")
	}
}

func TestTheInterfaceFilesTakeAPlaceAmongTheReportsThatAreDecoded(t *testing.T) {
	srv := serveArtifacts(t, `{"total_count":1,"artifacts":[{"id":1,"name":"interface-1","size_in_bytes":900}]}`, map[string][]byte{
		"1": zipOf(t, map[string]string{"mitoshi-interface/1.jsonl": fmt.Sprintf(interfaceLine, "pays", true)}),
	}, true)
	d, done := NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil), make(chan error, 1)
	for range e2eDecoders {
		e2eSeats <- struct{}{}
	}
	go func() {
		rep, err := d.UIReport(t.Context(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}}, nil)
		if err == nil && rep.Empty() {
			err = errors.New("the report is empty")
		}
		done <- err
	}()
	select {
	case err := <-done:
		t.Errorf("it was read while every place was taken, err = %v", err)
		done <- err
	case <-time.After(50 * time.Millisecond):
	}
	for range e2eDecoders {
		<-e2eSeats
	}
	if err := <-done; err != nil || len(e2eSlots)+len(e2eSeats) != 0 {
		t.Errorf("err = %v, %d slots and %d seats held at the end", err, len(e2eSlots), len(e2eSeats))
	}
}
