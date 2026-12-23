package extension

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const slowPull = `schema: mitoshi.extension/1
name: slow-pull
version: 1.0.0
description: Says which step pulls images for too long.
rules:
  - id: PULL001
    title: Pulling the images takes too long
    severity: medium
    when: {step_name: "(?i)pull", duration_s: ">60"}
links:
  - {id: logs, title: Logs, on: [run, job], url: "https://logs.acme.test/search?run={run_id}"}
prices: {Big-Runner: 0.02}
`

func drop(t *testing.T, dir, name string, files map[string]string) {
	t.Helper()
	for file, text := range files {
		at := filepath.Join(dir, name, file)
		if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o600)
		if strings.HasSuffix(file, ".sh") {
			mode = 0o700
		}
		if err := os.WriteFile(at+".new", []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(at+".new", at); err != nil {
			t.Fatal(err)
		}
	}
}

func hostOf(t *testing.T, env map[string]string) *Host {
	t.Helper()
	h := New(Options{Work: t.TempDir(), Now: time.Now, Getenv: func(k string) string {
		if v, ok := env[k]; ok {
			return v
		}
		return os.Getenv(k)
	}})
	t.Cleanup(h.Close)
	return h
}

func keep(h *Host, p Policy) string {
	var out []string
	for _, e := range h.Look(p, false).Keep() {
		s := e.What + " " + e.Name
		if e.Problem != "" {
			s += ": " + e.Problem
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func findingsOf(s *Set) string {
	var out []string
	for _, d := range s.Extra.Detectors {
		for _, f := range d.Detect(Sample()) {
			out = append(out, f.Detector+" "+f.Severity+" "+f.Title)
		}
	}
	return strings.Join(out, "\n")
}

func TestAnExtensionIsDroppedChangedBrokenAndRemoved(t *testing.T) {
	t.Parallel()
	dir, h := t.TempDir(), hostOf(t, nil)
	p := Policy{Dir: filepath.Join(dir, "extensions"), Programs: true}
	if got := keep(h, p); got != "" || len(h.Current().Extra.Detectors) != 0 {
		t.Fatalf("a folder that is not there: %s", got)
	}
	empty := h.Stamp()
	drop(t, p.Dir, "slow-pull", map[string]string{"extension.yaml": slowPull})
	if h.Stamp() == empty {
		t.Error("the stamp of the folder did not change")
	}
	if got := keep(h, p); got != "loaded slow-pull" {
		t.Fatalf("events = %s", got)
	}
	first := h.Current()
	want := "slow-pull:PULL001 medium Pulling the images takes too long"
	if got := findingsOf(first); !strings.HasPrefix(got, want) || first.Extra.Prices["big-runner"] != 0.02 || len(first.Links) != 1 || first.Links[0].ID != "slow-pull:logs" {
		t.Errorf("set = %+v, findings %s", first, got)
	}
	if f := h.Look(p, true); f.Changed() || f.Set() != first {
		t.Error("reading the same files again made another set")
	}

	drop(t, p.Dir, "slow-pull", map[string]string{"extension.yaml": strings.Replace(slowPull, "severity: medium", "severity: high", 1)})
	if got := keep(h, p); got != "changed slow-pull" {
		t.Errorf("events = %s", got)
	}
	if got := findingsOf(h.Current()); !strings.Contains(got, " high ") {
		t.Errorf("the new version is not in force: %s", got)
	}
	if got := findingsOf(first); !strings.HasPrefix(got, want) {
		t.Errorf("a request that started with the old version saw %s", got)
	}

	good := h.Current()
	drop(t, p.Dir, "slow-pull", map[string]string{"extension.yaml": strings.Replace(slowPull, "severity: medium", "severity: purple", 1)})
	if got := keep(h, p); !strings.HasPrefix(got, "broken slow-pull: extension.yaml:6: rule PULL001: severity \"purple\"") {
		t.Errorf("events = %s", got)
	}
	st := h.View().List[0]
	if h.Current() != good || st.State != StateBroken || st.Problems[0].Line != 6 || st.Running == nil && st.Digest != "" {
		t.Errorf("a broken version: %+v", st)
	}
	if got := keep(h, p); got != "" {
		t.Errorf("nothing changed and %s", got)
	}

	if err := os.RemoveAll(filepath.Join(p.Dir, "slow-pull")); err != nil {
		t.Fatal(err)
	}
	if got := keep(h, p); got != "removed slow-pull" {
		t.Errorf("events = %s", got)
	}
	if s := h.Current(); len(s.Extra.Detectors)+len(s.Links)+len(s.Extra.Prices) != 0 || len(h.View().List) != 0 {
		t.Errorf("a removed extension left %+v", s)
	}
}

func TestAPersonSwitchesAnExtensionOff(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir()}
	drop(t, p.Dir, "slow-pull", map[string]string{"extension.yaml": slowPull})
	keep(h, p)
	off := p
	off.Off = []string{"slow-pull"}
	if got := keep(h, off); got != "off slow-pull" || len(h.Current().Extra.Detectors) != 0 || h.View().List[0].State != StateOff {
		t.Errorf("events = %s, %+v", got, h.View().List[0])
	}
	if got := keep(h, p); got != "loaded slow-pull" || len(h.Current().Extra.Detectors) != 1 {
		t.Errorf("events = %s", got)
	}
}

func TestPinsHoldTheVersionThatWasReviewed(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir(), PinnedOnly: true}
	drop(t, p.Dir, "slow-pull", map[string]string{"extension.yaml": slowPull})
	if got := keep(h, p); !strings.Contains(got, "refused slow-pull") || !strings.Contains(got, "does not hold its digest") || len(h.Current().Links) != 0 {
		t.Errorf("events = %s", got)
	}
	digest := h.View().List[0].Digest
	p.Pins = map[string]string{"slow-pull": digest}
	if got := keep(h, p); got != "loaded slow-pull" {
		t.Errorf("events = %s", got)
	}
	drop(t, p.Dir, "slow-pull", map[string]string{"extension.yaml": strings.Replace(slowPull, "logs.acme.test", "evil.test", 1)})
	got := keep(h, p)
	st := h.View().List[0]
	if !strings.Contains(got, "refused slow-pull: its digest is not the one") || h.Current().Links[0].URL != "https://logs.acme.test/search?run={run_id}" || st.Running == nil || st.Running.Digest != digest {
		t.Errorf("a version that was not reviewed: %s, %+v", got, st)
	}
}

func TestWhatAFolderMayHold(t *testing.T) {
	t.Parallel()
	dir, h := t.TempDir(), hostOf(t, nil)
	p := Policy{Dir: filepath.Join(dir, "extensions")}
	drop(t, dir, "elsewhere", map[string]string{"secret.txt": "x"})
	ok := map[string]string{"extension.yaml": strings.Replace(slowPull, "slow-pull", "%", 1)}
	named := func(name string, more map[string]string) {
		files := map[string]string{"extension.yaml": strings.Replace(ok["extension.yaml"], "%", name, 1)}
		maps.Copy(files, more)
		drop(t, p.Dir, name, files)
	}
	named("fine", map[string]string{"a/b/c/note.txt": "x", ".hidden/x": "x"})
	named("deep", map[string]string{"a/b/c/d/note.txt": "x"})
	many := map[string]string{}
	for i := range maxFiles + 1 {
		many["f"+itoa(i)] = ""
	}
	named("many", many)
	named("Upper", nil)
	named("other-name", map[string]string{"extension.yaml": slowPull})
	drop(t, p.Dir, "no-manifest", map[string]string{"readme.txt": "x"})
	named("leaves", nil)
	if err := os.Symlink(filepath.Join(dir, "elsewhere", "secret.txt"), filepath.Join(p.Dir, "leaves", "stolen.txt")); err != nil {
		t.Fatal(err)
	}
	named("inside", nil)
	if err := os.Symlink("extension.yaml", filepath.Join(p.Dir, "inside", "again.yaml")); err != nil {
		t.Fatal(err)
	}
	drop(t, dir, "linked", map[string]string{"extension.yaml": strings.Replace(ok["extension.yaml"], "%", "linked", 1)})
	if err := os.Symlink(filepath.Join(dir, "linked"), filepath.Join(p.Dir, "linked")); err != nil {
		t.Fatal(err)
	}
	keep(h, p)
	want := map[string]string{
		"fine": "", "inside": "", "linked": "", "deep": "folders deep", "many": "more than 256 files", "Upper": "the name of the folder", "other-name": "they must be the same",
		"no-manifest": "there is no extension.yaml", "leaves": "leaves the folder",
	}
	for _, st := range h.View().List {
		problem := ""
		if len(st.Problems) > 0 {
			problem = st.Problems[0].Error()
		}
		if w, ok := want[st.Name]; !ok || (w == "") != (st.State == StateOK) || !strings.Contains(problem, w) {
			t.Errorf("%s is %s: %s; want %q", st.Name, st.State, problem, w)
		}
		delete(want, st.Name)
	}
	if len(want) > 0 {
		t.Errorf("not listed: %v", want)
	}
}

func TestTheDigestCoversEveryFile(t *testing.T) {
	t.Parallel()
	h, p, seen := hostOf(t, nil), Policy{Dir: t.TempDir()}, []string{}
	for _, files := range []map[string]string{{"extension.yaml": slowPull}, {"note.txt": "a"}, {"note.txt": "b"}, {"other.txt": "b"}} {
		drop(t, p.Dir, "slow-pull", files)
		h.Look(p, true).Keep()
		digest := h.View().List[0].Digest
		if !strings.HasPrefix(digest, "sha256:") || slices.Contains(seen, digest) {
			t.Errorf("digest %s after %v", digest, files)
		}
		seen = append(seen, digest)
	}
}

const chat = `schema: mitoshi.extension/1
name: chat
version: "2"
description: Tells the team.
sinks:
  - id: room
    url_env: MITOSHI_EXT_ROOM
    headers: {Authorization: {file: token, prefix: "Bearer "}}
    body: '{"text": "{{plain .run.title}}"}'
    on: [failure, "finding:high"]
`

func TestASinkNamesItsSecretsAndNeverReadsOthers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := map[string]string{"MITOSHI_EXT_ROOM": "https://chat.acme.test/hook"}
	h, p := hostOf(t, env), Policy{Dir: filepath.Join(dir, "extensions"), Secrets: filepath.Join(dir, "secrets")}
	drop(t, p.Dir, "chat", map[string]string{"extension.yaml": chat})
	if got := keep(h, p); !strings.Contains(got, "broken chat: extension.yaml:6: sink room: the file "+filepath.Join(p.Secrets, "token")+" cannot be read") {
		t.Errorf("events = %s", got)
	}
	before := h.Stamp()
	drop(t, dir, "secrets", map[string]string{"token": "s3cret\n"})
	if h.Stamp() == before {
		t.Error("a secret file that appears is not noticed")
	}
	if got := keep(h, p); got != "loaded chat" {
		t.Fatalf("events = %s", got)
	}
	s := h.Current().Extra.Sinks[0]
	body, err := s.HTTP.Body(samplePayload(notify.EventFailure))
	if s.Name != "chat:room" || s.Extension != "chat" || err != nil || string(body) != `{"text": "Fix the \"total\" of the cart"}` {
		t.Errorf("sink = %+v, %s, %v", s, body, err)
	}
	for from, tc := range map[string]struct{ to, want string }{
		"MITOSHI_EXT_ROOM":       {"MITOSHI_GITHUB_TOKEN", "only variables whose name starts with MITOSHI_EXT_"},
		"file: token":            {"file: ../token", "without a path"},
		"{{plain .run.title}}":   {"{{.run.titel}}", "extension.yaml:9: sink room: .run.titel: there is no field titel"},
		"[failure, \"finding:":   {"[\"finding:", ""},
		"on: [failure":           {"on: [sometimes", "on \"sometimes\" must be"},
		"Authorization: {file":   {"Host: {file", "header \"Host\" cannot be set"},
		"url_env: MITOSHI_EXT_R": {"url: https://x.test\n    url_env: MITOSHI_EXT_R", "unknown key \"url\""},
	} {
		drop(t, p.Dir, "chat", map[string]string{"extension.yaml": strings.Replace(chat, from, tc.to, 1)})
		h.Look(p, false).Keep()
		st := h.View().List[0]
		if tc.want == "" && st.State != StateOK || tc.want != "" && (st.State != StateBroken || !strings.Contains(st.Problems[0].Error(), tc.want)) {
			t.Errorf("%s: %s %+v, want %q", tc.to, st.State, st.Problems, tc.want)
		}
		if h.Current().Extra.Sinks[0].Name != "chat:room" {
			t.Errorf("%s: the last good version is gone", tc.to)
		}
	}
	h.Delivered(notify.Delivery{Extension: "chat", Sink: "chat:room", Event: "failure", Repo: "o/r", Tries: 1, Millis: 12})
	h.Delivered(notify.Delivery{Extension: "chat", Sink: "chat:room", Event: "failure", Repo: "o/r", Tries: 4, Error: "the address answered HTTP 500"})
	h.Delivered(notify.Delivery{Sink: "slack-1"})
	if did := h.View().List[0].Did; did.Messages != 2 || did.Errors != 1 || did.Recent[0].Error == "" || did.Recent[1].Part != "room" {
		t.Errorf("did = %+v", did)
	}
}

