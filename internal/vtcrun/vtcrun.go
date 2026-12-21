// Package vtcrun reads vtc run records (schema vtc.run/1) from the job artifact the sampler uploads and maps them into the tests model.
// The decoder owns the documented shape only; it bounds every input and never panics on hostile data.
package vtcrun

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// Dir is the folder of the sampler artifact that holds the run records.
	Dir = "vtc"
	// File is the name of a run record inside its run folder.
	File = "run.json"
	// MaxRecordBytes is the largest run record that is decoded.
	MaxRecordBytes = 8 << 20
	// MaxUnits is the most packages and tests kept from one record.
	MaxUnits = 20000

	maxEntries        = 16
	maxTotal          = 32 << 20
	maxEntriesScanned = 1000
	maxHints          = 50
	maxText           = 512

	schemaCurrent = "vtc.run/1"
	schemaLegacy  = "shinsoku.run/1"
)

// ErrSchema reports a record whose schema is not vtc.run/1 or its legacy name.
var ErrSchema = errors.New("vtcrun: unknown schema")

// ErrTooLarge reports a record or an archive over a limit.
var ErrTooLarge = errors.New("vtcrun: input too large")

type wireUnit struct {
	Name    string `json:"name"`
	Package string `json:"package"`
	Outcome string `json:"outcome"`
	MS      int64  `json:"ms"`
	Cached  bool   `json:"cached"`
	Retries int    `json:"retries"`
	Flaky   string `json:"flaky"`
}

type wireRecord struct {
	Schema string `json:"schema"`
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Gate   string `json:"gate"`
	Task   string `json:"task"`
	Shard  *struct {
		Index int `json:"index"`
		Of    int `json:"of"`
	} `json:"shard"`
	Git struct {
		Commit string `json:"commit"`
		Branch string `json:"branch"`
	} `json:"git"`
	Start      time.Time  `json:"start"`
	WallMS     int64      `json:"wall_ms"`
	CPUMS      int64      `json:"cpu_ms"`
	PeakRSSKiB int64      `json:"peak_rss_kib"`
	Status     string     `json:"status"`
	Packages   []wireUnit `json:"packages"`
	Tests      []wireUnit `json:"tests"`
	Cache      struct {
		Units   int   `json:"units"`
		Hits    int   `json:"hits"`
		SavedMS int64 `json:"saved_ms_est"`
	} `json:"cache"`
	Flaky []struct {
		Name    string `json:"name"`
		Package string `json:"package"`
		Label   string `json:"label"`
	} `json:"flaky"`
	Hints []struct {
		Kind     string `json:"kind"`
		Subject  string `json:"subject"`
		ImpactMS int64  `json:"impact_ms"`
		Detail   string `json:"detail"`
	} `json:"hints"`
}

// Record is one decoded run record: its summary and the test cases it holds.
type Record struct {
	Run   model.VTCRun
	Cases []model.TestCase
}

// Decode reads one run record; a schema other than vtc.run/1 (or shinsoku.run/1) is ErrSchema and a record over MaxRecordBytes is ErrTooLarge.
// Numbers are clamped to zero or above and text is clipped, so a hostile record cannot skew a report or grow it.
func Decode(data []byte) (Record, error) {
	if len(data) > MaxRecordBytes {
		return Record{}, ErrTooLarge
	}
	var w wireRecord
	if err := json.Unmarshal(data, &w); err != nil {
		return Record{}, err
	}
	if w.Schema != schemaCurrent && w.Schema != schemaLegacy {
		return Record{}, ErrSchema
	}
	run := model.VTCRun{
		ID: clip(w.ID), Kind: clip(w.Kind), Gate: clip(w.Gate), Task: clip(w.Task), Branch: clip(w.Git.Branch), Commit: clip(w.Git.Commit),
		Status: clip(w.Status), Start: w.Start.UTC(), WallMS: pos(w.WallMS), CPUMS: pos(w.CPUMS), PeakRSSKiB: pos(w.PeakRSSKiB),
		CacheUnits: int(min(pos(int64(w.Cache.Units)), MaxUnits*2)), CacheHits: int(min(pos(int64(w.Cache.Hits)), MaxUnits*2)), CacheSavedMS: pos(w.Cache.SavedMS),
	}
	if w.Shard != nil && w.Shard.Of > 0 && w.Shard.Index >= 0 && w.Shard.Index < w.Shard.Of && w.Shard.Of <= 4096 {
		run.ShardIndex, run.ShardOf = w.Shard.Index, w.Shard.Of
	}
	for _, h := range w.Hints {
		if len(run.Hints) == maxHints {
			break
		}
		run.Hints = append(run.Hints, model.VTCHint{Kind: clip(h.Kind), Subject: clip(h.Subject), ImpactMS: pos(h.ImpactMS), Detail: clip(h.Detail)})
	}
	labels := map[string]string{}
	for _, f := range w.Flaky {
		labels[f.Package+"."+f.Name] = f.Label
	}
	var cases []model.TestCase
	for _, u := range w.Tests {
		if len(cases) == MaxUnits {
			break
		}
		cases = append(cases, testCase(u, labels))
		if len(run.Units) < MaxUnits {
			run.Units = append(run.Units, unitOf(u, false))
		}
	}
	for _, u := range w.Packages {
		if len(run.Units) >= MaxUnits {
			break
		}
		run.Units = append(run.Units, unitOf(u, true))
	}
	return Record{Run: run, Cases: cases}, nil
}

