package e2ereport

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	snapError    = "Image was 0.6377% different from saved snapshot with 1372 different pixels."
	namedError   = "The 'home' image is different. Threshold limit of '0' exceeded: '0.04'"
	folderError  = "Image difference greater than threshold: 0"
	countedError = "Image diff factor (0.013%) is bigger than maximum threshold option 0.01."
	otherError   = "AssertionError: Timed out retrying after 4000ms: expected '<h1>' to be visible"
	visualFile   = "cypress/e2e/home.cy.ts"
)

type visualCase struct {
	titles  []string
	states  string
	message string
}

func visualTest(message, states string, titles ...string) visualCase {
	return visualCase{titles: titles, states: states, message: message}
}

func visualResult(t *testing.T, spec string, shots []string, tests ...visualCase) string {
	t.Helper()
	type object = map[string]any
	words := map[rune]string{'f': "failed", 'p': "passed"}
	rows, listed := []object{}, []object{}
	for _, c := range tests {
		attempts, state := []object{}, ""
		for _, s := range c.states {
			state = words[s]
			attempts = append(attempts, object{"state": state})
		}
		row := object{"title": c.titles, "state": state, "attempts": attempts}
		if c.message != "" {
			row["error"] = c.message
		}
		rows = append(rows, row)
	}
	for _, s := range shots {
		listed = append(listed, object{"path": s})
	}
	raw, err := json.Marshal(object{"schema": CypressSchema, "cypress": "16.3.0", "browser": "chrome", "spec": spec, "tests": rows, "screenshots": listed})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func visualFiles(result string, names ...string) map[string]string {
	files := map[string]string{"results.json": result}
	for i, n := range names {
		files[n] = strings.Repeat("p", i+1)
	}
	return files
}

func visualRun(t *testing.T, result string, names ...string) model.E2ERunRecord {
	t.Helper()
	r, _ := run(t, collect(t, 1, "cypress", archive(t, visualFiles(result, names...))))
	return r
}

func roles(media []model.E2EMedia) map[string]string {
	out := map[string]string{}
	for _, m := range media {
		if m.Role != "" {
			key := m.Group + ": " + m.Role
			if m.Composite {
				key += ", composite"
			}
			out[key] = m.Loc.Entry
		}
	}
	return out
}

func sameRoles(t *testing.T, media []model.E2EMedia, want map[string]string) {
	t.Helper()
	if got := roles(media); !maps.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestVisualPluginsNameTheirPicturesInTheirOwnWay(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/"
	titled := []visualCase{visualTest(snapError, "f", "Home page", "matches"), visualTest("", "p", "Home page", "opens")}
	given := []visualCase{visualTest(snapError, "f", "Home page", "looks right"), visualTest("", "p", "Home page", "opens")}
	byFolder := []visualCase{visualTest(namedError, "f", "Home page", "looks right"), visualTest(otherError, "f", "Home page", "opens")}
	unnamed := []visualCase{visualTest(folderError, "f", "Home page", "looks right"), visualTest(otherError, "f", "Home page", "opens")}
	counted := []visualCase{visualTest(countedError, "f", "Home page", "matches"), visualTest(otherError, "f", "Home page", "opens")}
	for name, c := range map[string]struct {
		tests []visualCase
		files []string
		want  map[string]string
	}{
		"cypress-image-snapshot 11 and 10, named by the test": {
			titled, []string{root + "home.cy.ts/matches.snap.png", root + "home.cy.ts/__diff_output__/matches.diff.png", root + "home.cy.ts/opens.snap.png"},
			map[string]string{"matches: expected": root + "home.cy.ts/matches.snap.png", "matches: diff, composite": root + "home.cy.ts/__diff_output__/matches.diff.png"},
		},
		"cypress-image-snapshot 11 and 10, one folder for every difference": {
			titled, []string{root + "home.cy.ts/matches.snap.png", root + "__diff_output__/home.cy.ts/matches.diff.png"},
			map[string]string{"matches: expected": root + "home.cy.ts/matches.snap.png", "matches: diff, composite": root + "__diff_output__/home.cy.ts/matches.diff.png"},
		},
		"cypress-image-snapshot 4 and 3, no folder of the spec": {
			titled, []string{root + "home.cy.ts/matches.snap.png", root + "__diff_output__/matches.diff.png"},
			map[string]string{"matches: expected": root + "home.cy.ts/matches.snap.png", "matches: diff, composite": root + "__diff_output__/matches.diff.png"},
		},
		"cypress-image-snapshot with a name of its own": {
			given, []string{root + "home.cy.ts/hero/wide.snap.png", root + "home.cy.ts/__diff_output__/hero/wide.diff.png", root + "home.cy.ts/opens.snap.png"},
			map[string]string{"hero/wide: expected": root + "home.cy.ts/hero/wide.snap.png", "hero/wide: diff, composite": root + "home.cy.ts/__diff_output__/hero/wide.diff.png"},
		},
		"cypress-image-snapshot, only its folder uploaded": {
			titled, []string{"home.cy.ts/matches.snap.png", "home.cy.ts/__diff_output__/matches.diff.png"},
			map[string]string{"matches: expected": "home.cy.ts/matches.snap.png", "matches: diff, composite": "home.cy.ts/__diff_output__/matches.diff.png"},
		},
		"cypress-visual-regression 6 and 5": {
			byFolder, []string{root + "base/home.cy.ts/home.png", root + "actual/home.cy.ts/home.png", root + "diff/home.cy.ts/home.png", root + "base/home.cy.ts/menu.png"},
			map[string]string{"home: expected": root + "base/home.cy.ts/home.png", "home: actual": root + "actual/home.cy.ts/home.png", "home: diff": root + "diff/home.cy.ts/home.png"},
		},
		"cypress-visual-regression, only its folder uploaded": {
			byFolder, []string{"base/home.cy.ts/home.png", "actual/home.cy.ts/home.png", "diff/home.cy.ts/home.png"},
			map[string]string{"home: expected": "base/home.cy.ts/home.png", "home: actual": "actual/home.cy.ts/home.png", "home: diff": "diff/home.cy.ts/home.png"},
		},
		"cypress-image-diff-js 2": {
			unnamed, []string{
				"cypress-image-diff-screenshots/baseline/home.cy-top-banner.png", "cypress-image-diff-screenshots/comparison/home.cy-top-banner.png",
				"cypress-image-diff-screenshots/diff/home.cy-top-banner.png", "cypress-image-diff-screenshots/baseline/home.cy-menu.png",
			},
			map[string]string{
				"top-banner: expected": "cypress-image-diff-screenshots/baseline/home.cy-top-banner.png",
				"top-banner: actual":   "cypress-image-diff-screenshots/comparison/home.cy-top-banner.png",
				"top-banner: diff":     "cypress-image-diff-screenshots/diff/home.cy-top-banner.png",
			},
		},
		"cypress-image-diff-js 1": {
			unnamed, []string{
				"cypress-visual-screenshots/baseline/home.cy-top-banner.png", "cypress-visual-screenshots/comparison/home.cy-top-banner.png",
				"cypress-visual-screenshots/diff/home.cy-top-banner.png",
			},
			map[string]string{
				"top-banner: expected": "cypress-visual-screenshots/baseline/home.cy-top-banner.png",
				"top-banner: actual":   "cypress-visual-screenshots/comparison/home.cy-top-banner.png",
				"top-banner: diff":     "cypress-visual-screenshots/diff/home.cy-top-banner.png",
			},
		},
		"cypress-image-diff-js with a template for the names": {
			unnamed, []string{"baseline/chrome/home.cy-top-banner.png", "comparison/chrome/home.cy-top-banner.png", "diff/chrome/home.cy-top-banner.png"},
			map[string]string{
				"chrome/top-banner: expected": "baseline/chrome/home.cy-top-banner.png", "chrome/top-banner: actual": "comparison/chrome/home.cy-top-banner.png",
				"chrome/top-banner: diff": "diff/chrome/home.cy-top-banner.png",
			},
		},
		"cypress-image-diff-js with exact names": {
			unnamed, []string{"baseline/banner.png", "comparison/banner.png", "diff/banner.png"},
			map[string]string{"banner: expected": "baseline/banner.png", "banner: actual": "comparison/banner.png", "banner: diff": "diff/banner.png"},
		},
		"cypress-plugin-visual-regression-diff 4 and its successor": {
			counted, []string{
				"cypress/e2e/__image_snapshots__/Home page matches_#0.png", "cypress/e2e/__image_snapshots__/Home page matches_#0.actual.png",
				"cypress/e2e/__image_snapshots__/Home page matches_#0.diff.png", "cypress/e2e/__image_snapshots__/Home page opens_#0.png",
			},
			map[string]string{
				"Home page matches #0: expected": "cypress/e2e/__image_snapshots__/Home page matches_#0.png",
				"Home page matches #0: actual":   "cypress/e2e/__image_snapshots__/Home page matches_#0.actual.png",
				"Home page matches #0: diff":     "cypress/e2e/__image_snapshots__/Home page matches_#0.diff.png",
			},
		},
		"cypress-plugin-visual-regression-diff 3": {
			counted, []string{"__image_snapshots__/Home page matches #0.png", "__image_snapshots__/Home page matches #0.actual.png", "__image_snapshots__/Home page matches #0.diff.png"},
			map[string]string{
				"Home page matches #0: expected": "__image_snapshots__/Home page matches #0.png",
				"Home page matches #0: actual":   "__image_snapshots__/Home page matches #0.actual.png",
				"Home page matches #0: diff":     "__image_snapshots__/Home page matches #0.diff.png",
			},
		},
		"cypress-plugin-visual-regression-diff, only its folder uploaded": {
			counted, []string{"Home page matches_#1.png", "Home page matches_#1.actual.png", "Home page matches_#1.diff.png"},
			map[string]string{
				"Home page matches #1: expected": "Home page matches_#1.png", "Home page matches #1: actual": "Home page matches_#1.actual.png",
				"Home page matches #1: diff": "Home page matches_#1.diff.png",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := visualRun(t, visualResult(t, visualFile, nil, c.tests...), c.files...)
			got := find(t, r, "chrome", c.tests[0].titles[1])
			sameRoles(t, got.Attempts[0].Media, c.want)
			if n := len(c.want); got.Test.MediaCount != n || got.Test.Pictures != n {
				t.Errorf("%d pictures of %d media, want %d", got.Test.Pictures, got.Test.MediaCount, n)
			}
			for _, m := range got.Attempts[0].Media {
				if !m.Available || m.ID == "" || m.SizeBytes == 0 {
					t.Errorf("%s is not served: %+v", m.Name, m)
				}
			}
			if other := find(t, r, "chrome", c.tests[1].titles[1]); len(other.Attempts[0].Media) > 0 || len(r.SpecMedia) > 0 {
				t.Errorf("the other test has %v, the spec %v", other.Attempts[0].Media, r.SpecMedia)
			}
		})
	}
}

func TestVisualPicturesOfRetries(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/"
	for name, c := range map[string]struct {
		test  visualCase
		files []string
		want  []map[string]string
	}{
		"a name for each attempt": {
			visualTest(namedError, "ff", "Home page", "looks right"),
			[]string{
				root + "base/home.cy.ts/home.png", root + "actual/home.cy.ts/home.png", root + "actual/home.cy.ts/home (attempt 2).png",
				root + "diff/home.cy.ts/home.png", root + "diff/home.cy.ts/home (attempt 2).png",
			},
			[]map[string]string{
				{"home: expected": root + "base/home.cy.ts/home.png", "home: actual": root + "actual/home.cy.ts/home.png", "home: diff": root + "diff/home.cy.ts/home.png"},
				{"home: expected": root + "base/home.cy.ts/home.png", "home: actual": root + "actual/home.cy.ts/home (attempt 2).png", "home: diff": root + "diff/home.cy.ts/home (attempt 2).png"},
			},
		},
		"one difference that every attempt writes again": {
			visualTest(namedError, "ff", "Home page", "looks right"),
			[]string{
				root + "base/home.cy.ts/home.png", root + "actual/home.cy.ts/home.png", root + "actual/home.cy.ts/home (attempt 2).png", root + "diff/home.cy.ts/home.png",
			},
			[]map[string]string{
				{},
				{"home: expected": root + "base/home.cy.ts/home.png", "home: actual": root + "actual/home.cy.ts/home (attempt 2).png", "home: diff": root + "diff/home.cy.ts/home.png"},
			},
		},
		"the last attempt passed": {
			visualTest("", "fp", "Home page", "home"),
			[]string{root + "home.cy.ts/home.snap.png", root + "home.cy.ts/__diff_output__/home.diff.png"},
			[]map[string]string{{"home: expected": root + "home.cy.ts/home.snap.png", "home: diff, composite": root + "home.cy.ts/__diff_output__/home.diff.png"}, {}},
		},
		"the last attempt failed for another reason": {
			visualTest(otherError, "ff", "Home page", "home"),
			[]string{root + "home.cy.ts/home.snap.png", root + "home.cy.ts/__diff_output__/home.diff.png"},
			[]map[string]string{{"home: expected": root + "home.cy.ts/home.snap.png", "home: diff, composite": root + "home.cy.ts/__diff_output__/home.diff.png"}, {}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := find(t, visualRun(t, visualResult(t, visualFile, nil, c.test), c.files...), "chrome", c.test.titles[1])
			for i, want := range c.want {
				sameRoles(t, got.Attempts[i].Media, want)
			}
		})
	}
}

func TestVisualPictureThatTwoTestsCouldOwnStaysWithTheSpec(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/home.cy.ts/"
	key := SpecKey("chrome", visualFile)
	want := map[string]string{"wide: expected": root + "wide.snap.png", "wide: diff, composite": root + "__diff_output__/wide.diff.png"}
	for name, tests := range map[string][]visualCase{
		"both failed on a picture":            {visualTest(snapError, "f", "Home page", "looks right"), visualTest(snapError, "f", "Home page", "looks the same")},
		"both have the name of the picture":   {visualTest(snapError, "f", "Home page", "wide"), visualTest(snapError, "f", "Menu", "wide")},
		"the report has no error of a failed": {visualTest("", "fp", "Home page", "looks right")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := visualRun(t, visualResult(t, visualFile, nil, tests...), root+"wide.snap.png", root+"__diff_output__/wide.diff.png")
			sameRoles(t, r.SpecMedia[key], want)
			for _, x := range r.Tests {
				if len(x.Attempts[0].Media) > 0 {
					t.Errorf("%v took %v", x.Test.TitlePath, x.Attempts[0].Media)
				}
			}
		})
	}
}

func TestVisualPictureWithoutAnOwner(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/"
	quiet := []visualCase{visualTest(otherError, "f", "Home page", "opens"), visualTest("", "p", "Home page", "wide")}
	for name, c := range map[string]struct {
		files []string
		title string
		want  map[string]string
	}{
		"a passed test keeps the difference it was told to accept": {
			[]string{root + "home.cy.ts/wide.snap.png", root + "home.cy.ts/__diff_output__/wide.diff.png"}, "wide",
			map[string]string{"wide: expected": root + "home.cy.ts/wide.snap.png", "wide: diff, composite": root + "home.cy.ts/__diff_output__/wide.diff.png"},
		},
		"a baseline alone is no failure":                    {[]string{root + "home.cy.ts/wide.snap.png", root + "home.cy.ts/opens.snap.png"}, "opens", nil},
		"a picture of a spec that did not run":              {[]string{root + "__diff_output__/menu.cy.ts/opens.diff.png", "diff/menu.cy-opens.png"}, "opens", nil},
		"a plain screenshot in a folder named like a role":  {[]string{"apps/diff/cypress/screenshots/home.cy.ts/opens.png"}, "opens", nil},
		"a difference that no test of the spec can explain": {[]string{root + "home.cy.ts/__diff_output__/tall.diff.png"}, "opens", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := visualRun(t, visualResult(t, visualFile, nil, quiet...), c.files...)
			sameRoles(t, find(t, r, "chrome", c.title).Attempts[0].Media, c.want)
			if len(r.SpecMedia) > 0 {
				t.Errorf("the spec has %v", r.SpecMedia)
			}
		})
	}
}

