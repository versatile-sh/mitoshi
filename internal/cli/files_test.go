package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestAFileThatIsNotThereSaysWhereAndWhichIsNear(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join("deploy", "blue"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mitoshi.yaml", filepath.Join("deploy", "server.yaml")} {
		if err := os.WriteFile(name, []byte("repos: []\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ci := filepath.Join("ci", "build.yml")
	for _, c := range []struct {
		name  string
		meant []string
		want  string
	}{
		{"mitoshi.yml", nil, "there is no file mitoshi.yml in " + dir + "; did you mean mitoshi.yaml?"},
		{"deploy/sever.yaml", nil, "there is no file sever.yaml in " + dir + "/deploy; did you mean deploy/server.yaml?"},
		{"other.toml", nil, "there is no file other.toml in " + dir},
		{"gone/other.yaml", nil, "there is no folder " + dir + "/gone"},
		{"deploy", nil, "deploy is a folder; name a file in it"},
		{"build.yml", []string{"ci/test.yml", ci}, "there is no file build.yml in " + dir + "; did you mean ci/build.yml?"},
		{"release.yml", []string{"ci/test.yml", ci}, "there is no file release.yml in " + dir + "; there is ci/test.yml, ci/build.yml"},
	} {
		_, err := os.ReadFile(c.name)
		if err = Unread(c.name, err, c.meant...); err.Error() != c.want {
			t.Errorf("%s: %v, want %s", c.name, err, c.want)
		}
	}
	if b, err := ReadFile("mitoshi.yaml"); err != nil || string(b) != "repos: []\n" {
		t.Errorf("%q, %v", b, err)
	}
	if _, err := ReadFile("none"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cause is gone: %v", err)
	}
	if err := Unread("mitoshi.yaml", &fs.PathError{Op: "open", Path: "mitoshi.yaml", Err: fs.ErrPermission}); err.Error() != "mitoshi.yaml cannot be read: permission denied" {
		t.Errorf("without the right to read it: %v", err)
	}
}
