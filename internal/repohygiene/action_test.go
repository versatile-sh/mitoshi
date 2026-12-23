package repohygiene

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestAFaultOfTheSamplerActionNeverFailsTheJob(t *testing.T) {
	t.Parallel()
	const page = "../../action/action.yml"
	raw, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	_, steps, _ := strings.Cut(string(raw), "\n  steps:\n")
	others := 0
	for _, step := range regexp.MustCompile(`(?m)^    - `).Split(steps, -1) {
		name := regexp.MustCompile(`(?m)^ +uses: (\S+)`).FindStringSubmatch(step)
		if name == nil {
			continue
		}
		others++
		if !regexp.MustCompile(`(?m)^ +continue-on-error: true$`).MatchString(step) {
			t.Errorf("%s: a job goes red when %s cannot do its work, for example on a GitHub that does not take this version of it", page, name[1])
		}
	}
	if others == 0 {
		t.Errorf("%s: no step with an action of somebody else was found, so this test looks at nothing", page)
	}
}

func TestARunnerWithoutInternetAccessDoesNotWaitForTheDownload(t *testing.T) {
	t.Parallel()
	const page = "../../action/fetch.sh"
	raw, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	downloads := 0
	for line := range strings.Lines(string(raw)) {
		if !strings.HasPrefix(line, "curl ") {
			continue
		}
		downloads++
		if !strings.Contains(line, " --connect-timeout 10 ") {
			t.Errorf("%s: a network that drops packets holds the job for minutes: %s", page, line)
		}
	}
	if downloads == 0 {
		t.Errorf("%s: no download was found, so this test looks at nothing", page)
	}
}
