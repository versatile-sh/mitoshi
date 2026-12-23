package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const (
	maxLogArchive   = 64 << 20
	maxLogsUnpacked = 512 << 20
	keptUnasked     = 16 << 20
	logHead         = 64 << 10
	archivePatience = time.Minute
	archiveAgain    = time.Hour
	archiveRetry    = time.Minute
	archivesKnown   = 256
	logClockSlack   = time.Minute
)

var (
	ownJobLine      = regexp.MustCompile(`(?m)^\S+ Complete job name: ([^\r\n]+)`)
	errLogsUnpacked = errors.New("github: the logs of the run are too long to read together")
)

type archiveRead struct {
	jobs  []int64
	done  chan struct{}
	until time.Time
}

type logArchives struct {
	mu    sync.Mutex
	reads map[model.RunRef]*archiveRead
}

func (a *logArchives) start(want model.LogsWanted, jobID int64, now func() time.Time, read func() (holds time.Duration)) *archiveRead {
	a.mu.Lock()
	defer a.mu.Unlock()
	ref := want.Run.RunRef
	if r, ok := a.reads[ref]; ok && (r.until.IsZero() || now().Before(r.until) && slices.Contains(r.jobs, jobID)) {
		return r
	}
	a.makeRoom()
	r := &archiveRead{jobs: want.Jobs, done: make(chan struct{})}
	a.reads[ref] = r
	go func() {
		defer close(r.done)
		holds := read()
		a.mu.Lock()
		defer a.mu.Unlock()
		r.until = now().Add(holds)
	}()
	return r
}

func (a *logArchives) makeRoom() {
	if a.reads == nil {
		a.reads = map[model.RunRef]*archiveRead{}
	}
	if len(a.reads) < archivesKnown {
		return
	}
	var first model.RunRef
	var until time.Time
	for ref, r := range a.reads {
		if !r.until.IsZero() && (until.IsZero() || r.until.Before(until)) {
			first, until = ref, r.until
		}
	}
	delete(a.reads, first)
}

func (d *DiagSource) gatheredLog(ctx context.Context, repo string, jobID int64) (model.JobLog, bool) {
	want, ok := model.LogsWantedBy(ctx)
	if !ok || ahead.Is(ctx) || want.Run.Repo != repo || want.Run.Status != model.StatusCompleted || want.Run.Attempt < 1 || !slices.Contains(want.Jobs, jobID) || !d.severalMissing(ctx, want) {
		return model.JobLog{}, false
	}
	for {
		read := d.archives.start(want, jobID, d.now, func() time.Duration {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), archivePatience)
			defer cancel()
			return d.readLogArchive(model.WithEnded(ctx, want.Run.CompletedAt), want)
		})
		select {
		case <-read.done:
		case <-ctx.Done():
			return model.JobLog{}, false
		}
		if l, held := d.heldLog(ctx, repo, jobID); held || slices.Contains(read.jobs, jobID) {
			return l, held
		}
	}
}

func (d *DiagSource) severalMissing(ctx context.Context, want model.LogsWanted) bool {
	missing := 0
	for _, id := range want.Jobs {
		if _, held := d.heldLog(ctx, want.Run.Repo, id); held {
			continue
		}
		if missing++; missing > 1 {
			return true
		}
	}
	return false
}

func (d *DiagSource) readLogArchive(ctx context.Context, want model.LogsWanted) (holds time.Duration) {
	base, err := repoPath(want.Run.Repo)
	if err != nil {
		return archiveAgain
	}
	f, err := d.store.spool(ctx, base+"/actions/runs/"+strconv.FormatInt(want.Run.ID, 10)+"/attempts/"+strconv.Itoa(want.Run.Attempt)+"/logs", maxLogArchive)
	switch {
	case errors.Is(err, zipfetch.ErrTooLarge):
		return archiveAgain
	case err != nil:
		return d.refuseLogs(ctx, want, err)
	}
	defer func() { _ = f.Close() }()
	if x, err := zipfetch.NewIndex(f); err == nil {
		d.keepLogs(ctx, &logArchive{Index: x, left: maxLogsUnpacked}, want)
	}
	return archiveAgain
}

