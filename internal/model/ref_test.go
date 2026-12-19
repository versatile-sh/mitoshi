package model

import "testing"

func TestRefClassSeparatesDefaultBranchPullRequestsAndTheRest(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, event, branch, def, want string
	}{
		{"push to the known default", "push", "develop", "develop", RefDefault},
		{"push to another branch", "push", "feature/x", "develop", RefOther},
		{"main is not the default here", "push", "main", "develop", RefOther},
		{"pull request", "pull_request", "feature/x", "main", RefPR},
		{"pull request on the default name", "pull_request", "main", "main", RefPR},
		{"merge queue", "merge_group", "gh-readonly-queue/main/pr-4-abc", "main", RefPR},
		{"schedule runs on the default branch", "schedule", "", "", RefDefault},
		{"dispatch on the default", "workflow_dispatch", "main", "main", RefDefault},
		{"main assumed while unknown", "push", "main", "", RefDefault},
		{"master assumed while unknown", "push", "Master", "", RefDefault},
		{"trunk assumed while unknown", "push", "trunk", "", RefDefault},
		{"other branch while unknown", "push", "release/1", "", RefOther},
		{"tag", "push", "", "main", RefOther},
	}
	for _, c := range cases {
		if got := RefClass(c.event, c.branch, c.def); got != c.want {
			t.Errorf("%s: RefClass(%q, %q, %q) = %q, want %q", c.name, c.event, c.branch, c.def, got, c.want)
		}
	}
}

func TestBranchBookIsNilSafeAndKeepsTheLastBranch(t *testing.T) {
	t.Parallel()
	var nilBook *BranchBook
	nilBook.Set("o/r", "main")
	if nilBook.Get("o/r") != "" {
		t.Fatal("a nil book must know nothing")
	}
	var b BranchBook
	if b.Get("o/r") != "" {
		t.Fatal("an empty book must know nothing")
	}
	b.Set("o/r", "main")
	b.Set("o/r", "")
	if b.Get("o/r") != "main" {
		t.Fatal("an empty branch must not erase a known one")
	}
	b.Set("o/r", "develop")
	if b.Get("o/r") != "develop" {
		t.Fatal("the latest branch wins")
	}
}

func TestValidRefClass(t *testing.T) {
	t.Parallel()
	for _, s := range []string{RefDefault, RefPR, RefOther} {
		if !ValidRefClass(s) {
			t.Errorf("%q must be valid", s)
		}
	}
	if ValidRefClass("") || ValidRefClass("main") {
		t.Fatal("anything else is not a ref class")
	}
}
