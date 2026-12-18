package server

import "testing"

func TestResolveStoreDSN(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "MITOSHI_DATABASE_URL" {
				return v
			}
			return ""
		}
	}
	cases := []struct{ flag, env, want string }{
		{"memory", "postgres://x", "memory"},
		{"", "postgres://x/db", "postgres://x/db"},
		{"", "", "file:/state/store"},
	}
	for _, c := range cases {
		if got := resolveStoreDSN(c.flag, env(c.env), "/state"); got != c.want {
			t.Fatalf("resolveStoreDSN(%q, %q) = %q, want %q", c.flag, c.env, got, c.want)
		}
	}
}
