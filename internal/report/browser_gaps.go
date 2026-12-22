package report

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var gapTexts = map[string]string{
	model.E2EGapRunning:        "other jobs of the run are still going",
	model.E2EGapStopped:        "a job was stopped before it was done",
	model.E2EGapErrors:         "an error happened outside of any test",
	model.E2EGapProject:        "a project that the base has left no result, and a job failed",
	model.E2EGapReport:         "there is no report, and a job failed",
	model.SkipFailed:           "an artifact could not be read",
	model.SkipExpired:          "an artifact has expired",
	model.SkipTooLarge:         "an artifact is too large to read",
	model.SkipTooManyArtifacts: "the run has more artifacts than are read",
	model.SkipTooManyEntries:   "an artifact holds too many files",
	model.SkipTruncated:        "a list was cut",
	model.SkipUnknownFormat:    "a report has a format that is not known",
	model.SkipUnknownVersion:   "a report comes from a version that is not known",
	model.SkipOnlyFailures:     "a report lists failures only",
	model.SkipRanAgain:         "a job ran again and left no new report",
	model.SkipMaybeRanAgain:    "it is not known if a job ran again, so a result may be old",
	model.SkipNeverStarted:     "a shard stopped before it started every spec file",
	model.SkipOtherNames:       "the artifacts of the run have names that tests.artifact_globs does not match",
}

func shardText(notes []model.CoverageNote, framework string) string {
	var shards []string
	for _, n := range notes {
		if n.Reason == model.SkipMissingShard && n.Shard > 0 && e2estats.Hides(n, framework) {
			shards = append(shards, strconv.Itoa(n.Shard))
		}
	}
	switch len(shards) {
	case 0:
		return "a shard left no report"
	case 1:
		return "shard " + shards[0] + " left no report"
	}
	return "shards " + strings.Join(shards[:len(shards)-1], ", ") + " and " + shards[len(shards)-1] + " left no report"
}

func gapText(gap string, notes []model.CoverageNote, framework string) string {
	if gap == model.SkipMissingShard {
		return shardText(notes, framework)
	}
	if text := gapTexts[gap]; text != "" {
		return text
	}
	return "a part of the report is missing"
}

func toolName(framework string) string {
	switch framework {
	case model.E2EPlaywright:
		return "Playwright"
	case model.E2ECypress:
		return "Cypress"
	}
	return esc(framework, nameCap)
}

func missingParts(c model.E2EComparison) []string {
	var out []string
	add := func(text string) {
		if !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	for _, tool := range c.Runs {
		for _, gap := range tool.Gaps {
			if text := gapText(gap, c.Coverage, tool.Framework); len(c.Runs) > 1 && gap != model.E2EGapRunning {
				add(toolName(tool.Framework) + ": " + text)
			} else {
				add(text)
			}
		}
	}
	if len(c.Runs) > 0 {
		return out
	}
	for _, n := range c.Coverage {
		if n.Reason == model.SkipOtherNames || e2estats.Hides(n, n.Framework) {
			add(gapText(n.Reason, c.Coverage, n.Framework))
		}
	}
	return out
}

func sentence(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + s[size:]
}
