package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/core"
)

func TestAnAgentReadsTheSameTuningAsThePage(t *testing.T) {
	t.Parallel()
	o := newOrg(30, 2*time.Hour, evenly(240))
	o.facts["o/r"] = deployFacts()
	s := o.server(t, Options{Mode: core.ModeLocal, IngestToken: "tok"})
	call := func(name, args string) map[string]any {
		t.Helper()
		text, isErr := toolText(t, mcpPostReq(s.Handler(), mcpCall(name, args), withToken))
		if isErr {
			t.Fatalf("%s = %s", name, text)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	if doc := call("get_tuning", `{"repo":"o/r"}`); doc["runs"].(float64) != 30 || doc["runs_read"].(float64) != 20 || len(doc["suggestions"].([]any)) == 0 {
		t.Errorf("tuning = %v", doc)
	}
	if doc := call("get_tuning", `{"repo":"o/r","workflow":"ci","edits":["shards:test:4"]}`); doc["after"].(map[string]any)["wall_s"].(float64) >= doc["today"].(map[string]any)["wall_s"].(float64) {
		t.Errorf("what if = %v", doc)
	}
	if doc := call("get_delivery", `{}`); doc["now"].(map[string]any)["deploys"].(float64) != 2 {
		t.Errorf("delivery = %v", doc)
	}
	if text, isErr := toolText(t, mcpPostReq(s.Handler(), mcpCall("get_tuning", `{"repo":"o/r","workflow":"ci","edits":["shards:gone:4"]}`), withToken)); !isErr || !strings.Contains(text, "has no job") {
		t.Errorf("a change the model cannot make = %s", text)
	}
}
