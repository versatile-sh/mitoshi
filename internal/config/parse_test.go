package config

import (
	"encoding/json"
	"testing"
)

func TestToJSONQuotingMatchesYAMLSubset(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		src  string
		want string
	}{
		"json slash escape":         {`a: "x\/y"`, `{"a":"x/y"}`},
		"apostrophe in flow scalar": {"a: [it's, fine]", `{"a":["it's","fine"]}`},
		"raw tab in quotes":         {"a: \"x\ty\"", `{"a":"x\ty"}`},
		"quoted flow item":          {`a: ["b, c", d]`, `{"a":["b, c","d"]}`},
	} {
		got, err := ToJSON([]byte(tc.src))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(got) != tc.want {
			t.Errorf("%s: got %s want %s", name, got, tc.want)
		}
	}
}

func FuzzToJSON(f *testing.F) {
	for _, seed := range []string{"a: 1", "a: [b, 'c']", "a:\n  - b\n  - \"c\"", "a: {b: it's}", "\"", "[", "a: \"\\"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		out, err := ToJSON(src)
		if err == nil && !json.Valid(out) {
			t.Fatalf("ToJSON produced invalid JSON for %q: %s", src, out)
		}
	})
}
