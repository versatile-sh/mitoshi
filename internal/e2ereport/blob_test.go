package e2ereport

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type obj = map[string]any

func jsonl(t testing.TB, events ...any) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	for _, e := range events {
		if err := enc.Encode(e); err != nil {
			t.Fatal(err)
		}
	}
	return b.String()
}

func ev(method string, params obj) obj { return obj{"method": method, "params": params} }

const t0 = 1790000000000

func attemptEvents(test string, retry int, status, expected, message string) []any {
	id := fmt.Sprintf("%s-r%d", test, retry)
	start := t0 + int64(retry)*10000
	result := obj{"id": id, "duration": 1500, "status": status, "errors": []any{}}
	step := obj{"id": "s2", "duration": 700}
	if message != "" {
		result["errors"] = []any{obj{"message": message, "stack": message + "\n    at a.spec.ts:5:1", "location": obj{"file": "e2e/a.spec.ts", "line": 5}}}
		step["error"] = obj{"message": message}
	}
	at := obj{"testId": test, "resultId": id}
	with := func(k string, v any) obj {
		o := obj{k: v}
		for a, b := range at {
			o[a] = b
		}
		return o
	}
	return []any{
		ev("onTestBegin", obj{"testId": test, "result": obj{"id": id, "retry": retry, "workerIndex": retry, "parallelIndex": 0, "startTime": start}}),
		ev("onStepBegin", with("step", obj{"id": "s1", "title": "outer", "category": "test.step", "startTime": start + 100})),
		ev("onStepBegin", with("step", obj{"id": "s2", "parentStepId": "s1", "title": "Click", "category": "pw:api", "startTime": start + 200})),
		ev("onStepEnd", with("step", step)),
		ev("onStepEnd", with("step", obj{"id": "s1", "duration": 900})),
		ev("onAttach", with("attachments", []any{
			obj{"name": "screenshot", "contentType": "image/png", "path": "resources/" + id + ".png"},
			obj{"name": "note", "contentType": "text/plain", "base64": strings.Repeat("A", 300000)},
			obj{"name": "_internal", "contentType": "text/plain", "base64": "AA"},
		})),
		ev("onTestEnd", obj{"test": obj{"testId": test, "expectedStatus": expected}, "result": result}),
	}
}

func sampleBlob(t testing.TB) string {
	test := func(id, title string) obj {
		return obj{"testId": id, "title": title, "location": obj{"file": "e2e/a.spec.ts", "line": 3}, "retries": 1, "tags": []any{"@smoke"}, "repeatEachIndex": 0}
	}
	events := []any{
		ev("onBlobReportMetadata", obj{"version": 2, "shard": obj{"current": 1, "total": 3}, "future": obj{"x": 1}}),
		ev("onConfigure", obj{"config": obj{"version": "1.66.1", "rootDir": "/home/runner/work/app"}}),
		ev("onProject", obj{"project": obj{"name": "chromium", "suites": []any{obj{
			"title": "e2e/a.spec.ts", "location": obj{"file": "e2e/a.spec.ts", "line": 0},
			"entries": []any{
				obj{"title": "cart", "entries": []any{test("flaky", "adds"), test("failed", "removes"), test("xfail", "is known broken")}},
				test("skipped", "later"), test("never", "not reached"), test("cut", "interrupted"),
			},
		}}}}),
		ev("onBegin", nil),
	}
	msg := "Error: \x1b[31mexpect(locator)\x1b[39m.toHaveText failed\n\nLocator: getByRole('x')\nExpected: \"1\"\nReceived: \"2\"\nTimeout: 5000ms"
	events = append(events, attemptEvents("flaky", 0, "failed", "passed", msg)...)
	events = append(events, attemptEvents("flaky", 1, "passed", "passed", "")...)
	events = append(events, attemptEvents("failed", 0, "timedOut", "passed", strings.Replace(msg, "5000ms", "7000ms", 1))...)
	events = append(events, attemptEvents("failed", 1, "failed", "passed", msg)...)
	events = append(events, attemptEvents("xfail", 0, "failed", "failed", msg)...)
	events = append(events, attemptEvents("skipped", 0, "skipped", "skipped", "")...)
	events = append(events, attemptEvents("cut", 0, "interrupted", "passed", "")...)
	events = append(events,
		ev("onUnknownFutureEvent", obj{"result": "text"}),
		ev("onEnd", obj{"result": obj{"status": "failed", "startTime": t0, "duration": 60000}}))
	return jsonl(t, events...)
}

