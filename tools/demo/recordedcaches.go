package main

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	samplePrefix = "deps-linux-"
	bytesASecond = 41_234_567
)

type toldCaches struct{ *world }

func (w toldCaches) JobLog(_ context.Context, _ string, id int64, _ bool) (model.JobLog, error) {
	for _, j := range w.runs[newestID].run.Jobs {
		if j.ID == id {
			return cacheLog(j), nil
		}
	}
	return model.JobLog{}, model.ErrLogGone
}

type sampleLog struct {
	b    strings.Builder
	from time.Time
	to   time.Time
}

func (l *sampleLog) line(part float64, format string, args ...any) {
	at := l.from.Add(time.Duration(part * float64(l.to.Sub(l.from))))
	l.b.WriteString(at.UTC().Format(stamp) + " " + fmt.Sprintf(format, args...) + "\n")
}

func isCache(s model.Step) bool { return strings.Contains(s.Name, "cache") }

func cacheLog(j model.Job) model.JobLog {
	l := &sampleLog{}
	var posts []model.Step
	for _, s := range j.Steps {
		if strings.HasPrefix(s.Name, "Post ") && isCache(s) {
			posts = append(posts, s)
		}
	}
	for _, s := range j.Steps {
		if s.StartedAt == nil || s.CompletedAt == nil || s.Conclusion == model.ConclusionSkipped {
			continue
		}
		l.from, l.to = *s.StartedAt, *s.CompletedAt
		switch post := strings.HasPrefix(s.Name, "Post "); {
		case s.Number == 1:
			l.line(0, "Current runner version")
		case s.Name == "Complete job":
			l.line(0, "Cleaning up orphan processes")
		case post:
			l.line(0, "Post job cleanup.")
			if isCache(s) {
				l.saved(s, lasted(s) >= 1)
			}
		default:
			l.line(0, "##[group]Run %s", strings.TrimPrefix(s.Name, "Run "))
			if isCache(s) {
				l.line(0, "  key: %s%s", samplePrefix, digest(s))
			}
			l.line(0, "##[endgroup]")
			switch {
			case strings.Contains(s.Name, "cache/save"):
				l.saved(s, true)
			case isCache(s):
				again := (j.ID+int64(s.Number))%5 == 0
				if n := len(posts); n > 0 {
					again, posts = lasted(posts[n-1]) >= 1, posts[:n-1]
				}
				l.restored(s, again)
			}
		}
	}
	return model.JobLog{Text: l.b.String()}
}

func digest(s model.Step) string {
	name, _, _ := strings.Cut(s.Name, "@")
	return fmt.Sprintf("%s-%07x", path.Base(name), 0x2a51c3d+s.Number*0x1f35)
}

func (l *sampleLog) size(s model.Step) int64 { return int64(max(lasted(s), 0.3) * bytesASecond) }

func (l *sampleLog) restored(s model.Step, again bool) {
	key := samplePrefix + digest(s)
	switch {
	case again && lasted(s) <= 1:
		l.line(0.4, "Cache not found for input keys: %s, %s", key, samplePrefix)
		return
	case again:
		key += "0"
		l.line(0.1, "Cache hit for restore-key: %s", key)
	default:
		l.line(0.1, "Cache hit for: %s", key)
	}
	n := l.size(s)
	l.line(0.6, "Cache Size: ~%d MB (%d B)", n>>20, n)
	l.line(0.9, "Cache restored successfully")
	l.line(0.9, "Cache restored from key: %s", key)
}

func (l *sampleLog) saved(s model.Step, changed bool) {
	key := samplePrefix + digest(s)
	if !changed {
		l.line(0.5, "Cache hit occurred on the primary key %s, not saving cache.", key)
		return
	}
	n := l.size(s)
	l.line(0.5, "Cache Size: ~%d MB (%d B)", n>>20, n)
	l.line(0.9, "Cache saved with key: %s", key)
}
