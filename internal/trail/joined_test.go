package trail

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

const manyRepos = 5000

func joinedAnswer(b *Board, reader, path string, checking ...string) {
	ctx, open := b.Open(context.Background(), reader, path)
	defer open.Close()
	ctx, end := Joined(ctx)
	defer end()
	for i := range manyRepos {
		Used(ctx, fmt.Sprint("runs", i), b.now().Add(-time.Hour))
	}
	for _, piece := range checking {
		Checking(ctx, piece)
	}
}

func TestAnAnswerOverManyRepositoriesIsToldOfAChangeInEach(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	sub := b.Subscribe("ana")
	defer sub.Close()
	joinedAnswer(b, "ana", "/fleet")
	for _, piece := range []string{"runs0", "runs2500", fmt.Sprint("runs", manyRepos-1)} {
		c.add(restMost)
		b.Checked(context.Background(), "o/r", piece, Changed)
		if got := sub.Take(); len(got) != 1 || !got[0].Changed {
			t.Fatalf("told %+v of a change in %s", got, piece)
		}
	}
	b.Checked(context.Background(), "o/r", "runs-of-another", Changed)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v of a piece that is no part of the answer", got)
	}
}

func TestAnAnswerOverManyRepositoriesWaitsForItsChecks(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("ana")
	defer sub.Close()
	joinedAnswer(b, "ana", "/fleet", "runs1", "runs2")
	b.Checked(context.Background(), "o/r", "runs1", Changed)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v while a check goes on", got)
	}
	b.Checked(context.Background(), "o/r", "runs2", Same)
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want one event for both checks", got)
	}
}

func TestAnAnswerOverManyRepositoriesIsToldOfAChangeWhileItsOtherChecksGoOn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := New(time.Now)
		sub := b.Subscribe("ana")
		defer sub.Close()
		joinedAnswer(b, "ana", "/fleet", "runs1", "slow")
		answerWith(b, "ana", "/two", "runs1", "slow")
		b.Checked(context.Background(), "o/r", "runs1", Changed)
		time.Sleep(patience - time.Millisecond)
		synctest.Wait()
		if got := sub.Take(); len(got) != 0 {
			t.Fatalf("told %+v before the other checks had their second", got)
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if got := sub.Take(); len(got) != 1 || got[0].Path != "/fleet" || !got[0].Changed {
			t.Fatalf("told %+v, want the change over many repositories alone", got)
		}
		b.Checked(context.Background(), "o/r", "slow", Same)
		if got := sub.Take(); len(got) != 2 || got[0].Changed || got[0].At.IsZero() || !got[1].Changed {
			t.Fatalf("told %+v once every check was done", got)
		}
	})
}

func TestAnAnswerThatSaysTheAgeOfManyRepositoriesIsReadAgainAfterTheirChecks(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	sub := b.Subscribe("ana")
	defer sub.Close()
	ctx, open := b.Open(context.Background(), "ana", "/ages")
	joined, end := Joined(ctx)
	Dated(joined, "runs1", c.now())
	Dated(joined, "runs2", c.now())
	Dated(joined, "never", time.Time{})
	end()
	open.Close()
	joinedAnswer(b, "ana", "/fleet")
	for _, piece := range []string{"runs1", "runs2"} {
		c.add(restMost)
		b.Checked(context.Background(), "o/r", piece, Same)
		if got := sub.Take(); len(got) != 1 || got[0].Path != "/ages" || !got[0].Changed {
			t.Fatalf("told %+v after a check of %s that found nothing new", got, piece)
		}
	}
	b.Checked(context.Background(), "o/r", "never", Same)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v of a piece without an age", got)
	}
}

