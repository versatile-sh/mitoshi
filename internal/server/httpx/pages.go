package httpx

import "strings"

var pageHeads = map[string]bool{
	"run":          true,
	"r":            true,
	"pr":           true,
	"prs":          true,
	"pulls":        true,
	"repos":        true,
	"runs":         true,
	"pipelines":    true,
	"tests":        true,
	"e2e":          true,
	"flaky":        true,
	"profile":      true,
	"interface":    true,
	"insights":     true,
	"failures":     true,
	"logs":         true,
	"trends":       true,
	"queue":        true,
	"cost":         true,
	"delivery":     true,
	"tuning":       true,
	"alerting":     true,
	"settings":     true,
	"admin":        true,
	"integrations": true,
	"audit":        true,
	"local":        true,
	"login":        true,
	"setup":        true,
}

func isPage(path string) bool {
	head, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	return path == "/" || pageHeads[head]
}