func (d *DiagSource) refuseLogs(ctx context.Context, want model.LogsWanted, err error) (holds time.Duration) {
	var all, one *APIError
	if !errors.As(err, &all) {
		return archiveRetry
	}
	_, err = d.readLog(ctx, want.Run.Repo, want.Jobs[0])
	switch {
	case err == nil:
		return archiveAgain
	case !errors.Is(err, model.ErrLogGone) && (!errors.As(err, &one) || one.Status != http.StatusForbidden):
		return archiveRetry
	}
	for _, id := range want.Jobs[1:] {
		if path, err := logPath(want.Run.Repo, id); err == nil {
			d.c.refuseLog(ctx, d.c.base+path, all)
		}
	}
	return archiveAgain
}

func (d *DiagSource) keepLogs(ctx context.Context, a *logArchive, want model.LogsWanted) {
	files, extra := a.files(want.Run.Jobs), keptUnasked
	for _, j := range want.Run.Jobs {
		wanted := slices.Contains(want.Jobs, j.ID)
		if files[j.ID] == "" || !wanted && extra <= 0 {
			continue
		}
		if _, held := d.heldLog(ctx, want.Run.Repo, j.ID); held {
			continue
		}
		l, err := a.log(files[j.ID])
		if err != nil || !wholeLog(l, j) {
			continue
		}
		if !wanted {
			extra -= len(l.Text)
		}
		d.keepLog(ctx, want.Run.Repo, j.ID, l)
	}
}

type logArchive struct {
	*zipfetch.Index
	left int64
}

type sharedLimit struct {
	io.ReadCloser
	left *int64
}

func (s sharedLimit) Read(p []byte) (int, error) {
	if *s.left <= 0 {
		return 0, errLogsUnpacked
	}
	n, err := s.ReadCloser.Read(p[:min(int64(len(p)), *s.left)])
	*s.left -= int64(n)
	return n, err
}

func (a *logArchive) open(file string) (io.ReadCloser, error) {
	rc, err := a.Open(file, maxLogRead)
	return sharedLimit{rc, &a.left}, err
}

func (a *logArchive) log(file string) (model.JobLog, error) {
	rc, err := a.open(file)
	if err != nil {
		return model.JobLog{}, err
	}
	defer func() { _ = rc.Close() }()
	return readTail(rc, maxLogBytes)
}

func (a *logArchive) jobName(file string) string {
	rc, err := a.open(file)
	if err != nil {
		return ""
	}
	defer func() { _ = rc.Close() }()
	head := make([]byte, logHead)
	n, _ := io.ReadFull(rc, head)
	if m := ownJobLine.FindSubmatch(head[:n]); m != nil {
		return string(m[1])
	}
	return ""
}

func (a *logArchive) files(jobs []model.Job) map[int64]string {
	named, twice := map[string]int64{}, map[string]bool{}
	for _, j := range jobs {
		if j.Conclusion == model.ConclusionSkipped {
			continue
		}
		if _, ok := named[j.Name]; ok {
			twice[j.Name] = true
		}
		named[j.Name] = j.ID
	}
	files := map[int64]string{}
	for _, e := range a.Entries {
		if strings.Contains(e.Name, "/") {
			continue
		}
		name := a.jobName(e.Name)
		id, ok := named[name]
		if !ok || name == "" || twice[name] {
			continue
		}
		if files[id] != "" {
			twice[name] = true
			delete(files, id)
			continue
		}
		files[id] = e.Name
	}
	return files
}

func wholeLog(l model.JobLog, j model.Job) bool {
	if j.StartedAt == nil || j.CompletedAt == nil {
		return false
	}
	text := strings.TrimPrefix(strings.TrimSpace(l.Text), "\ufeff")
	first, last := lineTime(text), lineTime(text[strings.LastIndexByte(text, '\n')+1:])
	return !first.Before(j.StartedAt.Add(-logClockSlack)) && last.Sub(*j.CompletedAt).Abs() <= logClockSlack
}

func lineTime(line string) time.Time {
	stamp, _, _ := strings.Cut(line, " ")
	at, _ := time.Parse(time.RFC3339Nano, stamp)
	return at
}
