package api

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

func lasts(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type cardPRs struct{ model.PRSource }

func (cardPRs) DefaultBranch(ctx context.Context, _ string) (string, error) {
	return "main", lasts(ctx, 10*time.Second)
}

func (cardPRs) OpenPRCount(ctx context.Context, _ string) (int, error) {
	return 4, lasts(ctx, 10*time.Second)
}

func TestWhatWaitsForItsTurnHasAllItsTimeOnceItBegins(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		r := newReads(time.Now, time.Hour, func(ctx context.Context, key int, since time.Time, _ *readOf[int]) (int, time.Time, error) {
			return key, since, lasts(ctx, 10*time.Minute)
		})
		keys := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
		if got := r.gather(t.Context(), keys, time.Time{}); len(got) != 0 {
			t.Fatalf("%d slow reads answered at once", len(got))
		}
		time.Sleep(3 * 10 * time.Minute)
		synctest.Wait()
		got := r.gather(t.Context(), keys, time.Time{})
		for _, k := range keys {
			if e, ok := got[k]; !ok || e.err != nil || e.val != k {
				t.Errorf("read %d = %+v, %v", k, e, ok)
			}
		}
	})
	synctest.Test(t, func(t *testing.T) {
		l := newLoader(time.Now, func(ctx context.Context, ref scanRef) (int64, error) {
			return ref.rs.ID, lasts(ctx, 40*time.Second)
		}, func(int64) time.Duration { return time.Hour })
		refs := lightRefs(3 * cap(l.sem))
		if vals, failed, pending := l.gather(t.Context(), refs, time.Second); len(vals) != 0 || failed != 0 || pending != len(refs) {
			t.Fatalf("%d values, %d failed, %d pending at once", len(vals), failed, pending)
		}
		time.Sleep(3 * 40 * time.Second)
		synctest.Wait()
		if vals, failed, pending := l.gather(t.Context(), refs, time.Second); len(vals) != len(refs) || failed != 0 || pending != 0 {
			t.Errorf("%d values of %d, %d failed, %d pending", len(vals), len(refs), failed, pending)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		s := New(Config{Hub: &loaderHub{}, Now: time.Now, PRs: cardPRs{}, Cache: memo.NewSet(time.Now)})
		for range cap(s.cardSem) {
			s.cardSem <- struct{}{}
		}
		j := s.startCard(t.Context(), "o/r", time.Time{}, time.Time{}, nil, time.Now())
		time.Sleep(2 * loaderFetchWait)
		for range cap(s.cardSem) {
			<-s.cardSem
		}
		<-j.done
		if j.card.DefaultBranch != "main" || j.card.OpenPRs != 4 {
			t.Errorf("the card = %+v", j.card)
		}
	})
}

func TestWhatWasReadWhileItsTimeRanOutIsAFailure(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		r := newReads(time.Now, time.Hour, func(ctx context.Context, _ int, since time.Time, _ *readOf[int]) (int, time.Time, error) {
			_ = lasts(ctx, time.Hour)
			return 1, since, nil
		})
		r.wait = time.Hour
		if got := r.gather(t.Context(), []int{1}, time.Time{}); !errors.Is(got[1].err, context.DeadlineExceeded) {
			t.Errorf("a read that was cut off = %+v", got[1])
		}
		if _, ok := r.last(1); ok {
			t.Error("a part passes for the last value")
		}
		l := newLoader(time.Now, func(ctx context.Context, _ scanRef) (int, error) {
			_ = lasts(ctx, time.Hour)
			return 1, nil
		}, func(int) time.Duration { return time.Hour })
		if vals, failed, pending := l.gather(t.Context(), lightRefs(1), time.Hour); len(vals) != 0 || failed != 1 || pending != 0 {
			t.Errorf("a page that was cut off = %v, %d failed, %d pending", vals, failed, pending)
		}
	})
}
