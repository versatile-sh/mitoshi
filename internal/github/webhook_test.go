package github

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestVerifyWebhook(t *testing.T) {
	t.Parallel()
	secret := []byte("It's a Secret to Everybody")
	body := []byte("Hello, World!")
	good := "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17"
	tests := []struct {
		name string
		sig  string
		want bool
	}{
		{"valid", good, true},
		{"wrong digest", "sha256=" + good[len("sha256="):len(good)-1] + "0", false},
		{"no prefix", good[len("sha256="):], false},
		{"sha1 prefix", "sha1=" + good[len("sha256="):], false},
		{"not hex", "sha256=zz", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		if got := VerifyWebhook(secret, body, tt.sig); got != tt.want {
			t.Errorf("%s: got %v", tt.name, got)
		}
	}
	if VerifyWebhook([]byte("other"), body, good) {
		t.Error("wrong secret accepted")
	}
}

func TestWebhookRun(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, event, body string
		want              model.RunRef
		ok                bool
	}{
		{"workflow_run", "workflow_run", `{"repository":{"full_name":"o/r"},"workflow_run":{"id":5,"run_attempt":2}}`, model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 2}, true},
		{"workflow_job", "workflow_job", `{"repository":{"full_name":"o/r"},"workflow_job":{"run_id":7,"run_attempt":1,"id":99}}`, model.RunRef{Provider: "github", Repo: "o/r", ID: 7, Attempt: 1}, true},
		{"other event", "push", `{"repository":{"full_name":"o/r"}}`, model.RunRef{}, false},
		{"no repo", "workflow_run", `{"workflow_run":{"id":5}}`, model.RunRef{}, false},
		{"no run", "workflow_job", `{"repository":{"full_name":"o/r"}}`, model.RunRef{}, false},
		{"bad json", "workflow_run", `{`, model.RunRef{}, false},
	}
	for _, tt := range tests {
		got, ok := WebhookRun(tt.event, []byte(tt.body))
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: got %+v %v", tt.name, got, ok)
		}
	}
}

func TestParseRunURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw     string
		repo    string
		id      int64
		attempt int
		wantErr bool
	}{
		{"https://github.com/o/r/actions/runs/123", "o/r", 123, 0, false},
		{"https://github.com/o/r/actions/runs/123/", "o/r", 123, 0, false},
		{"https://github.com/o/r/actions/runs/123/attempts/2", "o/r", 123, 2, false},
		{"https://github.com/o/r/actions/runs/123/job/456", "o/r", 123, 0, false},
		{"https://ghe.example.com/org/repo/actions/runs/9?pr=1", "org/repo", 9, 0, false},
		{" https://github.com/o/r/actions/runs/123 ", "o/r", 123, 0, false},
		{"https://github.com/o/r/actions", "", 0, 0, true},
		{"https://github.com/o/r/pull/12", "", 0, 0, true},
		{"https://github.com/o/r/actions/runs/abc", "", 0, 0, true},
		{"https://github.com/o/r/actions/runs/1/attempts/x", "", 0, 0, true},
		{"https://github.com/o/r/actions/runs/1/logs", "", 0, 0, true},
		{"ftp://github.com/o/r/actions/runs/1", "", 0, 0, true},
		{"not a url", "", 0, 0, true},
		{"", "", 0, 0, true},
	}
	for _, tt := range tests {
		repo, id, attempt, err := ParseRunURL(tt.raw)
		if (err != nil) != tt.wantErr || repo != tt.repo || id != tt.id || attempt != tt.attempt {
			t.Errorf("%q: got %q %d %d %v", tt.raw, repo, id, attempt, err)
		}
	}
}

func TestParseHook(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name, event, body string
		check             func(t *testing.T, h Hook)
	}{
		{"run", "workflow_run", `{"action":"in_progress","repository":{"full_name":"o/r"},"workflow_run":{"id":9,"name":"ci","run_attempt":2,"status":"in_progress","head_branch":"main","created_at":"2026-12-18T11:00:00Z","updated_at":"2026-12-18T11:01:00Z"}}`, func(t *testing.T, h Hook) {
			t.Helper()
			if h.Run == nil || h.Run.ID != 9 || h.Run.Attempt != 2 || h.Run.Repo != "o/r" || h.Run.Status != model.StatusInProgress || h.Run.Workflow != "ci" || h.Job != nil {
				t.Fatalf("hook = %+v", h)
			}
		}},
		{"job", "workflow_job", `{"action":"in_progress","repository":{"full_name":"o/r"},"workflow_job":{"id":5,"run_id":9,"run_attempt":2,"name":"test (3)","status":"in_progress","labels":["ubuntu-latest"],"steps":[{"number":1,"name":"Set up job","status":"completed","conclusion":"success"}]}}`, func(t *testing.T, h Hook) {
			t.Helper()
			if h.Job == nil || h.Job.ID != 5 || h.Ref.ID != 9 || h.Ref.Attempt != 2 || len(h.Job.Steps) != 1 || h.Job.Group != "test" || h.Job.Index != 3 || h.Run != nil {
				t.Fatalf("hook = %+v", h)
			}
		}},
		{"check run of actions", "check_run", `{"action":"completed","repository":{"full_name":"o/r"},"check_run":{"id":5,"name":"build","status":"completed","conclusion":"success","details_url":"https://github.com/o/r/actions/runs/9/job/5","app":{"slug":"github-actions"}}}`, func(t *testing.T, h Hook) {
			t.Helper()
			if h.Job == nil || h.Job.ID != 5 || h.Ref.ID != 9 || h.Job.Conclusion != model.ConclusionSuccess {
				t.Fatalf("hook = %+v", h)
			}
		}},
		{"check run of another app", "check_run", `{"repository":{"full_name":"o/r"},"check_run":{"id":5,"details_url":"https://github.com/o/r/actions/runs/9/job/5","app":{"slug":"other"}}}`, func(t *testing.T, h Hook) {
			t.Helper()
			if h.Job != nil || h.Repo != "o/r" {
				t.Fatalf("hook = %+v", h)
			}
		}},
		{"pull request", "pull_request", `{"action":"opened","repository":{"full_name":"o/r"}}`, func(t *testing.T, h Hook) {
			t.Helper()
			if h.Repo != "o/r" || h.Action != "opened" || h.Run != nil || h.Job != nil {
				t.Fatalf("hook = %+v", h)
			}
		}},
		{"job without run id", "workflow_job", `{"repository":{"full_name":"o/r"},"workflow_job":{"id":5}}`, func(t *testing.T, h Hook) {
			t.Helper()
			if h.Job != nil || h.Repo != "o/r" {
				t.Fatalf("hook = %+v", h)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, ok := ParseHook(tc.event, []byte(tc.body), now)
			if !ok {
				t.Fatal("not parsed")
			}
			tc.check(t, h)
		})
	}
	if _, ok := ParseHook("ping", []byte(`{"zen":"x"}`), now); ok {
		t.Fatal("payload without repository parsed")
	}
	if _, ok := ParseHook("push", []byte(`{`), now); ok {
		t.Fatal("invalid JSON parsed")
	}
}
