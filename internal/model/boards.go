package model

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the boards one person keeps.
const (
	MaxBoards      = 12
	MaxBoardPanels = 24
	MaxBoardDepth  = 6
	MaxBoardName   = 60
)

// Limits of the dashboards that everybody on a server sees.
const (
	MaxSharedBoards     = 50
	MaxSharedBoardBytes = 32 << 10
)

const (
	boardRow    = "row"
	boardColumn = "column"
)

var (
	boardIDPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)
	boardPanelPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}(:[a-z0-9][a-z0-9_-]{0,63})?$`)
)

// Boards are the dashboards a person made, and which of them was open last.
type Boards struct {
	Open string  `json:"open,omitempty"`
	List []Board `json:"list"`
}

// Board is one dashboard: its name and how its panels share the screen.
type Board struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Root BoardNode `json:"root"`
}

// SharedBoard is a dashboard that everybody on the server sees.
// Version is a number that only grows, also when a dashboard of the same ID is made again; an edit names the one it was made from.
type SharedBoard struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
	Root      BoardNode `json:"root"`
}

// BoardNode is one panel, or a row or column of parts; Size is its share of the part it stands in.
// Tall says that somebody gave a row of figures its height. Hidden stands in place of Repo in the answer to somebody who may not read that repository; it is never stored.
type BoardNode struct {
	ID     string      `json:"id,omitempty"`
	Panel  string      `json:"panel,omitempty"`
	Repo   string      `json:"repo,omitempty"`
	Hidden bool        `json:"hidden,omitempty"`
	Folded bool        `json:"folded,omitempty"`
	Tall   bool        `json:"tall,omitempty"`
	Dir    string      `json:"dir,omitempty"`
	Size   float64     `json:"size"`
	Parts  []BoardNode `json:"parts,omitempty"`
}

// Count is how many boards there are.
func (b *Boards) Count() int {
	if b == nil {
		return 0
	}
	return len(b.List)
}

// Panels returns the panels of n in the order in which they are read.
func (n BoardNode) Panels() []BoardNode {
	if n.Parts == nil {
		return []BoardNode{n}
	}
	var out []BoardNode
	for _, p := range n.Parts {
		out = append(out, p.Panels()...)
	}
	return out
}

// Each returns n with every panel replaced by what change makes of it; at is where the panel stands, as an issue names it.
func (n BoardNode) Each(at string, change func(at string, panel BoardNode) BoardNode) BoardNode {
	if n.Parts == nil {
		return change(at, n)
	}
	parts := make([]BoardNode, len(n.Parts))
	for i, p := range n.Parts {
		parts[i] = p.Each(partAt(at, i), change)
	}
	n.Parts = parts
	return n
}

func partAt(at string, i int) string { return fmt.Sprintf("%s.parts[%d]", at, i) }

type boardReader struct {
	seen map[string]struct{}
	bad  func(field, format string, args ...any)
}

func validBoardName(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= MaxBoardName && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Cc, unicode.Bidi_Control)
	})
}

func (r boardReader) panel(n BoardNode, at string) bool {
	switch _, twice := r.seen[n.ID]; {
	case n.Dir != "":
		r.bad(at+".parts", "a row or a column needs at least two parts")
	case !boardIDPattern.MatchString(n.ID):
		r.bad(at+".id", "must be lowercase letters, digits, - or _, at most 48")
	case twice:
		r.bad(at+".id", "is there twice")
	case !boardPanelPattern.MatchString(n.Panel):
		r.bad(at+".panel", "must be the name of a panel")
	case n.Repo != "" && !validRepoRef(n.Repo):
		r.bad(at+".repo", "must be a repository as owner/name")
	case n.Hidden:
		r.bad(at+".hidden", "must name a repository, or none for all of them")
	case len(r.seen) == MaxBoardPanels:
		r.bad(at, "at most %d panels on a board", MaxBoardPanels)
	default:
		r.seen[n.ID] = struct{}{}
		return true
	}
	return false
}

func (r boardReader) node(n BoardNode, at string, depth int) bool {
	switch {
	case !(n.Size > 0 && n.Size <= 1):
		r.bad(at+".size", "must be more than 0 and at most 1")
		return false
	case n.Parts == nil:
		return r.panel(n, at)
	case depth == MaxBoardDepth:
		r.bad(at, "at most %d rows and columns inside each other", MaxBoardDepth)
		return false
	case len(n.Parts) < 2:
		r.bad(at+".parts", "a row or a column needs at least two parts")
		return false
	case n.Dir != boardRow && n.Dir != boardColumn:
		r.bad(at+".dir", "must be %s or %s", boardRow, boardColumn)
		return false
	case n.ID != "" || n.Panel != "" || n.Repo != "" || n.Hidden || n.Folded:
		r.bad(at, "is a panel and a %s at once", n.Dir)
		return false
	}
	for i, p := range n.Parts {
		if !r.node(p, partAt(at, i), depth+1) {
			return false
		}
	}
	return true
}

func (b *Boards) normalize(bad func(field, format string, args ...any)) *Boards {
	if b == nil {
		return nil
	}
	if len(b.List) > MaxBoards {
		bad("boards.list", "at most %d boards", MaxBoards)
		return nil
	}
	out := &Boards{List: make([]Board, 0, len(b.List))}
	for i, d := range b.List {
		at := fmt.Sprintf("boards.list[%d]", i)
		d.Name = strings.TrimSpace(d.Name)
		switch {
		case !boardIDPattern.MatchString(d.ID):
			bad(at+".id", "must be lowercase letters, digits, - or _, at most 48")
		case slices.ContainsFunc(out.List, func(o Board) bool { return o.ID == d.ID }):
			bad(at+".id", "is there twice")
		case !validBoardName(d.Name):
			bad(at+".name", "must be 1 to %d characters", MaxBoardName)
		default:
			boardReader{seen: make(map[string]struct{}), bad: bad}.node(d.Root, at+".root", 0)
		}
		out.List = append(out.List, d)
		if d.ID == b.Open {
			out.Open = b.Open
		}
	}
	return out
}

// Normalize returns b with a clean name, and every issue found; an issue means that it must not be stored.
func (b SharedBoard) Normalize() (SharedBoard, []PreferenceIssue) {
	var issues []PreferenceIssue
	bad := func(field, format string, args ...any) {
		issues = append(issues, PreferenceIssue{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	b.Name = strings.TrimSpace(b.Name)
	if !boardIDPattern.MatchString(b.ID) {
		bad("id", "must be lowercase letters, digits, - or _, at most 48")
	}
	if !validBoardName(b.Name) {
		bad("name", "must be 1 to %d characters", MaxBoardName)
	}
	boardReader{seen: make(map[string]struct{}), bad: bad}.node(b.Root, "root", 0)
	return b, issues
}
