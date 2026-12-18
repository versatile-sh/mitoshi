package progress

import (
	"sort"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const maxTasksPerPoll = 100

type taskBuffer struct{ pending []model.Task }

func (b *taskBuffer) add(t model.Task) {
	if len(b.pending) < 4*maxTasksPerPoll {
		b.pending = append(b.pending, t)
	}
}

func (b *taskBuffer) drain() []model.Task {
	out := b.pending
	b.pending = nil
	if len(out) > maxTasksPerPoll {
		sort.SliceStable(out, func(i, j int) bool { return out[i].DurationS > out[j].DurationS })
		out = out[:maxTasksPerPoll]
	}
	return out
}

type taskSource interface{ drainTasks() []model.Task }

func taskOf(e event, testKind string) (model.Task, bool) {
	if e.Action != "pass" && e.Action != "fail" && e.Action != "skip" {
		return model.Task{}, false
	}
	switch {
	case e.Test == "" && e.Package != "":
		return model.Task{Name: e.Package, Kind: model.TaskPackage, DurationS: e.Elapsed, Status: e.Action}, true
	case topLevel(e.Test):
		return model.Task{Name: e.Package + " " + e.Test, Kind: testKind, DurationS: e.Elapsed, Status: e.Action}, true
	}
	return model.Task{}, false
}
