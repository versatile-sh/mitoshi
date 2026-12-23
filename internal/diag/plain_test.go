package diag

import (
	"regexp"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestTheAdviceOfAFailureReadsPlainly(t *testing.T) {
	t.Parallel()
	inBrackets := regexp.MustCompile(`\([^()]*\)`)
	notPlain := regexp.MustCompile(`(?i)\b(?:samplers?|samples?|matrix|siblings?|labels?|superseded|preempted|ephemeral|legitimately|p95|median)\b`)
	said := map[string]string{}
	for _, r := range append(slices.Concat(infraRules, permRules), timeoutRule) {
		said[r.title] = r.hint
	}
	for _, c := range exitClasses {
		said[c.title] = c.hint
	}
	for code, c := range npmCodes {
		said["npm "+code] = c.hint
	}
	for _, f := range []model.Failure{timeoutFailure(model.Job{}), timeoutFailure(model.Job{TimeoutMinutes: 30}), cancelledFailure(model.Job{}), jobFailure(Input{}), genericFailure(Segment{Name: "Build"})} {
		said[f.Title+", "+f.Message] = f.Hint
	}
	if len(said) < 30 {
		t.Fatalf("read only %d pieces of advice", len(said))
	}
	for title, hint := range said {
		if word := notPlain.FindString(inBrackets.ReplaceAllString(title+" "+hint, "")); word != "" || hint == "" {
			t.Errorf("%q says %q: %q", title, word, hint)
		}
	}
}
