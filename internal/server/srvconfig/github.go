package srvconfig

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

// JobIssuer returns who signs the identity tokens of the jobs on the GitHub that an API URL belongs to.
func JobIssuer(apiURL string) string {
	web := github.WebOf(apiURL)
	if web == github.PublicWeb {
		return oidc.DefaultIssuer
	}
	if own, ok := strings.CutPrefix(web, "https://"); ok && strings.HasSuffix(own, ".ghe.com") && !strings.HasPrefix(own, "api.") {
		return "https://token.actions." + own
	}
	return web + "/_services/token"
}

func (c Config) validateJobIssuer() error {
	own := JobIssuer(c.GitHub.APIURL)
	if c.OIDC.Issuer == own {
		return nil
	}
	u, err := url.Parse(c.OIDC.Issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("config: oidc.issuer must be an https URL")
	}
	if own != oidc.DefaultIssuer && strings.HasPrefix(strings.TrimRight(c.OIDC.Issuer, "/")+"/", oidc.DefaultIssuer+"/") {
		return fmt.Errorf("config: oidc.issuer is the one of github.com, but github.api_url names %s, so a job of anybody on github.com could send samples for a repository of the same name; leave oidc.issuer out, or set %s", github.WebOf(c.GitHub.APIURL), own)
	}
	return nil
}
