package uicover

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func lineOf(view, test string, elements ...string) string {
	return fmt.Sprintf(`{"format":"mitoshi.interface/1","tool":"playwright","spec":"tests/shop.spec.ts","project":"chromium","title":["shop",%q],"view":%q,"viewport":[1280,720],"size":[1280,2000],"elements":[%s]}`,
		test, view, strings.Join(elements, ","))
}

const (
	home  = `{"role":"link","name":"Home","to":"/","in":"banner","box":[0,0,60,20],"count":1}`
	help  = `{"role":"link","name":"Help","to":"/help","in":"contentinfo","box":[0,1900,60,20],"count":1}`
	pay   = `{"role":"button","name":"Pay","box":[10.4,20.6,100,40],"count":1,"used":true}`
	pay0  = `{"role":"button","name":"Pay","box":[10,20,100,40],"count":1}`
	field = `{"role":"textbox","name":"Card number","test_id":"card","box":[10,80,200,40],"count":1}`
)

func build(t *testing.T, files ...string) (*model.UICoverage, []model.CoverageNote) {
	t.Helper()
	all := NewBuilder()
	for _, f := range files {
		part := NewBuilder()
		if err := part.Read(strings.NewReader(f)); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(part.Part())
		if err != nil {
			t.Fatal(err)
		}
		var saved *model.UICoverage
		if err := json.Unmarshal(raw, &saved); err != nil {
			t.Fatal(err)
		}
		all.Merge(saved)
		all.Notes = append(all.Notes, part.Notes...)
	}
	return all.Build(), all.Notes
}

func viewOf(t *testing.T, c *model.UICoverage, name string) model.UIView {
	t.Helper()
	i := slices.IndexFunc(c.Views, func(v model.UIView) bool { return v.View == name })
	if i < 0 {
		t.Fatalf("no view %s in %+v", name, c.Views)
	}
	return c.Views[i]
}

func names(list []model.UIControl) (out []string) {
	for _, c := range list {
		out = append(out, c.Name)
	}
	slices.Sort(out)
	return out
}

func TestBuilderJoinsMachinesAndTests(t *testing.T) {
	t.Parallel()
	first := lineOf("/cart", "pays", home, help, pay, field) + "\n" + lineOf("/", "pays", home, help)
	second := lineOf("/cart", "opens the cart", home, help, pay0) + "\n" + lineOf("/", "opens the cart", strings.Replace(home, `"count":1`, `"count":1,"used":true`, 1), help)
	c, notes := build(t, first, second)
	if len(notes) != 0 || len(c.Tests) != 2 || !slices.Equal(c.Tools, []string{"playwright"}) || !slices.Equal(c.Screens, []model.UISize{{1280, 720}}) {
		t.Fatalf("notes %v, tests %+v, tools %v, screens %v", notes, c.Tests, c.Tools, c.Screens)
	}
	if got := c.Count(); got != (model.UICount{Controls: 4, Used: 2}) {
		t.Errorf("count = %+v: the links of the header and the foot must count once", got)
	}
	cart := viewOf(t, c, "/cart")
	if got := names(cart.Controls); !slices.Equal(got, []string{"Card number", "Pay"}) || len(cart.Shared) != 2 || len(cart.Tests) != 2 {
		t.Errorf("cart has %v and %v, opened by %v", got, cart.Shared, cart.Tests)
	}
	payed := cart.Controls[slices.IndexFunc(cart.Controls, func(c model.UIControl) bool { return c.Name == "Pay" })]
	if len(payed.Tests) != 1 || c.Tests[payed.Tests[0]].TitlePath[1] != "pays" {
		t.Errorf("Pay was used by %v of %+v", payed.Tests, c.Tests)
	}
	if want := []model.UIPlace{{Screen: 0, Box: model.UIBox{10, 21, 100, 40}, Look: true}}; !reflect.DeepEqual(payed.Places, want) {
		t.Errorf("Pay stands at %+v, want %+v", payed.Places, want)
	}
	if want := []model.UIUnopened{{View: "/help", From: []string{"/", "/cart"}}}; !reflect.DeepEqual(c.Unopened, want) {
		t.Errorf("unopened %+v, want %+v", c.Unopened, want)
	}
	again, _ := build(t, second, first)
	if again.Views[0].Controls == nil || again.Count() != c.Count() || viewOf(t, again, "/cart").Controls[0].ID == "" {
		t.Error("the order of the files changed the answer")
	}
	ids := func(c *model.UICoverage) (out []string) {
		for _, v := range c.Views {
			for _, o := range v.Controls {
				out = append(out, o.ID)
			}
		}
		slices.Sort(out)
		return out
	}
	if !slices.Equal(ids(c), ids(again)) {
		t.Error("a control changed its id with the order of the files")
	}
}