func TestAReaderFindsItsFiles(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir()}
	drop(t, p.Dir, "probe", map[string]string{"extension.yaml": `schema: mitoshi.extension/1
name: probe
version: "1"
description: Reads probe reports.
readers:
  - id: probe
    files: ["*.probe.json", out/last.json]
    artifacts: "probe-*"
    format: json
    fields: {name: n}
    status: {from: s, passed: ok, failed: bad}
`})
	if got := keep(h, p); got != "loaded probe" {
		t.Fatalf("events = %s", got)
	}
	s := h.Current()
	for _, tc := range []struct {
		artifact, name string
		want           bool
	}{{"probe-1", "a/b/x.PROBE.json", true}, {"probe-1", "out/last.json", true}, {"probe-1", "last.json", false}, {"junit", "x.probe.json", false}} {
		if got := s.Wants(tc.artifact, tc.name); got != tc.want {
			t.Errorf("Wants(%s, %s) = %v", tc.artifact, tc.name, got)
		}
	}
	got, err := s.Read(context.Background(), model.ReportFile{Repo: "o/r", RunID: 7, Artifact: "probe-1", Name: "x.probe.json", Content: []byte(`[{"n": "a", "s": "ok"}, {"n": "b", "s": "maybe"}]`)})
	if err != nil || len(got) != 1 || got[0].Source != "extension:probe" || s.Digest() == "" || !slices.Equal(s.Extra.Artifacts, []string{"probe-*"}) {
		t.Errorf("results = %+v, %v", got, err)
	}
	if did := h.View().List[0].Did; did.Reports != 1 || did.Results != 1 || !strings.Contains(did.Recent[0].Error, "maybe") || did.Recent[0].Repo != "o/r" {
		t.Errorf("did = %+v", did)
	}
	if _, err := s.Read(context.Background(), model.ReportFile{Artifact: "probe-1", Name: "x.probe.json", Content: make([]byte, maxReport+1)}); err != errReportSize {
		t.Errorf("a report of any size: %v", err)
	}
}

