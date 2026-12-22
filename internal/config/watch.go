package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Source is where the configuration of one process comes from: the file at Path, or the one Open finds from Dir when Path is empty.
type Source struct {
	Path string
	Dir  string
	Env  Env
}

// Open reads the configuration as the start of the process does, with the same limits on a file found by its name.
func (s Source) Open() (*Config, error) { return Open(s.Path, s.Dir, s.Env) }

// Accept says why Open would refuse c once it is in its file: one that was found by its name may not run programs or let data out.
func (s Source) Accept(c *Config) error {
	if s.Path != "" {
		return nil
	}
	p, ok := Find(s.Dir)
	return c.found(ok && p == c.Path)
}

func (s Source) places() []string {
	if s.Path != "" {
		return []string{s.Path}
	}
	var out []string
	for _, n := range FileNames {
		out = append(out, filepath.Join(s.Dir, n))
	}
	return append(out, UserPath(s.Env))
}

// Stamp tells one state of the files from another without reading them.
func (s Source) Stamp() string {
	var b strings.Builder
	for _, p := range s.places() {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			fmt.Fprintf(&b, "%s|%d|%d\n", p, st.Size(), st.ModTime().UnixNano())
		}
	}
	return b.String()
}

// Watch calls read when stamp differs from last, once two looks in a row saw the same, so a file that is still being written is left alone.
// A value of force calls read at once. It returns when ctx ends.
func Watch(ctx context.Context, every time.Duration, stamp func() string, last string, force <-chan struct{}, read func(forced bool)) {
	t := time.NewTicker(every)
	defer t.Stop()
	before := last
	for {
		select {
		case <-ctx.Done():
			return
		case <-force:
			last = stamp()
			before = last
			read(true)
		case <-t.C:
			now := stamp()
			if now != last && now == before {
				last = now
				read(false)
			}
			before = now
		}
	}
}
