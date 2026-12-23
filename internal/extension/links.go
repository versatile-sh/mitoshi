package extension

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	maxLinkURL   = 1000
	maxLinkTitle = 60
)

var (
	repoPlaces = []string{"repo", "owner", "name"}
	timePlaces = []string{"started_at", "completed_at", "started_ms", "completed_ms"}
	runPlaces  = slices.Concat(repoPlaces, []string{"run_id", "attempt", "workflow", "branch", "sha", "event"}, timePlaces)

	linkPlaces = map[string][]string{
		"repository":   repoPlaces,
		"run":          runPlaces,
		"job":          slices.Concat(runPlaces, []string{"job_id", "job", "runner"}),
		"test":         slices.Concat(repoPlaces, []string{"test", "suite", "file"}),
		"pull_request": slices.Concat(repoPlaces, []string{"number", "branch", "sha"}),
	}
	linkPlace = regexp.MustCompile(`\{([^{}]*)\}`)
)

func linkMistakes(title string, on []string, address string) []string {
	var found []string
	wrong := func(format string, a ...any) { found = append(found, fmt.Sprintf(format, a...)) }
	if len(title) > maxLinkTitle {
		wrong("title is longer than %d characters", maxLinkTitle)
	}
	if len(address) > maxLinkURL {
		wrong("url is longer than %d characters", maxLinkURL)
	}
	scheme, rest, ok := strings.Cut(address, "://")
	host := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host = rest[:i]
	}
	if !ok || scheme != "https" && scheme != "http" || host == "" || strings.ContainsAny(host, "{}@") {
		wrong("url must start with https:// or http:// and the name of a host, which no place in braces may change")
	}
	left := linkPlace.ReplaceAllString(address, "x")
	if strings.ContainsAny(left, "{}") {
		wrong("url has a brace that no other closes")
	} else if _, err := url.Parse(left); err != nil || strings.ContainsFunc(left, func(r rune) bool { return r <= ' ' || r == '"' || r == '<' || r == '>' || r == '\\' }) {
		wrong("url is not a usable address")
	}
	for _, what := range on {
		places, ok := linkPlaces[what]
		if !ok {
			wrong("on: %q must be one of %s", what, strings.Join(sortedKeys(linkPlaces), ", "))
			continue
		}
		for _, m := range linkPlace.FindAllStringSubmatch(address, -1) {
			if !slices.Contains(places, m[1]) {
				wrong("url: a link on a %s does not know {%s}; it knows %s", strings.ReplaceAll(what, "_", " "), m[1], strings.Join(places, ", "))
			}
		}
	}
	return found
}

func (b *builder) links(v *version) {
	for _, m := range v.manifest.Links {
		found := linkMistakes(m.Title, m.On, m.URL)
		for _, mistake := range found {
			b.wrong(m.Line, "link %s: %s", m.ID, mistake)
		}
		if len(found) == 0 {
			v.links = append(v.links, Link{ID: v.name + ":" + m.ID, Extension: v.name, Title: m.Title, On: m.On, URL: m.URL})
		}
	}
}

// Fill writes values in the places of the address of a link, each one escaped so that it stays inside its part of the address.
func (l Link) Fill(values map[string]string) string {
	return linkPlace.ReplaceAllStringFunc(l.URL, func(place string) string {
		return strings.ReplaceAll(url.QueryEscape(values[strings.Trim(place, "{}")]), "+", "%20")
	})
}
