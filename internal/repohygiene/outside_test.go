package repohygiene

import (
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	addressIn  = regexp.MustCompile(`https?://([A-Za-z0-9.{}<>-]+)`)
	hostAlone  = regexp.MustCompile("[\"'`]((?:[a-z0-9-]+\\.)+(?:com|net|org|io|dev|sh|cloud|app|ai))[\"'`]")
	hostInTwo  = regexp.MustCompile("[\"'`]https?://([a-z0-9.-]+\\.)[\"'`] \\+ (\\w+)(?: \\+ [\"'`](\\.[a-z0-9.-]+))?")
	hostInText = regexp.MustCompile(`\b(www\.[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,})`)
	madeUpHost = regexp.MustCompile(`(^|\.)(example(\.(com|org|net))?|test|invalid|localhost)$|^127\.|^0\.0\.0\.0$|^\{?tenant\}?$|\.$`)
	notShipped = regexp.MustCompile(`_test\.go$|\.(test|stories|fixture|e2e)\.tsx?$|/(testdata|testing|fixtures|githubtest)/|/testData\.tsx?$|/web/static/`)
	shippedAs  = []string{".go", ".ts", ".tsx", ".css", ".html", ".js"}
	noAddress  = map[string]string{
		"acme.com": "the example in a field", "erasure.org": "an action of the audit log", "incident.io": "the name of a product",
		"outlook.office.com": "a retired webhook that is refused", "outlook.office365.com": "a retired webhook that is refused",
		"token.actions.<own>": "the enterprise on GHE.com of the configuration",
	}
)

func hostsIn(text string) []string {
	var hosts []string
	for _, form := range []*regexp.Regexp{addressIn, hostAlone, hostInText} {
		for _, found := range form.FindAllStringSubmatch(text, -1) {
			host := strings.NewReplacer("{", "<", "}", ">").Replace(strings.TrimSuffix(found[1], "."))
			if strings.Contains(host, ".") && !madeUpHost.MatchString(found[1]) {
				hosts = append(hosts, host)
			}
		}
	}
	for _, found := range hostInTwo.FindAllStringSubmatch(text, -1) {
		hosts = append(hosts, found[1]+"<"+found[2]+">"+found[3])
	}
	return hosts
}

func outsideAddresses(t *testing.T) map[string]string {
	t.Helper()
	hosts := map[string]string{}
	for _, root := range []string{"internal", "cmd", "web/src", "web/index.html", "web/public/theme.js"} {
		err := fs.WalkDir(repository, root, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || notShipped.MatchString("/"+name) || !slices.Contains(shippedAs, path.Ext(name)) {
				return err
			}
			raw, err := fs.ReadFile(repository, name)
			for _, host := range hostsIn(string(raw)) {
				hosts[host] = name
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return hosts
}

func TestEveryOutsideAddressIsInTheGuide(t *testing.T) {
	t.Parallel()
	const page, heading = "docs/DEPLOY.md", "### Addresses that stay unused\n"
	raw, err := fs.ReadFile(repository, page)
	if err != nil {
		t.Fatal(err)
	}
	_, part, _ := strings.Cut(string(raw), heading)
	part, _, _ = strings.Cut(part, "\n### ")
	named := map[string]bool{}
	for line := range strings.Lines(part) {
		if strings.HasPrefix(line, "| `") {
			first, _, _ := strings.Cut(line[2:], " | ")
			for _, host := range codeIn(first) {
				named[host] = true
			}
		}
	}
	shipped := outsideAddresses(t)
	for host, what := range noAddress {
		if _, ok := shipped[host]; !ok {
			t.Errorf("nothing that is shipped holds %s any more, %s: take it out of this list", host, what)
		}
		delete(shipped, host)
	}
	for _, host := range slices.Sorted(maps.Keys(shipped)) {
		if !named[host] && !named[strings.TrimPrefix(host, "www.")] {
			t.Errorf("%s holds the address %s, and %q of %s does not say who asks it and when", shipped[host], host, strings.TrimSpace(heading), page)
		}
	}
	for _, host := range slices.Sorted(maps.Keys(named)) {
		if _, ok := shipped[host]; !ok {
			t.Errorf("%s names %s, which nothing that is shipped holds", page, host)
		}
	}
}

func TestAnOutsideAddressIsFoundInEveryForm(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		`const api = "https://api.github.com"`:                   "api.github.com",
		`DefaultTenant: "accounts.google.com", Guide: "google"`:  "accounts.google.com",
		`return host === own || (own === 'github.com' && a)`:     "github.com",
		`Issuer: "https://cognito-idp.{region}.amazonaws.com/x"`: "cognito-idp.<region>.amazonaws.com",
		`Try again in a few minutes; www.githubstatus.com says`:  "www.githubstatus.com",
		`Issuer: "https://{tenant}/oidc/2"`:                      "",
		`Tenant: "the Okta domain, as acme.okta.com"`:            "",
		`"https://mitoshi.example.com/run"`:                      "",
		`return "https://token.actions." + own`:                  "token.actions.<own>",
		`endpoint = "https://s3." + region + ".amazonaws.com"`:   "s3.<region>.amazonaws.com",
		`"http://127.0.0.1:7788"`:                                "",
	} {
		if got := slices.Compact(slices.Sorted(slices.Values(hostsIn(text)))); strings.Join(got, " ") != want {
			t.Errorf("%s gives %q, want %q", text, got, want)
		}
	}
}
