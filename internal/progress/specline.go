package progress

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// FormatSpecs is the progress file of a browser suite: a JSON object per line for its start, for each spec that starts or ends, and for its end.
const FormatSpecs = "specs"

const (
	lineStart = "start"
	lineSpec  = "spec"
	lineEnd   = "end"

	specRunning = "running"
	maxTookMS   = 1e12
)

var (
	specSchemas = []string{"vtc.spec.progress/1", "mitoshi.spec.progress/1"}
	schemaMark  = []byte("spec.progress/")
	lineHeads   = [][]byte{[]byte(`{"schema":"`), []byte(`{"type":"`)}
)

type specLine struct {
	Schema      string     `json:"schema"`
	Type        string     `json:"type"`
	At          string     `json:"at"`
	Runner      string     `json:"runner"`
	Shard       float64    `json:"shard"`
	Shards      float64    `json:"shards"`
	Specs       *float64   `json:"specs"`
	Spec        string     `json:"spec"`
	Status      string     `json:"status"`
	DurationMS  *float64   `json:"duration_ms"`
	FromAttempt float64    `json:"from_attempt"`
	Tests       []specTest `json:"tests"`
}

type specTest struct {
	Title      []string `json:"title"`
	Project    string   `json:"project"`
	Status     string   `json:"status"`
	DurationMS *float64 `json:"duration_ms"`
	Retries    *float64 `json:"retries"`
}

func parseSpecLine(line []byte) (specLine, bool) {
	var l specLine
	err := json.Unmarshal(line, &l)
	var wrongType *json.UnmarshalTypeError
	if err == nil || errors.As(err, &wrongType) {
		return l, true
	}
	glued := 0
	for _, head := range lineHeads {
		glued = max(glued, bytes.LastIndex(line, head))
	}
	if glued == 0 {
		return specLine{}, false
	}
	return parseSpecLine(line[glued:])
}

func isSpecs(head []byte) bool {
	first, _, _ := bytes.Cut(head, []byte("\n"))
	if !bytes.Contains(first, schemaMark) {
		return false
	}
	l, ok := parseSpecLine(bytes.TrimSpace(first))
	return ok && slices.Contains(specSchemas, l.Schema)
}

func whole(v float64) int {
	if v > 0 {
		return int(min(v, model.MaxSuiteCount))
	}
	return 0
}

func millis(v *float64) *int64 {
	if v == nil || *v < 0 || *v > maxTookMS {
		return nil
	}
	n := int64(*v)
	return &n
}

func seconds(ms *int64) float64 {
	if ms == nil {
		return 0
	}
	return float64(*ms) / 1000
}
