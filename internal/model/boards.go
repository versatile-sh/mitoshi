package model

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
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

// BoardNode is one panel, or a row or column of parts; Size is its share of the part it stands in.
type BoardNode struct {
	ID     string      `json:"id,omitempty"`
	Panel  string      `json:"panel,omitempty"`
	Repo   string      `json:"repo,omitempty"`
	Folded bool        `json:"folded,omitempty"`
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

type boardReader struct {
	seen map[string]struct{}
	bad  func(field, format string, args ...any)
}

func validBoardName(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= MaxBoardName && !strings.ContainsFunc(s, unicode.IsControl)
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
	case n.ID != "" || n.Panel != "" || n.Repo != "" || n.Folded:
		r.bad(at, "is a panel and a %s at once", n.Dir)
		return false
	}
	for i, p := range n.Parts {
		if !r.node(p, fmt.Sprintf("%s.parts[%d]", at, i), depth+1) {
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