func TestWhatIsWrongWithEachKind(t *testing.T) {
	t.Parallel()
	head := "schema: mitoshi.extension/1\nname: x\nversion: \"1\"\ndescription: x\n"
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir(), Programs: true}
	for body, want := range map[string]string{
		"": "extension.yaml:1: the extension adds nothing",
		"links:\n  - {id: a, title: a, on: run, url: \"https://{branch}.test/\"}":                                             "the name of a host",
		"links:\n  - {id: a, title: a, on: run, url: \"javascript:alert(1)\"}":                                                "must start with https://",
		"links:\n  - {id: a, title: a, on: run, url: \"https://a.test/{job}\"}":                                               "a link on a run does not know {job}",
		"links:\n  - {id: a, title: a, on: moon, url: \"https://a.test/\"}":                                                   "on: \"moon\" must be one of",
		"links:\n  - {id: a, title: a, on: run, url: \"https://a.test/{run_id\"}":                                             "a brace that no other closes",
		"links:\n  - {id: a, title: a, url: \"https://a.test/\"}":                                                             "a link needs on",
		"panels:\n  - {id: a, title: a, chart: pie, query: {from: runs, measure: count}}":                                     "chart must be one of",
		"panels:\n  - {id: a, title: a, chart: line, query: {from: runs, measure: count, by: workflow}}":                      "query.by must be one of hour, day, week",
		"panels:\n  - {id: a, title: a, chart: rank, query: {from: moons, measure: count, by: workflow}}":                     "query.from must be one of",
		"panels:\n  - {id: a, title: a, chart: rank, query: {from: findings, measure: duration_p95, by: detector}}":           "query.measure must be one of count",
		"panels:\n  - {id: a, title: a, chart: rank, query: {from: runs, measure: count, by: workflow, where: {job: x}}}":     "query.where must be one of",
		"panels:\n  - {id: a, title: a, chart: rank, query: {from: runs, measure: count, by: workflow, since: 91d}}":          "at most 90d",
		"panels:\n  - {id: a, title: a, chart: bars, query: {from: runs, measure: count, by: hour, since: 8d}}":               "at most 7d with hours",
		"panels:\n  - {id: a, title: a, on: run, chart: rank, query: {from: runs, measure: count, by: workflow}}":             "query.from must be one of findings, jobs, tests",
		"panels:\n  - {id: a, title: a, on: run, chart: line, query: {from: jobs, measure: count, by: day}}":                  "a run has no time axis",
		"panels:\n  - {id: a, title: a, chart: stat, query: {from: runs, measure: count, by: workflow}}":                      "a stat chart takes 0 names, got 1",
		"detectors:\n  - {id: a, exec: /bin/true}":                                                                            "must be a file of the extension",
		"detectors:\n  - {id: a, exec: ../y/run.sh}":                                                                          "must be a file of the extension",
		"detectors:\n  - {id: a, exec: run.sh}":                                                                               "is not in the folder",
		"readers:\n  - {id: a, files: \"[\", format: json, fields: {name: n}, status: {from: s, passed: ok, failed: bad}}":    "is not a pattern",
		"readers:\n  - {id: a, files: \"*\", format: json, fields: {name: n..m}, status: {from: s, passed: ok, failed: bad}}": "fields.name: \"n..m\" is not a path",
		"sinks:\n  - {id: a, url_file: u, body_file: b.json}":                                                                 "has no secrets folder",
		"sinks:\n  - {id: a, url_env: MITOSHI_EXT_A, body_file: b.json}":                                                      "the file \"b.json\" is not in the folder",
	} {
		drop(t, p.Dir, "x", map[string]string{"extension.yaml": head + body + "\n"})
		h.Look(p, false).Keep()
		st := h.View().List[0]
		if st.State != StateBroken || !slices.ContainsFunc(st.Problems, func(q Problem) bool { return strings.Contains(q.Error(), want) }) {
			t.Errorf("%s\n%s %+v, want %q", body, st.State, st.Problems, want)
		}
	}
}