func byTitle(t testing.TB, r *Report) map[string]model.E2ETestRecord {
	t.Helper()
	out := map[string]model.E2ETestRecord{}
	for _, x := range r.Tests {
		out[x.Test.TitlePath[len(x.Test.TitlePath)-1]] = x
	}
	return out
}

func TestDecodeBlobJudgesEachTestAgainstItsExpectedStatus(t *testing.T) {
	t.Parallel()
	r, err := decodeBlob(strings.NewReader(sampleBlob(t)), newRoom())
	if err != nil {
		t.Fatal(err)
	}
	if r.Shard != 1 || r.Shards != 3 || r.Status != "failed" || r.Version != "1.66.1" || *r.DurationMS != 60000 || len(r.Unavailable) != 0 {
		t.Errorf("report = %+v", r)
	}
	got := byTitle(t, r)
	for title, want := range map[string]model.E2EOutcome{
		"adds": model.E2EFlaky, "removes": model.E2EFailed, "is known broken": model.E2EPassed,
		"later": model.E2ESkipped, "not reached": model.E2ENotRun, "interrupted": model.E2ENotRun,
	} {
		if got[title].Test.Outcome != want {
			t.Errorf("%s = %q, want %q", title, got[title].Test.Outcome, want)
		}
	}
	flaky := got["adds"]
	if *flaky.Test.Retries != 1 || !slices.Equal(flaky.Test.FlakyReasons, []string{model.E2EFlakyRetry}) || !slices.Equal(flaky.Test.Tags, []string{"smoke"}) {
		t.Errorf("flaky test = %+v", flaky.Test)
	}
	if want := TestID(model.E2EPlaywright, "chromium", "e2e/a.spec.ts", []string{"cart", "adds"}); flaky.Test.ID != want {
		t.Errorf("id = %s, want %s", flaky.Test.ID, want)
	}
	a := flaky.Attempts[0]
	if strings.Contains(a.Errors[0].Message, "\x1b") || a.Errors[0].Line != 5 || a.Fingerprint == "" {
		t.Errorf("error = %+v", a.Errors)
	}
	if len(a.Steps) != 2 || a.Steps[1].Depth != 1 || *a.Steps[1].OffsetMS != 200 || a.Steps[1].DurationMS != 700 || !a.Steps[1].Failed {
		t.Errorf("steps = %+v", a.Steps)
	}
	if len(a.Media) != 2 || a.Media[0].Kind != model.E2EMediaImage || a.Media[1].Reason != model.E2EMediaEmbedded {
		t.Errorf("media = %+v", a.Media)
	}
	if got["is known broken"].Attempts[0].Fingerprint != "" {
		t.Error("an expected failure must not form a failure group")
	}
	if got["removes"].Attempts[0].Fingerprint != a.Fingerprint {
		t.Error("the same failure with another timeout must share its fingerprint")
	}
}

func TestDecodeBlobStatesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	unknown, err := decodeBlob(strings.NewReader(jsonl(t, ev("onBlobReportMetadata", obj{"version": 9}))), newRoom())
	if err != nil || len(unknown.Notes) != 1 || unknown.Notes[0].Reason != model.SkipUnknownVersion {
		t.Errorf("unknown version: %+v, %v", unknown, err)
	}
	if _, err := decodeBlob(strings.NewReader(`{"hello":1}`), newRoom()); err != ErrNotAReport {
		t.Errorf("err = %v", err)
	}
	whole := sampleBlob(t)
	cut, err := decodeBlob(strings.NewReader(whole[:len(whole)*2/3]), newRoom())
	if err != nil || len(cut.Notes) != 1 || cut.Notes[0].Reason != model.SkipTruncated || cut.Status != "" || !slices.Contains(cut.Unavailable, model.E2ELacksRunStatus) {
		t.Errorf("cut log: %+v, %v", cut, err)
	}
}

func FuzzDecodeBlob(f *testing.F) {
	f.Add(strings.ReplaceAll(sampleBlob(f), strings.Repeat("A", 300000), "AA"))
	f.Fuzz(func(_ *testing.T, raw string) { _, _ = decodeBlob(strings.NewReader(raw), newRoom()) })
}