func TestVisualSetThatLacksAPart(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/"
	r := visualRun(t, visualResult(t, visualFile, nil, visualTest(namedError, "f", "Home page", "looks right")), root+"base/home.cy.ts/home.png", root+"diff/home.cy.ts/home.png")
	sameRoles(t, find(t, r, "chrome", "looks right").Attempts[0].Media, map[string]string{
		"home: expected": root + "base/home.cy.ts/home.png", "home: diff": root + "diff/home.cy.ts/home.png",
	})
}

func TestVisualSpecsWithOneFileName(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/"
	files := visualFiles(visualResult(t, "cypress/e2e/home.cy.ts", nil, visualTest(snapError, "f", "matches")),
		root+"home.cy.ts/matches.snap.png", root+"home.cy.ts/__diff_output__/matches.diff.png",
		root+"admin/home.cy.ts/matches.snap.png", root+"admin/home.cy.ts/__diff_output__/matches.diff.png")
	files["admin.json"] = visualResult(t, "cypress/e2e/admin/home.cy.ts", nil, visualTest(snapError, "f", "matches"))
	r, _ := run(t, collect(t, 1, "cypress", archive(t, files)))
	for _, x := range r.Tests {
		folder := root + strings.TrimPrefix(x.Test.Spec, "cypress/e2e/")
		sameRoles(t, x.Attempts[0].Media, map[string]string{
			"matches: expected": folder + "/matches.snap.png", "matches: diff, composite": folder + "/__diff_output__/matches.diff.png",
		})
	}
}

