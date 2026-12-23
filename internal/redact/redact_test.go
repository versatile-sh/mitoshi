package redact

import (
	"math/rand/v2"
	"slices"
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

func TestNoTextThatMatchesIsSkipped(t *testing.T) {
	t.Parallel()
	pieces := []string{
		"ghp_", "ghr_", "github_pat_", "AKIA", "ASIA", "asia", "xoxb-", "xox", "eyJ", ".abcdefgh.ABCDEFGH",
		"Bearer ", "bEaReR\t", "bearer", "-----BEGIN RSA PRIVATE KEY-----", "-----BEGIN ", "-----END RSA PRIVATE KEY-----",
		"token", "to\u212aen", "\u017fecret", "PASSWORD", "api-key", "=", ": ", "HTTPS://user:", "http://", "@", "/", " ", "\n", `"`, "'",
		"${{ secrets.X }}", "ABCDEFGHIJKLMNOP", "abcdefghijklmnop01234567",
	}
	patterns := append(slices.Clone(secretPatterns), assignment, urlAuth)
	matched := make([]int, len(patterns))
	random := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		var text strings.Builder
		for range 1 + random.IntN(12) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		for i, p := range patterns {
			if !p.re.MatchString(text.String()) {
				continue
			}
			matched[i]++
			if !p.mayMatch(text.String()) {
				t.Fatalf("%q matches %s, but Redact would skip it", text.String(), p.re)
			}
		}
	}
	for i, n := range matched {
		if n < 10 {
			t.Errorf("only %d texts matched %s, so they prove nothing about it", n, patterns[i].re)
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
