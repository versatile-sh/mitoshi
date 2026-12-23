package report

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func unevenRun() model.RunView {
	start := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	at := func(s int) *time.Time {
		t := start.Add(time.Duration(s) * time.Second)
		return &t
	}
	part := func(id int64, name string, starts, ends int) model.Job {
		group, index := model.PartOf(name)
		return model.Job{
			ID: id, Name: name, Group: group, Index: index, OS: "linux", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
			CreatedAt: start, StartedAt: at(starts), CompletedAt: at(ends),
			Steps: []model.Step{{Number: 1, Name: "Run the tests", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: at(starts), CompletedAt: at(ends)}},
		}
	}
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "acme/shop", ID: 7, Attempt: 1}, Workflow: "ci", URL: "https://github.com/acme/shop/actions/runs/7",
		Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: start, ObservedAt: *at(700), CompletedAt: at(700), UpdatedAt: *at(700),
		Jobs: []model.Job{part(1, "unit (1)", 5, 205), part(2, "unit (2)", 5, 700), part(3, "docs", 200, 260)},
	}
	return model.RunView{Run: run, Analysis: detect.Analyze(model.Input{Run: run, Now: *at(700)}, detect.All())}
}

func onSlack(t *testing.T, v model.RunView) string {
	t.Helper()
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		got <- body.Text
	}))
	t.Cleanup(srv.Close)
	n, err := notify.New(t.Context(), []notify.Spec{{Type: notify.TypeSlack, URLEnv: "HOOK", On: []string{"finding:low"}}}, notify.Options{Now: func() time.Time { return *v.Run.CompletedAt }, Getenv: func(string) string { return srv.URL }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	n.Observe(v)
	select {
	case text := <-got:
		return text
	case <-time.After(5 * time.Second):
		t.Fatal("no message within 5 s")
		return ""
	}
}

func TestAFindingReadsTheSameEverywhere(t *testing.T) {
	v := unevenRun()
	page, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	surfaces := map[string]string{
		"the page":                 string(page),
		"mitoshi analyze":          text(v, nil, cli.Screen{Width: 400}),
		"the pull request comment": markdown(v, nil),
		"the Slack message":        onSlack(t, v),
	}
	seen := 0
	for _, f := range v.Analysis.Findings {
		if model.SeverityRank(f.Severity) <= model.SeverityRank(model.SeverityInfo) {
			continue
		}
		seen++
		for name, whole := range surfaces {
			whole = strings.Join(strings.Fields(whole), " ")
			for _, said := range []string{f.Title, f.Happened} {
				if said == "" || !strings.Contains(whole, said) {
					t.Errorf("%s: %s does not say %q", f.Detector, name, said)
				}
			}
			if name != "the Slack message" && !strings.Contains(whole, f.Action.Text) {
				t.Errorf("%s: %s does not say what to do, %q", f.Detector, name, f.Action.Text)
			}
		}
	}
	if seen < 2 {
		t.Errorf("only %d findings were compared: %+v", seen, v.Analysis.Findings)
	}
}
