package auth

import "testing"

func TestAPersonIsNamedTheSameAtEverySignIn(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		session Session
		want    string
	}{
		"by the subject of the provider": {Session{provider: "okta", sub: "00u1", login: "Amy"}, "okta\x0000u1"},
		"by the login without a subject": {Session{provider: "github", login: "Amy"}, "github\x00amy"},
	} {
		if got := tc.session.Person(); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
