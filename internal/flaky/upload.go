package flaky

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const samplerPrefix = "mitoshi-samples-"

var (
	digits  = regexp.MustCompile(`[0-9]+`)
	leading = regexp.MustCompile(`^[0-9]+`)
)

type upload struct {
	name      string
	execution int64
}

// Uploads tells which artifacts of one run are the same upload made again by a rerun, for workflows that put the number of the attempt in the name.
type Uploads map[string]upload

// UploadsOf finds the artifacts of the last attempt named like one of an earlier attempt except for the number of the attempt; the sampler also ends its names with the runner, which a rerun changes.
// A number that is zero or not below the last attempt in any of those names counts shards or machines, so the names stay apart.
func UploadsOf(run model.Run, cases []model.TestCase) Uploads {
	if run.Attempt < 2 || run.StartedAt == nil {
		return nil
	}
	earlier, last := map[string]bool{}, map[string]bool{}
	for _, c := range cases {
		switch {
		case c.Artifact == "" || c.ArtifactAt == nil:
		case c.ArtifactAt.Before(*run.StartedAt):
			earlier[c.Artifact] = true
		default:
			last[c.Artifact] = true
		}
	}
	out, number := Uploads{}, strconv.Itoa(run.Attempt)
	for name := range last {
		if earlier[name] {
			continue
		}
		var same Uploads
		places := 0
		for _, at := range digits.FindAllStringIndex(name, -1) {
			if name[at[0]:at[1]] != number {
				continue
			}
			if found := attempts(name[:at[0]], name[at[1]:], run.Attempt, earlier); len(found) > 0 {
				found[name] = upload{found.name(), int64(run.Attempt)}
				same, places = found, places+1
			}
		}
		if places == 1 {
			for n, u := range same {
				out[n] = u
			}
		}
	}
	return out
}

// Of returns the upload a case came from and which execution of it: its artifact as it is, unless a rerun changed the name.
func (u Uploads) Of(c model.TestCase) (name string, execution int64) {
	if same, ok := u[c.Artifact]; ok {
		return same.name, same.execution
	}
	return c.Artifact, c.ArtifactID
}

func (u Uploads) name() string {
	for _, same := range u {
		return same.name
	}
	return ""
}

func attempts(head, tail string, last int, earlier map[string]bool) Uploads {
	runner := strings.HasPrefix(head, samplerPrefix) && strings.HasSuffix(head, "-") && strings.HasPrefix(tail, "-")
	if runner {
		tail = "-"
	}
	out := Uploads{}
	for name := range earlier {
		rest, ok := strings.CutPrefix(name, head)
		n := leading.FindString(rest)
		if after := rest[len(n):]; !ok || n == "" || (after != tail && (!runner || !strings.HasPrefix(after, tail))) {
			continue
		}
		attempt, err := strconv.Atoi(n)
		if err != nil || attempt < 1 || attempt >= last {
			return nil
		}
		out[name] = upload{head + "*" + tail, int64(attempt)}
	}
	return out
}
