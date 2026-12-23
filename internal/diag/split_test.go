package diag

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type splitCase struct {
	Name    string   `json:"name"`
	Skipped int      `json:"skipped"`
	Steps   []string `json:"steps"`
	Log     []string `json:"log"`
	Want    []string `json:"want"`
}

var stepLine = regexp.MustCompile(`^(\d+) (\w+) (?:(\d+)-(\d+)|-) (.+)$`)

func secondOf(t *testing.T, s string) time.Time {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return t0.Add(time.Duration(n) * time.Second)
}

func (c splitCase) steps(t *testing.T) []model.Step {
	t.Helper()
	out := make([]model.Step, 0, len(c.Steps))
	for _, l := range c.Steps {
		m := stepLine.FindStringSubmatch(l)
		if m == nil {
			t.Fatalf("step %q", l)
		}
		n, _ := strconv.Atoi(m[1])
		s := model.Step{Number: n, Name: m[5], Status: model.StatusCompleted, Conclusion: model.Conclusion(m[2])}
		if m[3] != "" {
			from, to := secondOf(t, m[3]).Add(300*time.Millisecond), secondOf(t, m[4]).Add(900*time.Millisecond)
			s.StartedAt, s.CompletedAt = &from, &to
		}
		out = append(out, s)
	}
	return out
}

func (c splitCase) log(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, l := range c.Log {
		at, text, _ := strings.Cut(l, " ")
		if at != "-" {
			b.WriteString(secondOf(t, at).Add(100*time.Millisecond).Format("2006-01-02T15:04:05.0000000Z") + " ")
		}
		b.WriteString(text + "\n")
	}
	return b.String()
}

func TestSplitGivesEachStepItsLinesAsTheWebAppDoes(t *testing.T) {
	t.Parallel()
	var cases []splitCase
	if err := json.Unmarshal([]byte(read(t, "steps.json")), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, s := range Split(c.log(t), c.Skipped, c.steps(t)) {
				got = append(got, fmt.Sprintf("%d: %d-%d", s.Step, s.First, s.First+len(s.Lines)-1))
			}
			if !slices.Equal(got, c.Want) {
				t.Errorf("got  %v\nwant %v", got, c.Want)
			}
		})
	}
}
