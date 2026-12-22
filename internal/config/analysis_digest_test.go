package config

import "testing"

func TestTheAnalysisDigestFollowsWhatAnAnalysisReads(t *testing.T) {
	t.Parallel()
	digest := func(text string) string {
		t.Helper()
		c, err := Parse("mitoshi.yaml", []byte(text), func(string) string { return "" })
		if err != nil {
			t.Fatal(err)
		}
		return c.AnalysisDigest()
	}
	for _, text := range []string{"# nothing\n", "repos: [o/r]\nfeatures: { prs: false }\nsinks:\n  - { type: webhook, url_env: HOOK }\n"} {
		if got := digest(text); got != "" {
			t.Errorf("%q has the digest %s, want none", text, got)
		}
	}
	seen := map[string]string{}
	for _, text := range []string{
		"thresholds:\n  PAR001: { ratio: 2 }\n", "thresholds:\n  PAR001: { ratio: 3 }\n", "disable: [PAR001]\n", "cost: { prices: { my-runner: 0.02 } }\n",
		"rules:\n  - { id: A01, title: a, severity: low, when: { duration_s: \">1\" } }\n", "rules:\n  - { id: A01, title: a, severity: high, when: { duration_s: \">1\" } }\n",
	} {
		got := digest(text)
		if was, taken := seen[got]; taken || got == "" || digest(text+"repos: [o/r]\n") != got {
			t.Errorf("%q has the digest %q, as %q has, or it does not stay the same", text, got, was)
		}
		seen[got] = text
	}
}
