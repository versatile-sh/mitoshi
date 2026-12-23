package settingsapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
)

func TestTheStateOfTheTokenIsNeitherAskedForNorKeptByAReadAhead(t *testing.T) {
	t.Parallel()
	asked := 0
	c := NewCtl(&Hooks{Probe: func(ctx context.Context) (TokenProbe, error) {
		if ahead.Miss(ctx) {
			return TokenProbe{}, ahead.ErrNotHeld
		}
		asked++
		return TokenProbe{Remaining: 4321}, nil
	}}, func() time.Time { return time.Unix(1700000000, 0) })
	early := func() (TokenProbe, error) {
		ctx, end := ahead.Bind(t.Context())
		defer end()
		p, err := c.probe(ctx)
		if ahead.Missed(ctx) != errors.Is(err, ahead.ErrNotHeld) {
			t.Errorf("missed is %v, the error %v", ahead.Missed(ctx), err)
		}
		return p, err
	}
	if _, err := early(); !errors.Is(err, ahead.ErrNotHeld) || asked != 0 {
		t.Errorf("before anybody opened the page: %v, asked %d times", err, asked)
	}
	if p, err := c.probe(t.Context()); err != nil || p.Remaining != 4321 || asked != 1 {
		t.Errorf("the click after it: %+v, %v, asked %d times", p, err, asked)
	}
	if p, err := early(); err != nil || p.Remaining != 4321 || asked != 1 {
		t.Errorf("while it is known: %+v, %v, asked %d times", p, err, asked)
	}
	c.probeMu.Lock()
	defer c.probeMu.Unlock()
	if _, err := early(); !errors.Is(err, ahead.ErrNotHeld) {
		t.Errorf("while somebody else asks: %v, want no wait", err)
	}
}
