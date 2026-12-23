package diag

import (
	"regexp"
	"slices"
	"strings"
)

var reTask = regexp.MustCompile(`^(\[[^\[\]\s]+\]) \$ \S`)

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
