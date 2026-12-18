package model

import (
	"strings"
	"testing"
)

func validPreferences() Preferences {
	return Preferences{
		Org:        "acme",
		Favourites: []string{"acme/api", "acme/web"},
		Categories: []Category{
			{ID: "c1", Org: "acme", Name: "Platform", Icon: "cpu", Repos: []string{"acme/api"}},
			{ID: "c2", Org: "acme", Name: "Web", Icon: "globe", Repos: []string{"acme/web"}},
		},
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
	if len(got.Favourites) != 2 || len(got.Categories) != 2 {
		t.Fatalf("document = %+v", got)
	}
}

func TestNormalizeMakesNilListsEmpty(t *testing.T) {
	t.Parallel()
	got, issues := Preferences{}.Normalize()
	if len(issues) != 0 || got.Favourites == nil || got.Categories == nil {
		t.Fatalf("got %+v, issues %v", got, issues)
	}
}

func TestNormalizeCleansWhatItCanAndKeepsTheOrder(t *testing.T) {
	t.Parallel()
	p := validPreferences()
	p.Favourites = []string{"acme/web", "ACME/web", "acme/api"}
	p.Categories[0].Name = "  Core   platform  "
	p.Categories[0].Repos = []string{"acme/api", "Acme/API"}
	got, issues := p.Normalize()
	if len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
	if strings.Join(got.Favourites, ",") != "acme/web,acme/api" {
		t.Fatalf("favourites = %v", got.Favourites)
	}
	if got.Categories[0].Name != "Core platform" || len(got.Categories[0].Repos) != 1 {
		t.Fatalf("category = %+v", got.Categories[0])
	}
}

func TestNormalizeRejectsWhatCannotBeStored(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		mutate func(*Preferences)
		field  string
	}{
		"org with a slash":         {func(p *Preferences) { p.Org = "a/b" }, "org"},
		"favourite without owner":  {func(p *Preferences) { p.Favourites = []string{"api"} }, "favourites[0]"},
		"favourite traversal":      {func(p *Preferences) { p.Favourites = []string{"../x"} }, "favourites[0]"},
		"empty name":               {func(p *Preferences) { p.Categories[0].Name = "   " }, "categories[0].name"},
		"control character":        {func(p *Preferences) { p.Categories[0].Name = "a\x00b" }, "categories[0].name"},
		"name too long":            {func(p *Preferences) { p.Categories[0].Name = strings.Repeat("x", MaxCategoryNameRunes+1) }, "categories[0].name"},
		"duplicate name":           {func(p *Preferences) { p.Categories[1].Name = "platform" }, "categories[1].name"},
		"duplicate id":             {func(p *Preferences) { p.Categories[1].ID = "c1" }, "categories[1].id"},
		"bad id":                   {func(p *Preferences) { p.Categories[0].ID = "a b" }, "categories[0].id"},
		"bad icon":                 {func(p *Preferences) { p.Categories[0].Icon = "<svg>" }, "categories[0].icon"},
		"repo of another org":      {func(p *Preferences) { p.Categories[0].Repos = []string{"other/api"} }, "categories[0].repos[0]"},
		"category without org":     {func(p *Preferences) { p.Categories[0].Org = "" }, "categories[0].org"},
		"too many favourites":      {func(p *Preferences) { p.Favourites = manyRepos(MaxFavourites + 1) }, "favourites"},
		"too many repos in a list": {func(p *Preferences) { p.Categories[0].Repos = manyRepos(MaxReposPerCategory + 1) }, "categories[0].repos"},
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

func TestNormalizeKeepsTheSameNameInAnotherOrg(t *testing.T) {
	t.Parallel()
	p := validPreferences()
	p.Categories[1] = Category{ID: "c3", Org: "other", Name: "Platform", Icon: "cpu", Repos: []string{}}
	if _, issues := p.Normalize(); len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
}

func TestNormalizeCapsCategoriesPerOrg(t *testing.T) {
	t.Parallel()
	p := Preferences{}
	for i := 0; i <= MaxCategoriesPerOrg; i++ {
		p.Categories = append(p.Categories, Category{ID: "c" + strings.Repeat("x", i), Org: "acme", Name: "n" + strings.Repeat("x", i), Icon: "cpu"})
	}
	if _, issues := p.Normalize(); len(issues) == 0 {
		t.Fatal("expected an issue past the per-organization cap")
	}
}

func manyRepos(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "acme/r" + strings.Repeat("a", i%7) + strings.Repeat("b", i/7)
	}
	return out
}
