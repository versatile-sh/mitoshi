package github

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"sync"
)

type requestKey struct {
	class  string
	result string
}

var (
	requestMu     sync.Mutex
	requestCounts = map[requestKey]uint64{}

	classRuns     = regexp.MustCompile(`/actions/(workflows/[^/]+/)?runs$`)
	classRun      = regexp.MustCompile(`/actions/runs/\d+(/attempts/\d+)?$`)
	classJobs     = regexp.MustCompile(`/actions/runs/\d+(/attempts/\d+)?/jobs$`)
	classLogs     = regexp.MustCompile(`/actions/(jobs/\d+|runs/\d+(/attempts/\d+)?)/logs$`)
	classArtifact = regexp.MustCompile(`/actions/(runs/\d+/)?artifacts`)
	classPulls    = regexp.MustCompile(`/(pulls|commits)(/|$)`)
)

func requestClass(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "other"
	}
	switch p := u.Path; {
	case classJobs.MatchString(p):
		return "jobs"
	case classLogs.MatchString(p):
		return "logs"
	case classRuns.MatchString(p):
		return "runs_list"
	case classRun.MatchString(p):
		return "run"
	case classArtifact.MatchString(p):
		return "artifacts"
	case classPulls.MatchString(p):
		return "pulls"
	}
	return "other"
}

func countRequest(rawURL string, status int) {
	result := "billed"
	if status == http.StatusNotModified {
		result = "conditional"
	}
	requestMu.Lock()
	requestCounts[requestKey{requestClass(rawURL), result}]++
	requestMu.Unlock()
}

// RequestCounts returns the GitHub HTTP requests this process sent, keyed by endpoint class and result (billed or conditional).
func RequestCounts() map[string]uint64 {
	requestMu.Lock()
	defer requestMu.Unlock()
	out := make(map[string]uint64, len(requestCounts))
	for k, v := range requestCounts {
		out[k.class+"/"+k.result] = v
	}
	return out
}

// WriteRequestMetrics writes mitoshi_github_requests_total in Prometheus text format.
func WriteRequestMetrics(w io.Writer) {
	requestMu.Lock()
	keys := make([]requestKey, 0, len(requestCounts))
	for k := range requestCounts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].class != keys[j].class {
			return keys[i].class < keys[j].class
		}
		return keys[i].result < keys[j].result
	})
	fmt.Fprintln(w, "# HELP mitoshi_github_requests_total GitHub HTTP requests sent by endpoint class; conditional answers (304) do not count against the primary rate limit.")
	fmt.Fprintln(w, "# TYPE mitoshi_github_requests_total counter")
	for _, k := range keys {
		fmt.Fprintf(w, "mitoshi_github_requests_total{class=%q,result=%q} %d\n", k.class, k.result, requestCounts[k])
	}
	requestMu.Unlock()
}
