package detect

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRunStartOfARerunAttemptIsWhenThatAttemptStarted(t *testing.T) {
	t.Parallel()
	created := time.Date(2026, 12, 20, 2, 28, 0, 0, time.UTC)
	started := created.Add(91 * time.Minute)
	first := model.Run{Attempt: 1, CreatedAt: created, StartedAt: &started, Jobs: []model.Job{{CreatedAt: created.Add(time.Second)}}}
	if got := RunStart(first); !got.Equal(created) {
		t.Fatalf("attempt 1 start = %v, want %v", got, created)
	}
	rerun := first
	rerun.Attempt = 2
	if got := RunStart(rerun); !got.Equal(started) {
		t.Fatalf("attempt 2 start = %v, want %v", got, started)
	}
	rerun.StartedAt = nil
	if got := RunStart(rerun); !got.Equal(created) {
		t.Fatalf("attempt 2 without a start = %v, want %v", got, created)
	}
}
