package github

import (
	"context"
	"errors"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestJobLogCachedOnly(t *testing.T) {
	t.Parallel()
	d := NewDiagSource(nil, NewClient("tok", "http://127.0.0.1:1"), nil)
	d.logs.put("o/r#7", model.JobLog{Text: "hello"})
	ctx := model.WithCachedLogsOnly(context.Background())
	l, err := d.JobLog(ctx, "o/r", 7, true)
	if err != nil || l.Text != "hello" {
		t.Fatalf("hit = %q, %v", l.Text, err)
	}
	if _, err := d.JobLog(ctx, "o/r", 8, true); !errors.Is(err, model.ErrLogNotCached) {
		t.Fatalf("miss err = %v, want ErrLogNotCached", err)
	}
}

func TestLogCacheSkipsOversizedItem(t *testing.T) {
	t.Parallel()
	c := newLogCache()
	c.put("small", model.JobLog{Text: "x"})
	c.put("huge", model.JobLog{Text: string(make([]byte, logCacheBudget/2+1))})
	if _, ok := c.get("small"); !ok {
		t.Fatal("an oversized item evicted the cache")
	}
	if _, ok := c.get("huge"); ok {
		t.Fatal("oversized item cached")
	}
}