func TestBuilderCountsWhatViewsShareOnce(t *testing.T) {
	t.Parallel()
	tab := `{"role":"tab","name":"Reviews","box":[10,60,80,30],"count":1}`
	buy := `{"role":"button","name":"Buy","in":"shared","box":[900,10,80,30],"count":1}`
	save := `{"role":"button","name":"Save","box":[900,60,80,30],"count":1}`
	c, _ := build(t, strings.Join([]string{
		lineOf("/shoes/:id", "buys", tab, strings.Replace(buy, `"count":1`, `"count":1,"used":true`, 1), save),
		lineOf("/shoes/:id?tab=reviews", "reads", tab, buy, save),
		lineOf("/login", "signs in", save),
	}, "\n"))
	if got := names(c.Shared); !slices.Equal(got, []string{"Buy", "Reviews"}) {
		t.Errorf("shared are %v: a tab and a part that a person named count once, a button with the same name on two views does not", got)
	}
	if got := c.Count(); got != (model.UICount{Controls: 5, Used: 1}) {
		t.Errorf("count = %+v", got)
	}
}

func TestBuilderKeepsOneLookOfAViewThatFitsTogether(t *testing.T) {
	t.Parallel()
	button := func(name string, y int, in string) string {
		return fmt.Sprintf(`{"role":"button","name":%q,"in":%q,"box":[10,%d,80,20],"count":1}`, name, in, y)
	}
	tall := func(line string) string { return strings.Replace(line, `"size":[1280,2000]`, `"size":[1280,5000]`, 1) }
	files := []string{
		tall(lineOf("/", "opens it empty", button("Add", 10, ""), button("Learn more", 40, ""))),
		lineOf("/", "opens it with orders", button("Add", 300, ""), button("Order 1", 40, ""), button("Order 2", 70, ""), button("Order 2", 90, "")),
		tall(lineOf("/", "opens a dialog", button("Add", 500, ""), button("Close", 1, "dialog New"), button("Save", 2, "dialog New"), button("Name", 3, "dialog New"), button("Help", 4, "dialog New"))),
	}
	for name, list := range map[string][]string{
		"one after the other": files,
		"in one file":         {strings.Join(files, "\n")},
		"the fullest first":   {files[1], files[0], files[2]},
		"the fullest last":    {files[2], files[0], files[1]},
	} {
		c, _ := build(t, list...)
		v := viewOf(t, c, "/")
		look := map[string]model.UIBox{}
		for _, o := range v.Controls {
			if len(o.Places) != 1 {
				t.Fatalf("%s: %s stands at %+v", name, o.Name, o.Places)
			}
			if o.Places[0].Look {
				look[o.Name] = o.Places[0].Box
			}
		}
		if want := (map[string]model.UIBox{"Add": {10, 300, 80, 20}, "Order 1": {10, 40, 80, 20}, "Order 2": {10, 70, 80, 20}}); !reflect.DeepEqual(look, want) {
			t.Errorf("%s: the look is %v, want %v", name, look, want)
		}
		if want := []model.UIScreen{{Page: model.UISize{1280, 2000}, Most: 4}}; !reflect.DeepEqual(v.Screens, want) {
			t.Errorf("%s: screens are %+v, want %+v", name, v.Screens, want)
		}
	}
}

func TestBuilderKnowsTheMachineThatSentNothing(t *testing.T) {
	t.Parallel()
	shard := func(n int) string {
		return strings.Replace(lineOf("/", "x", home), `"view"`, fmt.Sprintf(`"shard":[%d,4],"view"`, n), 1)
	}
	c, _ := build(t, shard(1), shard(4), shard(2))
	if c.Shards == nil || c.Shards.Total != 4 || !slices.Equal(c.Shards.Missing, []int{3}) {
		t.Errorf("shards = %+v", c.Shards)
	}
	if c, _ := build(t, lineOf("/", "x", home)); c.Shards != nil {
		t.Errorf("a run without shards has %+v", c.Shards)
	}
}

