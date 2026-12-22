// Package secret reads values that a configuration names but never holds: a variable of the environment, or a file that may change while Mitoshi runs.
package secret

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxFile = 4 << 10

var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// Ref names where one value is; at most one of the two fields is set.
type Ref struct{ Env, File string }

// Set reports whether r names a place.
func (r Ref) Set() bool { return r.Env != "" || r.File != "" }

// Name is the variable or the file, for a message; it is not the value.
func (r Ref) Name() string {
	if r.File != "" {
		return r.File
	}
	return r.Env
}

// Check refuses a name that is no variable, and a value that is named twice; key is the key without _env and _file.
func (r Ref) Check(key string) error {
	switch {
	case r.Env != "" && r.File != "":
		return fmt.Errorf("use %s_env or %s_file, not both", key, key)
	case r.Env != "" && !envName.MatchString(r.Env):
		return fmt.Errorf("%s_env must name an environment variable", key)
	case len(r.File) > 1024 || strings.ContainsAny(r.File, "\x00\n\r"):
		return fmt.Errorf("%s_file must be the path of a file", key)
	}
	return nil
}

// In returns r with a relative file resolved from dir.
func (r Ref) In(dir string) Ref {
	r.File = Resolve(dir, r.File)
	return r
}

// Resolve joins a relative path to dir and leaves an empty or absolute one as it is.
func Resolve(dir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// Read returns the value, of a file without the space around it. An error names the place and never quotes what is there.
func (r Ref) Read(getenv func(string) string) (string, error) {
	if r.File == "" {
		if v := getenv(r.Env); v != "" {
			return v, nil
		}
		return "", fmt.Errorf("environment variable %s is empty", r.Env)
	}
	st, err := os.Stat(r.File)
	if err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("the file %s cannot be read", r.File)
	}
	f, err := os.Open(r.File)
	if err != nil {
		return "", fmt.Errorf("the file %s cannot be read", r.File)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	switch v := strings.TrimSpace(string(b)); {
	case err != nil:
		return "", fmt.Errorf("the file %s cannot be read", r.File)
	case len(b) > maxFile:
		return "", fmt.Errorf("the file %s is larger than %d bytes", r.File, maxFile)
	case v == "":
		return "", fmt.Errorf("the file %s is empty", r.File)
	default:
		return v, nil
	}
}
