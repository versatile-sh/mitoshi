package server

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func counts(v any) string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, n := range list {
		if n == nil {
			out = append(out, "-")
			continue
		}
		out = append(out, fmt.Sprint(n))
	}
	return strings.Join(out, " ")
}

func (r *running) effect(query string) map[string]any {
	r.t.Helper()
	var v map[string]any
	r.until("every run of the preview is read", func() bool {
		v = r.get("/api/alerting/effect" + query)
		return v["pending"] == float64(0) && len(v["runs"].([]any)) > 0
	})
	return v
}

func (r *running) try(want int, body string) map[string]any {
	r.t.Helper()
	code, v := r.ask(http.MethodPost, "/api/alerting/effect", body)
	if code != want {
		r.t.Fatalf("POST effect %s = %d %v, want %d", body, code, v, want)
	}
	return v
}

func TestAPreviewSaysWhatTheRuleSaysOnceItIsSaved(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	for id := 2; id <= 4; id++ {
		r.gh.add(id, "success", time.Now().Add(-time.Duration(60-id)*time.Minute))
	}
	if code, _ := r.ask(http.MethodPost, "/api/refresh", `{}`); code >= 300 {
		t.Fatalf("refresh = %d", code)
	}
	r.until("four runs are listed", func() bool { return len(r.effect("")["runs"].([]any)) == 4 })

	before := r.effect("")
	detectors := before["detectors"].(map[string]any)
	if got := counts(detectors["RES001"]); got != "- - - -" {
		t.Errorf("a run without samples was judged by its CPU: %s", got)
	}
	if got := counts(detectors["PAR002"]); got != "0 0 0 0" {
		t.Errorf("the critical path is a flag: %s", got)
	}

	rule := `{"id":"SLOW001","title":"A job above ten seconds","severity":"high","when":{"job_name":"build","duration_s":">10"}}`
	draft := r.try(200, `{"rule":`+rule+`}`)
	said := counts(draft["draft"])
	if draft["now"] != nil || !strings.Contains(said, "1") || len(draft["examples"].([]any)) == 0 {
		t.Fatalf("draft of a new rule = %v", draft)
	}
	if example := draft["examples"].([]any)[0].(map[string]any); example["job"] != "build" || example["severity"] != "high" {
		t.Errorf("example = %v", example)
	}
	if _, there := r.effect("")["detectors"].(map[string]any)["SLOW001"]; there {
		t.Error("a preview put the rule in force")
	}
	r.patch(200, `{"rules":{"SLOW001":`+rule+`}}`)
	if got := counts(r.effect("")["detectors"].(map[string]any)["SLOW001"]); got != said {
		t.Errorf("saved, the rule says %q, the preview said %q", got, said)
	}

	never := r.try(200, `{"detector":"SLOW001","rule":{"id":"SLOW001","title":"x","severity":"high","when":{"job_name":"build","duration_s":">86000"}}}`)
	if counts(never["now"]) != said || strings.Contains(counts(never["draft"]), "1") {
		t.Errorf("a change beside what is in force = %v and %v", counts(never["now"]), counts(never["draft"]))
	}
}

func TestAPreviewOfAThresholdMatchesTheSavedOne(t *testing.T) {
	r := startServe(t, "thresholds:\n  REL003: { ratio: 0.99 }\n")
	before := counts(r.effect("?repo=o/r")["detectors"].(map[string]any)["REL003"])
	v := r.try(200, `{"detector":"REL003","thresholds":{"ratio":0.0001}}`)
	if counts(v["now"]) != before || counts(v["draft"]) == before {
		t.Fatalf("now %q, was %q, draft %q", counts(v["now"]), before, counts(v["draft"]))
	}
	r.patch(200, `{"detectors":{"REL003":{"thresholds":{"ratio":0.0001}}}}`)
	if got := counts(r.effect("?repo=o/r")["detectors"].(map[string]any)["REL003"]); got != counts(v["draft"]) {
		t.Errorf("saved it says %q, the preview said %q", got, counts(v["draft"]))
	}
	r.patch(200, `{"detectors":{"REL003":{"enabled":false}}}`)
	if got := counts(r.effect("")["detectors"].(map[string]any)["REL003"]); got != counts(v["draft"]) {
		t.Errorf("switched off it would say %q, want %q", got, counts(v["draft"]))
	}
	reset := r.try(200, `{"detector":"REL003","thresholds":{"ratio":null}}`)
	if counts(reset["draft"]) != before {
		t.Errorf("with its defaults it says %q", counts(reset["draft"]))
	}
}

func TestADraftThatCannotBeUsedNamesItsField(t *testing.T) {
	r := startServe(t, "# nothing yet\n")
	r.effect("")
	for body, field := range map[string]string{
		`{"detector":"PAR001","thresholds":{"ratio":0}}`:                       "thresholds.ratio",
		`{"detector":"PAR001","thresholds":{"nope":1}}`:                        "thresholds.nope",
		`{"detector":"FAIL001","thresholds":{}}`:                               "detector",
		`{"detector":"no-such","thresholds":{}}`:                               "detector",
		`{"rule":{"when":{"job_name":"("}}}`:                                   "rule.job_name",
		`{"rule":{"when":{"duration_s":"fast"}}}`:                              "rule.duration_s",
		`{"rule":{"title":"` + strings.Repeat("x", 200) + `","when":{}}}`:      "rule.title",
		`{"rule":{"when":{"job_name":"` + strings.Repeat("(a+)+", 90) + `"}}}`: "rule.job_name",
	} {
		if got := fieldsOf(r.try(422, body)); !strings.Contains(got, field) {
			t.Errorf("%.60s names %q, want %q", body, got, field)
		}
	}
	r.try(400, `{"detector":"PAR001","command":"x"}`)
	r.try(413, `{"detector":"`+strings.Repeat("x", 20<<10)+`"}`)
	if code, _ := r.ask(http.MethodGet, "/api/alerting/effect?repo=other/one", ""); code != http.StatusNotFound {
		t.Errorf("a repository that is not followed = %d", code)
	}
	limited := slices.ContainsFunc(make([]int, 40), func(int) bool {
		code, _ := r.ask(http.MethodPost, "/api/alerting/effect", `{"detector":"PAR001","thresholds":{}}`)
		return code == http.StatusTooManyRequests
	})
	if !limited {
		t.Error("forty previews at once were all answered")
	}
}

func TestAReaderSeesWhatRulesSayAndCannotTryOne(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	reader := f.signIn(t, "carol", []string{"contractors"}, "carol")
	if rec := f.get("/api/alerting/effect", reader); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"detectors"`) {
		t.Errorf("a reader = %d %s", rec.Code, rec.Body)
	}
	rec := do(f.srv.Handler(), http.MethodPost, "/api/alerting/effect", func(r *http.Request) {
		r.AddCookie(reader)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", ssoPublicURL)
	})
	if rec.Code != http.StatusNotFound {
		t.Errorf("a reader tried a rule: %d %s", rec.Code, rec.Body)
	}
	if rec := f.get("/api/alerting/effect", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("nobody = %d", rec.Code)
	}
}
