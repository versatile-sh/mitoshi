package notify

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	pagerDutyURL = "https://events.pagerduty.com/v2/enqueue"
	opsgenieURL  = "https://api.opsgenie.com/v2/alerts"
	maxOpenKeys  = 4096
	maxDedupKey  = 255
)

type openAlert struct {
	scope, rule string
	at          time.Time
}

type alert struct {
	key      string
	rule     string
	severity string
	title    string
	findings []FindingInfo
	resolve  bool
}

func (s Spec) incidentType() bool {
	return s.Type == TypeIncidentIO || s.Type == TypePagerDuty || s.Type == TypeOpsgenie
}

func (s Spec) urlOptional() bool { return s.Type == TypePagerDuty || s.Type == TypeOpsgenie }

// Endpoint is the address the sink posts to: the value of its variable, or the one of the service when it names no variable. It is a secret.
func (s Spec) Endpoint(getenv func(string) string) string {
	switch {
	case s.URLEnv != "":
		return getenv(s.URLEnv)
	case s.Type == TypePagerDuty:
		return pagerDutyURL
	case s.Type == TypeOpsgenie:
		return opsgenieURL
	}
	return ""
}

func (s Spec) validateCredentials() error {
	switch s.Type {
	case TypeIncidentIO, TypeOpsgenie:
		if !envName.MatchString(s.TokenEnv) {
			return errors.New("token_env must name an environment variable that holds the API token")
		}
		if s.RoutingKeyEnv != "" {
			return errors.New("routing_key_env only applies to pagerduty sinks")
		}
	case TypePagerDuty:
		if !envName.MatchString(s.RoutingKeyEnv) {
			return errors.New("routing_key_env must name an environment variable that holds the routing key")
		}
		if s.TokenEnv != "" {
			return errors.New("token_env does not apply to pagerduty sinks")
		}
	default:
		if s.TokenEnv != "" || s.RoutingKeyEnv != "" {
			return errors.New("token_env and routing_key_env only apply to incident_io, pagerduty and opsgenie sinks")
		}
	}
	return nil
}

func (s *sink) incident() bool { return s.spec.incidentType() }

func (s *sink) loadCredentials(getenv func(string) string) error {
	switch s.spec.Type {
	case TypeIncidentIO, TypeOpsgenie:
		if s.token = getenv(s.spec.TokenEnv); s.token == "" {
			return fmt.Errorf("environment variable %s is empty", s.spec.TokenEnv)
		}
	case TypePagerDuty:
		if s.route = getenv(s.spec.RoutingKeyEnv); s.route == "" {
			return fmt.Errorf("environment variable %s is empty", s.spec.RoutingKeyEnv)
		}
	}
	return nil
}

func (s *sink) auth() (name, value string) {
	switch s.spec.Type {
	case TypeIncidentIO:
		return "Authorization", "Bearer " + s.token
	case TypeOpsgenie:
		return "Authorization", "GenieKey " + s.token
	}
	return "", ""
}

func (s *sink) target(j job) string {
	if s.spec.Type == TypeOpsgenie && j.alert.resolve {
		return strings.TrimRight(s.url, "/") + "/" + url.PathEscape(j.alert.key) + "/close?identifierType=alias"
	}
	return s.url
}

func dedupKey(parts ...string) string {
	k := "mitoshi:" + strings.Join(parts, ":")
	if len(k) <= maxDedupKey {
		return k
	}
	sum := sha256.Sum256([]byte(k))
	return "mitoshi:" + hex.EncodeToString(sum[:])
}

func (n *Notifier) enqueueAll(s *sink, js []job) {
	for _, j := range js {
		select {
		case s.queue <- j:
		default:
			n.opt.Logger.Warn("notification dropped: queue full", "sink", s.name, "event", j.kind)
		}
	}
}

func (s *sink) alertsOf(v model.RunView) []alert {
	byKey := map[string]alert{}
	for kind, sev := range s.kinds {
		fs, ok := raised(kind, sev, v)
		if !ok {
			continue
		}
		if kind == EventFailure {
			k := dedupKey(v.Run.Repo, v.Run.Workflow, EventFailure)
			byKey[k] = alert{key: k, rule: EventFailure, severity: model.SeverityHigh, title: fmt.Sprintf("%s failed in %s", v.Run.Workflow, v.Run.Repo), findings: payloadOf(kind, v, fs, time.Time{}).Findings}
			continue
		}
		for _, f := range fs {
			k := dedupKey(v.Run.Repo, v.Run.Workflow, f.Detector)
			a, seen := byKey[k]
			if !seen {
				a = alert{key: k, rule: f.Detector, severity: f.Severity, title: fmt.Sprintf("%s: %s (%s, %s)", f.Detector, f.Title, v.Run.Repo, v.Run.Workflow)}
			}
			if r := model.SeverityRank(f.Severity); r > model.SeverityRank(a.severity) {
				a.severity = f.Severity
			}
			if len(a.findings) < maxFindings {
				a.findings = append(a.findings, FindingInfo{ID: f.ID, Detector: f.Detector, Severity: f.Severity, Title: f.Title, Target: f.Target})
			}
			byKey[k] = a
		}
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]alert, 0, len(keys))
	for _, k := range keys {
		out = append(out, byKey[k])
	}
	return out
}

