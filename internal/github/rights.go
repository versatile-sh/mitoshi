package github

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// ReadTried is what came of the last read that needs a right; the right has the name that the manifest of a GitHub App gives it.
type ReadTried struct {
	Right  string `json:"right"`
	Worked bool   `json:"worked"`
}

const rightPulls = "pull_requests"

var (
	namesItsScopes = regexp.MustCompile(`^(gh[po]_|[0-9a-f]{40}$)`)

	rightsOfPaths = []struct {
		right string
		path  *regexp.Regexp
	}{
		{"organization_self_hosted_runners", regexp.MustCompile(`/orgs/[^/]+/actions/runners$`)},
		{"administration", regexp.MustCompile(`/repos/[^/]+/[^/]+/(actions/runners$|branches/.+/protection/)`)},
		{"actions", regexp.MustCompile(`/repos/[^/]+/[^/]+/actions/`)},
		{"checks", regexp.MustCompile(`/repos/[^/]+/[^/]+/(commits/[^/]+/)?check-(runs|suites)(/|$)`)},
		{"deployments", regexp.MustCompile(`/repos/[^/]+/[^/]+/deployments(/|$)`)},
		{rightPulls, regexp.MustCompile(`/repos/[^/]+/[^/]+/pulls(/|$)`)},
		{"contents", regexp.MustCompile(`/repos/[^/]+/[^/]+/(contents|commits|compare)/`)},
	}
)

func rightOf(req *http.Request) string {
	if req == nil || req.Method != http.MethodGet {
		return ""
	}
	for _, r := range rightsOfPaths {
		if r.path.MatchString(req.URL.Path) {
			return r.right
		}
	}
	return ""
}

func (c *Client) noteTried(resp *http.Response, worked bool) {
	right := rightOf(resp.Request)
	if right == "" {
		return
	}
	c.noteRight(right, worked)
}

func (c *Client) noteRight(right string, worked bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rights[right] = worked
}

// Tried returns what came of the reads so far, by the right that each needs. GitHub names the rights of a classic token only: of another one this is all there is to know.
func (c *Client) Tried() []ReadTried {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ReadTried, 0, len(c.rights))
	for right, worked := range c.rights {
		out = append(out, ReadTried{Right: right, Worked: worked})
	}
	slices.SortFunc(out, func(a, b ReadTried) int { return strings.Compare(a.Right, b.Right) })
	return out
}