func testCase(u wireUnit, labels map[string]string) model.TestCase {
	suite, name := split(u)
	label := cmp.Or(u.Flaky, labels[u.Name])
	status := statusOf(u.Outcome)
	c := model.TestCase{
		Suite: suite, Name: name, DurationS: float64(pos(u.MS)) / 1000, Status: status, Cached: u.Cached, Retries: int(min(pos(int64(u.Retries)), 1000)), Source: model.SourceVTC,
	}
	c.Flaky = label == "flaky" && status != model.TestFailed && status != model.TestError
	return c
}

func split(u wireUnit) (suite, name string) {
	pkg := clip(u.Package)
	n := u.Name
	if pkg != "" {
		if rest, ok := strings.CutPrefix(n, u.Package+"."); ok {
			n = rest
		}
	}
	return pkg, clip(n)
}

func unitOf(u wireUnit, pkg bool) model.VTCUnit {
	key := clip(u.Name)
	if !pkg && u.Package != "" {
		if rest, ok := strings.CutPrefix(u.Name, u.Package+"."); ok {
			key = clip(u.Package + " " + rest)
		}
	}
	st := statusOf(u.Outcome)
	return model.VTCUnit{Key: key, Package: pkg, MS: pos(u.MS), Pass: st == model.TestPassed, Cached: u.Cached}
}

func statusOf(outcome string) model.TestStatus {
	switch strings.ToLower(outcome) {
	case "pass", "passed", "ok":
		return model.TestPassed
	case "fail", "failed":
		return model.TestFailed
	case "error":
		return model.TestError
	}
	return model.TestSkipped
}

func pos(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func clip(s string) string {
	if len(s) > maxText {
		s = s[:maxText]
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	return s
}

func isRecord(name string) bool {
	return path.Base(name) == File && strings.HasPrefix(name, Dir+"/") && !strings.ContainsAny(name, "\\:") && !strings.HasPrefix(name, "/") && !slices.Contains(strings.Split(name, "/"), "..")
}

// ParseZip decodes every vtc/<id>/run.json of an artifact archive; an unknown schema, a malformed record or an unsafe name is skipped with a debug line.
func ParseZip(raw []byte) ([]Record, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	if len(zr.File) > maxEntriesScanned {
		return nil, ErrTooLarge
	}
	var out []Record
	var total uint64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !isRecord(f.Name) {
			continue
		}
		if len(out) >= maxEntries {
			break
		}
		total += f.UncompressedSize64
		if f.UncompressedSize64 > MaxRecordBytes || total > maxTotal {
			slog.Debug("vtc record skipped", "reason", "too large")
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, MaxRecordBytes+1))
		_ = rc.Close()
		if err != nil {
			continue
		}
		rec, err := Decode(data)
		if err != nil {
			slog.Debug("vtc record skipped", "reason", err.Error())
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}

// MergeCases folds a vtc case into the case of the same suite and name already listed, so one test reported by JUnit and by a vtc record, or by
// several records, counts once; the vtc facts (cached, retries, flaky label) are kept and a failure is never hidden by a pass.
func MergeCases(cases []model.TestCase) []model.TestCase {
	index := map[string]int{}
	out := make([]model.TestCase, 0, len(cases))
	for _, c := range cases {
		k := c.Suite + "\x00" + c.Project + "\x00" + c.Name
		i, ok := index[k]
		if !ok {
			index[k] = len(out)
			out = append(out, c)
			continue
		}
		if c.Source != model.SourceVTC && out[i].Source != model.SourceVTC {
			out = append(out, c)
			continue
		}
		prev := out[i]
		if c.Source == model.SourceVTC {
			prev.Source = model.SourceVTC
		}
		prev.Cached = prev.Cached || c.Cached
		prev.Retries = max(prev.Retries, c.Retries)
		if c.Failing() && !prev.Failing() {
			prev.Status = c.Status
		}
		prev.Flaky = (prev.Flaky || c.Flaky) && !prev.Failing()
		if prev.DurationS == 0 {
			prev.DurationS = c.DurationS
		}
		out[i] = prev
	}
	return out
}
