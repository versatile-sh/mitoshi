package github

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const (
	ssoHeader  = "X-GitHub-SSO"
	ssoRequest = "authorization_request"
	viewerPath = "/user/repos"
	maxLeftOut = 1000
)

var (
	ssoPath  = regexp.MustCompile(`^/orgs/[A-Za-z0-9-]{1,39}/sso$`)
	ssoValue = regexp.MustCompile(`^[A-Za-z0-9_=-]{1,512}$`)
)

func (c *Client) web() string {
	return strings.TrimSuffix(strings.Replace(c.base, "://api.", "://", 1), "/api/v3")
}

func (c *Client) signOn(h http.Header) (turnedAway bool, page string) {
	state, rest, _ := strings.Cut(h.Get(ssoHeader), ";")
	if strings.TrimSpace(state) != "required" {
		return false, ""
	}
	_, address, _ := strings.Cut(rest, "url=")
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.User != nil || !strings.EqualFold(u.Scheme+"://"+u.Host, c.web()) || !ssoPath.MatchString(u.EscapedPath()) {
		return true, ""
	}
	page = c.web() + u.EscapedPath()
	if v := u.Query().Get(ssoRequest); ssoValue.MatchString(v) {
		page += "?" + ssoRequest + "=" + url.QueryEscape(v)
	}
	return true, page
}

func (c *Client) noteLeftOut(resp *http.Response) {
	if resp.Request == nil || !strings.HasSuffix(resp.Request.URL.Path, viewerPath) || resp.Request.URL.Query().Get("page") != "1" {
		return
	}
	state, rest, _ := strings.Cut(resp.Header.Get(ssoHeader), ";")
	ids := ""
	if strings.TrimSpace(state) == "partial-results" {
		_, ids, _ = strings.Cut(rest, "organizations=")
	}
	n := len(strings.FieldsFunc(ids, func(r rune) bool { return r < '0' || r > '9' }))
	if n > 0 || resp.StatusCode == http.StatusOK {
		c.leftOut.Store(int32(min(n, maxLeftOut)))
	}
}

// LeftOut is how many organizations GitHub left out of the newest list of the viewer's repositories, because their single sign-on has
// not let the token in.
func (c *Client) LeftOut() int { return int(c.leftOut.Load()) }
