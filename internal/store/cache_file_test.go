package store

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func openCacheFolder(t *testing.T, dir string) *fileStore {
	t.Helper()
	f, ok := mustOpen(t, "file:"+dir).(*fileStore)
	if !ok {
		t.Fatal("not a file store")
	}
	return f
}

func answerOfRuns() model.CacheEntry {
	return model.CacheEntry{
		ETag: `W/"abc"`, Next: "https://api.github.com/x?page=2", Immutable: true, At: base,
		Body: []byte("[" + strings.Repeat(`{"id":1,"name":"test \n1/12","status":"completed","conclusion":"success"},`+"\n", 2000) + "{}]"),
	}
}

func cacheFiles(t *testing.T, f *fileStore, kind string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(f.dir, cacheDirName, kind, "*"))
	must(t, err)
	return files
}

func wantCached(t *testing.T, f *fileStore, key string, want model.CacheEntry) {
	t.Helper()
	got, ok, err := f.GetCache(t.Context(), "http", key)
	must(t, err)
	if !ok || got.ETag != want.ETag || got.Next != want.Next || got.Immutable != want.Immutable || !got.At.Equal(want.At) || !bytes.Equal(got.Body, want.Body) {
		t.Fatalf("read ok=%v etag=%q next=%q immutable=%v at=%v and %d bytes, want %q %q %v %v and %d bytes",
			ok, got.ETag, got.Next, got.Immutable, got.At, len(got.Body), want.ETag, want.Next, want.Immutable, want.At, len(want.Body))
	}
}

func TestAStoreThatWasClosedKeepsNothingMore(t *testing.T) {
	f := openCacheFolder(t, t.TempDir())
	var all sync.WaitGroup
	for i := range 8 {
		all.Go(func() {
			for n := range 200 {
				if err := f.PutCache(t.Context(), "http", strconv.Itoa(i*1000+n), answerOfRuns()); err != nil {
					if !errors.Is(err, os.ErrClosed) {
						t.Error(err)
					}
					return
				}
			}
		})
	}
	must(t, f.Close())
	kept := filepath.Join(f.dir, cacheDirName)
	must(t, os.RemoveAll(kept))
	all.Wait()
	if _, err := os.Stat(kept); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a closed store wrote %d answers", len(cacheFiles(t, f, "http")))
	}
}

func writePlain(t *testing.T, f *fileStore, key string, e model.CacheEntry) string {
	t.Helper()
	path, err := f.cachePath("http", key)
	must(t, err)
	raw, err := json.Marshal(fileCacheRecord{Key: key, CacheEntry: e})
	must(t, err)
	must(t, os.MkdirAll(filepath.Dir(path), dirMode))
	must(t, os.WriteFile(path+plainCacheExt, raw, fileMode))
	return path + plainCacheExt
}

func TestAnAnswerIsKeptPacked(t *testing.T) {
	f, in := openCacheFolder(t, t.TempDir()), answerOfRuns()
	must(t, f.PutCache(t.Context(), "http", "runs", in))
	wantCached(t, f, "runs", in)
	files := cacheFiles(t, f, "http")
	if len(files) != 1 {
		t.Fatalf("files %v, want one", files)
	}
	info, err := os.Stat(files[0])
	must(t, err)
	if info.Size() > int64(len(in.Body))/10 {
		t.Errorf("%d bytes on disk for a list of %d bytes, want a tenth at most", info.Size(), len(in.Body))
	}
	if info.Mode().Perm() != fileMode {
		t.Errorf("mode %v, want %v", info.Mode().Perm(), os.FileMode(fileMode))
	}
	empty := model.CacheEntry{ETag: `"e"`, At: base}
	must(t, f.PutCache(t.Context(), "http", "empty", empty))
	wantCached(t, f, "empty", empty)
}

func TestAnAnswerOfAnOlderVersionIsReadAndThenPacked(t *testing.T) {
	f, in := openCacheFolder(t, t.TempDir()), answerOfRuns()
	plain := writePlain(t, f, "runs", in)
	wantCached(t, f, "runs", in)
	in.ETag, in.Body = `"newer"`, []byte(`[]`)
	must(t, f.PutCache(t.Context(), "http", "runs", in))
	wantCached(t, f, "runs", in)
	if files := cacheFiles(t, f, "http"); len(files) != 1 || files[0] == plain {
		t.Errorf("files %v, want the packed one alone", files)
	}
}

