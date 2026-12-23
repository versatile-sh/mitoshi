package diag

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxCommand = 60

var (
	reNotFoundBash = regexp.MustCompile(`(?:line \d+: |^)([^\s:'"]+): command not found`)
	reNotFoundSh   = regexp.MustCompile(`(?:^|: )([^\s:'"]+): not found$`)
	reExecMissing  = regexp.MustCompile(`exec: "([^"]+)": executable file not found`)
	reNoSuchFile   = regexp.MustCompile(`(?:^|: )([^\s:'"]+): No such file or directory`)
	reDenied       = regexp.MustCompile(`(?:^|: )([^\s:'"]+): [Pp]ermission denied`)
)

type exitClass struct {
	kind  string
	tool  string
	title string
	hint  string
	find  []*regexp.Regexp
}

var exitClasses = map[int]exitClass{
	127: {
		model.FailDependency, "shell", "Command not found",
		"The step ran a command this machine does not have. Install it before the step (apt-get, brew, a setup-* action or a download step), add its directory to PATH with `echo \"<dir>\" >> $GITHUB_PATH`, or build it earlier in the job; check the spelling, and that every machine this job runs on has it.",
		[]*regexp.Regexp{reNotFoundBash, reNotFoundSh, reExecMissing, reNoSuchFile},
	},
	126: {
		model.FailPermission, "shell", "Command not executable",
		"The file exists but cannot run: make it executable (`chmod +x`, committed with `git update-index --chmod=+x`) or call it through its interpreter (`bash script.sh`).",
		[]*regexp.Regexp{reDenied},
	},
	143: {
		model.FailCancelled, "runner", "Process terminated (SIGTERM)",
		"Exit 143 is SIGTERM: the process was stopped from outside, usually because the run was cancelled or the job ran into its time limit. Look for a newer run that took its place, or for the limit of the job.",
		nil,
	},
	124: {
		model.FailTimeout, "shell", "Command timed out",
		"Exit 124 comes from `timeout(1)`: the command ran past its own limit. Find out why it is slow or stuck, or raise the limit only if the work is meant to take this long.",
		nil,
	},
}

func exitCodeOf(message string) (int, bool) {
	m := reExit.FindStringSubmatch(message)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

func findCommand(lines []string, res []*regexp.Regexp) (string, int) {
	for i := len(lines) - 1; i >= 0; i-- {
		for _, re := range res {
			if m := re.FindStringSubmatch(strings.TrimSpace(lines[i])); m != nil {
				return cleanText(m[1], maxCommand), i
			}
		}
	}
	return "", -1
}

func classifyExit(f model.Failure, seg Segment, code int) model.Failure {
	c, ok := exitClasses[code]
	if !ok {
		return f
	}
	f.Kind, f.Tool, f.Title, f.Hint = c.kind, c.tool, c.title, c.hint
	f.Message = "Process completed with exit code " + strconv.Itoa(code)
	cmd, at := findCommand(seg.Lines, c.find)
	if cmd == "" {
		return f
	}
	f.Title += ": " + cmd
	f.Message = strings.TrimSpace(unprefix(seg.Lines[at]))
	f.Excerpt = window(seg.Lines, at-5, at+6)
	f.LogLine = seg.First + at
	return f
}
