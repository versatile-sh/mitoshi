package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
)

func TestServeReadsARepositoryAsPeopleCopyIt(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{
		"acme/web-shop":                     "acme/web-shop",
		"acme/.github":                      "acme/.github",
		"github.com/acme/web-shop":          "acme/web-shop",
		"https://github.com/acme/web-shop":  "acme/web-shop",
		"https://github.com/acme/web-shop/": "acme/web-shop",
		"https://github.com/acme/web-shop/actions/runs/5?pr=7#summary": "acme/web-shop",
		"https://ghes.example.org/acme/web-shop.git":                   "acme/web-shop",
		"git@github.com:acme/web-shop.git":                             "acme/web-shop",
		"ssh://git@github.com:22/acme/web-shop.git":                    "acme/web-shop",
	} {
		if got, err := repoNamed(word); got != want || err != nil {
			t.Errorf("%s: %q, %v", word, got, err)
		}
	}
	for word, want := range map[string]string{
		"acme":                         "acme",
		"acme/":                        "acme",
		"github.com/acme":              "acme",
		"https://github.com/acme":      "acme",
		"https://github.com/orgs/acme": "acme",
		"https://github.com/orgs/acme/repositories": "acme",
		"https://github.com/acme/web-shop":          "acme",
	} {
		if got, err := ownerNamed(word); got != want || err != nil {
			t.Errorf("%s: %q, %v", word, got, err)
		}
	}
	for word, want := range map[string]string{
		"7972":                "127.0.0.1:7972",
		"0":                   "127.0.0.1:0",
		"localhost:80":        "localhost:80",
		"0.0.0.0:7788":        "0.0.0.0:7788",
		"[::1]:7788":          "[::1]:7788",
		"example.org:https":   "example.org:https",
		"192.168.0.7:7788":    "192.168.0.7:7788",
		":7788":               ":7788",
		"box.example.org:443": "box.example.org:443",
	} {
		if got, err := listenAddress(word); got != want || err != nil {
			t.Errorf("%s: %q, %v", word, got, err)
		}
	}
}

func TestServeSaysHowToWriteWhatItCannotRead(t *testing.T) {
	for _, name := range []string{"HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR", "GH_CONFIG_DIR"} {
		t.Setenv(name, t.TempDir())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--repo", "web-shop"}, `mitoshi serve: invalid value "web-shop" for --repo: its owner is missing, write owner/web-shop.`},
		{[]string{"--repo", "https://github.com/acme"}, `mitoshi serve: invalid value "https://github.com/acme" for --repo: that is an owner, follow all of its repositories with --org acme.`},
		{[]string{"--repo", "acme/web shop"}, `mitoshi serve: invalid value "acme/web shop" for --repo: write owner/name, or the address of the repository.`},
		{[]string{"--repo", ""}, `mitoshi serve: invalid value "" for --repo: write owner/name, or the address of the repository.`},
		{[]string{"--org", "acme/web-shop"}, `mitoshi serve: invalid value "acme/web-shop" for --org: that is one repository, follow it with --repo acme/web-shop.`},
		{[]string{"--org", "acme,widgets"}, `mitoshi serve: invalid value "acme,widgets" for --org: write the name or the address of one organization or user, and repeat --org for the next.`},
		{[]string{"--github-budget", "500"}, "mitoshi serve: --github-budget is a percentage of your GitHub limit, from 1 to 100."},
		{[]string{"--max-repos", "0"}, "mitoshi serve: --max-repos is a number from 1 to 200. To follow only what --repo names, use --discover=false."},
		{[]string{"--addr", "localhost"}, `mitoshi serve: --addr takes a port, or an address with one such as 127.0.0.1:7788, not "localhost".`},
		{[]string{"--addr", "0.0.0.0:7788"}, "mitoshi: 0.0.0.0:7788 can be reached from other machines. Add --allow-remote if you want that: the page then asks for the access link that is printed here."},
	} {
		var errb strings.Builder
		code := MainServe(ctx, append([]string{"--addr", "127.0.0.1:0", "--store", "memory"}, c.args...), &errb, &errb)
		if first, _, _ := strings.Cut(errb.String(), "\n"); code != 2 || first != c.want {
			t.Errorf("%q: exit %d, %q", c.args, code, errb.String())
		}
	}
	if _, err := openStore("/srv/mitoshi"); err == nil || err.Error() != `"/srv/mitoshi" is no place to keep what was read: for a folder write --store file:/srv/mitoshi, and to keep nothing --store memory` {
		t.Errorf("a plain folder: %v", err)
	}
}

func TestWhatNobodyNamedIsToldApart(t *testing.T) {
	t.Parallel()
	followed := []string{"acme/api", "acme/web", "ana/notes", "local/ana"}
	if got := notNamed(followed, []string{"Acme/Web"}); !slices.Equal(got, []string{"acme/api", "ana/notes"}) {
		t.Errorf("found %v", got)
	}
	if len(followed) != 4 || followed[1] != "acme/web" {
		t.Errorf("the list itself changed: %v", followed)
	}
}

func TestTheFirstOwnerIsTheOneThatWasNamed(t *testing.T) {
	t.Parallel()
	found := func(repos ...string) *fleet.LocalDiscovery {
		list := make([]discover.Repo, len(repos))
		for i, name := range repos {
			list[i] = discover.Repo{Name: name, PushedAt: time.Unix(int64(1700000000-i), 0)}
		}
		ctx, stop := context.WithCancel(t.Context())
		d := &fleet.LocalDiscovery{
			Finder: discover.New(discover.Options{}), Pins: func() []string { return nil }, OnDemand: true,
			List: func(context.Context, int) ([]discover.Repo, bool, error) { return list, false, nil },
			Told: func(discover.Result, error) { stop() },
			Add:  func(string) bool { return false },
		}
		d.Run(ctx)
		return d
	}
	for name, c := range map[string]struct {
		asked, followed []string
		found           *fleet.LocalDiscovery
		want            string
	}{
		"nothing is followed":                         {nil, nil, nil, ""},
		"named when it was started":                   {[]string{"zed/app"}, []string{"zed/app", "acme/web"}, found("beta/api", "ana/notes"), "zed"},
		"named in the configuration, more were found": {nil, []string{"acme/web"}, found("beta/api", "ana/notes"), "beta"},
		"named in the configuration, nothing found":   {nil, []string{"acme/web"}, found(), "acme"},
		"only named ones are followed":                {nil, []string{"zed/app", "acme/web"}, nil, "zed"},
		"found":                                       {nil, nil, found("beta/api", "ana/notes"), "beta"},
	} {
		if got := firstOwner(c.asked, c.followed, c.found); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