func TestAnswersFromTheSamePiecesShareTheirRecord(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	joinedAnswer(b, "ana", "/fleet")
	joinedAnswer(b, "ana", "/fleet")
	joinedAnswer(b, "bob", "/fleet?since=24h")
	ana, bob := b.answers[answerKey{"ana", "/fleet"}], b.answers[answerKey{"bob", "/fleet?since=24h"}]
	if len(ana.sets) != 1 || len(bob.sets) != 1 || ana.sets[0] != bob.sets[0] || len(ana.pieces) != 0 {
		t.Fatalf("%d and %d sets, %d single pieces", len(ana.sets), len(bob.sets), len(ana.pieces))
	}
	for i := range maxSets + 2 {
		ctx, open := b.Open(context.Background(), "ana", "/fleet")
		ctx, end := Joined(ctx)
		Used(ctx, fmt.Sprint("set", i), b.now())
		end()
		open.Close()
	}
	if len(ana.sets) != maxSets || !ana.uses(setHash("set5")) || ana.uses(setHash("set0")) {
		t.Fatalf("%d sets, want the newest %d", len(ana.sets), maxSets)
	}
}

func keptOf(b *Board, piece string) Made {
	ctx, made := Making(context.Background())
	Used(ctx, piece, b.now())
	return made()
}

func TestKeptValuesAreInTheRecordOfAnAnswerOverManyRepositories(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	sub := b.Subscribe("ana")
	defer sub.Close()
	same, other := keptOf(b, "count1"), keptOf(b, "count2")
	ctx, open := b.Open(context.Background(), "ana", "/overview")
	joined, end := Joined(ctx)
	b.Checked(context.Background(), "o/r", "count2", Changed)
	if !same.Take(joined) || other.Take(joined) {
		t.Fatal("only the value whose piece changed has to be made again")
	}
	other.Note(joined)
	end()
	open.Close()
	if a := b.answers[answerKey{"ana", "/overview"}]; len(a.pieces) != 0 || len(a.sets) != 1 {
		t.Fatalf("%d single pieces and %d sets, want one set", len(a.pieces), len(a.sets))
	}
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v of an answer with a value that had changed", got)
	}
	for _, piece := range []string{"count1", "count2"} {
		c.add(restMost)
		b.Checked(context.Background(), "o/r", piece, Changed)
		if got := sub.Take(); len(got) != 1 || !got[0].Changed {
			t.Fatalf("told %+v of a change in %s", got, piece)
		}
	}
}

func setHash(piece string) uint64 {
	m := &joining{}
	ctx := context.WithValue(context.Background(), joinKey{}, m)
	Used(ctx, piece, time.Unix(1, 0))
	return m.pieces[0]
}

func TestAChangeWhileAnAnswerOverManyIsMadeIsTold(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("ana")
	defer sub.Close()
	ctx, open := b.Open(context.Background(), "ana", "/fleet")
	joined, end := Joined(ctx)
	Used(joined, "runs1", b.now())
	Used(Without(joined), "runs9", b.now())
	b.Checked(context.Background(), "o/r", "runs1", Changed)
	if at, _ := Age(ctx); !at.IsZero() {
		t.Fatalf("aged %v before the record ended", at)
	}
	end()
	open.Close()
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want the change that came while the answer was made", got)
	}
	if at, _ := Age(ctx); !at.Equal(b.now()) {
		t.Fatalf("aged %v", at)
	}
	b.Checked(context.Background(), "o/r", "runs9", Changed)
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v of a piece that was read without a record", got)
	}
}

func TestAnAnswerOverManyRepositoriesIsReadAgainEveryFewSecondsAtMost(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		b := New(time.Now)
		sub := b.Subscribe("ana")
		defer sub.Close()
		joinedAnswer(b, "ana", "/fleet")
		answerWith(b, "ana", "/one", "runs1")
		start, fleet, one := time.Now(), []time.Duration{}, 0
		for range 600 {
			b.Checked(context.Background(), "o/r", "runs1", Changed)
			synctest.Wait()
			for _, ev := range sub.Take() {
				if ev.Path == "/one" {
					one++
					continue
				}
				fleet = append(fleet, time.Since(start))
				joinedAnswer(b, "ana", "/fleet")
			}
			time.Sleep(50 * time.Millisecond)
		}
		if len(fleet) != 6 || fleet[0] != 0 {
			t.Errorf("told at %v within half a minute of changes, want at once and then every %v", fleet, restMost)
		}
		if one != 600 {
			t.Errorf("the answer over one repository was told %d of 600 changes", one)
		}
		time.Sleep(restMost)
		synctest.Wait()
		if got := sub.Take(); len(got) != 1 || !got[0].Changed {
			t.Errorf("told %+v after the last change, which came while the reader rested", got)
		}
	})
}
