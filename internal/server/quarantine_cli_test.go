package server

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestTheQuarantineOfAStoreIsPrintedForARunner(t *testing.T) {
	t.Setenv("MITOSHI_DATABASE_URL", "")
	t.Setenv("GITHUB_REPOSITORY", "acme/shop")
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	run := func(args ...string) (int, string, string) {
		var out, errs strings.Builder
		code := MainTests(os.Getenv, time.Now)(context.Background(), args, &out, &errs)
		return code, out.String(), errs.String()
	}
	if code, out, errs := run("quarantine", "list"); code != 1 || out != "" || !strings.Contains(errs, "there is no store at") {
		t.Errorf("before the first serve: exit %d, %q, %q", code, out, errs)
	}
	place := "file:" + dir + "/mitoshi/store"
	st, err := store.Open(place)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []model.QuarantineEntry{
		{Repo: "acme/shop", Suite: "acme.com/shop", Name: "TestPay", Stack: "go", Actor: "alice", At: time.Now()},
		{Repo: "acme/web", Suite: "acme.com/web", Name: "TestOther", Stack: "go", Actor: "alice", At: time.Now()},
	} {
		if _, err := st.(model.QuarantineStore).PutQuarantine(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"the repository of the job": {"quarantine", "list", "--format", "go"},
		"words after the flags":     {"--format=go", "quarantine", "list", "--repo", "ACME/Shop", "--store", place},
	} {
		if code, out, errs := run(args...); code != 0 || out != "^TestPay$\n" || errs != "" {
			t.Errorf("%s: exit %d, %q, %q", name, code, out, errs)
		}
	}
	for want, args := range map[string][]string{
		"it is mitoshi tests quarantine list":   {"quarantine"},
		`is written owner/name, not "shop"`:     {"quarantine", "list", "--repo", "shop"},
		"--format takes table, json, csv, go, ": {"quarantine", "list", "--format", "yaml"},
		"two places":                            {"quarantine", "list", "--store", place, "--server", "https://ci.acme.com"},
	} {
		if code, out, errs := run(args...); code != 2 || out != "" || !strings.Contains(errs, want) {
			t.Errorf("%v: exit %d, %q, %q", args, code, out, errs)
		}
	}
	if code, _, errs := run("quarantine", "list", "--store", "memory"); code != 1 || !strings.Contains(errs, "belongs to one process") {
		t.Errorf("a store in memory: exit %d, %q", code, errs)
	}
}
