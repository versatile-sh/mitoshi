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

func checkLink(on []string, address string) error {
	if len(address) > maxLinkURL {
		return fmt.Errorf("url is longer than %d characters", maxLinkURL)
	}
	scheme, rest, ok := strings.Cut(address, "://")
	host := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host = rest[:i]
	}
	if !ok || scheme != "https" && scheme != "http" || host == "" || strings.ContainsAny(host, "{}@") {
		return fmt.Errorf("url must start with https:// or http:// and the name of a host, which no place in braces may change")
	}
	left := linkPlace.ReplaceAllString(address, "x")
	if strings.ContainsAny(left, "{}") {
		return fmt.Errorf("url has a brace that no other closes")
	}
	if _, err := url.Parse(left); err != nil || strings.ContainsFunc(left, func(r rune) bool { return r <= ' ' || r == '"' || r == '<' || r == '>' || r == '\\' }) {
		return fmt.Errorf("url is not a usable address")
	}
	for _, what := range on {
		places, ok := linkPlaces[what]
		if !ok {
			return fmt.Errorf("on: %q must be one of %s", what, strings.Join(sortedKeys(linkPlaces), ", "))
		}
		for _, m := range linkPlace.FindAllStringSubmatch(address, -1) {
			if !slices.Contains(places, m[1]) {
				return fmt.Errorf("url: a link on a %s does not know {%s}; it knows %s", strings.ReplaceAll(what, "_", " "), m[1], strings.Join(places, ", "))
			}
		}
	}
	return nil
}

func (b *builder) links(v *version) {
	for _, m := range v.manifest.Links {
		err := checkLink(m.On, m.URL)
		if len(m.Title) > maxLinkTitle {
			err = fmt.Errorf("title is longer than %d characters", maxLinkTitle)
		}
		if err != nil {
			b.wrong(m.Line, "link %s: %v", m.ID, err)
			continue
		}
		v.links = append(v.links, Link{ID: v.name + ":" + m.ID, Extension: v.name, Title: m.Title, On: m.On, URL: m.URL})
	}
}

// Fill writes values in the places of the address of a link, each one escaped so that it stays inside its part of the address.
func (l Link) Fill(values map[string]string) string {
	return linkPlace.ReplaceAllStringFunc(l.URL, func(place string) string {
		return strings.ReplaceAll(url.QueryEscape(values[strings.Trim(place, "{}")]), "+", "%20")
	})
}
