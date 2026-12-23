package trail

import (
	"context"
	"slices"
	"testing"
	"time"
)

func dropped(b *Board, reader, path string, checking ...string) {
	ctx, t := b.Open(context.Background(), reader, path)
	for _, piece := range checking {
		Used(ctx, piece, b.now().Add(-time.Hour))
		Checking(ctx, piece)
	}
	t.Drop()
}

func TestAnAnswerThatNobodyGotIsToldToNobody(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	sub := b.Subscribe("")
	defer sub.Close()
	dropped(b, "", "/refused", "pull")
	b.Checked(context.Background(), "o/r", "pull", Changed)
	if got := sub.Take(); len(got) != 0 || len(b.answers) != 0 {
		t.Fatalf("told %+v and kept %d records of an answer that was refused", got, len(b.answers))
	}
	_, first := b.Open(context.Background(), "", "/refused")
	ctx, second := b.Open(context.Background(), "", "/refused")
	Used(ctx, "pull", b.now())
	first.Drop()
	second.Close()
	b.Checked(context.Background(), "o/r", "pull", Changed)
	if got := sub.Take(); len(got) != 1 {
		t.Fatalf("told %+v, want the answer that was given while another one was refused", got)
	}
}

func TestAnEarlierAnswerStaysWhenALaterOneIsRefused(t *testing.T) {
	t.Parallel()
	c := newClock()
	b := New(c.now)
	want := func(at time.Time) []Event { return []Event{{Path: "/a", At: at, Changed: true}} }

	answerWith(b, "", "/a", "pull")
	dropped(b, "", "/a", "files")
	b.Checked(context.Background(), "o/r", "files", Same)
	b.Checked(context.Background(), "o/r", "pull", Changed)
	at := c.now()
	c.add(time.Second)
	dropped(b, "", "/a")
	sub := b.Subscribe("")
	defer sub.Close()
	if got := sub.Take(); !slices.Equal(got, want(at)) {
		t.Fatalf("a page that connects late is told %+v, want the end that it missed", got)
	}

	b.Checked(context.Background(), "o/r", "pull", Changed)
	if got := sub.Take(); !slices.Equal(got, want(c.now())) {
		t.Fatalf("told %+v, want the change of the answer that the page has", got)
	}

	ctx, late := b.Open(context.Background(), "", "/a")
	answerWith(b, "", "/a")
	Used(ctx, "pull", c.now())
	late.Drop()
	again := b.Subscribe("")
	defer again.Close()
	if got := again.Take(); len(got) != 0 {
		t.Fatalf("a page that read the answer again is told %+v, an end that it has seen", got)
	}
}
