package local

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxJobLogBytes  = 8 << 20
	maxPartialBytes = 64 << 10
	logStamp        = "2006-01-02T15:04:05.0000000Z"
	maskedValue     = "***"
	minSecretLen    = 4
	truncatedMarker = "Log truncated:"
)

var secretKey = regexp.MustCompile(`(?i)token|secret|passw|api[_-]?key|private[_-]?key|credential|auth|(^|_)key$`)

type logSink struct {
	mu      sync.Mutex
	mask    *strings.Replacer
	limit   int
	buf     []byte
	partial []byte
	dropped int
}

func newLogSink(secrets []string, limit int) *logSink {
	if limit <= 0 {
		limit = maxJobLogBytes
	}
	return &logSink{mask: maskerFor(secrets), limit: limit}
}

func secretValues(sources ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if len(v) >= minSecretLen && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, env := range sources {
		for _, kv := range env {
			k, v, ok := strings.Cut(kv, "=")
			if !ok || !secretKey.MatchString(k) {
				continue
			}
			add(v)
			for _, line := range strings.Split(v, "\n") {
				add(strings.TrimSpace(line))
			}
		}
	}
	return out
}

func maskerFor(secrets []string) *strings.Replacer {
	if len(secrets) == 0 {
		return nil
	}
	sorted := append([]string{}, secrets...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	pairs := make([]string, 0, 2*len(sorted))
	for _, s := range sorted {
		pairs = append(pairs, s, maskedValue)
	}
	return strings.NewReplacer(pairs...)
}

func (l *logSink) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	data := p
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			l.partial = append(l.partial, data...)
			if len(l.partial) > maxPartialBytes {
				l.emit(string(l.partial))
				l.partial = l.partial[:0]
			}
			break
		}
		l.partial = append(l.partial, data[:i]...)
		l.emit(string(l.partial))
		l.partial = l.partial[:0]
		data = data[i+1:]
	}
	return len(p), nil
}

func (l *logSink) emit(line string) {
	line = strings.TrimSuffix(line, "\r")
	if l.mask != nil {
		line = l.mask.Replace(line)
	}
	l.buf = append(l.buf, time.Now().UTC().Format(logStamp)...)
	l.buf = append(l.buf, ' ')
	l.buf = append(l.buf, line...)
	l.buf = append(l.buf, '\n')
	if len(l.buf) > l.limit+l.limit/4 {
		l.trim()
	}
}

func (l *logSink) trim() {
	cut := len(l.buf) - l.limit
	if i := bytes.IndexByte(l.buf[cut:], '\n'); i >= 0 {
		cut += i + 1
	}
	l.dropped += bytes.Count(l.buf[:cut], []byte{'\n'})
	l.buf = append(l.buf[:0], l.buf[cut:]...)
}

func (l *logSink) line(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushPartial()
	l.emit(s)
}

func (l *logSink) flushPartial() {
	if len(l.partial) > 0 {
		l.emit(string(l.partial))
		l.partial = l.partial[:0]
	}
}

func (l *logSink) beginStep(name, command string) {
	l.line("##[group]Run " + strings.ReplaceAll(name, "\n", " "))
	for _, c := range strings.Split(command, "\n") {
		l.line(c)
	}
	l.line("##[endgroup]")
}

func (l *logSink) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushPartial()
	if l.dropped == 0 {
		return string(l.buf)
	}
	head := time.Now().UTC().Format(logStamp) + " ##[warning]" + truncatedMarker + " " + strconv.Itoa(l.dropped) + " earlier lines omitted\n"
	return head + string(l.buf)
}

func stepCommand(spec StepSpec) string {
	if len(spec.Argv) > 0 {
		return strings.Join(spec.Argv, " ")
	}
	return spec.Command
}