func (n *Notifier) incidentJobs(s *sink, v model.RunView, now time.Time) []job {
	if !n.markSeen(fmt.Sprintf("%s|%s|%d|%d|incident", s.name, v.Run.Repo, v.Run.ID, v.Run.Attempt)) {
		return nil
	}
	raisedNow := s.alertsOf(v)
	scope, ended := v.Run.Repo+"|"+v.Run.Workflow, completedAt(v.Run)
	var jobs []job
	n.mu.Lock()
	current := map[string]bool{}
	for _, a := range raisedNow {
		if s.green[scope].After(ended) {
			break
		}
		current[a.key] = true
		if o := s.open[a.key]; len(s.open) < maxOpenKeys && !o.at.After(ended) {
			s.open[a.key] = openAlert{scope, a.rule, ended}
		}
		jobs = append(jobs, job{key: a.key, kind: a.rule, payload: payloadOf(a.rule, v, nil, now), alert: a})
	}
	if v.Run.Conclusion == model.ConclusionSuccess {
		s.noteGreen(scope, ended)
		var stale []string
		for k, o := range s.open {
			unknown := v.Analysis.Unread() && o.rule != EventFailure
			if o.scope == scope && !current[k] && !unknown && !o.at.After(ended) {
				stale = append(stale, k)
			}
		}
		sort.Strings(stale)
		for _, k := range stale {
			rule := s.open[k].rule
			delete(s.open, k)
			jobs = append(jobs, job{key: k + ":resolve", kind: "resolve", payload: payloadOf("resolve", v, nil, now), alert: alert{key: k, rule: rule, resolve: true}})
		}
	}
	n.mu.Unlock()
	return jobs
}

func (s *sink) noteGreen(scope string, at time.Time) {
	if len(s.green) >= maxOpenKeys {
		clear(s.green)
	}
	if at.After(s.green[scope]) {
		s.green[scope] = at
	}
}

func clip(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	return textx.Clip(s, max)
}

func pagerDutySeverity(sev string) string {
	switch sev {
	case model.SeverityCritical:
		return "critical"
	case model.SeverityHigh:
		return "error"
	case model.SeverityMedium:
		return "warning"
	}
	return "info"
}

func opsgeniePriority(sev string) string {
	switch sev {
	case model.SeverityCritical:
		return "P1"
	case model.SeverityHigh:
		return "P2"
	case model.SeverityMedium:
		return "P3"
	case model.SeverityLow:
		return "P4"
	}
	return "P5"
}

func details(j job) map[string]any {
	p := j.payload
	d := map[string]any{
		"repo": p.Run.Repo, "workflow": p.Run.Workflow, "branch": p.Run.Branch, "run_id": p.Run.ID,
		"attempt": p.Run.Attempt, "conclusion": p.Run.Conclusion, "url": p.Run.URL, "rule": j.alert.rule,
	}
	switch {
	case p.BrokenTests != nil:
		d["broken_tests"] = p.BrokenTests
	case p.FlakyRate != nil:
		d["flaky_rate"] = p.FlakyRate
	default:
		d["findings"] = j.alert.findings
	}
	if p.FindingsUnread {
		d["findings_unread"] = true
	}
	return d
}

func incidentBody(s *sink, j job) []byte {
	a, p := j.alert, j.payload
	var out any
	switch s.spec.Type {
	case TypePagerDuty:
		m := map[string]any{"routing_key": s.route, "dedup_key": a.key, "event_action": "trigger"}
		if a.resolve {
			m["event_action"] = "resolve"
		} else {
			m["payload"] = map[string]any{
				"summary": clip(a.title, 1024), "source": p.Run.Repo, "severity": pagerDutySeverity(a.severity),
				"component": clip(p.Run.Workflow, 255), "custom_details": details(j),
			}
			if strings.HasPrefix(p.Run.URL, "https://") {
				m["links"] = []map[string]string{{"href": p.Run.URL, "text": "Run"}}
			}
		}
		out = m
	case TypeOpsgenie:
		if a.resolve {
			out = map[string]string{"source": "mitoshi", "note": cmp.Or(a.title, "The workflow run succeeded.")}
			break
		}
		d := map[string]string{"repo": p.Run.Repo, "workflow": p.Run.Workflow, "branch": p.Run.Branch, "url": p.Run.URL, "rule": a.rule}
		out = map[string]any{
			"message": clip(a.title, 130), "alias": a.key, "description": clip(describe(j), 15000),
			"priority": opsgeniePriority(a.severity), "source": "mitoshi", "details": d, "tags": []string{"mitoshi", a.rule},
		}
	default:
		status := "firing"
		if a.resolve {
			status = "resolved"
		}
		m := map[string]any{
			"title": clip(titleOf(j), 1024), "status": status, "deduplication_key": a.key,
			"description": describe(j), "metadata": map[string]any{
				"repo": p.Run.Repo, "workflow": p.Run.Workflow, "branch": p.Run.Branch, "rule": a.rule, "severity": a.severity,
			},
		}
		if strings.HasPrefix(p.Run.URL, "https://") {
			m["source_url"] = p.Run.URL
		}
		out = m
	}
	b, _ := json.Marshal(out)
	return b
}

func titleOf(j job) string {
	if j.alert.resolve && j.alert.title == "" {
		return fmt.Sprintf("%s recovered in %s", j.payload.Run.Workflow, j.payload.Run.Repo)
	}
	return j.alert.title
}

func describe(j job) string {
	var b strings.Builder
	b.WriteString(titleOf(j))
	if j.payload.Run.URL != "" {
		b.WriteString("\n" + j.payload.Run.URL)
	}
	for _, f := range j.alert.findings {
		fmt.Fprintf(&b, "\n- %s %s: %s", f.Severity, f.Detector, f.Title)
	}
	if j.payload.FindingsUnread && !j.alert.resolve {
		b.WriteString("\n" + unreadNote)
	}
	_, tests, more := testLines(j.payload)
	for _, l := range tests {
		b.WriteString("\n- " + l.name + ", " + l.note)
	}
	if more > 0 {
		fmt.Fprintf(&b, "\nand %d more", more)
	}
	return b.String()
}
