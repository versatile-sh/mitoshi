package trail

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)} }

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func answerWith(b *Board, reader, path string, checking ...string) {
	ctx, t := b.Open(context.Background(), reader, path)
	for _, piece := range checking {
		Used(ctx, piece, b.now().Add(-time.Hour))
		Checking(ctx, piece)
	}
	t.Close()
}

func TestAReaderIsToldOnceWhenAllTheChecksOfAnAnswerAreDone(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	sub := b.Subscribe("ana")
	defer sub.Close()
	answerWith(b, "ana", "/api/pr?number=1", "pull", "checks")

	b.Checked(context.Background(), "o/r", "pull", Same)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v while a check goes on", got)
	}
	c.add(time.Second)
	b.Checked(context.Background(), "o/r", "checks", Changed)
	want := []Event{{Path: "/api/pr?number=1", At: c.now(), Changed: true}}
	if got := sub.Take(); !slices.Equal(got, want) {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	b.Checked(context.Background(), "o/r", "checks", Same)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v about a check that nobody waited for", got)
	}
}

func TestAChangeReachesEveryAnswerMadeFromThePieceAndNoOther(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	answerWith(b, "", "/checking", "pull")
	ctx, open := b.Open(context.Background(), "", "/read-before")
	Used(ctx, "pull", b.now())
	open.Close()
	ctx, open = b.Open(context.Background(), "", "/other")
	Used(ctx, "files", b.now())
	open.Close()

	b.Checked(context.Background(), "o/r", "pull", Changed)
	var paths []string
	for _, ev := range sub.Take() {
		if !ev.Changed {
			t.Errorf("%s was told that nothing changed", ev.Path)
		}
		paths = append(paths, ev.Path)
	}
	if !slices.Equal(paths, []string{"/checking", "/read-before"}) {
		t.Fatalf("told %v", paths)
	}
}

func TestAPieceIsTheSameHoweverItsRepositoryIsWritten(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	answerWith(b, "", "/pull", "https://api.github.com/repos/Acme/App/pulls/7")
	b.Checked(context.Background(), "acme/app", "https://api.github.com/repos/acme/app/pulls/7", Changed)
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want the page of the repository that is written otherwise", got)
	}
}

func TestAnAnswerThatSaysWhenItsPieceWasReadIsReadAgainAfterEveryCheck(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	sub := b.Subscribe("")
	defer sub.Close()
	open := func(path string, record func(ctx context.Context)) {
		ctx, tr := b.Open(context.Background(), "", path)
		defer tr.Close()
		record(ctx)
	}
	open("/rows", func(ctx context.Context) { Used(ctx, "runs", c.now()) })
	open("/ages", func(ctx context.Context) { Dated(ctx, "runs", c.now()) })
	open("/never", func(ctx context.Context) { Dated(ctx, "runs", time.Time{}) })
	Dated(context.Background(), "runs", c.now())

	for found, want := range map[Outcome][]Event{
		Same: {{Path: "/ages", At: c.now(), Changed: true}}, Failed: nil,
		Changed: {{Path: "/ages", At: c.now(), Changed: true}, {Path: "/rows", At: c.now(), Changed: true}},
	} {
		b.Checked(context.Background(), "o/r", "runs", found)
		if got := sub.Take(); !slices.Equal(got, want) {
			t.Errorf("a check that found %v told %+v, want %+v", found, got, want)
		}
	}
}

func TestAnAnswerThatIsStillBeingMadeIsToldAfterItEnds(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	ctx, open := b.Open(context.Background(), "", "/slow")
	Used(ctx, "pull", b.now())
	Checking(ctx, "pull")
	b.Checked(context.Background(), "o/r", "pull", Changed)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v before the answer was given", got)
	}
	open.Close()
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want the change that the answer missed", got)
	}
}

func TestNobodyIsToldAboutTheAnswersOfAnotherReader(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	ana, bia := b.Subscribe("ana"), b.Subscribe("bia")
	defer ana.Close()
	defer bia.Close()
	answerWith(b, "ana", "/api/prs?repo=o/secret", "list")
	b.Checked(context.Background(), "o/secret", "list", Changed)
	if got := bia.Take(); len(got) != 0 {
		t.Fatalf("bia was told %+v", got)
	}
	if got := ana.Take(); len(got) != 1 {
		t.Fatalf("ana was told %+v", got)
	}
}

func TestAPageThatConnectsLateGetsTheEventsItMissed(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	answerWith(b, "", "/missed", "a")
	answerWith(b, "", "/read-again", "b")
	b.Checked(context.Background(), "o/r", "a", Changed)
	b.Checked(context.Background(), "o/r", "b", Changed)
	_, open := b.Open(context.Background(), "", "/read-again")
	open.Close()

	sub := b.Subscribe("")
	defer sub.Close()
	select {
	case <-sub.Ready():
	default:
		t.Fatal("nothing is ready for a page that missed an event")
	}
	if got := sub.Take(); len(got) != 1 || got[0].Path != "/missed" || !got[0].Changed {
		t.Fatalf("told %+v, want only the answer that was not read again", got)
	}
	c.add(replayFor)
	late := b.Subscribe("")
	defer late.Close()
	if got := late.Take(); len(got) != 0 {
		t.Fatalf("told %+v after a minute", got)
	}
}

