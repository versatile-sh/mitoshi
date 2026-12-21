package store

import (
	"context"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func seedResults(t *testing.T, st model.Store, repo string) model.RunRef {
	t.Helper()
	ref := model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}
	must(t, st.(model.TestResultStore).PutTestResults(context.Background(), ref, 7, []model.TestResult{
		{Seq: 1, Pkg: "p", Name: "TestA", Outcome: model.OutcomeFail, At: base, Output: []string{"private"}},
	}))
	return ref
}

func hasResults(t *testing.T, st model.Store, ref model.RunRef) bool {
	t.Helper()
	got, err := st.(model.TestResultStore).RunTestResults(context.Background(), ref)
	must(t, err)
	return len(got) > 0
}

func testErasesResults(t *testing.T, st model.Store) {
	t.Helper()
	ctx := context.Background()
	tenant, foreign := freshOwner(), freshOwner()
	a, b, f := seedResults(t, st, tenant+"/a"), seedResults(t, st, tenant+"/b"), seedResults(t, st, foreign+"/a")
	er := st.(Eraser)
	_, err := er.EraseRepo(ctx, a.Repo, true)
	must(t, err)
	if !hasResults(t, st, a) {
		t.Fatal("a dry run deleted test results")
	}
	_, err = er.EraseRepo(ctx, a.Repo, false)
	must(t, err)
	if hasResults(t, st, a) {
		t.Error("erasing a repository leaves its test results")
	}
	if !hasResults(t, st, b) || !hasResults(t, st, f) {
		t.Error("erasing a repository removed the results of another one")
	}
	_, err = er.EraseTenant(ctx, tenant, false)
	must(t, err)
	if hasResults(t, st, b) {
		t.Error("erasing a tenant leaves its test results")
	}
	if !hasResults(t, st, f) {
		t.Error("erasing a tenant removed the results of another one")
	}
}

func TestEraseRemovesTestResults(t *testing.T) {
	for name, dsn := range map[string]string{"memory": "memory", "file": "file:" + t.TempDir()} {
		t.Run(name, func(t *testing.T) { testErasesResults(t, mustOpen(t, dsn)) })
	}
	t.Run("postgres", func(t *testing.T) { testErasesResults(t, openAppRoleStore(t)) })
}

func TestEraseRemovesTheCachedReadingOfArtifacts(t *testing.T) {
	st, ctx := openAppRoleStore(t), context.Background()
	tenant := freshOwner()
	key := func(repo string) string { return "https://api.github.com/" + tenant + "/" + repo + "#9" }
	for _, repo := range []string{"a", "b"} {
		must(t, st.PutCache(ctx, "artifact-tests-4", key(repo), model.CacheEntry{Immutable: true, Body: []byte("private")}))
	}
	has := func(repo string) bool {
		_, ok, err := st.GetCache(ctx, "artifact-tests-4", key(repo))
		must(t, err)
		return ok
	}
	_, err := st.EraseRepo(ctx, tenant+"/a", false)
	must(t, err)
	if has("a") || !has("b") {
		t.Errorf("after erasing one repository: a %v, b %v", has("a"), has("b"))
	}
	_, err = st.EraseTenant(ctx, tenant, false)
	must(t, err)
	if has("b") {
		t.Error("erasing a tenant leaves the cached reading of its artifacts")
	}
}
