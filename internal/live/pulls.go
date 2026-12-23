package live

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxPullLooks = 32
	sharedLook   = 4 * time.Second
	listSlack    = 2 * time.Second
)

type pullLook struct {
	askedAt, newsAt time.Time
	goesOn          bool
}

func (r *repoState) pullLocked(number int) *pullLook {
	if l := r.pulls[number]; l != nil {
		return l
	}
	if len(r.pulls) >= maxPullLooks {
		oldest := number
		for n, l := range r.pulls {
			if o := r.pulls[oldest]; o == nil || l.askedAt.Before(o.askedAt) {
				oldest = n
			}
		}
		delete(r.pulls, oldest)
	}
	if r.pulls == nil {
		r.pulls = map[int]*pullLook{}
	}
	l := &pullLook{}
	r.pulls[number] = l
	return l
}

// LookAtPull lets a page that shows one pull request look at it: ask is called unless another page just did or GitHub must not be asked now, and the runs it read
// are taken in as if GitHub had told of them. The result says in how long the page should look again.
func (p *Poller) LookAtPull(ctx context.Context, repo string, number int, ask func(ctx context.Context) (model.PRLook, error)) (time.Duration, error) {
	r := p.repo(repo)
	if r == nil {
		return 0, nil
	}
	may, shared, now := p.mayLook(r), p.stretched(sharedLook), p.now()
	r.mu.Lock()
	l := r.pullLocked(number)
	if may = may && now.Sub(l.askedAt) >= shared; may {
		l.askedAt = now
	}
	r.mu.Unlock()
	var err error
	if may {
		err = p.askOfPull(ctx, r, l, ask)
	}
	r.mu.Lock()
	gap, asked := p.gapLocked(r, l.newsAt, l.goesOn), l.askedAt
	r.mu.Unlock()
	return p.nextLook(r, gap, asked), err
}

func (p *Poller) askOfPull(ctx context.Context, r *repoState, l *pullLook, ask func(ctx context.Context) (model.PRLook, error)) error {
	seen, err := ask(ctx)
	var rl resetter
	if errors.As(err, &rl) {
		p.noteError(r, err)
	}
	if err != nil {
		return err
	}
	p.learn(r, seen.Runs)
	r.mu.Lock()
	defer r.mu.Unlock()
	if seen.Changed || seen.GoesOn && !l.goesOn {
		l.newsAt = p.now()
	}
	l.goesOn = seen.GoesOn
	return nil
}

func (p *Poller) learn(r *repoState, runs []model.Run) {
	r.hooks.Lock()
	defer r.hooks.Unlock()
	for _, run := range runs {
		run.Repo = r.name
		r.mu.Lock()
		old, known := r.knownRunLocked(run.RunRef)
		asKnown := known && sameRun(old, run) || !known && r.listsLocked(run)
		r.mu.Unlock()
		if asKnown {
			continue
		}
		p.hookRun(r, run)
		p.hear(r, old, run)
	}
}

func (r *repoState) listsLocked(run model.Run) bool {
	return slices.ContainsFunc(r.runs, func(row model.RunSummary) bool {
		return row.ID == run.ID && row.Attempt == run.Attempt && row.Status == run.Status && row.Conclusion == run.Conclusion
	})
}

// GoesOn reports whether a run of repo that is listed goes on.
func (p *Poller) GoesOn(repo string) bool {
	r := p.repo(repo)
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.goesOnLocked()
}

// LookAtList lets a page look at the runs of one repository, which are listed again behind the call once their time has come. The result says in how long
// the page should look again: the more lists are shown the longer, and a minute when none is and the page only counts them, or webhooks tell of the repository.
func (p *Poller) LookAtList(repo string, shown int) time.Duration {
	r := p.repo(repo)
	if r == nil {
		return 0
	}
	may, now := p.onDemand(r) && p.mayLook(r), p.now()
	r.mu.Lock()
	gap, asked := max(stillLook, time.Duration(shown)*listsApart), r.syncedAt
	if shown <= 0 || p.hookedLocked(r) {
		gap = max(gap, idleLook)
	}
	if r.lookedAt.After(asked) {
		asked = r.lookedAt
	}
	may = may && !r.looking && r.hasRuns && r.actions != actionsNone
	r.mu.Unlock()
	if !may || now.Sub(asked) < p.stretched(gap)-listSlack {
		return p.nextLook(r, gap, asked)
	}
	r.mu.Lock()
	r.looking = true
	r.mu.Unlock()
	p.signal(r)
	if shown > 0 {
		gap = stillLook
	}
	return p.nextLook(r, gap, now)
}

func (r *repoState) goesOnLocked() bool {
	for _, row := range r.runs {
		if row.Status != model.StatusCompleted && !waits(row.Conclusion) {
			return true
		}
	}
	return false
}
