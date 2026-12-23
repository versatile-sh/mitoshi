// Package queue splits job time into waiting time and execution and aggregates it per runner label, repository and moment.
package queue

import (
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Kinds of runner label a group can have.
const (
	KindHosted = "github-hosted"
	KindLarger = "larger"
	KindSelf   = "self-hosted"
	KindARC    = "arc"
)

var arcRunnerName = regexp.MustCompile(`-runner-[a-z0-9]{5}$`)

var genericLabels = map[string]bool{
	"self-hosted": true, "linux": true, "windows": true, "macos": true,
	"x64": true, "x86": true, "arm": true, "arm64": true,
}

func custom(labels []string) string {
	for _, l := range labels {
		if !genericLabels[strings.ToLower(l)] {
			return l
		}
	}
	return ""
}

// Label names the runner label a job waited for and its kind: GitHub-hosted, larger, self-hosted, or an ARC scale set.
func Label(j model.Job) (label, kind string) {
	class := cost.Class(j)
	if class != "self-hosted" {
		if strings.Contains(class, "-cores") || strings.HasSuffix(class, "-xl") || strings.HasSuffix(class, "-large") {
			return class, KindLarger
		}
		return class, KindHosted
	}
	name := custom(j.Labels)
	if arcRunnerName.MatchString(j.RunnerName) {
		if name == "" {
			name = "unnamed"
		}
		return "arc:" + name, KindARC
	}
	if name == "" {
		return "self-hosted", KindSelf
	}
	return "self-hosted:" + name, KindSelf
}
