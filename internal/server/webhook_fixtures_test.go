package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/core"
)

const fixtureDir = "../../e2e/webhook-replay/testdata/github"

func TestWebhookRealFixtures(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(fixtureDir, "*.json"))
	if err != nil || len(files) != 10 {
		t.Fatalf("fixtures = %d, err = %v", len(files), err)
	}
	for _, file := range files {
		event, _, _ := strings.Cut(filepath.Base(file), ".")
		t.Run(filepath.Base(file), func(t *testing.T) {
			t.Parallel()
			body, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			hub := &hookHub{fakeHub: newFakeHub()}
			h := newHookServer(t, hub, Options{Mode: core.ModeServer, WebhookSecret: webhookSecret, Repos: []string{"Codertocat/*", "octo-org/*", "versatile-sh/*"}}).Handler()

			bad := postWebhook(h, event, "bad-"+filepath.Base(file), sign([]byte("other"), body), string(body))
			if bad.Code != http.StatusUnauthorized {
				t.Fatalf("bad signature: %d", bad.Code)
			}
			if len(hub.applied()) != 0 || hub.touchedCount() != 0 {
				t.Fatal("hub reached on a rejected delivery")
			}

			ok := postWebhook(h, event, "ok-"+filepath.Base(file), sign(webhookSecret, body), string(body))
			if ok.Code < 200 || ok.Code > 299 {
				t.Fatalf("valid signature: %d %s", ok.Code, ok.Body.String())
			}
			switch event {
			case "workflow_run":
				got := hub.applied()
				if len(got) != 1 || got[0].Run == nil || got[0].Run.ID != fixtureID(t, body, "workflow_run", "id") {
					t.Fatalf("applied = %+v, want the run of the delivery", got)
				}
			case "workflow_job":
				got := hub.applied()
				if len(got) != 1 || got[0].Job == nil || got[0].Job.ID != fixtureID(t, body, "workflow_job", "id") || got[0].Ref.ID != fixtureID(t, body, "workflow_job", "run_id") {
					t.Fatalf("applied = %+v, want the job of the delivery", got)
				}
			}
		})
	}
}

func fixtureID(t *testing.T, body []byte, object, field string) int64 {
	t.Helper()
	var p map[string]json.RawMessage
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatal(err)
	}
	var o map[string]any
	if err := json.Unmarshal(p[object], &o); err != nil {
		t.Fatal(err)
	}
	v, ok := o[field].(float64)
	if !ok {
		t.Fatalf("fixture has no %s.%s", object, field)
	}
	return int64(v)
}
