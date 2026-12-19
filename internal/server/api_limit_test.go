package server

import (
	"net/http/httptest"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func TestIntParamReportsUnparsableValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, query string
		want        int
		ok          bool
	}{
		{"absent uses the default", "", 50, true},
		{"empty uses the default", "limit=", 50, true},
		{"number is kept", "limit=5", 5, true},
		{"large number clamps", "limit=900", 200, true},
		{"small number clamps", "limit=-3", 1, true},
		{"text is refused", "limit=abc", 0, false},
		{"fraction is refused", "limit=1.5", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest("GET", "/api/runs?"+tc.query, nil)
			got, ok := httpx.IntParam(r, "limit", 50, 1, 200)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("intParam(%q) = %d, %v; want %d, %v", tc.query, got, ok, tc.want, tc.ok)
			}
		})
	}
}
