package server

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAnOpenPageIsToldWhenAnExtensionComesOrGoes(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	r.get("/api/config")
	rd, leave, resp := openStreamAt(t, http.DefaultClient, r.base+"/api/stream?answers=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	defer time.AfterFunc(15*time.Second, leave).Stop()
	rd.next(t)
	const panel = "panels:\n  - id: failed\n    title: Failed runs\n    on: [home]\n    query: { from: runs, measure: failures, by: workflow }\n    chart: rank\n"
	for _, step := range []struct {
		does  func()
		shown bool
	}{
		{func() { r.install("extra", map[string]string{"extension.yaml": manifest("extra", "1.0.0", panel)}) }, true},
		{func() { r.uninstall("extra") }, false},
	} {
		step.does()
		for told := rd.answer(t); !strings.Contains(told, `"path":"config"`) || !strings.Contains(told, `"changed":true`); told = rd.answer(t) {
		}
		if _, shown := r.get("/api/config")["extensions"]; shown != step.shown {
			t.Errorf("the page was told, and its answer has the extension: %v, want %v", shown, step.shown)
		}
	}
}
