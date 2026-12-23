package srvconfig

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

// PublicWeb is the address of the pages of github.com.
const PublicWeb = "https://github.com"

// WebBase returns the address of the pages of the GitHub that an API URL belongs to: github.com, an enterprise on GHE.com or an Enterprise Server.
func WebBase(apiURL string) string {
	web, _ := gitHubOf(apiURL)
	return web
}

// JobIssuer returns who signs the identity tokens of the jobs on the GitHub that an API URL belongs to.
func JobIssuer(apiURL string) string {
	_, issuer := gitHubOf(apiURL)
	return issuer
}

func gitHubOf(apiURL string) (web, issuer string) {
	web = strings.TrimSuffix(strings.TrimRight(apiURL, "/"), "/api/v3")
	host := ""
	if u, err := url.Parse(web); err == nil {
		host = strings.ToLower(u.Hostname())
	}
	if web == "" || host == "api.github.com" {
		return PublicWeb, oidc.DefaultIssuer
	}
	if own, ok := strings.CutPrefix(host, "api."); ok && strings.HasSuffix(own, ".ghe.com") {
		return "https://" + own, "https://token.actions." + own
	}
	return web, web + "/_services/token"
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
		return fmt.Errorf("config: oidc.issuer is the one of github.com, but github.api_url names %s, so a job of anybody on github.com could send samples for a repository of the same name; leave oidc.issuer out, or set %s", WebBase(c.GitHub.APIURL), own)
	}
	return nil
}
