package auth

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

const b64url = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func TestUnsignRejectsEveryAlteredLastCharacter(t *testing.T) {
	t.Parallel()
	a := &Auth{Keys: secrets.FixedRing([]byte("0123456789abcdef0123456789abcdef"))}
	for _, payload := range []string{"alice", "bob|1735000000", "x"} {
		v := a.sign(payload)
		if got, ok := a.Unsign(v); !ok || got != payload {
			t.Fatalf("valid value %q: got %q, %v", v, got, ok)
		}
		p, s, _ := strings.Cut(v, ".")
		for _, c := range b64url {
			for _, part := range []string{"payload", "signature"} {
				pp, ss := p, s
				if part == "payload" {
					if rune(pp[len(pp)-1]) == c {
						continue
					}
					pp = pp[:len(pp)-1] + string(c)
				} else {
					if rune(ss[len(ss)-1]) == c {
						continue
					}
					ss = ss[:len(ss)-1] + string(c)
				}
				if _, ok := a.Unsign(pp + "." + ss); ok {
					t.Fatalf("%s last character %q accepted for payload %q", part, c, payload)
				}
			}
		}
	}
}
