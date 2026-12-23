package diag

import (
	"regexp"
	"slices"
	"strings"
)

var reTask = regexp.MustCompile(`^(\[[^\[\]\s]+\]) \$ \S`)

// withoutTasks drops the name that a task runner writes in front of every line of a task ("[lint:web] a.ts(1,2): error"), so that a reader sees what the tool wrote.
// Only a name that stood in front of a command first ("[lint:web] $ tsc") is one.
func withoutTasks(seg Segment) Segment {
	var tasks []string
	for _, l := range seg.Lines {
		if m := reTask.FindStringSubmatch(l); m != nil && !slices.Contains(tasks, m[1]) {
			tasks = append(tasks, m[1])
		}
	}
	if tasks == nil {
		return seg
	}
	seg.Lines = slices.Clone(seg.Lines)
	for i, l := range seg.Lines {
		if end := strings.IndexByte(l, ']') + 1; slices.Contains(tasks, l[:end]) {
			seg.Lines[i] = strings.TrimPrefix(l[end:], " ")
		}
	}
	return seg
}
