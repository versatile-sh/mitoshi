// Package secrets holds values that come from a variable or a file, and picks up a changed file without a restart.
package secrets

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	maxBytes     = 64 << 10
	defaultEvery = 2 * time.Second
)

// Value is one secret; a value from a file follows the file, and keeps its last good text while the file cannot be used.
type Value struct {
	path  string
	check func(string) error
	every time.Duration
	now   func() time.Time

	mu     sync.Mutex
	text   string
	seen   os.FileInfo
	looked time.Time
	warn   func(error)
	warned string
}

// Fixed is a value that never changes, as one read from a variable.
func Fixed(text string) *Value { return &Value{text: text} }

// File reads path now and again whenever it changes; check refuses a text that cannot be used.
func File(path string, check func(string) error) (*Value, error) {
	v := &Value{path: path, check: check, every: defaultEvery, now: time.Now}
	text, info, err := v.read()
	if err != nil {
		return nil, err
	}
	v.text, v.seen, v.looked = text, info, v.now()
	return v, nil
}

// FromFile reports whether the value follows a file.
func (v *Value) FromFile() bool { return v != nil && v.path != "" }

// Every sets the shortest time between two looks at the file.
func (v *Value) Every(d time.Duration) {
	if v == nil {
		return
	}
	v.mu.Lock()
	v.every = d
	v.mu.Unlock()
}

// OnError sets who hears, once per cause, that a changed file could not be used; the error never holds the text.
func (v *Value) OnError(fn func(error)) {
	if v == nil {
		return
	}
	v.mu.Lock()
	v.warn = fn
	v.mu.Unlock()
}

// Get is the current text, empty for a nil value.
func (v *Value) Get() string {
	if v == nil {
		return ""
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.path == "" {
		return v.text
	}
	if now := v.now(); now.Sub(v.looked) >= v.every || now.Before(v.looked) {
		v.looked = now
		v.follow()
	}
	return v.text
}

// Lines are the lines of the current text that are not empty.
func (v *Value) Lines() []string {
	var out []string
	for line := range strings.Lines(v.Get()) {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (v *Value) follow() {
	info, err := os.Stat(v.path)
	if err == nil && v.seen != nil && os.SameFile(info, v.seen) && info.ModTime().Equal(v.seen.ModTime()) && info.Size() == v.seen.Size() {
		return
	}
	text, info, err := v.read()
	if err != nil {
		v.report(err)
		return
	}
	v.text, v.seen, v.warned = text, info, ""
}

func (v *Value) report(err error) {
	if v.warn == nil || v.warned == err.Error() {
		return
	}
	v.warned = err.Error()
	v.warn(err)
}

func (v *Value) read() (string, os.FileInfo, error) {
	f, err := os.Open(v.path)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", v.path, cause(err))
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", v.path, cause(err))
	}
	if info.IsDir() {
		return "", nil, fmt.Errorf("%s is a folder", v.path)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", v.path, cause(err))
	}
	if len(raw) > maxBytes {
		return "", nil, fmt.Errorf("%s holds more than %d bytes", v.path, maxBytes)
	}
	text := strings.TrimRight(string(raw), "\r\n")
	if text == "" {
		return "", nil, fmt.Errorf("%s is empty", v.path)
	}
	if v.check != nil {
		if err := v.check(text); err != nil {
			return "", nil, fmt.Errorf("%s: %w", v.path, err)
		}
	}
	return text, info, nil
}

func cause(err error) error {
	var p *os.PathError
	if errors.As(err, &p) {
		return p.Err
	}
	return err
}
