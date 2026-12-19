package server

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/dto"
)

func TestHostOnlyDropsPathQueryAndUserinfo(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"https://hooks.example.com/services/T0/B0/secret?token=x": "hooks.example.com",
		"https://user:pass@alerts.example.org:8443/a":             "alerts.example.org",
		"not a url \x7f": "",
		"":               "",
	}
	for in, want := range cases {
		if got := dto.HostOnly(in); got != want {
			t.Errorf("hostOnly(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaskSinksShowsHostOnly(t *testing.T) {
	t.Setenv("MITOSHI_TEST_HOOK_URL", "https://hooks.example.com/services/secret")
	got := dto.MaskSinks([]notify.Spec{{Type: notify.TypeSlack, URLEnv: "MITOSHI_TEST_HOOK_URL"}})
	if len(got) != 1 || got[0].Target != "hooks.example.com" || got[0].ID != "slack-1" || len(got[0].On) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestTimeRangeRejectsBadTimes(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	if _, _, ok := api.TimeRange(rec, httptest.NewRequest("GET", "/api/overview?since=yesterday", nil), now); ok || rec.Code != 400 {
		t.Fatalf("ok %v code %d", ok, rec.Code)
	}
	rec = httptest.NewRecorder()
	since, until, ok := api.TimeRange(rec, httptest.NewRequest("GET", "/api/overview?since=2026-12-01T00:00:00Z&until=2026-12-02T00:00:00Z", nil), now)
	if !ok || since.Day() != 1 || until.Day() != 2 {
		t.Fatalf("ok %v since %v until %v", ok, since, until)
	}
}

func TestTimeRangeAcceptsSpans(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		query string
		want  time.Time
		ok    bool
	}{
		{"since=1h", now.Add(-time.Hour), true},
		{"since=24h", now.Add(-24 * time.Hour), true},
		{"since=7d", now.Add(-7 * 24 * time.Hour), true},
		{"since=30d", now.Add(-30 * 24 * time.Hour), true},
		{"since=15m", now.Add(-15 * time.Minute), true},
		{"since=0h", time.Time{}, false},
		{"since=-1h", time.Time{}, false},
		{"since=9999d", time.Time{}, false},
		{"since=h", time.Time{}, false},
		{"since=5w", time.Time{}, false},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			since, _, ok := api.TimeRange(rec, httptest.NewRequest("GET", "/api/overview?"+c.query, nil), now)
			if ok != c.ok || (ok && !since.Equal(c.want)) {
				t.Fatalf("ok %v since %v want %v", ok, since, c.want)
			}
			if !ok && rec.Code != 400 {
				t.Fatalf("code %d", rec.Code)
			}
		})
	}
}

func TestInRangeAndSummarize(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	runs := []model.RunSummary{
		{CreatedAt: base, Status: model.StatusCompleted, QueueS: 10},
		{CreatedAt: base.Add(time.Hour), Status: model.StatusCompleted, QueueS: 30},
		{CreatedAt: base.Add(48 * time.Hour), Status: model.StatusCompleted, QueueS: 500},
		{CreatedAt: base.Add(time.Hour), Status: model.StatusInProgress, QueueS: 900},
	}
	got := api.InRange(runs, base, base.Add(2*time.Hour))
	if len(got) != 3 {
		t.Fatalf("in range = %d", len(got))
	}
	sum := api.Summarize([][]model.RunSummary{got})
	if sum.QueueP50S != 20 || sum.CostUSD != nil {
		t.Errorf("summary %+v", sum)
	}
}
