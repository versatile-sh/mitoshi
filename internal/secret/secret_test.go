package secret_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/secret"
)

func TestReadTakesAVariableOrAFileAndNeverQuotesIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, body := range map[string]string{"good": " value \n", "empty": "\n", "big": strings.Repeat("s3cret", 1000)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	getenv := func(k string) string { return map[string]string{"TOKEN": " kept as it is "}[k] }
	for _, c := range []struct {
		ref        secret.Ref
		value, err string
	}{
		{secret.Ref{Env: "TOKEN"}, " kept as it is ", ""},
		{secret.Ref{Env: "NOTHING"}, "", "environment variable NOTHING is empty"},
		{secret.Ref{File: "good"}, "value", ""},
		{secret.Ref{File: "empty"}, "", "is empty"},
		{secret.Ref{File: "big"}, "", "is larger than 4096 bytes"},
		{secret.Ref{File: "missing"}, "", "cannot be read"},
		{secret.Ref{File: "."}, "", "cannot be read"},
	} {
		got, err := c.ref.In(dir).Read(getenv)
		if got != c.value || (err == nil) != (c.err == "") || err != nil && (!strings.Contains(err.Error(), c.err) || strings.Contains(err.Error(), "s3cret")) {
			t.Errorf("%+v: %q, %v", c.ref, got, err)
		}
	}
}

func TestCheckRefusesWhatIsNoPlace(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		ref  secret.Ref
		want string
	}{
		{secret.Ref{Env: "A", File: "b"}, "use url_env or url_file, not both"},
		{secret.Ref{Env: "https://hooks.example/x"}, "url_env must name an environment variable"},
		{secret.Ref{File: "a\nb"}, "url_file must be the path of a file"},
	} {
		if err := c.ref.Check("url"); err == nil || err.Error() != c.want {
			t.Errorf("%+v: %v", c.ref, err)
		}
	}
	if err := (secret.Ref{File: "keys/url"}).Check("url"); err != nil {
		t.Error(err)
	}
}