func TestVisualPicturesInAnotherArtifact(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/home.cy.ts/"
	result := visualResult(t, visualFile, nil, visualTest(snapError, "f", "matches"))
	results := collect(t, 1, "results", archive(t, map[string]string{"results.json": result}))
	pictures := func(id int64, name, content string) *Artifact {
		return collect(t, id, name, archive(t, map[string]string{root + "matches.snap.png": "p", root + "__diff_output__/matches.diff.png": content}))
	}
	entries := map[string]string{"matches: expected": root + "matches.snap.png", "matches: diff, composite": root + "__diff_output__/matches.diff.png"}
	for name, c := range map[string]struct {
		artifacts []*Artifact
		want      map[string]string
		from      int64
		reason    string
	}{
		"beside the results":                {[]*Artifact{results, pictures(2, "visual", "pp")}, entries, 2, ""},
		"the same file in two of them":      {[]*Artifact{results, pictures(2, "visual", "pp"), pictures(3, "all", "pp")}, entries, 2, ""},
		"another file with the same name":   {[]*Artifact{results, pictures(2, "chrome", "pp"), pictures(3, "edge", "ppp")}, map[string]string{"matches: expected": "", "matches: diff, composite": ""}, 0, model.E2EMediaAmbiguous},
		"the baseline alone in the results": {[]*Artifact{collect(t, 1, "results", archive(t, map[string]string{"results.json": result, root + "matches.snap.png": "p"})), pictures(2, "visual", "pp")}, entries, 2, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, _ := run(t, c.artifacts...)
			media := find(t, r, "chrome", "matches").Attempts[0].Media
			sameRoles(t, media, c.want)
			ids := map[string]bool{}
			for _, m := range media {
				ids[m.ID] = true
				if m.Loc.ArtifactID != c.from || m.Reason != c.reason || m.Available != (c.reason == "") {
					t.Errorf("%s: from %d, %q", m.Name, m.Loc.ArtifactID, m.Reason)
				}
			}
			if len(ids) != len(media) {
				t.Errorf("%d ids for %d pictures", len(ids), len(media))
			}
		})
	}
}

