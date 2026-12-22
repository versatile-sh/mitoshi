package web

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEveryBuildHasAPageAtItsAddress(t *testing.T) {
	t.Parallel()
	page, err := fs.ReadFile(FS(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if says := strings.Contains(string(page), "This build has no dashboard"); says == HasDashboard() {
		t.Errorf("the page says it has no dashboard: %t, and the build has one: %t", says, HasDashboard())
	}
}

func TestThePageOfABareBuildHasItsFiles(t *testing.T) {
	t.Parallel()
	page, err := none.ReadFile("none/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `href="/none.css"`) || strings.Contains(string(page), "<style") {
		t.Error("the page has to take its style from none.css: the policy of the server blocks a style inside it")
	}
	if _, err := none.ReadFile("none/none.css"); err != nil {
		t.Error(err)
	}
}
