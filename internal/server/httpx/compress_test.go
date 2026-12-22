package httpx

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type jobRow struct {
	Repo, Workflow, Job, Runner string
	Seconds                     int
}

func jobRows(n int) []jobRow {
	rows := make([]jobRow, n)
	for i := range rows {
		rows[i] = jobRow{Repo: "versatile-sh/vtc", Workflow: "ci", Job: "test (ubuntu-latest)", Runner: "ubuntu-latest", Seconds: i}
	}
	return rows
}

func answered(t *testing.T, h http.HandlerFunc, method string, header ...string) *http.Response {
	t.Helper()
	r := httptest.NewRequest(method, "/api/x", nil)
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	CompressJSON(h).ServeHTTP(w, r)
	return w.Result()
}

func rowsAnswer(n int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, http.StatusOK, jobRows(n)) }
}

func TestTheOwnPageGetsSmallJSON(t *testing.T) {
	t.Parallel()
	plain := answered(t, rowsAnswer(500), http.MethodGet)
	want, _ := io.ReadAll(plain.Body)
	for _, header := range [][]string{
		{"Accept-Encoding", "gzip, deflate, br, zstd", "Sec-Fetch-Site", "same-origin", "Cookie", "mitoshi=1"},
		{"Accept-Encoding", "gzip"},
	} {
		res := answered(t, rowsAnswer(500), http.MethodGet, header...)
		sent, _ := io.ReadAll(res.Body)
		zr, err := gzip.NewReader(bytes.NewReader(sent))
		if err != nil || res.Header.Get("Content-Encoding") != "gzip" || res.Header.Get("Vary") != "Accept-Encoding" {
			t.Fatalf("%v: headers %v, %v", header, res.Header, err)
		}
		got, err := io.ReadAll(zr)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%v: the answer changed on the way: %d bytes of %d, %v", header, len(got), len(want), err)
		}
		if len(sent)*8 > len(want) {
			t.Errorf("%v: %d bytes sent for %d, want at most an eighth", header, len(sent), len(want))
		}
	}
}

func TestOtherAnswersStayPlain(t *testing.T) {
	t.Parallel()
	own := []string{"Accept-Encoding", "gzip", "Sec-Fetch-Site", "same-origin", "Cookie", "mitoshi=1"}
	big := strings.Repeat("a line of text\n", 500)
	for name, c := range map[string]struct {
		h      http.HandlerFunc
		method string
		header []string
	}{
		"another site":           {rowsAnswer(500), http.MethodGet, []string{"Accept-Encoding", "gzip", "Sec-Fetch-Site", "cross-site"}},
		"another host of a site": {rowsAnswer(500), http.MethodGet, []string{"Accept-Encoding", "gzip", "Sec-Fetch-Site", "same-site"}},
		"an unknown page":        {rowsAnswer(500), http.MethodGet, []string{"Accept-Encoding", "gzip", "Cookie", "mitoshi=1"}},
		"a change":               {rowsAnswer(500), http.MethodPost, own},
		"no gzip":                {rowsAnswer(500), http.MethodGet, []string{"Accept-Encoding", "gzip;q=0", "Sec-Fetch-Site", "same-origin"}},
		"a small one":            {rowsAnswer(2), http.MethodGet, own},
		"an error":               {func(w http.ResponseWriter, r *http.Request) { WriteJSON(w, http.StatusBadGateway, jobRows(500)) }, http.MethodGet, own},
		"text":                   {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, big) }, http.MethodGet, own},
		"one with a validator":   {func(w http.ResponseWriter, r *http.Request) { w.Header().Set("ETag", `"a"`); rowsAnswer(500)(w, r) }, http.MethodGet, own},
		"one that is encoded": {func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Encoding", "br")
			rowsAnswer(500)(w, r)
		}, http.MethodGet, own},
		"one that is only a code": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
		}, http.MethodGet, own},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, want := answered(t, c.h, c.method, c.header...), httptest.NewRecorder()
			c.h(want, httptest.NewRequest(c.method, "/api/x", nil))
			body, _ := io.ReadAll(got.Body)
			if got.StatusCode != want.Code || got.Header.Get("Content-Encoding") != want.Header().Get("Content-Encoding") || !bytes.Equal(body, want.Body.Bytes()) {
				t.Errorf("%d %v with %d bytes, want %d %v with %d", got.StatusCode, got.Header, len(body), want.Code, want.Header(), want.Body.Len())
			}
		})
	}
}

func TestAStreamIsNotHeld(t *testing.T) {
	t.Parallel()
	for name, kind := range map[string]string{"events": "text/event-stream", "rows": "application/json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			step := make(chan struct{})
			srv := httptest.NewServer(CompressJSON(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", kind)
				rc := http.NewResponseController(w)
				w.WriteHeader(http.StatusOK)
				for range 2 {
					_, _ = io.WriteString(w, strings.Repeat("x", minCompressed)+"\n")
					_ = rc.Flush()
					select {
					case <-step:
					case <-r.Context().Done():
						return
					}
				}
			})))
			defer srv.Close()
			res, err := srv.Client().Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			for range 2 {
				line := make([]byte, minCompressed+1)
				if _, err := io.ReadFull(res.Body, line); err != nil || line[minCompressed] != '\n' {
					t.Fatalf("a flushed part did not arrive: %v", err)
				}
				step <- struct{}{}
			}
			if rest, err := io.ReadAll(res.Body); err != nil || len(rest) > 0 {
				t.Errorf("rest %q, %v", rest, err)
			}
		})
	}
}
