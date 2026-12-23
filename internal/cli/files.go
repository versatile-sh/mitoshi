package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type unreadError struct {
	text string
	err  error
}

func (e *unreadError) Error() string { return e.text }

func (e *unreadError) Unwrap() error { return e.err }

// ReadFile reads the file that somebody named; its error is the one of Unread.
func ReadFile(name string) ([]byte, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, Unread(name, err)
	}
	return b, nil
}

// Unread says why the file that somebody named cannot be read, where it was looked for, and which file they may have meant.
// Meant are files of another folder that the name can stand for.
func Unread(name string, err error, meant ...string) error {
	if st, wrong := os.Stat(name); wrong == nil && st.IsDir() {
		return &unreadError{name + " is a folder; name a file in it", err}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		cause := err
		if at, ok := errors.AsType[*fs.PathError](err); ok {
			cause = at.Err
		}
		return &unreadError{fmt.Sprintf("%s cannot be read: %v", name, cause), err}
	}
	where, wrong := filepath.Abs(filepath.Dir(name))
	if wrong != nil {
		where = filepath.Dir(name)
	}
	if _, wrong := os.Stat(where); wrong != nil {
		return &unreadError{"there is no folder " + where, err}
	}
	text := fmt.Sprintf("there is no file %s in %s", filepath.Base(name), where)
	if near := Near(name, meant...); near != "" {
		text += "; did you mean " + near + "?"
	} else if len(meant) > 0 {
		text += "; there is " + strings.Join(meant, ", ")
	}
	return &unreadError{text, err}
}

// Near returns the file beside name, else the one of meant, that has almost the same name, or "" when none has.
func Near(name string, meant ...string) string {
	folder, base := filepath.Split(name)
	entries, _ := os.ReadDir(filepath.Dir(name))
	var beside []string
	for _, e := range entries {
		if !e.IsDir() {
			beside = append(beside, e.Name())
		}
	}
	if near := Closest(base, beside); near != "" {
		return folder + near
	}
	if i := slices.IndexFunc(meant, func(other string) bool { return Closest(base, []string{filepath.Base(other)}) != "" }); i >= 0 {
		return meant[i]
	}
	return ""
}
