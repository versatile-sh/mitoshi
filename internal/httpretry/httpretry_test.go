package httpretry

import (
	"net/http"
	"testing"
	"time"
)

func TestAfter(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		v    string
		want time.Duration
	}{
		"seconds":   {"7", 7 * time.Second},
		"date":      {now.Add(90 * time.Second).Format(http.TimeFormat), 90 * time.Second},
		"past date": {now.Add(-time.Minute).Format(http.TimeFormat), 0},
		"huge":      {"99999999999999999", MaxAfter},
		"negative":  {"-5", 0},
		"junk":      {"soon", 0},
		"empty":     {"", 0},
	} {
		h := http.Header{}
		if tc.v != "" {
			h.Set("Retry-After", tc.v)
		}
		if got := After(h, now); got != tc.want {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
}
