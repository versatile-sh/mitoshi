package live

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	looksAtOnce  = 4
	looksWaiting = 64
	lookPatience = time.Minute
	readsAtOnce  = 64
	readPatience = 5 * time.Minute
	listLookGap  = 30 * time.Second
	settledAfter = time.Minute
)

// Looks is the few places for what Pollers ask GitHub behind their answers. The Pollers of a process share one, so that no page waits in line behind them.
// A run that a page waits for has places of its own.
type Looks struct{ places, soon chan struct{} }

// NewLooks returns the places of one process.
func NewLooks() *Looks {
	return &Looks{places: make(chan struct{}, looksAtOnce), soon: make(chan struct{}, looksAtOnce)}
}

type look struct {
	r    *repoState
	w    *watch
	mode int
}

type lookLine struct {
	places  chan struct{}
	waiting []look
	working int
}

func viewPiece(repo string, k watchKey) string { return "view|" + viewKey(strings.ToLower(repo), k) }

func viewEndsPiece(repo string, k watchKey) string {
	return "view-ends|" + viewKey(strings.ToLower(repo), k)
}

func pieceFor(ctx context.Context, repo string, k watchKey) string {
	if model.StepsAside(ctx) {
		return viewEndsPiece(repo, k)
	}
	return viewPiece(repo, k)
}

func listPiece(repo string) string { return "runs|" + strings.ToLower(repo) }

func movesPiece(repo string) string { return "runs-moves|" + strings.ToLower(repo) }

func listPieceFor(ctx context.Context, repo string) string {
	if model.StepsAside(ctx) {
		return movesPiece(repo)
	}
	return listPiece(repo)
}

func (p *Poller) checked(ctx context.Context, repo, piece string, found trail.Outcome) {
	if p.opt.OnChecked != nil {
		p.opt.OnChecked(ctx, repo, piece, found)
	}
}

func (p *Poller) life() context.Context {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.running || p.stopped || p.follower() {
		return nil
	}
	return p.runCtx
}

func (p *Poller) mayLook(r *repoState) bool {
	if p.life() == nil || p.rateLow() || p.pace().Paused {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.until.After(p.now())
}

func (p *Poller) stretched(gap time.Duration) time.Duration {
	return time.Duration(float64(gap) * max(p.pace().Stretch, 1))
}

func (p *Poller) lookBehind(ctx context.Context, r *repoState, w *watch, attempt int) {
	piece, may := pieceFor(ctx, r.name, w.key), !github.HeldOnly(ctx) && p.mayLook(r)
	gap, now := p.stretched(p.opt.MinGap), p.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if w.done && attempt > 0 {
		trail.Used(ctx, pieceFor(ctx, r.name, watchKey{w.key.id, attempt}), time.Time{})
		return
	}
	trail.Used(ctx, piece, w.lastFetch)
	if !w.looking {
		if !may || now.Sub(w.lastFetch) < gap || now.Sub(w.lookedAt) < gap || !p.queueLook(&p.behind, look{r, w, modeLook}) {
			return
		}
		w.looking = true
	}
	trail.Checking(ctx, piece)
}

func (p *Poller) queueLook(q *lookLine, l look) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	p.lookMu.Lock()
	defer p.lookMu.Unlock()
	if !p.running || p.stopped || len(p.soon.waiting)+len(p.behind.waiting) >= looksWaiting {
		return false
	}
	q.waiting = append(q.waiting, l)
	if q.working < looksAtOnce {
		q.working++
		p.loops.Go(func() { p.lookAtViews(q) })
	}
	return true
}

func (p *Poller) lookAtViews(q *lookLine) {
	for {
		p.lookMu.Lock()
		if len(q.waiting) == 0 {
			q.working--
			p.lookMu.Unlock()
			return
		}
		l := q.waiting[0]
		q.waiting = q.waiting[1:]
		p.lookMu.Unlock()
		found, ended := p.lookAtView(q.places, l)
		l.r.mu.Lock()
		l.w.looking, l.w.lookedAt = false, p.now()
		l.w.answerLocked()
		l.r.mu.Unlock()
		p.checked(context.Background(), l.r.name, viewPiece(l.r.name, l.w.key), found)
		p.checked(context.Background(), l.r.name, viewEndsPiece(l.r.name, l.w.key), ended)
	}
}

