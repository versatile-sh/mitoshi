package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func validPreferences() Preferences {
	return Preferences{
		Org:        "acme",
		Favourites: []string{"acme/api", "acme/web"},
	}
}

func fields(issues []PreferenceIssue) []string {
	out := make([]string, len(issues))
	for i, is := range issues {
		out[i] = is.Field
	}
	return out
}

func TestNormalizeAcceptsAValidDocument(t *testing.T) {
	t.Parallel()
	got, issues := validPreferences().Normalize()
	if len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
	if len(got.Favourites) != 2 {
		t.Fatalf("document = %+v", got)
	}
}

func TestNormalizeMakesNilListsEmpty(t *testing.T) {
	t.Parallel()
	got, issues := Preferences{}.Normalize()
	if len(issues) != 0 || got.Favourites == nil {
		t.Fatalf("got %+v, issues %v", got, issues)
	}
}

func TestNormalizeDropsRepeatedFavouritesAndKeepsTheOrder(t *testing.T) {
	t.Parallel()
	p := validPreferences()
	p.Favourites = []string{"acme/web", "ACME/web", "acme/api"}
	got, issues := p.Normalize()
	if len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
	if strings.Join(got.Favourites, ",") != "acme/web,acme/api" {
		t.Fatalf("favourites = %v", got.Favourites)
	}
}

func TestNormalizeRejectsWhatCannotBeStored(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		mutate func(*Preferences)
		field  string
	}{
		"org with a slash":        {func(p *Preferences) { p.Org = "a/b" }, "org"},
		"favourite without owner": {func(p *Preferences) { p.Favourites = []string{"api"} }, "favourites[0]"},
		"favourite traversal":     {func(p *Preferences) { p.Favourites = []string{"../x"} }, "favourites[0]"},
		"too many favourites":     {func(p *Preferences) { p.Favourites = manyRepos(MaxFavourites + 1) }, "favourites"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := validPreferences()
			tc.mutate(&p)
			_, issues := p.Normalize()
			for _, f := range fields(issues) {
				if f == tc.field {
					return
				}
			}
			t.Fatalf("want an issue on %q, got %v", tc.field, issues)
		})
	}
}

func TestPreferencesDocumentHasNoCategories(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(validPreferences())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "categories") {
		t.Fatalf("document = %s", raw)
	}
}

func manyRepos(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "acme/r" + strings.Repeat("a", i%7) + strings.Repeat("b", i/7)
	}
	return out
}