func TestBuilderDoesNotCallADownloadAView(t *testing.T) {
	t.Parallel()
	c, _ := build(t, lineOf("/", "x", `{"role":"link","name":"Report","to":"/files/report.pdf"}`, `{"role":"link","name":"Terms","to":"/terms"}`))
	if len(c.Unopened) != 1 || c.Unopened[0].View != "/terms" {
		t.Errorf("unopened = %+v", c.Unopened)
	}
}

func TestReadLeavesOutWhatItCannotRead(t *testing.T) {
	t.Parallel()
	good := lineOf("/", "x", home)
	for name, tc := range map[string]struct{ file, reason string }{
		"half a line":     {good + "\n" + good[:80] + "\n" + good, model.SkipFailed},
		"no end of line":  {good + "\n" + good[:len(good)-1], model.SkipFailed},
		"another version": {good + "\n" + strings.Replace(good, "interface/1", "interface/2", 1), model.SkipUnknownVersion},
		"a huge line":     {good + "\n" + lineOf("/", strings.Repeat("a", maxLine), home), model.SkipTooLarge},
		"no view":         {good + "\n" + lineOf("", "x", home), model.SkipFailed},
		"a text for a list": {
			good + "\n" + strings.Replace(good, `"elements":[`, `"elements":"x","was":[`, 1), model.SkipFailed,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, notes := build(t, tc.file)
			if c == nil || c.Count().Controls != 1 {
				t.Fatalf("the good lines were lost: %+v", c)
			}
			if len(notes) != 1 || notes[0].Reason != tc.reason || notes[0].Count != 1 {
				t.Errorf("notes %+v, want one %s", notes, tc.reason)
			}
		})
	}
}

func TestReadSurvivesHostileInput(t *testing.T) {
	t.Parallel()
	text := `\u001b[31mred\u202e\u0000<script>`
	c, _ := build(t, lineOf("/"+strings.Repeat("v", 5000), "x",
		`{"role":"button","name":"`+text+`","at":"`+strings.Repeat("a > ", 5000)+`","box":[1e300,-1e300,10,10],"count":1e300}`,
		`{"role":"","name":"nothing"}`, `{"role":"button","name":"no size","box":[0,0,0,0],"count":-4}`, `{"role":"button","name":"no box","box":null}`,
	))
	v := c.Views[0]
	if len(v.View) > maxView+4 || len(v.Controls) != 3 {
		t.Fatalf("view of %d bytes with %+v", len(v.View), v.Controls)
	}
	for _, o := range v.Controls {
		if strings.ContainsAny(o.Name, "\x1b\x00\u202e") || len(o.Selector) > maxSelector+4 || o.Count < 1 || o.Count > maxCount {
			t.Errorf("kept %+v", o)
		}
		for _, p := range o.Places {
			for _, n := range p.Box {
				if n > maxPixels || n < -maxPixels {
					t.Errorf("a box reaches %d", n)
				}
			}
		}
	}
	if len(v.Controls[1].Places)+len(v.Controls[2].Places) != 0 {
		t.Error("a control without a size has a place")
	}
}

func TestBuilderStaysWithinItsMemory(t *testing.T) {
	t.Parallel()
	b := NewBuilder()
	var elements []string
	for i := range maxElements + 10 {
		elements = append(elements, fmt.Sprintf(`{"role":"button","name":"b %d"}`, i))
	}
	list := strings.Join(elements, ",")
	for i := range 20 {
		if err := b.Read(strings.NewReader(lineOf(fmt.Sprintf("/v%d", i), "x", list))); err != nil {
			t.Fatal(err)
		}
	}
	c := b.Build()
	if n := c.Count().Controls; n > maxMemory/sizeControl || n < 10000 {
		t.Errorf("%d controls were kept", n)
	}
	if len(b.Notes) != 1 || b.Notes[0].Reason != model.SkipTruncated || b.Notes[0].Count < 20*10 {
		t.Errorf("notes %+v do not say what was left out", b.Notes)
	}
	if w := Weight(&model.UIReport{Coverage: c}); w > 2*maxMemory {
		t.Errorf("a full report weighs %d", w)
	}
}

func TestBuildOfNothingIsNoAnswer(t *testing.T) {
	t.Parallel()
	b := NewBuilder()
	b.Merge(nil)
	if b.Build() != nil || b.Part() != nil {
		t.Error("a run without interface files has a coverage")
	}
	if Weight(nil) <= 0 {
		t.Error("an empty report must weigh something")
	}
}