func TestVisualPluginMovesTheScreenshotOfTheReport(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/"
	listed := []string{
		"cypress/screenshots/home.cy.ts/matches.png", "cypress/screenshots/home.cy.ts/wide.png", "cypress/screenshots/home.cy.ts/gone.png",
		"cypress/screenshots/home.cy.ts/Home page -- matches (failed).png",
	}
	r := visualRun(t, visualResult(t, visualFile, listed, visualTest(snapError, "f", "Home page", "matches"), visualTest("", "p", "Home page", "opens")),
		root+"home.cy.ts/matches.snap.png", root+"home.cy.ts/__diff_output__/matches.diff.png", root+"home.cy.ts/wide.snap.png",
		"cypress/screenshots/home.cy.ts/Home page -- matches (failed).png")
	got := find(t, r, "chrome", "matches")
	var names []string
	for _, m := range got.Attempts[0].Media {
		names = append(names, m.Name)
	}
	if want := []string{"Home page -- matches (failed).png", "matches.snap.png", "matches.diff.png"}; !slices.Equal(names, want) || got.Test.MediaCount != 3 || got.Test.Pictures != 3 {
		t.Errorf("the test has %q, %d of %d", names, got.Test.Pictures, got.Test.MediaCount)
	}
	left := r.SpecMedia[SpecKey("chrome", visualFile)]
	if len(left) != 1 || left[0].Name != "gone.png" || left[0].Reason != model.E2EMediaMissing {
		t.Errorf("the spec has %+v, want the one file that nothing explains", left)
	}
}