func TestADamagedAnswerIsAMissAndIsWrittenAgain(t *testing.T) {
	f, in := openCacheFolder(t, t.TempDir()), answerOfRuns()
	must(t, f.PutCache(t.Context(), "http", "runs", in))
	path := cacheFiles(t, f, "http")[0]
	whole, err := os.ReadFile(path)
	must(t, err)
	flipped := slices.Clone(whole)
	flipped[len(flipped)/2] ^= 0xff
	var other, headless bytes.Buffer
	must(t, packCache(&other, "another key", in))
	zw := gzip.NewWriter(&headless)
	_, err = zw.Write([]byte("no line and no JSON"))
	must(t, err)
	must(t, zw.Close())
	for name, raw := range map[string][]byte{
		"empty": {}, "not packed": []byte(`{"key":"runs"}`), "cut": whole[:len(whole)-9], "flipped": flipped,
		"followed by something": append(slices.Clone(whole), "tail"...), "of another key": other.Bytes(), "without a head": headless.Bytes(),
	} {
		must(t, os.WriteFile(path, raw, fileMode))
		if e, ok, err := f.GetCache(t.Context(), "http", "runs"); ok || err != nil {
			t.Errorf("%s: read %d bytes, ok=%v err=%v, want a miss", name, len(e.Body), ok, err)
		}
		must(t, f.PutCache(t.Context(), "http", "runs", in))
		wantCached(t, f, "runs", in)
	}
}

func TestWhatIsUnpackedHasALimit(t *testing.T) {
	var packed bytes.Buffer
	must(t, packCache(&packed, "zeros", model.CacheEntry{Body: make([]byte, maxCacheHead+4096), At: base}))
	if packed.Len() > 32<<10 {
		t.Fatalf("%d bytes packed, want a small file that opens to a large one", packed.Len())
	}
	if rec, ok := unpackCache(bytes.NewReader(packed.Bytes()), maxCacheHead+4096); !ok || len(rec.Body) != maxCacheHead+4096 {
		t.Errorf("at the limit read %d bytes, ok=%v", len(rec.Body), ok)
	}
	if _, ok := unpackCache(bytes.NewReader(packed.Bytes()), 1024); ok {
		t.Error("read past the limit")
	}
	f := openCacheFolder(t, t.TempDir())
	if err := f.PutCache(t.Context(), "http", "huge", model.CacheEntry{Body: make([]byte, maxCacheBody+1)}); err == nil {
		t.Error("kept an answer that would be too large to read back")
	}
	if err := f.PutCache(t.Context(), "http", strings.Repeat("k", maxCacheHead), model.CacheEntry{}); err == nil {
		t.Error("kept an answer whose address would be too long to read back")
	}
	if files := cacheFiles(t, f, "http"); len(files) != 0 {
		t.Errorf("left %v behind", files)
	}
}

func TestPruneCacheCountsPackedAndPlainAnswers(t *testing.T) {
	f := openCacheFolder(t, t.TempDir())
	const size = 10_000
	old := writePlain(t, f, "old", model.CacheEntry{Body: bytes.Repeat([]byte("x"), size), At: base})
	must(t, os.Chtimes(old, base, base))
	putAged(t, f, "http", "mid", size, base.Add(time.Hour))
	putAged(t, f, "http", "new", size, base.Add(2*time.Hour))
	removed, err := f.PruneCache(t.Context(), "", 2*size+size/2)
	must(t, err)
	if _, err := os.Stat(old); removed != 1 || !os.IsNotExist(err) {
		t.Fatalf("removed %d, the oldest one is still there: %v", removed, err == nil)
	}
	if removed, err = f.PruneCache(t.Context(), "", size+size/2); err != nil || removed != 1 {
		t.Fatalf("removed %d packed ones, err %v, want 1", removed, err)
	}
	if _, ok, _ := f.GetCache(t.Context(), "http", "new"); !ok {
		t.Error("the newest one went")
	}
}