func (p *Poller) lookAtView(places chan struct{}, l look) (found, ended trail.Outcome) {
	life := p.life()
	if life == nil {
		return trail.Failed, trail.Failed
	}
	select {
	case places <- struct{}{}:
	case <-life.Done():
		return trail.Failed, trail.Failed
	}
	defer func() { <-places }()
	ctx, cancel := context.WithTimeout(github.Waiting(life), lookPatience)
	defer cancel()
	l.r.mu.Lock()
	news, ends := l.w.news, l.w.ends.n
	l.r.mu.Unlock()
	if err := p.refreshWatch(ctx, l.r, l.w, l.mode); err != nil {
		p.noteError(l.r, err)
		return trail.Failed, trail.Failed
	}
	l.r.mu.Lock()
	defer l.r.mu.Unlock()
	return outcomeOf(l.w.news != news), outcomeOf(l.w.ends.n != ends)
}

type viewRead struct {
	mode  int
	asked bool
	done  chan struct{}
	err   error
	left  bool
}

func (p *Poller) readView(ctx context.Context, r *repoState, w *watch, now bool) error {
	b := p.beginView(ctx, r, w, now)
	select {
	case <-b.done:
		return b.err
	case <-ctx.Done():
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-b.done:
		return b.err
	default:
	}
	b.left = true
	trail.Checking(ctx, viewPiece(r.name, w.key))
	return ctx.Err()
}

func (p *Poller) beginView(ctx context.Context, r *repoState, w *watch, now bool) *viewRead {
	b := &viewRead{mode: modeFirst, asked: github.Asked(ctx), done: make(chan struct{})}
	r.mu.Lock()
	switch {
	case now:
		b.mode = modeAsk
	case w.unsureLocked(w.key.attempt):
		b.mode = modeLook
	}
	if on := w.read; on != nil && on.mode == b.mode && on.asked == b.asked {
		r.mu.Unlock()
		return on
	}
	w.readers++
	if p.reads.Add(1) <= readsAtOnce && p.later(func(life context.Context) {
		defer p.reads.Add(-1)
		life, cancel := context.WithTimeout(life, readPatience)
		defer cancel()
		p.finishView(life, r, w, b)
	}) {
		w.read = b
		r.mu.Unlock()
		return b
	}
	p.reads.Add(-1)
	r.mu.Unlock()
	p.finishView(ctx, r, w, b)
	return b
}

func (p *Poller) finishView(ctx context.Context, r *repoState, w *watch, b *viewRead) {
	read := github.Waiting(ctx)
	if b.asked {
		read = github.WithAsk(read)
	}
	err := p.refreshWatch(read, r, w, b.mode)
	p.noteError(r, err)
	r.mu.Lock()
	w.readers--
	if w.read == b {
		w.read = nil
	}
	b.err = err
	close(b.done)
	left := b.left
	r.mu.Unlock()
	if !left {
		return
	}
	found := trail.Changed
	if err != nil {
		found = trail.Failed
	}
	p.checked(context.Background(), r.name, viewPiece(r.name, w.key), found)
}

func (p *Poller) readRest(life context.Context, r *repoState, w *watch, run model.Run) {
	ctx, cancel := context.WithTimeout(github.WithStale(life), readPatience)
	defer cancel()
	_, err := p.v.View(model.WithPatience(ctx), run)
	if err == nil {
		err = p.refreshWatch(ctx, r, w, modeRest)
	}
	r.mu.Lock()
	w.resting = false
	r.mu.Unlock()
	p.noteError(r, err)
}

// RefreshRun asks GitHub for one run and returns its new view; calls within MinGap of the last one share its answer.
// What GitHub refused a while ago is asked for again only with a context made by github.WithAsk, for a person who pressed refresh.
func (p *Poller) RefreshRun(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return p.viewOf(ctx, repo, id, attempt, true)
}

func longEnded(run model.Run, now time.Time) bool {
	at := endedAt(run)
	return !at.IsZero() && now.Sub(at) > settledAfter
}

type listState struct {
	listings int
	rev      int64
}

func (p *Poller) lookAtList(ctx context.Context, r *repoState) {
	select {
	case p.looks.places <- struct{}{}:
	case <-r.touch:
		p.signal(r)
		return
	case <-ctx.Done():
		return
	}
	defer func() { <-p.looks.places }()
	seen := p.beginLook(r, true)
	p.cycle(ctx, r, modeList)
	p.endLook(r, seen)
}

