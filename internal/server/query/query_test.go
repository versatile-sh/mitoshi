package query

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func answered(t *testing.T, target string) (code int, detail string) {
	t.Helper()
	mux := http.NewServeMux()
	r := Router(mux)
	fine := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
	for _, pattern := range []string{"GET /api/runs", "GET /api/logs", "GET /api/config", "GET /api/pr", "GET /api/run/e2e/tests", "GET /api/run/e2e/replay/page", "GET /api/interface", "GET /api/dashboards/{id}", "POST /api/refresh", "GET /badge/{owner}/{file}"} {
		r.HandleFunc(pattern, fine)
	}
	method, target, _ := strings.Cut(target, " ")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody))
	var problem struct {
		Detail string `json:"detail"`
		Code   string `json:"code"`
	}
	if w.Code == http.StatusNoContent {
		return w.Code, ""
	}
	if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil || problem.Code != "bad_request" || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("%s: no problem in %q, %v", target, w.Body, err)
	}
	return w.Code, problem.Detail
}

func TestAReadTakesOnlyItsParameters(t *testing.T) {
	const pull = "GET /api/pr?repo=acme/shop&number="
	for name, c := range map[string]struct{ ask, want string }{
		"its own parameters":            {ask: "GET /api/runs?repo=acme/shop&limit=5&branch=main"},
		"nothing at all":                {ask: "GET /api/runs"},
		"an empty value":                {ask: "GET /api/runs?repo=acme/shop&branch=&limit="},
		"the smallest and the greatest": {ask: "GET /api/runs?repo=acme/shop&limit=200"},
		"a range of its own":            {ask: "GET /api/logs?query=panic&limit=5000"},
		"a name that takes many values": {ask: "GET /api/run/e2e/tests?repo=acme/shop&id=1&outcome=failed&outcome=flaky"},
		"a mistyped name":               {ask: "GET /api/runs?repo=acme/shop&limt=5", want: `unknown parameter "limt", did you mean "limit"?`},
		"a capital letter":              {ask: "GET /api/runs?Repo=acme/shop", want: `unknown parameter "Repo", did you mean "repo"?`},
		"the name of another read":      {ask: "GET /api/logs?q=panic", want: `unknown parameter "q", did you mean "query"?`},
		"the name that GitHub uses":     {ask: "GET /api/runs?repo=acme/shop&per_page=5", want: `unknown parameter "per_page", did you mean "limit"?`},
		"a name that is near to none":   {ask: pull + "7&colour=red", want: `unknown parameter "colour"; /api/pr takes repo and number`},
		"a name that changes nothing":   {ask: "GET /api/interface?repo=acme/shop&actor=octocat", want: `unknown parameter "actor"; /api/interface takes since, until, repo, org, workflow, ref, list and format`},
		"a read that takes nothing":     {ask: "GET /api/config?x=1", want: `unknown parameter "x"; /api/config takes none`},
		"a read with a name in it":      {ask: "GET /api/dashboards/7?x=1", want: `unknown parameter "x"; /api/dashboards/{id} takes none`},
		"a number above the greatest":   {ask: "GET /api/runs?repo=acme/shop&limit=100000", want: `limit must be a whole number from 1 to 200, not "100000"`},
		"a number below the smallest":   {ask: "GET /api/runs?repo=acme/shop&limit=0", want: `limit must be a whole number from 1 to 200, not "0"`},
		"no number":                     {ask: pull + "x", want: `number must be a whole number of at least 1, not "x"`},
		"a number that is too long":     {ask: pull + "99999999999999999999", want: `number must be a whole number of at least 1, not "99999999999999999999"`},
		"one name twice":                {ask: "GET /api/runs?repo=acme/shop&workflow=ci&workflow=build", want: "workflow can be given once"},
		"half of a sign":                {ask: "GET /api/runs?repo=%zz", want: `the parameters cannot be read: invalid URL escape "%zz"`},
		"a long name":                   {ask: "GET /api/config?" + strings.Repeat("x", 500) + "=1", want: `unknown parameter "` + strings.Repeat("x", 64) + `"; /api/config takes none`},
		"a page that a frame shows":     {ask: "GET /api/run/e2e/replay/page?repo=acme/shop&id=1&n=x"},
		"no read":                       {ask: "POST /api/refresh?repo=acme/shop&anything=1"},
		"the picture of a README":       {ask: "GET /badge/acme/shop.svg?anything=1"},
	} {
		t.Run(name, func(t *testing.T) {
			code, detail := answered(t, c.ask)
			if wanted := map[bool]int{true: http.StatusNoContent, false: http.StatusBadRequest}[c.want == ""]; code != wanted || detail != c.want {
				t.Errorf("%d %s\nwant %d %s", code, detail, wanted, c.want)
			}
		})
	}
}

func TestATableThatCannotBeReadSaysSo(t *testing.T) {
	for file, want := range map[string]string{
		`{"reads":`: "unexpected EOF",
		`{"reads":{"/api/runs":{"take":["limit"]}}}`:                           `json: unknown field "take"`,
		`{"reads":{"/api/runs":{"takes":["repo"],"own":{"limit":{"max":5}}}}}`: "/api/runs does not take limit",
	} {
		if _, err := parse([]byte(file)); err == nil || err.Error() != "the table of the reads: "+want {
			t.Errorf("%s: %v, want %q", file, err, want)
		}
	}
}
