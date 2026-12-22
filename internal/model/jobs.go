package model

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Span is the seconds from start to end, or to now while end is nil; 0 before start and for a negative span.
func Span(start, end *time.Time, now time.Time) float64 {
	if start == nil {
		return 0
	}
	e := now
	if end != nil {
		e = *end
	}
	if d := e.Sub(*start).Seconds(); d > 0 {
		return d
	}
	return 0
}

// SelfHosted reports whether j carries the self-hosted label.
func SelfHosted(j Job) bool {
	for _, l := range j.Labels {
		if strings.EqualFold(l, "self-hosted") {
			return true
		}
	}
	return false
}

// OSFamily maps a runner OS or label to linux, windows or macos; empty when it names none.
func OSFamily(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "windows"):
		return "windows"
	case strings.Contains(s, "macos"), strings.Contains(s, "darwin"), strings.Contains(s, "osx"):
		return "macos"
	case strings.Contains(s, "linux"), strings.Contains(s, "ubuntu"):
		return "linux"
	}
	return ""
}

// JobOS is the runner family of a job: linux, windows or macos from its OS field, then its labels; linux when unknown.
func JobOS(j Job) string {
	if f := OSFamily(j.OS); f != "" {
		return f
	}
	for _, l := range j.Labels {
		if f := OSFamily(l); f != "" {
			return f
		}
	}
	return "linux"
}

// SystemsOf returns the runner families of the jobs that ran, sorted.
func SystemsOf(jobs []Job) []string {
	seen := map[string]bool{}
	for _, j := range jobs {
		if !NeverRan(j.Conclusion) {
			seen[JobOS(j)] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// JobKey names the job of the workflow file behind j: matrix and shard expansions share the part of the name before " (".
func JobKey(j Job) string {
	name := j.Group
	if name == "" {
		name = j.Name
	}
	if i := strings.Index(name, " ("); i > 0 {
		name = name[:i]
	}
	return strings.TrimSpace(name)
}