func (p *Poller) beginLook(r *repoState, glance bool) listState {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.glance = glance
	return listState{r.listings, r.runsRev}
}

func (p *Poller) wantsJobs(r *repoState) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	open := !r.glance
	for s := range r.subs {
		open = open || s.id == 0
	}
	return open
}

func (p *Poller) endLook(r *repoState, seen listState) {
	r.mu.Lock()
	rows, moves := trail.Failed, trail.Failed
	if r.listings != seen.listings {
		rows, moves = outcomeOf(r.runsRev != seen.rev), outcomeOf(r.moves.take())
	}
	r.looking, r.glance, r.lookedAt = false, false, p.now()
	r.endListLocked()
	r.mu.Unlock()
	p.checked(context.Background(), r.name, listPiece(r.name), rows)
	p.checked(context.Background(), r.name, movesPiece(r.name), moves)
}

func outcomeOf(changed bool) trail.Outcome {
	if changed {
		return trail.Changed
	}
	return trail.Same
}

func sameRun(a, b model.Run) bool {
	return a.Attempt == b.Attempt && a.Status == b.Status && a.Conclusion == b.Conclusion && a.UpdatedAt.Equal(b.UpdatedAt)
}

// List returns the runs of repo for the answer under ctx. On demand it also asks GitHub behind the answer for newer ones, once every 30 seconds.
func (p *Poller) List(ctx context.Context, repo string) []model.RunSummary {
	rows, _ := p.Lend(ctx, repo)
	return slices.Clone(rows)
}

// Lend is List without a copy: the rows stay those of the poller, which never changes one that it gave away.
// With full there are as many as it keeps of one repository, so that older ones may be missing.
func (p *Poller) Lend(ctx context.Context, repo string) (rows []model.RunSummary, full bool) {
	if ahead.Is(ctx) {
		rows = p.listAhead(ctx, repo)
		return rows, len(rows) >= p.listLimit()
	}
	r := p.repo(repo)
	if r == nil {
		return nil, false
	}
	rows = p.held(r)
	full = len(rows) >= p.listLimit()
	piece, may := listPieceFor(ctx, r.name), !github.HeldOnly(ctx) && p.onDemand(r) && p.mayLook(r)
	gap, now := p.stretched(listLookGap), p.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	trail.Used(ctx, piece, r.syncedAt)
	if !r.looking {
		if !may || p.unlistedLocked(r) || r.actions == actionsNone && !r.actionsDueLocked(now) || now.Sub(r.syncedAt) < gap || now.Sub(r.lookedAt) < gap {
			return rows, full
		}
		r.looking = true
		p.signal(r)
	}
	trail.Checking(ctx, piece)
	return rows, full
}

func latestKey(repo string, id int64) string { return repo + "#" + strconv.FormatInt(id, 10) }

func (p *Poller) latestAttempts(r *repoState, id int64) (read, listed int) {
	p.load(kindLatest, latestKey(r.name, id), &read)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, row := range r.runs {
		if row.ID == id {
			listed = max(listed, row.Attempt)
		}
	}
	return read, listed
}

func (p *Poller) viewWatch(r *repoState, id int64, attempt int) *watch {
	w := p.knownWatch(r, id, attempt)
	r.mu.Lock()
	defer r.mu.Unlock()
	if other := r.watches[w.key]; other != nil {
		w = other
	}
	r.watches[w.key], w.lastWant = w, p.now()
	return w
}

func (p *Poller) knownWatch(r *repoState, id int64, attempt int) *watch {
	key := watchKey{id, attempt}
	r.mu.Lock()
	w := r.watches[key]
	r.mu.Unlock()
	if w != nil {
		return w
	}
	latest := 0
	if attempt == 0 {
		read, listed := p.latestAttempts(r, id)
		latest = max(read, listed)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	best := r.watchOfLocked(id, attempt)
	switch {
	case best == nil, attempt == 0 && best.key != key && (!best.has || best.run.Attempt < latest):
		return newWatch(key)
	case best.key == key, attempt > 0, !best.done:
		return best
	}
	w = newWatch(key)
	w.run, w.view, w.has, w.rev = best.run, best.view, true, best.rev
	w.done, w.completed, w.lastFetch, w.stored = true, true, best.lastFetch, best.stored
	return w
}
