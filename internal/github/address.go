package github

import (
	"cmp"
	"net/url"
	"strings"
)

// PublicWeb is the address of the pages of github.com.
const PublicWeb = "https://github.com"

// APIURL returns the API that a command asks: the given one, else the one that GitHub Actions names to its jobs, else "" for api.github.com.
func APIURL(given string, getenv func(string) string) string {
	return cmp.Or(given, getenv("GITHUB_API_URL"))
}

// WebOf returns the address of the pages of the GitHub that an API URL belongs to: github.com, an enterprise on GHE.com or an Enterprise Server.
func WebOf(apiURL string) string {
	web := strings.TrimSuffix(strings.TrimRight(apiURL, "/"), "/api/v3")
	host := hostOf(web)
	if web == "" || host == "api.github.com" {
		return PublicWeb
	}
	if own, ok := strings.CutPrefix(host, "api."); ok && strings.HasSuffix(own, ".ghe.com") {
		return "https://" + own
	}
	return web
}

func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
