package governance

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func TestLinkTimeVariablesMatchBuildScripts(t *testing.T) {
	t.Parallel()
	_, _, _ = &buildVersion, &buildCommit, &buildProvenance
	pkg := reflect.TypeOf(Handlers{}).PkgPath()
	root := repoRoot(t)
	want := map[string][]string{
		"tools/release/archives.sh": {"buildVersion", "buildCommit"},
		"deploy/Dockerfile":         {"buildVersion"},
	}
	for f, names := range want {
		raw, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if !strings.Contains(string(raw), "-X "+pkg+"."+name+"=") {
				t.Errorf("%s does not set -X %s.%s", f, pkg, name)
			}
		}
	}
}
