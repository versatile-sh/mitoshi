package store

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func uiRecord(repo string, id int64, name string) model.UIRecord {
	at := base.Add(time.Duration(id) * time.Hour).UTC()
	return model.UIRecord{
		Ref: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1},
		Summary: model.UIRunSummary{
			Repo: repo, RunID: id, RunAttempt: 1, RunNumber: int(id), Workflow: "E2E", Branch: "main", SHA: "sha-" + name, RefClass: model.RefDefault, At: at,
			Total: &model.UICount{Controls: 2, Used: 1}, Views: []model.UIViewCount{{View: "/cart", UICount: model.UICount{Controls: 2, Used: 1}}},
			Problems: map[string]int{model.A11yCritical: 1}, Rules: []model.A11yRuleCount{{ID: "label", Tool: "axe", Problems: 1, Views: 1}},
		},
		Report: model.UIReport{
			Coverage: &model.UICoverage{
				Tools: []string{"playwright"}, Screens: []model.UISize{{1280, 720}}, Tests: []model.UITest{{ID: "t1", Tool: "playwright", TitlePath: []string{"pays"}}},
				Views: []model.UIView{{
					View: "/cart", Screens: []model.UIScreen{{Page: model.UISize{1280, 2000}}}, Tests: []int{0}, Shared: []model.UIShared{{Control: 0, Places: []model.UIPlace{{Box: model.UIBox{1, 2, 3, 4}}}}},
					Controls: []model.UIControl{{ID: "c1", Role: "button", Name: name + " <&>\u2028", Count: 1, Places: []model.UIPlace{{Box: model.UIBox{1, 2, 3, 4}}}, Tests: []int{0}}},
				}},
				Shared: []model.UIControl{{ID: "s1", Role: "link", Name: "Home", In: "banner", Count: 1, Places: []model.UIPlace{}, Tests: []int{}}}, Unopened: []model.UIUnopened{{View: "/help", From: []string{"/cart"}}}, Shards: &model.E2EShards{Total: 2, Reported: []int{1}, Missing: []int{2}},
			},
			Notes: []model.CoverageNote{{Reason: model.SkipExpired, Artifact: "old", Count: 1}}, Sources: []string{"ui"}, Failed: 3,
		},
	}
}

func TestInterfaceReportsRoundTrip(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, us, repo := context.Background(), st.(model.UIStore), freshOwner()+"/App"
		one, two := uiRecord(repo, 1, "old"), uiRecord(repo, 2, "two")
		must(t, us.PutUI(ctx, one))
		must(t, us.PutUI(ctx, two))
		one = uiRecord(repo, 1, "new")
		must(t, us.PutUI(ctx, one))
		got, ok, err := us.UIRun(ctx, one.Ref)
		must(t, err)
		if !ok || !reflect.DeepEqual(got, one.Report) {
			t.Errorf("report = %+v\nwant     %+v", got, one.Report)
		}
		if _, ok, err := us.UIRun(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 77, Attempt: 1}); ok || err != nil {
			t.Errorf("unknown run: %v %v", ok, err)
		}
		runs, more, err := us.UIRuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		if want := []model.UIRunSummary{two.Summary, one.Summary}; more || !reflect.DeepEqual(runs, want) {
			t.Errorf("runs = %+v, more %v\nwant   %+v", runs, more, want)
		}
	})
}

