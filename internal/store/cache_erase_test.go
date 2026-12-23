package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type keptKey struct{ kind, key string }

func keptOfRepo(repo string) []keptKey {
	const api = "https://api.github.com"
	lower := strings.ToLower(repo)
	return []keptKey{
		{"http", api + "/repos/" + repo},
		{"http", api + "/repos/" + repo + "?per_page=1"},
		{"http", api + "/repos/" + repo + "/actions/runs/7/attempts/1/jobs?per_page=100"},
		{"http", "https://ghe.example.com/api/v3/repos/" + repo + "/pulls/7"},
		{"http", "done|" + api + "/repos/" + repo + "/actions/runs/7/attempts/1"},
		{"http", "kept|pulls|" + lower + "|open|30|"},
		{"http", "kept|pull-context|" + lower + "#7"},
		{"http", "kept|open-pulls|" + lower},
		{"http", "kept|required|" + lower + "|main"},
		{"log", api + "|" + repo + "#11"},
		{"artifact-tests-13", api + "/" + repo + "#5"},
		{"samples", repo + "#7#1"},
		{"log-caches-1", "/" + repo + "#7#1"},
		{"hub-runs", repo},
		{"hub-synced", repo},
		{"hub-view", repo + "#7#1"},
		{"hub-latest", repo + "#7"},
	}
}

func keptOfOthers(owner string) []keptKey {
	const api = "https://api.github.com"
	var out []keptKey
	for _, repo := range []string{owner + "/app-2", owner + "/app.js", owner + "/my-app", owner + "/ap", "x" + owner + "/app"} {
		out = append(out, keptOfRepo(repo)...)
	}
	return append(out,
		keptKey{"http", api + "/repos/neighbour/tools/contents/" + owner + "/app"},
		keptKey{"http", api + "/repos/neighbour/tools/contents/repos/" + owner + "/app/readme.md"},
		keptKey{"http", api + "/repos/neighbour/" + owner + "/app"},
		keptKey{"http", "kept|required|neighbour/tools|" + owner + "/app"},
		keptKey{"http", api + "/orgs/" + owner + "/actions/runners"},
		keptKey{"http", "kept|login|0123456789abcdef"},
		keptKey{"http", "kept|status|gh|0123456789abcdef"},
		keptKey{"http", api + "/user"},
		keptKey{"http", api + "/user/repos?per_page=100"},
	)
}

func openEachStore(t *testing.T) map[string]model.Store {
	t.Helper()
	return map[string]model.Store{"memory": mustOpen(t, "memory"), "file": mustOpen(t, "file:"+t.TempDir())}
}

func putKept(t *testing.T, st model.Store, keys []keptKey) {
	t.Helper()
	for _, k := range keys {
		must(t, st.(model.Cache).PutCache(context.Background(), k.kind, k.key, model.CacheEntry{Body: []byte("private " + k.key), At: base}))
	}
}

func stillKept(t *testing.T, st model.Store, keys []keptKey) (left []keptKey) {
	t.Helper()
	for _, k := range keys {
		_, ok, err := st.(model.Cache).GetCache(context.Background(), k.kind, k.key)
		must(t, err)
		if ok {
			left = append(left, k)
		}
	}
	return left
}

func testErasesWhatIsKept(t *testing.T, st model.Store) {
	ctx, er, owner := context.Background(), st.(Eraser), freshOwner()
	mine, others := keptOfRepo(strings.ToUpper(owner)+"/App"), keptOfOthers(owner)
	putKept(t, st, mine)
	putKept(t, st, others)
	erase := func(what func(context.Context, string, bool) (ErasureReport, error), name string, dry bool, want int) {
		t.Helper()
		rep, err := what(ctx, name, dry)
		must(t, err)
		if rep.Rows["cache_entries"] != want {
			t.Errorf("erasing %s (dry %v) counted %d kept answers, want %d", name, dry, rep.Rows["cache_entries"], want)
		}
	}

	erase(er.EraseRepo, owner+"/app", true, len(mine))
	if left := stillKept(t, st, mine); len(left) != len(mine) {
		t.Fatalf("a dry run left %d of %d kept answers", len(left), len(mine))
	}
	erase(er.EraseRepo, owner+"/app", false, len(mine))
	if left := stillKept(t, st, mine); len(left) != 0 {
		t.Errorf("still kept of the repository: %q", left)
	}
	if left := stillKept(t, st, others); len(left) != len(others) {
		t.Errorf("%d of %d kept answers of others are left", len(left), len(others))
	}
	erase(er.EraseRepo, owner+"/app", false, 0)

	stays := func(k keptKey) bool {
		return strings.Contains(k.key, "neighbour/") || strings.Contains(strings.ToLower(k.key), "x"+owner+"/") || strings.HasPrefix(k.key, "kept|login") ||
			strings.HasPrefix(k.key, "kept|status") || strings.Contains(k.key, "/user")
	}
	want := 0
	for _, k := range others {
		if stays(k) {
			want++
		}
	}
	erase(er.EraseTenant, owner, false, len(others)-want)
	for _, k := range stillKept(t, st, others) {
		if !stays(k) {
			t.Errorf("still kept of the organisation: %q", k)
		}
		want--
	}
	if want != 0 {
		t.Errorf("%d kept answers of others are gone with the organisation", want)
	}
}

func TestErasingReachesEveryKeptAnswerAndNoNeighbour(t *testing.T) {
	for name, st := range openEachStore(t) {
		t.Run(name, func(t *testing.T) { testErasesWhatIsKept(t, st) })
	}
	t.Run("postgres", func(t *testing.T) { testErasesWhatIsKept(t, openAppRoleStore(t)) })
}

func TestErasingReachesOldAndDamagedFiles(t *testing.T) {
	f := openCacheFolder(t, t.TempDir())
	owner := freshOwner()
	mine, other := "https://api.github.com/repos/"+owner+"/app/pulls/7", "https://api.github.com/repos/"+owner+"/app-2/pulls/7"
	writePlain(t, f, mine, answerOfRuns())
	writePlain(t, f, other, answerOfRuns())
	damaged := filepath.Join(f.dir, cacheDirName, "http", strings.Repeat("0", 64)+packedCacheExt)
	must(t, os.WriteFile(damaged, []byte("half of an answer of "+owner+"/app"), 0o600))
	rep, err := f.EraseRepo(context.Background(), owner+"/app", false)
	must(t, err)
	if rep.Rows["cache_entries"] != 2 {
		t.Errorf("counted %d kept answers, want the one of an older version and the damaged one", rep.Rows["cache_entries"])
	}
	if left := cacheFiles(t, f, "http"); len(left) != 1 {
		t.Errorf("files left: %q", left)
	}
	wantCached(t, f, other, answerOfRuns())
}
