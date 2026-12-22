package e2ereport

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestAScreenshotOfAHookGoesToTheTestItNames(t *testing.T) {
	t.Parallel()
	type attempt struct {
		State string `json:"state"`
	}
	type test struct {
		Title    []string  `json:"title"`
		State    string    `json:"state"`
		Attempts []attempt `json:"attempts"`
	}
	type file struct {
		Path string `json:"path"`
	}
	passed, failed := attempt{"passed"}, attempt{"failed"}
	doc := struct {
		Schema      string `json:"schema"`
		Spec        string `json:"spec"`
		Tests       []test `json:"tests"`
		Screenshots []file `json:"screenshots"`
	}{Schema: CypressSchema, Spec: "e2e/shop.cy.js", Tests: []test{
		{[]string{"cart", "adds"}, "failed", []attempt{failed}},
		{[]string{"cart", "offers", "adds"}, "passed", []attempt{passed}},
		{[]string{"cart", "offers", "removes"}, "failed", []attempt{failed, failed}},
		{[]string{"wishlist", "adds"}, "failed", []attempt{failed}},
		{[]string{"wishlist", "shares"}, "passed", []attempt{failed, passed}},
		{[]string{"wishlist", "says it -- before each hook"}, "passed", []attempt{passed}},
	}}
	for name, want := range map[string]string{
		"cart -- adds -- before all hook (failed).png":                              "cart › adds #0",
		"cart -- offers -- removes -- after each hook (failed).png":                 "cart › offers › removes #0",
		"cart -- removes -- after all hook (failed) (attempt 2).png":                "cart › offers › removes #1",
		"removes -- before each hook seed the shop (failed).png":                    "cart › offers › removes #0",
		"wishlist -- shares -- before each hook (failed).png":                       "wishlist › shares #0",
		"wishlist -- shares -- after each hook (attempt 2).png":                     "wishlist › shares #1",
		"cart -- offers -- adds -- after each hook.png":                             "cart › offers › adds #0",
		"wishlist -- says it -- before each hook.png":                               "wishlist › says it -- before each hook #0",
		"adds -- before each hook (failed).png":                                     "",
		"cart -- offers -- adds -- before each hook (failed).png":                   "",
		"cart -- adds -- after each hook.png":                                       "",
		"cart -- adds -- before all hooks (failed).png":                             "",
		"cart -- gone -- before each hook (failed).png":                             "",
		"-- -- before each hook (failed).png":                                       "",
		"wishlist -- shares -- before each hook (failed) (attempt 2).png":           "",
		"cart -- offers -- removes -- after each hook (failed) (attempt 2) (1).png": "cart › offers › removes #1",
	} {
		doc.Screenshots = []file{{"cypress/screenshots/shop.cy.js/" + name}}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := run(t, collect(t, 1, "cypress", archive(t, map[string]string{"a.json": string(raw), "screenshots/shop.cy.js/" + name: "png"})))
		var on []string
		for _, x := range got.Tests {
			for i, a := range x.Attempts {
				for range a.Media {
					on = append(on, fmt.Sprintf("%s #%d", strings.Join(x.Test.TitlePath, titleSep), i))
				}
			}
		}
		spec := got.SpecMedia[SpecKey("", "e2e/shop.cy.js")]
		if want == "" && (len(on) != 0 || len(spec) != 1) || want != "" && (!slices.Equal(on, []string{want}) || len(spec) != 0) {
			t.Errorf("%s: on the attempts %q, %d files on the spec, want %q", name, on, len(spec), want)
		}
	}
}

func TestTheScreenshotOfARealHookIsOnItsTest(t *testing.T) {
	t.Parallel()
	got, _ := run(t, realCypress(t)...)
	opens := find(t, got, "electron", "opens")
	if media := opens.Attempts[0].Media; len(media) != 1 || media[0].Name != "session -- opens -- before all hook (failed).png" || !media[0].Available || opens.Test.MediaCount != 1 || opens.Test.Pictures != 1 {
		t.Errorf("media of the test = %+v", media)
	}
	if rest := got.SpecMedia[SpecKey("electron", opens.Test.Spec)]; len(rest) != 1 || rest[0].Kind != model.E2EMediaVideo {
		t.Errorf("media of the spec = %+v", rest)
	}
}