func TestInterfaceReportsKeepToTheirWindow(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, us, repo := context.Background(), st.(model.UIStore), freshOwner()+"/app"
		for id := range int64(5) {
			rec := uiRecord(repo, id+1, "x")
			if id == 4 {
				rec.Summary.Workflow, rec.Summary.Branch, rec.Summary.RefClass = "Nightly", "topic", model.RefPR
			}
			must(t, us.PutUI(ctx, rec))
		}
		must(t, us.PutUI(ctx, uiRecord(freshOwner()+"/app", 9, "foreign")))
		hour := func(n int) time.Time { return base.Add(time.Duration(n) * time.Hour) }
		for name, tc := range map[string]struct {
			w    model.E2EWindow
			want []int64
			more bool
		}{
			"the newest":        {model.E2EWindow{Runs: 2}, []int64{5, 4}, true},
			"a range of time":   {model.E2EWindow{Since: hour(2), Until: hour(4)}, []int64{3, 2}, false},
			"a workflow":        {model.E2EWindow{Workflow: "nightly"}, []int64{5}, false},
			"a kind of branch":  {model.E2EWindow{RefClass: model.RefDefault}, []int64{4, 3, 2, 1}, false},
			"a branch":          {model.E2EWindow{Branch: "topic"}, []int64{5}, false},
			"a commit, nothing": {model.E2EWindow{SHA: "nope"}, nil, false},
		} {
			runs, more, err := us.UIRuns(ctx, strings.ToUpper(repo), tc.w)
			must(t, err)
			var ids []int64
			for _, r := range runs {
				ids = append(ids, r.RunID)
			}
			if !reflect.DeepEqual(ids, tc.want) || more != tc.more {
				t.Errorf("%s: %v, more %v; want %v, %v", name, ids, more, tc.want, tc.more)
			}
		}
		n, err := us.PruneUI(ctx, hour(3))
		must(t, err)
		if _, postgres := st.(*postgres); n != 2 && !postgres {
			t.Errorf("pruned %d runs, want 2", n)
		}
		runs, _, err := us.UIRuns(ctx, repo, model.E2EWindow{})
		must(t, err)
		if len(runs) != 3 {
			t.Errorf("%d runs are left, want 3", len(runs))
		}
	})
}

func TestInterfaceReportsNeedAValidRun(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, us := context.Background(), st.(model.UIStore)
		for _, repo := range []string{"", "no-owner", "../etc/passwd", "a/../../b"} {
			rec := uiRecord(repo, 1, "x")
			if err := us.PutUI(ctx, rec); err == nil {
				t.Errorf("%q was stored", repo)
			}
			if _, _, err := us.UIRun(ctx, rec.Ref); err == nil {
				t.Errorf("%q was read", repo)
			}
			if _, _, err := us.UIRuns(ctx, repo, model.E2EWindow{}); err == nil {
				t.Errorf("%q was listed", repo)
			}
		}
	})
}

func TestAReportAboutTheInterfaceHasALimit(t *testing.T) {
	st := mustOpen(t, "memory").(model.UIStore)
	rec := uiRecord(freshOwner()+"/app", 1, "x")
	var noise strings.Builder
	for i := uint32(1); noise.Len() < 3*maxUIReport; i = i*1664525 + 1013904223 {
		noise.WriteByte(byte(33 + (i>>16)%90))
	}
	rec.Report.Sources = []string{noise.String()}
	if err := st.PutUI(context.Background(), rec); !errors.Is(err, errUITooLarge) {
		t.Errorf("a report over the limit: %v", err)
	}
}

func TestEraseRemovesInterfaceReports(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, us, er := context.Background(), st.(model.UIStore), st.(Eraser)
		tenant, foreign := freshOwner(), freshOwner()
		a, b, f := uiRecord(tenant+"/a", 1, "x"), uiRecord(tenant+"/b", 1, "x"), uiRecord(foreign+"/a", 1, "x")
		for _, rec := range []model.UIRecord{a, b, f} {
			must(t, us.PutUI(ctx, rec))
		}
		has := func(rec model.UIRecord) bool {
			_, ok, err := us.UIRun(ctx, rec.Ref)
			must(t, err)
			return ok
		}
		_, err := er.EraseRepo(ctx, a.Ref.Repo, true)
		must(t, err)
		if !has(a) {
			t.Error("a dry run removed a report")
		}
		_, err = er.EraseRepo(ctx, a.Ref.Repo, false)
		must(t, err)
		if has(a) || !has(b) || !has(f) {
			t.Errorf("after erasing one repository: a %v, b %v, foreign %v", has(a), has(b), has(f))
		}
		_, err = er.EraseTenant(ctx, tenant, false)
		must(t, err)
		if has(b) || !has(f) {
			t.Errorf("after erasing the tenant: b %v, foreign %v", has(b), has(f))
		}
	})
}

func TestSweepPrunesInterfaceReportsWithTheBrowserTests(t *testing.T) {
	st := mustOpen(t, "memory")
	ctx, us, repo := context.Background(), st.(model.UIStore), freshOwner()+"/app"
	must(t, us.PutUI(ctx, uiRecord(repo, 1, "x")))
	got, err := Retention{E2E: time.Hour}.Sweep(ctx, st, base.Add(10*time.Hour))
	must(t, err)
	if _, ok, _ := us.UIRun(ctx, uiRecord(repo, 1, "x").Ref); ok || got.E2E != 1 {
		t.Errorf("swept %+v and the report is there: %v", got, ok)
	}
}
