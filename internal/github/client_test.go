package github

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetJSONETag304(t *testing.T) {
	t.Parallel()
	var calls, conditional atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("User-Agent") != "mitoshi" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" ||
			r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "bad headers", http.StatusBadRequest)
			return
		}
		w.Header().Set("X-RateLimit-Remaining", "4321")
		if r.Header.Get("If-None-Match") == `"v1"` {
			conditional.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprint(w, `{"n":7}`)
	}))
	defer srv.Close()
	c := NewClient("tok", srv.URL)
	if c.RateRemaining() != -1 {
		t.Fatalf("RateRemaining before call = %d", c.RateRemaining())
	}
	for i := 0; i < 2; i++ {
		var out struct{ N int }
		if err := c.GetJSON(context.Background(), "/x", &out); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if out.N != 7 {
			t.Fatalf("call %d: N = %d", i, out.N)
		}
	}
	if calls.Load() != 2 || conditional.Load() != 1 {
		t.Fatalf("calls=%d conditional=%d", calls.Load(), conditional.Load())
	}
	if c.RateRemaining() != 4321 {
		t.Fatalf("RateRemaining = %d", c.RateRemaining())
	}
}

func TestGetPagesFollowsLink(t *testing.T) {
	t.Parallel()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page == 0 {
			page = 1
		}
		if page < 3 {
			w.Header().Set("Link", fmt.Sprintf(`<%s/items?page=%d>; rel="next", <%s/items?page=3>; rel="last"`, srv.URL, page+1, srv.URL))
		}
		_, _ = fmt.Fprintf(w, `{"page":%d}`, page)
	}))
	defer srv.Close()
	var got []string
	err := NewClient("", srv.URL).GetPages(context.Background(), "/items", func(b []byte) error {
		got = append(got, string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2] != `{"page":3}` {
		t.Fatalf("pages = %v", got)
	}
}

func TestRateLimitErrors(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name   string
		status int
		hdr    map[string]string
		body   string
		want   time.Time
	}{
		{"retry-after", 429, map[string]string{"Retry-After": "30"}, `{}`, now.Add(30 * time.Second)},
		{"remaining zero", 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "1800000100"}, `{}`, time.Unix(1_800_000_100, 0)},
		{"secondary message", 403, nil, `{"message":"You have exceeded a secondary rate limit"}`, now.Add(time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tt.hdr {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprint(w, tt.body)
			}))
			defer srv.Close()
			c := NewClient("secret-token", srv.URL)
			c.now = func() time.Time { return now }
			err := c.GetJSON(context.Background(), "/x", &struct{}{})
			var rl *RateLimitError
			if !errors.As(err, &rl) {
				t.Fatalf("err = %v", err)
			}
			if !rl.Reset.Equal(tt.want) {
				t.Fatalf("Reset = %v want %v", rl.Reset, tt.want)
			}
		})
	}
}

func TestPlainForbiddenIsAPIError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"message":"Resource not accessible"}`)
	}))
	defer srv.Close()
	err := NewClient("secret-token", srv.URL).GetJSON(context.Background(), "/x", &struct{}{})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 403 {
		t.Fatalf("err = %v", err)
	}
	if contains(err.Error(), "secret-token") {
		t.Fatal("token leaked in error")
	}
}

func TestATextOfTheOtherSideNeverRepeatsTheToken(t *testing.T) {
	t.Parallel()
	token := "madeup" + rand.Text()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		said := "not with " + r.Header.Get("Authorization")
		var data any
		if raw, _ := io.ReadAll(r.Body); strings.Contains(string(raw), "in part") {
			data = map[string]string{"a": "b"}
		}
		if r.URL.Path == "/x" {
			w.WriteHeader(http.StatusBadGateway)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": said, "data": data, "errors": []any{map[string]string{"message": said}}})
	}))
	defer srv.Close()
	c := NewClient(token, srv.URL)
	_, refused := c.GraphQL(t.Context(), "nothing", nil, &struct{}{})
	in, err := c.GraphQL(t.Context(), "in part", nil, &struct{}{})
	if err != nil || len(in) != 1 {
		t.Fatalf("%v, %v", in, err)
	}
	var kept struct{ Message string }
	if err := c.GetJSON(t.Context(), "/kept", &kept); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"REST": fmt.Sprint(c.GetJSON(t.Context(), "/x", &struct{}{})), "GraphQL": fmt.Sprint(refused), "a part of GraphQL": in[0].Message, "an answer that is kept": kept.Message,
	} {
		if strings.Contains(text, token) || !strings.Contains(text, "not with Bearer [token]") {
			t.Errorf("%s says %q", name, strings.ReplaceAll(text, token, "<HERE>"))
		}
	}
}

func TestTokenNotSentToOtherHost(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			http.Error(w, "leak", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(w, `{}`)
	}))
	defer other.Close()
	home := httptest.NewServer(http.NotFoundHandler())
	defer home.Close()
	if err := NewClient("tok", home.URL).GetJSON(context.Background(), other.URL+"/abs", &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func TestCacheBounded(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"e"`)
		_, _ = fmt.Fprint(w, `{}`)
	}))
	defer srv.Close()
	c := NewClient("", srv.URL)
	for i := 0; i < cacheLimit+20; i++ {
		if err := c.GetJSON(context.Background(), fmt.Sprintf("/p/%d", i), &struct{}{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.cache) != cacheLimit {
		t.Fatalf("cache size = %d", len(c.cache))
	}
}

func TestSendPost(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(w, `{"ok":true}`)
	}))
	defer srv.Close()
	var out struct{ OK bool }
	if err := NewClient("t", srv.URL).Send(context.Background(), http.MethodPost, "/y", map[string]int{"a": 1}, &out); err != nil || !out.OK {
		t.Fatalf("out=%v err=%v", out, err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestGetBodyRefusesOversizeAndDoesNotCacheIt(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("ETag", `"big"`)
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxBody+1))
	}))
	defer srv.Close()
	c := NewClient("", srv.URL)
	for range 2 {
		var out struct{}
		if err := c.GetJSON(context.Background(), "/x", &out); err == nil || !strings.Contains(err.Error(), "too large") {
			t.Fatalf("err = %v", err)
		}
	}
	if len(c.cache) != 0 {
		t.Errorf("oversize body cached: %d entries", len(c.cache))
	}
}

func TestNextLinkHandlesCommasAndOrder(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		`<https://api.github.com/x?a=1,2&page=2>; rel="next", <https://api.github.com/x?page=9>; rel="last"`: "https://api.github.com/x?a=1,2&page=2",
		`<https://api.github.com/x?page=1>; rel="prev", <https://api.github.com/x?page=3>; rel="next"`:       "https://api.github.com/x?page=3",
		`<https://api.github.com/x?page=1>; rel="prev"`:                                                      "",
		``: "",
	}
	for h, want := range tests {
		if got := nextLink(h); got != want {
			t.Errorf("nextLink(%q) = %q, want %q", h, got, want)
		}
	}
}
