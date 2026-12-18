package redact

import (
	"strings"
	"testing"
)

func TestRedactEveryBuiltInPattern(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, in, secret, want string }{
		{"github token", "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "abcdefghijklmnopqrstuvwxyz", "[redacted]"},
		{"github pat", "github_pat_11ABCDEFG0123456789_abcdefghijklmnop", "11ABCDEFG0123456789", "[redacted]"},
		{"aws key", "AKIAABCDEFGHIJKLMNOP", "ABCDEFGHIJKLMNOP", "[redacted]"},
		{"slack token", "xoxb-1234567890-abcdefghij", "1234567890", "[redacted]"},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnop", "abcdefghijklmnop", "[redacted]"},
		{"bearer", "Authorization: Bearer abcdefghijklmnop12345678", "abcdefghijklmnop12345678", "Authorization: [redacted]"},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----\nMIIabc\n-----END RSA PRIVATE KEY-----", "MIIabc", "[redacted]"},
		{"assignment", "password=hunter2hunter2", "hunter2hunter2", "password=[redacted]"},
		{"quoted assignment", `API_TOKEN: "abcdef1234567890abcdef"`, "abcdef1234567890", "API_TOKEN: [redacted]"},
		{"url credentials", "https://user:pa55w0rd@host/x", "pa55w0rd", "https://user:[redacted]@host/x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := Redact(c.in)
			if strings.Contains(got, c.secret) || got != c.want && !strings.Contains(got, c.want) {
				t.Fatalf("Redact(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestRedactLeavesPlainTextAndSecretReferences(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"plain text with no secret", "token: ${{ secrets.NPM_TOKEN }}", "user@example.com"} {
		if got := Redact(in); got != in {
			t.Errorf("Redact(%q) = %q", in, got)
		}
	}
}

func TestZeroRedactorEqualsBuiltIn(t *testing.T) {
	t.Parallel()
	r, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	in := "x ghp_abcdefghijklmnopqrstuvwxyz0123456789 mail a@b.io"
	if r.Redact(in) != Redact(in) {
		t.Fatalf("zero options differ: %q vs %q", r.Redact(in), Redact(in))
	}
	var nilR *Redactor
	if nilR.Redact(in) != Redact(in) {
		t.Fatal("nil redactor differs from built-in")
	}
}

func TestRedactorExtraPatternsAndEmail(t *testing.T) {
	t.Parallel()
	r, err := New(Options{ExtraPatterns: []string{`ACME-[0-9]{6}`}, MaskEmail: true})
	if err != nil {
		t.Fatal(err)
	}
	got := r.Redact("ticket ACME-123456 from dev.one+ci@corp.example.com")
	if got != "ticket [redacted] from [redacted]" {
		t.Fatalf("got %q", got)
	}
}

func TestNewRejectsBadPatterns(t *testing.T) {
	t.Parallel()
	many := make([]string, MaxExtraPatterns+1)
	for i := range many {
		many[i] = "x"
	}
	cases := map[string][]string{
		"invalid":       {`(unclosed`},
		"lookahead":     {`(?=x)x`},
		"too long":      {strings.Repeat("a", MaxPatternLen+1)},
		"empty":         {"  "},
		"matches empty": {`a*`},
		"too many":      many,
	}
	for name, ps := range cases {
		if _, err := New(Options{ExtraPatterns: ps}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if _, err := New(Options{ExtraPatterns: []string{strings.Repeat("a", MaxPatternLen)}}); err != nil {
		t.Errorf("pattern at the cap: %v", err)
	}
}