func TestVisualPicturesOfAJUnitReport(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/home.cy.ts/"
	report := `<testsuites name="Mocha Tests" tests="1" failures="1"><testsuite name="Root Suite" file="cypress/e2e/home.cy.ts" tests="0"></testsuite>
<testsuite name="Home page" tests="1" failures="1"><testcase name="Home page matches" time="1.5" classname="matches"><failure message="` + snapError + `" type="Error">x</failure></testcase></testsuite></testsuites>`
	r, _ := run(t, collect(t, 1, "cypress", archive(t, map[string]string{"results/home.xml": report, root + "wide.snap.png": "p", root + "__diff_output__/wide.diff.png": "pp"})))
	sameRoles(t, r.Tests[0].Attempts[0].Media, map[string]string{"wide: expected": root + "wide.snap.png", "wide: diff, composite": root + "__diff_output__/wide.diff.png"})
}

func TestVisualPicturesOfATestAndOfASpecAreBounded(t *testing.T) {
	t.Parallel()
	const root = "cypress/snapshots/home.cy.ts/__diff_output__/"
	var names []string
	for i := range 500 {
		names = append(names, root+"part "+strconv.Itoa(i)+".diff.png")
	}
	first, second := visualTest(snapError, "f", "Home page", "looks right"), visualTest(snapError, "f", "Home page", "looks the same")
	one, notes := run(t, collect(t, 1, "cypress", archive(t, visualFiles(visualResult(t, visualFile, nil, first), names...))))
	if n := len(one.Tests[0].Attempts[0].Media); n != maxMedia || !hasNote(notes, model.SkipTruncated, 0) {
		t.Errorf("one test has %d pictures, notes %v", n, notes)
	}
	two := visualRun(t, visualResult(t, visualFile, nil, first, second), names...)
	if n := len(two.SpecMedia[SpecKey("chrome", visualFile)]); n != maxShared {
		t.Errorf("the spec has %d pictures", n)
	}
}
