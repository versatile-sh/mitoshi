package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestARunNamesTheJiraProjectOfItsRepositoryOnly(t *testing.T) {
	t.Parallel()
	const entry = "issues: { jira: [{ site: \"https://acme.atlassian.net\", project: 10000, issue_type: 10004, repos: [%s] }] }\n"
	for repos, want := range map[string]*model.JiraProject{
		`"o/*"`:     {Site: "https://acme.atlassian.net", Project: 10000, IssueType: 10004},
		`"other/*"`: nil,
	} {
		conf, err := config.Parse("x.yaml", []byte(strings.Replace(entry, "%s", repos, 1)), nil)
		if err != nil {
			t.Fatal(err)
		}
		h := browserServer(t, newBrowserFake(t), func(s *Server) { s.opt.Actions = conf })
		got := browserJSON[model.E2ERunReport](t, h, "/api/run/e2e?repo=o/r&id=1").Jira
		if (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("repos %s: jira = %+v, want %+v", repos, got, want)
		}
	}
	h := browserServer(t, newBrowserFake(t), nil)
	if body := do(h, http.MethodGet, "/api/run/e2e?repo=o/r&id=1", nil).Body.String(); strings.Contains(body, "jira") {
		t.Errorf("a server without a tracker names one: %s", body)
	}
}
