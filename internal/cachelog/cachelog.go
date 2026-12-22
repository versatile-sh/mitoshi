// Package cachelog reads from the log of a job what each of its steps did with a cache.
package cachelog

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxUses = 64
	maxKey  = 512
)

// Result is what became of one cache.
type Result string

// The results of a restore. Restored is a hit whose log does not say whether the key was the one asked for.
const (
	Exact       Result = "exact"
	Partial     Result = "partial"
	Restored    Result = "restored"
	Missed      Result = "missed"
	NotRestored Result = "not_restored"
)

// The results of a save. Kept means that a cache with this key was there already, so nothing was saved.
const (
	Saved    Result = "saved"
	Kept     Result = "kept"
	NotSaved Result = "not_saved"
)

// Use is one cache that a step restored, looked for or saved. Key is the one found or saved, or the one asked for when none was found.
// SizeBytes and MS are null when the log does not say them.
type Use struct {
	Step      int    `json:"step"`
	Name      string `json:"name"`
	Action    string `json:"action"`
	Result    Result `json:"result"`
	Key       string `json:"key"`
	SizeBytes *int64 `json:"size_bytes"`
	MS        *int64 `json:"ms"`
}

var (
	hitLine      = regexp.MustCompile(`^Cache hit for: (.+)$`)
	partialLine  = regexp.MustCompile(`^Cache hit for restore-key: (.+)$`)
	sizeLine     = regexp.MustCompile(`^Cache Size: ~\d+ [KMGT]?B \((\d{1,15}) B\)$`)
	movedLine    = regexp.MustCompile(`^(?:Received|Sent) \d+ of (\d{1,15}) \(`)
	unpackedLine = regexp.MustCompile(`^Cache restored successfully$`)
	restoredLine = regexp.MustCompile(`^(?:Cache (?:restored|found and can be restored) from key: (.+)|Restored cache for .+ from key '(.+)' in \d+ms|Restored from cache key "(.+)" full match: (?:true|false)\.?)$`)
	missedLine   = regexp.MustCompile(`(?i)^(?:##\[\w+\])?(?:Cache not found for input keys: (.+)|(?:[\w.-]+ )?cache is not found|No cache found\.?|Failed to restore cache entry\. Exiting as fail-on-cache-miss is set\. Input key: (.+))$`)
	brokenLine   = regexp.MustCompile(`^(?:##\[\w+\])?Failed to restore: `)
	savedLine    = regexp.MustCompile(`^(?:Cache saved with (?:the )?key: (.+)|Saved cache for .+ in \d+ms)$`)
	keptLine     = regexp.MustCompile(`^Cache hit occurred on the primary key (.+), not saving cache\.?$`)
	unsavedLine  = regexp.MustCompile(`^(?:##\[\w+\])?(?:Failed to save: |Cache reservation failed: |Cache save failed)`)
	reservedKey  = regexp.MustCompile(`with key (.+?), another job`)
	actionTitle  = regexp.MustCompile(`^(?:Post )?Run ([\w.-]+/[\w./-]+@\S+|\./\S*)$`)
	startAction  = regexp.MustCompile(`^##\[start-action display=(.*?);id=`)
)

// Read lists what the steps of a job did with their caches, in the order of the log. Only lines that an action wrote count: a script can print anything.
// A log without its head lists nothing, because its lines cannot be tied to their steps.
func Read(log model.JobLog, steps []model.Step) []Use {
	r := reader{uses: []Use{}}
	if log.Truncated || log.SkippedLines > 0 {
		return r.uses
	}
	for _, seg := range diag.Split(log.Text, log.SkippedLines, steps) {
		r.begin(seg)
		for i, line := range seg.Lines {
			r.line(line, seg.Raw[i])
		}
		r.close()
	}
	return r.uses
}

type reader struct {
	uses   []Use
	open   *Use
	step   diag.Segment
	action string
	script bool
	header bool
	asked  string
	size   *int64
	since  time.Time
	first  time.Time
	last   time.Time
}

func (r *reader) begin(seg diag.Segment) {
	*r = reader{uses: r.uses, step: seg, action: actionOf(seg.Name)}
}

func (r *reader) enter(title, raw string) {
	r.close()
	r.action, r.asked, r.size, r.since, r.first = actionOf(title), "", nil, timeOf(raw), time.Time{}
	r.script = r.action == ""
}

