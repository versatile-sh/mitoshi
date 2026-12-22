package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const filesHead = "0123456789abcdef0123456789abcdef01234567"

type fakeFile struct {
	Filename    string `json:"filename"`
	Status      string `json:"status"`
	Additions   int    `json:"additions"`
	Deletions   int    `json:"deletions"`
	Changes     int    `json:"changes"`
	Patch       string `json:"patch,omitempty"`
	ContentsURL string `json:"contents_url"`
}

func filesServer(t *testing.T, total int, patch string, hits *atomic.Int32) *prSource {
	t.Helper()
	return newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/pulls/7":
			_, _ = fmt.Fprintf(w, `{"number":7,"state":"open","changed_files":%d,"head":{"ref":"f","sha":%q},"base":{"ref":"main"}}`, total, filesHead)
		case "/repos/o/r/pulls/7/files":
			hits.Add(1)
			var page, per int
			_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
			_, _ = fmt.Sscan(r.URL.Query().Get("per_page"), &per)
			var out []fakeFile
			for i := (page - 1) * per; i < min(page*per, total); i++ {
				out = append(out, fakeFile{Filename: fmt.Sprintf("f%d.go", i), Status: "modified", Additions: 1, Changes: 1, Patch: patch, ContentsURL: "https://x/contents/f?ref=" + filesHead})
			}
			_ = json.NewEncoder(w).Encode(out)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestPullRequestFilesPagesAndCaps(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := filesServer(t, 450, "@@ -1 +1 @@\n-a\n+b", &hits)
	got, err := p.PullRequestFiles(context.Background(), "o/r", 7, "")
	if err != nil || len(got.Files) != maxPRFiles || !got.Truncated || got.HeadSHA != filesHead {
		t.Fatalf("files=%d truncated=%v head=%q err=%v", len(got.Files), got.Truncated, got.HeadSHA, err)
	}
	if got.Files[0].Patch == "" {
		t.Fatalf("first = %+v", got.Files[0])
	}
	for i, f := range got.Files {
		if f.Filename != fmt.Sprintf("f%d.go", i) {
			t.Fatalf("file %d is %s, want the order of GitHub", i, f.Filename)
		}
	}
	if hits.Load() != 3 {
		t.Fatalf("read %d pages, want only the 3 that are shown", hits.Load())
	}
}

func TestPullRequestFilesReadsItsPagesTogether(t *testing.T) {
	t.Parallel()
	var started atomic.Int32
	all := make(chan struct{})
	p := newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r/pulls/7" {
			_, _ = fmt.Fprintf(w, `{"number":7,"changed_files":250,"head":{"sha":%q}}`, filesHead)
			return
		}
		if started.Add(1) == 3 {
			close(all)
		}
		select {
		case <-all:
			_, _ = fmt.Fprintf(w, `[{"filename":"page-%s.go"}]`, r.URL.Query().Get("page"))
		case <-r.Context().Done():
		}
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := p.PullRequestFiles(ctx, "o/r", 7, "")
	if err != nil || len(got.Files) != 3 || got.Files[0].Filename != "page-1.go" || got.Files[2].Filename != "page-3.go" {
		t.Fatalf("files=%+v err=%v: every page must start before another one ends", got.Files, err)
	}
}

func TestPullRequestFilesFailsWithTheErrorOfItsPage(t *testing.T) {
	t.Parallel()
	p := newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/pulls/7":
			_, _ = fmt.Fprintf(w, `{"number":7,"changed_files":250,"head":{"sha":%q}}`, filesHead)
		case r.URL.Query().Get("page") == "3":
			http.NotFound(w, r)
		default:
			<-r.Context().Done()
		}
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := p.PullRequestFiles(ctx, "o/r", 7, "")
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the answer of page 3 at once", err)
	}
}

func TestPullRequestFilesExactCapIsNotTruncated(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := filesServer(t, maxPRFiles, "", &hits)
	got, err := p.PullRequestFiles(context.Background(), "o/r", 7, "")
	if err != nil || len(got.Files) != maxPRFiles || got.Truncated {
		t.Fatalf("files=%d truncated=%v err=%v", len(got.Files), got.Truncated, err)
	}
}

func TestPullRequestFilesPatchCaps(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	big := "@@ -1 +1 @@\n" + strings.Repeat("+"+strings.Repeat("x", 99)+"\n", 2000)
	p := filesServer(t, 40, big, &hits)
	got, err := p.PullRequestFiles(context.Background(), "o/r", 7, "")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, f := range got.Files {
		if len(f.Patch) > maxFilePatchBytes {
			t.Fatalf("%s patch %d bytes over the file cap", f.Filename, len(f.Patch))
		}
		if !f.PatchTruncated {
			t.Fatalf("%s should be marked truncated", f.Filename)
		}
		total += len(f.Patch)
	}
	if total > maxTotalPatchBytes {
		t.Fatalf("total patch %d over the cap", total)
	}
	if got.Files[0].Patch == "" || got.Files[len(got.Files)-1].Patch != "" {
		t.Fatalf("first/last patch = %d/%d bytes", len(got.Files[0].Patch), len(got.Files[len(got.Files)-1].Patch))
	}
	if !strings.HasSuffix(got.Files[0].Patch, "x") {
		t.Fatal("patch must end on a whole line")
	}
}

func TestPullRequestFilesImmutableByHead(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := filesServer(t, 3, "@@ -1 +1 @@", &hits)
	for range 2 {
		if _, err := p.PullRequestFiles(context.Background(), "o/r", 7, ""); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("files read %d times for one head", hits.Load())
	}

	if _, err := p.PullRequestFiles(context.Background(), "o/r", 7, filesHead); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("a known head must not refetch, hits=%d", hits.Load())
	}
}

func TestPRFilesPageIsImmutableOnlyForItsOwnHead(t *testing.T) {
	t.Parallel()
	own := []byte(`[{"contents_url":"https://x/c?ref=` + filesHead + `"}]`)
	other := []byte(`[{"contents_url":"https://x/c?ref=ffffffffffffffffffffffffffffffffffffffff"}]`)
	if !prFilesImmutable(filesHead, own) || prFilesImmutable(filesHead, other) || prFilesImmutable("abc", own) || prFilesImmutable(filesHead, []byte("x")) {
		t.Fatal("immutability must hold only for a full head whose files belong to it")
	}
}
