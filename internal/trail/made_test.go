package trail

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func keptFrom(ctx context.Context, b *Board, pieces ...string) Made {
	inner, made := Making(ctx)
	for _, piece := range pieces {
		Used(inner, piece, b.now())
	}
	return made()
}

func TestAKeptValueIsTakenUntilSomethingItWasMadeFromChanges(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	ctx, open := b.Open(context.Background(), "", "/a")
	defer open.Close()
	made := keptFrom(ctx, b, "list", "status")
	for _, tc := range []struct {
		piece string
		found Outcome
		taken bool
	}{
		{"list", Same, true},
		{"list", Failed, true},
		{"another", Changed, true},
		{"status", Changed, false},
	} {
		b.Checked(context.Background(), "o/r", tc.piece, tc.found)
		if got := made.Take(ctx); got != tc.taken {
			t.Errorf("taken = %v after a check of %q that found %v, want %v", got, tc.piece, tc.found, tc.taken)
		}
	}
	if again := keptFrom(ctx, b, "list", "status"); !again.Take(ctx) {
		t.Error("a value made after the change is not taken")
	}
}

func TestAChangeWhileAKeptValueIsBeingMadeCounts(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	ctx, open := b.Open(context.Background(), "", "/a")
	defer open.Close()
	inner, made := Making(ctx)
	Used(inner, "list", b.now())
	b.Checked(context.Background(), "o/r", "list", Changed)
	if made().Take(ctx) {
		t.Fatal("a value made from the list as it was before the change was taken")
	}
}

func TestAReaderWhoGotAKeptValueIsToldOfALaterChange(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	ctx, open := b.Open(context.Background(), "ana", "/list")
	inner, made := Making(ctx)
	outer := keptFrom(inner, b, "list")
	open.Close()
	if !outer.Take(inner) {
		t.Fatal("the value was not taken")
	}

	sub := b.Subscribe("bia")
	defer sub.Close()
	ctx, open = b.Open(context.Background(), "bia", "/list")
	if !made().Take(ctx) {
		t.Fatal("a value made from a kept one was not taken")
	}
	if at, _ := Age(ctx); !at.Equal(b.now()) {
		t.Errorf("age = %v, want that of the kept value", at)
	}
	open.Close()
	b.Checked(context.Background(), "o/r", "list", Changed)
	want := []Event{{Path: "/list", At: b.now(), Changed: true}}
	if got := sub.Take(); !slices.Equal(got, want) {
		t.Fatalf("told %+v, want %+v", got, want)
	}
}

func TestWhatIsNotRecordedCountsAsChanged(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	ctx, open := b.Open(context.Background(), "", "/a")
	defer open.Close()
	var pieces []string
	for i := range maxPieces + 1 {
		pieces = append(pieces, fmt.Sprint(i))
	}
	many, one, none := keptFrom(ctx, b, pieces...), keptFrom(ctx, b, "list"), keptFrom(ctx, b)
	if !many.Take(ctx) {
		t.Fatal("a value with many pieces was not taken though nothing changed")
	}
	b.Checked(context.Background(), "o/r", "another", Changed)
	if many.Take(ctx) || !one.Take(ctx) {
		t.Fatal("any change has to count for a value with more pieces than are recorded, and for no other")
	}
	for i := range maxChanges {
		b.Checked(context.Background(), "o/r", fmt.Sprint("changed", i), Changed)
	}
	if len(b.changes) > maxChanges {
		t.Fatalf("%d changes are remembered", len(b.changes))
	}
	if one.Take(ctx) {
		t.Fatal("a value from before the changes that are remembered was taken")
	}
	if !none.Take(ctx) {
		t.Fatal("a value that nothing can change was not taken")
	}
}

func TestAKeptValueIsTakenWhereNothingIsRecorded(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	made := keptFrom(context.Background(), b, "list")
	b.Checked(context.Background(), "o/r", "list", Changed)
	if !made.Take(context.Background()) {
		t.Fatal("only the time limit of a kept value counts without a record")
	}
	ctx, open := b.Open(context.Background(), "", "")
	defer open.Close()
	if made.Take(ctx) {
		t.Fatal("a value made without a record was taken after its piece changed")
	}
}

func TestAReaderWhoIsShownAnOutdatedValueIsToldToReadAgain(t *testing.T) {
	t.Parallel()
	b := New(newClock().now)
	made := keptFrom(context.Background(), b, "list")
	b.Checked(context.Background(), "o/r", "list", Changed)

	sub := b.Subscribe("")
	defer sub.Close()
	ctx, open := b.Open(context.Background(), "", "/a")
	inner, outer := Making(ctx)
	made.Note(inner)
	open.Close()
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want to read again", got)
	}
	if outer().Take(ctx) {
		t.Fatal("a value made from the outdated one was taken as if it was new")
	}

	ctx, open = b.Open(context.Background(), "", "/a")
	keptFrom(ctx, b, "list").Note(ctx)
	open.Close()
	if got := sub.Take(); len(got) != 0 {
		t.Fatalf("told %+v about a value that is as it was made", got)
	}
}
