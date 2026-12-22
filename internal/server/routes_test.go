package server

import (
	"flag"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

var updateRoutes = flag.Bool("update-routes", false, "rewrite testdata/routes.golden")

type routeRecorder struct{ patterns []string }

func (r *routeRecorder) Handle(pattern string, _ http.Handler) {
	r.patterns = append(r.patterns, pattern)
}

func (r *routeRecorder) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	r.patterns = append(r.patterns, pattern)
}

func routeOptionSets() []struct {
	name string
	opt  Options
} {
	srv := Options{Mode: core.ModeServer, Repos: []string{"o/r"}}
	withAuth := func(a *auth.Auth) Options {
		o := srv
		o.Auth = a
		return o
	}
	scim := withAuth(&auth.Auth{ClientID: "c", ClientSecret: secrets.Fixed("s")})
	scim.SCIMToken = secrets.Fixed("scim")
	return []struct {
		name string
		opt  Options
	}{
		{"local", Options{Mode: core.ModeLocal, Repos: []string{"o/r"}}},
		{"server-auth", withAuth(&auth.Auth{ClientID: "c", ClientSecret: secrets.Fixed("s")})},
		{"server-auth-scim", scim},
		{"server-auth-device", withAuth(&auth.Auth{ClientID: "c", ClientSecret: secrets.Fixed("s"), Device: &auth.DeviceFlow{ClientID: "c"}})},
		{"server-auth-idp", withAuth(&auth.Auth{IDP: &oidc.IDP{Issuer: "https://idp.example.com", ClientID: "c", ClientSecret: secrets.Fixed("s"), PublicURL: "https://va.example.com"}})},
	}
}

func renderRoutes(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, set := range routeOptionSets() {
		s := newTestServer(t, newFakeHub(), nil, set.opt)
		rec := &routeRecorder{}
		s.routes(rec)
		b.WriteString("# " + set.name + "\n")
		for _, p := range rec.patterns {
			b.WriteString(p + "\n")
		}
	}
	return b.String()
}

func TestRoutesGolden(t *testing.T) {
	const golden = "testdata/routes.golden"
	got := renderRoutes(t)
	if *updateRoutes {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("route table changed; rerun with -update-routes if intended\n--- want\n%s\n--- got\n%s", want, got)
	}
}
