package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func pane(id string, size float64) BoardNode {
	return BoardNode{ID: id, Panel: "cost", Size: size}
}

func row(size float64, parts ...BoardNode) BoardNode {
	return BoardNode{Dir: "row", Size: size, Parts: parts}
}

func column(size float64, parts ...BoardNode) BoardNode {
	return BoardNode{Dir: "column", Size: size, Parts: parts}
}

func tall(n BoardNode) BoardNode {
	n.Tall = true
	return n
}

func validBoards() *Boards {
	return &Boards{
		Open: "releases",
		List: []Board{
			{ID: "default", Name: "Default", Root: pane("only", 1)},
			{ID: "releases", Name: "Releases", Root: column(1,
				tall(row(0.2, pane("a", 0.5), BoardNode{ID: "b", Panel: "extension:queue", Repo: "acme/web", Folded: true, Size: 0.5})),
				pane("c", 0.8),
			)},
		},
	}
}

func nested(depth int) BoardNode {
	n := pane("deepest", 0.5)
	for i := range depth {
		n = column(0.5, pane(fmt.Sprintf("p%d", i), 0.5), n)
	}
	n.Size = 1
	return n
}

func panes(n int) BoardNode {
	parts := make([]BoardNode, n)
	for i := range parts {
		parts[i] = pane(fmt.Sprintf("p%d", i), 1/float64(n))
	}
	return row(1, parts...)
}

func TestNormalizeKeepsBoardsAsTheyWereSaved(t *testing.T) {
	t.Parallel()
	got, issues := Preferences{Boards: validBoards()}.Normalize()
	if len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
	want, _ := json.Marshal(validBoards())
	raw, _ := json.Marshal(got.Boards)
	if string(raw) != string(want) {
		t.Fatalf("boards = %s\nwant   %s", raw, want)
	}
}

func TestNormalizeLeavesOutBoardsNobodyMade(t *testing.T) {
	t.Parallel()
	got, issues := validPreferences().Normalize()
	if len(issues) != 0 || got.Boards != nil {
		t.Fatalf("boards = %+v, issues %v", got.Boards, issues)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "boards") {
		t.Fatalf("document = %s", raw)
	}
}

func TestNormalizeTrimsTheNameAndForgetsAnOpenBoardThatIsGone(t *testing.T) {
	t.Parallel()
	b := validBoards()
	b.Open, b.List[0].Name = "gone", "  Default "
	got, issues := Preferences{Boards: b}.Normalize()
	if len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
	if got.Boards.Open != "" || got.Boards.List[0].Name != "Default" {
		t.Fatalf("boards = %+v", got.Boards)
	}
}

func TestNormalizeAcceptsBoardsUpToTheLimits(t *testing.T) {
	t.Parallel()
	b := &Boards{List: []Board{
		{ID: "deep", Name: strings.Repeat("é", MaxBoardName), Root: nested(MaxBoardDepth)},
		{ID: "wide", Name: "Wide", Root: panes(MaxBoardPanels)},
	}}
	for i := range MaxBoards - 2 {
		b.List = append(b.List, Board{ID: fmt.Sprintf("b%d", i), Name: "B", Root: pane("only", 1)})
	}
	if _, issues := (Preferences{Boards: b}).Normalize(); len(issues) != 0 {
		t.Fatalf("issues = %v", issues)
	}
}

func TestNormalizeRejectsBoardsThatCannotBeDrawn(t *testing.T) {
	t.Parallel()
	const root = "boards.list[1].root"
	set := func(n BoardNode) func(*Boards) { return func(b *Boards) { b.List[1].Root = n } }
	cases := map[string]struct {
		mutate func(*Boards)
		field  string
	}{
		"too many boards": {func(b *Boards) { b.List = make([]Board, MaxBoards+1) }, "boards.list"},
		"id with a space": {func(b *Boards) { b.List[1].ID = "my board" }, "boards.list[1].id"},
		"the same id":     {func(b *Boards) { b.List[1].ID = "default" }, "boards.list[1].id"},
		"no name":         {func(b *Boards) { b.List[1].Name = "  " }, "boards.list[1].name"},
		"a long name":     {func(b *Boards) { b.List[1].Name = strings.Repeat("a", MaxBoardName+1) }, "boards.list[1].name"},
		"a line break in the name": {
			func(b *Boards) { b.List[1].Name = "a\nb" }, "boards.list[1].name",
		},
		"a name that turns around": {
			func(b *Boards) { b.List[1].Name = "a\u202eb" }, "boards.list[1].name",
		},
		"too many panels":      {set(panes(MaxBoardPanels + 1)), root + ".parts[24]"},
		"too deep":             {set(nested(MaxBoardDepth + 1)), root + strings.Repeat(".parts[1]", MaxBoardDepth)},
		"no root":              {set(BoardNode{}), root + ".size"},
		"no size":              {set(row(1, pane("a", 0), pane("b", 1))), root + ".parts[0].size"},
		"a size above one":     {set(pane("a", 1.5)), root + ".size"},
		"one part":             {set(row(1, pane("a", 1))), root + ".parts"},
		"no parts":             {set(BoardNode{Dir: "row", Size: 1}), root + ".parts"},
		"another direction":    {set(BoardNode{Dir: "up", Size: 1, Parts: []BoardNode{pane("a", 0.5), pane("b", 0.5)}}), root + ".dir"},
		"a panel with parts":   {set(BoardNode{ID: "x", Dir: "row", Size: 1, Parts: []BoardNode{pane("a", 0.5), pane("b", 0.5)}}), root},
		"a panel twice":        {set(row(1, pane("a", 0.5), pane("a", 0.5))), root + ".parts[1].id"},
		"a panel without id":   {set(BoardNode{Panel: "cost", Size: 1}), root + ".id"},
		"not a panel's name":   {set(BoardNode{ID: "a", Panel: "<b>", Size: 1}), root + ".panel"},
		"not a repository":     {set(BoardNode{ID: "a", Panel: "cost", Repo: "../x", Size: 1}), root + ".repo"},
		"a problem far inside": {set(row(1, pane("a", 0.5), column(0.5, pane("b", 0.5), pane("c", 2)))), root + ".parts[1].parts[1].size"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := validBoards()
			tc.mutate(b)
			_, issues := Preferences{Boards: b}.Normalize()
			if got := fields(issues); len(got) != 1 || got[0] != tc.field {
				t.Fatalf("want one issue on %q, got %v", tc.field, issues)
			}
		})
	}
}