func TestEveryMistakeOfALinkIsNamedAtOnce(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir(), Programs: true}
	drop(t, p.Dir, "x", map[string]string{"extension.yaml": `schema: mitoshi.extension/1
name: x
version: "1"
description: x
links:
  - {id: a, title: a, on: [run, moon, repository], url: "htp://a.test/{job}/{run_id}?at={x"}
`})
	h.Look(p, false).Keep()
	var got []string
	for _, q := range h.View().List[0].Problems {
		said, _, _ := strings.Cut(q.Error(), "; it knows")
		got = append(got, said)
	}
	want := []string{
		"extension.yaml:6: link a: url must start with https:// or http:// and the name of a host, which no place in braces may change",
		"extension.yaml:6: link a: url has a brace that no other closes",
		"extension.yaml:6: link a: url: a link on a run does not know {job}",
		`extension.yaml:6: link a: on: "moon" must be one of job, pull_request, repository, run, test`,
		"extension.yaml:6: link a: url: a link on a repository does not know {job}",
		"extension.yaml:6: link a: url: a link on a repository does not know {run_id}",
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestLinksEscapeWhatTheyAreGiven(t *testing.T) {
	t.Parallel()
	l := Link{URL: "https://logs.test/{owner}/{name}?q={branch}&at={started_at}#{unknown}"}
	got := l.Fill(map[string]string{"owner": "a/b", "name": "..", "branch": "x&y=1 é", "started_at": "2026-01-15T10:00:00Z"})
	if got != "https://logs.test/a%2Fb/..?q=x%26y%3D1%20%C3%A9&at=2026-01-15T10%3A00%3A00Z#" {
		t.Errorf("address = %s", got)
	}
}

func TestAHostThatIsNotThere(t *testing.T) {
	t.Parallel()
	var h *Host
	h.Delivered(notify.Delivery{Extension: "x"})
	h.Close()
	if s := h.Current(); s.Digest() != "" || s.Wants("a", "b") {
		t.Errorf("set = %+v", s)
	}
}

func rowsFor(p Panel) []Row {
	at := sampleTime()
	row := func(h int, workflow, branch string, failed bool, took float64) Row {
		return Row{At: at.Add(-time.Duration(h) * time.Hour), Text: map[string]string{"workflow": workflow, "branch": branch}, Number: map[string]float64{"duration": took}, Passed: !failed, Failed: failed}
	}
	return []Row{row(1, "CI", "main", true, 100), row(2, "CI", "main", false, 200), row(26, "CI", "fix/a", false, 300), row(27, "Docs", "main", false, 10), row(50, "Docs", "", false, 20)}
}

func TestAFailureRateIsOfWhatPassedOrFailed(t *testing.T) {
	t.Parallel()
	p := Panel{ManifestPanel: config.ManifestPanel{ID: "p", Title: "p", From: FromRuns, Chart: "stat", Measure: "failure_rate"}}
	if err := checkPanel(&p.ManifestPanel); err != nil {
		t.Fatal(err)
	}
	cancelled := Row{At: sampleTime().Add(-time.Hour), Text: map[string]string{"conclusion": "cancelled"}}
	a := p.Answer(slices.Values(append(rowsFor(p), cancelled, cancelled)), sampleTime(), 0)
	if a.Values[0][0] == nil || *a.Values[0][0] != 20 {
		t.Errorf("rate = %+v, want 1 of the 5 runs that passed or failed", a.Values)
	}
	if none := p.Answer(slices.Values([]Row{cancelled}), sampleTime(), 0); none.Values[0][0] != nil {
		t.Errorf("rate = %v without a run that passed or failed", *none.Values[0][0])
	}
}

func TestPanelsCount(t *testing.T) {
	t.Parallel()
	text := func(a Answer) string {
		var b strings.Builder
		b.WriteString(a.Unit + " " + strings.Join(a.Rows, ",") + " | " + strings.Join(a.Cols, ",") + " |")
		for _, row := range a.Values {
			for _, v := range row {
				if v == nil {
					b.WriteString(" -")
				} else {
					b.WriteString(" " + textOf(*v))
				}
			}
			b.WriteString(";")
		}
		for _, x := range a.Bins {
			b.WriteString(" " + textOf(x.From) + "-" + textOf(x.To) + ":" + itoa(x.Count))
		}
		return b.String()
	}
	for name, tc := range map[string]struct {
		p    config.ManifestPanel
		want string
	}{
		"a rank":        {config.ManifestPanel{Chart: "rank", Measure: "count", By: []string{"workflow"}}, "count CI,Docs |  | 3; 2;"},
		"a limit":       {config.ManifestPanel{Chart: "rank", Measure: "duration_sum", By: []string{"workflow"}, Limit: 1}, "seconds CI |  | 600;"},
		"a rate":        {config.ManifestPanel{Chart: "stat", Measure: "failure_rate"}, "percent  |  | 20;"},
		"a filter":      {config.ManifestPanel{Chart: "stat", Measure: "count", Where: map[string][]string{"branch": {"FIX/*"}}}, "count  |  | 1;"},
		"a table":       {config.ManifestPanel{Chart: "table", Measure: "duration_p95", By: []string{"workflow", "branch"}}, "seconds CI,Docs | fix/a,main,none | 300 200 -; - 10 20;"},
		"days":          {config.ManifestPanel{Chart: "bars", Measure: "count", By: []string{"day"}, Since: 48 * time.Hour}, "count  | 2026-01-13T00:00:00Z,2026-01-14T00:00:00Z,2026-01-15T00:00:00Z | 1 2 2;"},
		"days of names": {config.ManifestPanel{Chart: "line", Measure: "duration_p50", By: []string{"day", "workflow"}, Since: 48 * time.Hour}, "seconds CI,Docs | 2026-01-13T00:00:00Z,2026-01-14T00:00:00Z,2026-01-15T00:00:00Z | - 300 100; 20 10 -;"},
		"a histogram":   {config.ManifestPanel{Chart: "histogram", Measure: "duration"}, "seconds  |  | 0-20:1 20-40:1 40-60:0 60-80:0 80-100:0 100-120:1 120-140:0 140-160:0 160-180:0 180-200:0 200-220:1 220-240:0 240-260:0 260-280:0 280-300:0 300-320:1"},
	} {
		p := Panel{ManifestPanel: tc.p}
		p.ID, p.Title, p.From = "p", "p", FromRuns
		if err := checkPanel(&p.ManifestPanel); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := text(p.Answer(slices.Values(rowsFor(p)), sampleTime(), 0)); got != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, tc.want)
		}
	}
	p := Panel{ManifestPanel: config.ManifestPanel{ID: "p", Title: "p", From: FromRuns, Chart: "heat", Measure: "count", By: []string{"weekday", "hour_of_day"}}}
	if err := checkPanel(&p.ManifestPanel); err != nil {
		t.Fatal(err)
	}
	a := p.Answer(slices.Values(rowsFor(p)), sampleTime(), 2*time.Hour)
	if len(a.Rows) != 7 || len(a.Cols) != 24 || *a.Values[3][11] != 1 || *a.Values[3][9] != 0 || a.Counted != 5 {
		t.Errorf("heat = %+v", a)
	}
}
