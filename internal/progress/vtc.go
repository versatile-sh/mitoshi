package progress

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

type planFile struct {
	Shards []struct {
		Index int      `json:"index"`
		Units []string `json:"units"`
	} `json:"shards"`
}

func loadShardUnits(path string, shard int) ([]string, error) {
	if path == "" {
		return nil, errors.New("no plan")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p planFile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	for _, s := range p.Shards {
		if s.Index == shard {
			return s.Units, nil
		}
	}
	return nil, errors.New("shard not in plan")
}

type vtc struct {
	units   map[string]bool
	byPkg   map[string][]string
	done    map[string]bool
	failed  map[string]bool
	current string
	tasks   taskBuffer
}

func newVTC(units []string) *vtc {
	v := &vtc{units: map[string]bool{}, byPkg: map[string][]string{}, done: map[string]bool{}, failed: map[string]bool{}}
	for _, u := range units {
		v.units[u] = true
		pkg, _, _ := strings.Cut(u, " ")
		v.byPkg[pkg] = append(v.byPkg[pkg], u)
	}
	return v
}

func (v *vtc) feed(line []byte) {
	e, ok := parseEvent(line)
	if !ok {
		return
	}
	switch e.Action {
	case "run":
		if topLevel(e.Test) {
			v.current = e.Package + " " + e.Test
		}
	case "pass", "fail", "skip":
		v.finish(e)
	}
}

func (v *vtc) drainTasks() []model.Task { return v.tasks.drain() }

func (v *vtc) finish(e event) {
	kind := model.TaskTest
	if v.units[e.Package+" "+e.Test] || (e.Test == "" && v.units[e.Package]) {
		kind = model.TaskTarget
	}
	if t, ok := taskOf(e, kind); ok {
		if kind == model.TaskTarget {
			t.Kind = model.TaskTarget
		}
		v.tasks.add(t)
	}
	bad := e.Action == "fail"
	if e.Test == "" {
		v.mark(e.Package, bad)
		for _, u := range v.byPkg[e.Package] {
			v.mark(u, bad)
		}
		return
	}
	key := e.Package + " " + e.Test
	if v.units[key] {
		v.mark(key, bad)
	}
	if topLevel(e.Test) && v.current == key {
		v.current = ""
	}
}

func (v *vtc) mark(unit string, bad bool) {
	if !v.units[unit] {
		return
	}
	v.done[unit] = true
	if bad {
		v.failed[unit] = true
	}
}

func (v *vtc) snapshot() model.TestProgress {
	return model.TestProgress{Runner: "vtc", Done: len(v.done), Total: len(v.units), Failed: len(v.failed), Current: v.current}
}