func TestNormalizeRejectsBoardsLargerThanTheDocumentMayBe(t *testing.T) {
	t.Parallel()
	long := func(at string, i int) string { return fmt.Sprintf("%s%02d-%s", at, i, strings.Repeat("x", 40)) }
	b := &Boards{}
	for i := range MaxBoards {
		root := panes(MaxBoardPanels)
		for j := range root.Parts {
			root.Parts[j].ID = long("p", j)
			root.Parts[j].Panel = "extension:" + long("e", j)
			root.Parts[j].Repo = strings.Repeat("o", 90) + "/" + strings.Repeat("r", 90)
		}
		b.List = append(b.List, Board{ID: fmt.Sprintf("b%d", i), Name: "B", Root: root})
	}
	_, issues := Preferences{Boards: b}.Normalize()
	if len(issues) != 1 || issues[0].Field != "" {
		t.Fatalf("issues = %v", issues)
	}
}

func validShared() SharedBoard {
	return SharedBoard{ID: "releases", Name: " Releases ", Root: validBoards().List[1].Root}
}

func TestASharedDashboardIsKeptAsItWasShared(t *testing.T) {
	t.Parallel()
	got, issues := validShared().Normalize()
	if len(issues) != 0 || got.Name != "Releases" || got.ID != "releases" {
		t.Fatalf("dashboard = %+v, issues %v", got, issues)
	}
	raw, _ := json.Marshal(got.Root)
	want, _ := json.Marshal(validShared().Root)
	if string(raw) != string(want) {
		t.Fatalf("root = %s\nwant   %s", raw, want)
	}
}

func TestASharedDashboardThatCannotBeDrawnIsRefused(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		change func(b *SharedBoard)
		field  string
	}{
		"an id with a dot": {func(b *SharedBoard) { b.ID = "a.b" }, "id"},
		"no name":          {func(b *SharedBoard) { b.Name = "  " }, "name"},
		"no panel":         {func(b *SharedBoard) { b.Root = BoardNode{} }, "root"},
		"too many panels":  {func(b *SharedBoard) { b.Root = panes(MaxBoardPanels + 1) }, "root.parts[24]"},
		"too deep":         {func(b *SharedBoard) { b.Root = nested(MaxBoardDepth + 1) }, "root.parts[1]"},
		"a repository unnamed": {func(b *SharedBoard) {
			b.Root = row(1, pane("a", 0.5), BoardNode{ID: "b", Panel: "cost", Hidden: true, Size: 0.5})
		}, "root.parts[1].hidden"},
	}
	for name, tc := range cases {
		b := validShared()
		tc.change(&b)
		_, issues := b.Normalize()
		if len(issues) == 0 || !strings.HasPrefix(issues[0].Field, tc.field) {
			t.Errorf("%s: %v, want an issue at %s", name, issues, tc.field)
		}
	}
}

func TestThePanelsOfABoardAreReadInOrderAndChangedInPlace(t *testing.T) {
	t.Parallel()
	root := validBoards().List[1].Root
	var ids, at []string
	for _, p := range root.Panels() {
		ids = append(ids, p.ID)
	}
	named := root.Each("root", func(where string, p BoardNode) BoardNode {
		at = append(at, where)
		p.Repo = "acme/" + p.ID
		return p
	})
	if got := strings.Join(ids, " "); got != "a b c" {
		t.Fatalf("panels = %s", got)
	}
	if got := strings.Join(at, " "); got != "root.parts[0].parts[0] root.parts[0].parts[1] root.parts[1]" {
		t.Fatalf("places = %s", got)
	}
	if p := named.Panels(); p[0].Repo != "acme/a" || p[2].Repo != "acme/c" || !p[1].Folded {
		t.Fatalf("changed = %+v", p)
	}
	if p := root.Panels(); p[0].Repo != "" {
		t.Fatalf("the board itself changed: %+v", p)
	}
}