func TestEventsThatWaitAreJoinedByPath(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	answerWith(b, "", "/a", "x")
	b.Checked(context.Background(), "o/r", "x", Changed)
	answerWith(b, "", "/a", "x")
	b.Checked(context.Background(), "o/r", "x", Same)
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want one event that keeps the change", got)
	}
}

func TestAFailedCheckEndsTheWaitWithoutANewAge(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	answerWith(b, "", "/a", "x", "y")
	b.Checked(context.Background(), "o/r", "x", Failed)
	b.Checked(context.Background(), "o/r", "y", Same)
	if got := sub.Take(); len(got) != 1 || got[0].Changed || !got[0].At.IsZero() {
		t.Fatalf("told %+v, want the end of the checks with no time", got)
	}
}

func TestTheReaderThatFoundTheChangeItselfIsNotTold(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	answerWith(b, "", "/other", "x")
	ctx, open := b.Open(context.Background(), "", "/refreshed")
	Used(ctx, "x", b.now())
	b.Checked(ctx, "o/r", "x", Changed)
	open.Close()
	if got := sub.Take(); len(got) != 1 || got[0].Path != "/other" || !got[0].Changed {
		t.Fatalf("told %+v, want only the other answer", got)
	}
}

func TestTheAgeIsThatOfTheOldestPieceThatCanChange(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	ctx, open := b.Open(context.Background(), "", "/a")
	defer open.Close()
	Used(ctx, "commit", time.Time{})
	if at, checks := Age(ctx); !at.IsZero() || checks != 0 {
		t.Fatalf("age = %v, %d checks for an answer that cannot change", at, checks)
	}
	old := c.now().Add(-time.Hour)
	Used(ctx, "new", c.now())
	Used(ctx, "old", old)
	Checking(ctx, "old")
	Checking(ctx, "old")
	Checking(ctx, "new")
	if at, checks := Age(ctx); !at.Equal(old) || checks != 2 {
		t.Fatalf("age = %v, %d checks, want %v and one for each piece that is checked", at, checks, old)
	}
	quiet := Without(ctx)
	Used(quiet, "hidden", old.Add(-time.Hour))
	if at, _ := Age(ctx); !at.Equal(old) {
		t.Fatalf("age = %v, a read without record counted", at)
	}
	if at, checks := Age(quiet); !at.IsZero() || checks != 0 {
		t.Fatalf("age = %v, %d checks without a record", at, checks)
	}
}

func TestThePiecesOfEarlierAnswersStayForAMemoThatRecordsNothing(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	answerWith(b, "", "/a", "x")
	b.Checked(context.Background(), "o/r", "x", Same)
	sub.Take()
	answerWith(b, "", "/a")
	b.Checked(context.Background(), "o/r", "x", Changed)
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want the change of the piece behind the memo", got)
	}
}

func TestTheBoardKeepsABoundedNumberOfAnswersAndPieces(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	for i := range maxAnswers + 50 {
		answerWith(b, "", fmt.Sprintf("/%d", i), "x")
	}
	if len(b.answers) != maxAnswers {
		t.Fatalf("%d answers", len(b.answers))
	}
	if b.answers[answerKey{"", "/0"}] != nil || b.answers[answerKey{"", fmt.Sprintf("/%d", maxAnswers+49)}] == nil {
		t.Fatal("the oldest answers have to leave first")
	}
	long := "/" + strings.Repeat("x", maxPath)
	answerWith(b, "", long, "x")
	answerWith(b, "", "", "x")
	if b.answers[answerKey{"", long}] != nil || b.answers[answerKey{}] != nil {
		t.Fatal("an address over the limit, or an answer without one, was kept")
	}

	ctx, open := b.Open(context.Background(), "", "/many")
	defer open.Close()
	for i := range maxPieces + 100 {
		Used(ctx, fmt.Sprint("first", i), c.now())
	}
	many := b.answers[answerKey{"", "/many"}]
	if len(many.pieces) != maxPieces {
		t.Fatalf("%d pieces", len(many.pieces))
	}
	Used(ctx, "one more", c.now())
	c.add(forgetAfter + time.Second)
	Used(ctx, "later", c.now())
	if len(many.pieces) != 1 {
		t.Fatalf("%d pieces, want the old ones to make room", len(many.pieces))
	}
}

func TestReadsAndChecksAtTheSameTimeLoseNoEnd(t *testing.T) {
	t.Parallel()
	b := New(time.Now)
	sub := b.Subscribe("")
	defer sub.Close()
	var checks sync.Mutex
	var wg sync.WaitGroup
	for i := range 200 {
		piece := fmt.Sprint(i % 7)
		wg.Go(func() {
			ctx, open := b.Open(context.Background(), "", "/a")
			defer open.Close()
			checks.Lock()
			defer checks.Unlock()
			Used(ctx, piece, time.Now())
			Checking(ctx, piece)
			wg.Go(func() {
				checks.Lock()
				defer checks.Unlock()
				b.Checked(context.Background(), "o/r", piece, Same)
			})
		})
	}
	wg.Wait()
	a := b.answers[answerKey{"", "/a"}]
	if len(a.waiting) != 0 || a.open != 0 {
		t.Fatalf("%d checks still waited for, %d answers open", len(a.waiting), a.open)
	}
	if got := sub.Take(); len(got) != 1 || got[0].Changed {
		t.Fatalf("told %+v", got)
	}
}
