package textx

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDurationReadsAsInTheWebApp(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../web/src/lib/duration.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][2]any
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no case was read")
	}
	for _, c := range cases {
		seconds, _ := c[0].(float64)
		if got := Duration(seconds); got != c[1] {
			t.Errorf("Duration(%v) = %q, want %q", c[0], got, c[1])
		}
	}
}