func (r *reader) line(l, raw string) {
	switch {
	case strings.HasPrefix(l, "##[group]Run "):
		r.enter(strings.TrimPrefix(l, "##[group]"), raw)
		r.header = true
		return
	case strings.HasPrefix(l, "##[endgroup]"):
		r.header = false
		return
	case strings.HasPrefix(l, "##[start-action"):
		if m := startAction.FindStringSubmatch(l); m != nil {
			r.enter(m[1], raw)
		}
		return
	case l == "Post job cleanup.":
		action := r.action
		r.enter("", raw)
		r.action, r.script = action, false
		return
	case r.header:
		if key, ok := strings.CutPrefix(l, "  key: "); ok && r.asked == "" {
			r.asked = clean(key)
		}
		return
	case r.script || !speaksOfCache(l):
		return
	}
	r.read(l, timeOf(raw))
}

func speaksOfCache(l string) bool {
	return strings.Contains(l, "ache") || strings.HasPrefix(l, "Received ") || strings.HasPrefix(l, "Sent ") || strings.Contains(l, "Failed to ")
}

func (r *reader) read(l string, at time.Time) {
	r.last = at
	if m := sizeLine.FindStringSubmatch(l); m != nil {
		r.moved(m[1], at)
	} else if m := movedLine.FindStringSubmatch(l); m != nil {
		r.moved(m[1], at)
	} else if m := hitLine.FindStringSubmatch(l); m != nil {
		r.found(Exact, m[1], at)
	} else if m := partialLine.FindStringSubmatch(l); m != nil {
		r.found(Partial, m[1], at)
	} else if unpackedLine.MatchString(l) {
		if r.open == nil {
			r.open = &Use{Result: Restored}
		}
	} else if m := restoredLine.FindStringSubmatch(l); m != nil {
		r.restored(m[1] + m[2] + m[3])
	} else if m := missedLine.FindStringSubmatch(l); m != nil {
		r.missed(m[1] + m[2])
	} else if brokenLine.MatchString(l) {
		r.open = &Use{Result: NotRestored, Key: r.asked}
	} else if m := savedLine.FindStringSubmatch(l); m != nil {
		r.add(Use{Result: Saved, Key: m[1]}, r.since)
	} else if m := keptLine.FindStringSubmatch(l); m != nil {
		r.size = nil
		r.add(Use{Result: Kept, Key: m[1]}, time.Time{})
	} else if unsavedLine.MatchString(l) {
		key := r.asked
		if m := reservedKey.FindStringSubmatch(l); m != nil {
			key = m[1]
		}
		r.size = nil
		r.add(Use{Result: NotSaved, Key: key}, time.Time{})
	}
}

func (r *reader) moved(size string, at time.Time) {
	r.size = bytesOf(size)
	if r.first.IsZero() {
		r.first = at
	}
}

func (r *reader) found(result Result, key string, at time.Time) {
	r.close()
	r.first, r.last = at, at
	r.open = &Use{Result: result, Key: key}
}

func (r *reader) restored(key string) {
	if r.open == nil {
		r.open = &Use{Result: Restored}
	}
	r.open.Key = key
	if r.open.Result == Restored && r.asked != "" {
		r.open.Result = Partial
		if strings.EqualFold(clean(key), r.asked) {
			r.open.Result = Exact
		}
	}
	r.close()
}

func (r *reader) missed(keys string) {
	if r.open != nil && r.open.Result == NotRestored {
		r.close()
		return
	}
	key := r.asked
	if key == "" {
		key, _, _ = strings.Cut(keys, ", ")
	}
	r.close()
	since := time.Time{}
	if r.asked != "" {
		since = r.since
	}
	r.size = nil
	r.add(Use{Result: Missed, Key: key}, since)
}

func (r *reader) close() {
	if r.open == nil {
		return
	}
	u := *r.open
	r.open = nil
	since := r.first
	if r.asked != "" {
		since = r.since
	}
	if u.Result == NotRestored {
		r.size, since = nil, time.Time{}
	}
	r.add(u, since)
}

func (r *reader) add(u Use, since time.Time) {
	if n := len(r.uses); n > 0 && u.Result == NotSaved && r.uses[n-1].Result == NotSaved && r.uses[n-1].Step == r.step.Step {
		return
	}
	u.Step, u.Name, u.Action, u.Key, u.SizeBytes = r.step.Step, r.step.Name, r.action, clean(u.Key), r.size
	if !since.IsZero() && !r.last.Before(since) {
		ms := r.last.Sub(since).Milliseconds()
		u.MS = &ms
	}
	r.size, r.first = nil, time.Time{}
	if len(r.uses) < maxUses {
		r.uses = append(r.uses, u)
	}
}

func actionOf(title string) string {
	m := actionTitle.FindStringSubmatch(title)
	if m == nil {
		return ""
	}
	name, _, _ := strings.Cut(m[1], "@")
	return textx.Clip(name, maxKey)
}

func bytesOf(s string) *int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func timeOf(raw string) time.Time {
	stamp, _, _ := strings.Cut(raw, " ")
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return time.Time{}
	}
	return t
}

func clean(key string) string {
	return textx.Clip(strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, key)), maxKey)
}
