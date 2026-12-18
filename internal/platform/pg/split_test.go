package pg

import (
	"reflect"
	"testing"
)

func TestSplitStatements(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"two statements", "SELECT 1; SELECT 2;", []string{"SELECT 1", "SELECT 2"}},
		{"no trailing semicolon", "SELECT 1", []string{"SELECT 1"}},
		{"line comment", "-- note; here\nSELECT 1; -- tail", []string{"SELECT 1"}},
		{"nested block comment", "/* a /* b; */ c; */ SELECT 1;", []string{"SELECT 1"}},
		{"semicolon in string", "SELECT 'a;b''c'; SELECT 2", []string{"SELECT 'a;b''c'", "SELECT 2"}},
		{"semicolon in identifier", `SELECT "a;b"; SELECT 2`, []string{`SELECT "a;b"`, "SELECT 2"}},
		{"escape string", `SELECT E'a\';b'; SELECT 2`, []string{`SELECT E'a\';b'`, "SELECT 2"}},
		{"dollar body", "DO $$ BEGIN PERFORM 1; END $$; SELECT 2;", []string{"DO $$ BEGIN PERFORM 1; END $$", "SELECT 2"}},
		{"tagged and nested dollar", "SELECT $a$ x; $b$ y; $b$ $a$; SELECT 2;", []string{"SELECT $a$ x; $b$ y; $b$ $a$", "SELECT 2"}},
		{"parameter is not a tag", "SELECT $1; SELECT $2;", []string{"SELECT $1", "SELECT $2"}},
		{"only comments", "-- a\n/* b */\n", nil},
		{"concurrently", "CREATE INDEX CONCURRENTLY IF NOT EXISTS i ON t (a);\n", []string{"CREATE INDEX CONCURRENTLY IF NOT EXISTS i ON t (a)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := SplitStatements(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseMode(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]Mode{"": Auto, "auto": Auto, "verify": Verify, "off": Off} {
		got, err := ParseMode(in)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseMode("sometimes"); err == nil {
		t.Error("an unknown mode must be refused")
	}
}
