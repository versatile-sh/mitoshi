package progress

import (
	"path/filepath"
	"testing"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const timedStream = `{"Action":"run","Package":"m/a","Test":"TestOne"}
{"Action":"pass","Package":"m/a","Test":"TestOne","Elapsed":0.25}
{"Action":"run","Package":"m/a","Test":"TestOne/sub"}
{"Action":"pass","Package":"m/a","Test":"TestOne/sub","Elapsed":0.1}
{"Action":"fail","Package":"m/a","Test":"TestTwo","Elapsed":2}
{"Action":"fail","Package":"m/a","Elapsed":2.5}
`

func TestGoJSONReportsPackagesAndTopLevelTestsOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "t.json")
	write(t, path, timedStream)
	tl := NewTailer(Options{Path: path})
	p := tl.Poll()
	if p == nil || len(p.Tasks) != 3 {
		t.Fatalf("got %+v", p)
	}
	want := map[string]model.Task{
		"m/a TestOne": {Name: "m/a TestOne", Kind: model.TaskTest, DurationS: 0.25, Status: "pass"},
		"m/a TestTwo": {Name: "m/a TestTwo", Kind: model.TaskTest, DurationS: 2, Status: "fail"},
		"m/a":         {Name: "m/a", Kind: model.TaskPackage, DurationS: 2.5, Status: "fail"},
	}
	for _, task := range p.Tasks {
		if w, ok := want[task.Name]; !ok || w != task {
			t.Errorf("unexpected task %+v", task)
		}
	}
	if again := tl.Poll(); again == nil || len(again.Tasks) != 0 {
		t.Fatalf("tasks repeated: %+v", again)
	}
	appendTo(t, path, `{"Action":"pass","Package":"m/b","Elapsed":1}`+"\n")
	if next := tl.Poll(); len(next.Tasks) != 1 || next.Tasks[0].Name != "m/b" {
		t.Fatalf("delta: %+v", next.Tasks)
	}
}

func TestJUnitTasksAreDeltas(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "r.xml")
	write(t, path, `<testsuite><testcase classname="c" name="a" time="1.5"/><testcase name="b" time="0.5"><failure/></testcase><testcase name="s"><skipped/></testcase></testsuite>`)
	tl := NewTailer(Options{Path: path})
	p := tl.Poll()
	if p == nil || len(p.Tasks) != 3 {
		t.Fatalf("got %+v", p)
	}
	got := map[string]model.Task{}
	for _, task := range p.Tasks {
		got[task.Name] = task
	}
	if got["c a"].DurationS != 1.5 || got["b"].Status != "fail" || got["s"].Status != "skip" {
		t.Fatalf("tasks = %+v", got)
	}
	write(t, path, `<testsuite><testcase classname="c" name="a" time="1.5"/><testcase name="b" time="0.5"><failure/></testcase><testcase name="s"><skipped/></testcase><testcase name="n" time="2"/></testsuite>`)
	if next := tl.Poll(); len(next.Tasks) != 1 || next.Tasks[0].Name != "n" {
		t.Fatalf("delta: %+v", next)
	}
}

func TestVTCTargetsFromPlanUnits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plan := filepath.Join(dir, "plan.json")
	write(t, plan, `{"shards":[{"index":0,"units":["m/a","m/b TestX"]}]}`)
	out := filepath.Join(dir, "t.json")
	write(t, out, `{"Action":"pass","Package":"m/a","Elapsed":3}`+"\n"+`{"Action":"pass","Package":"m/b","Test":"TestX","Elapsed":4}`+"\n"+`{"Action":"pass","Package":"m/b","Test":"TestY","Elapsed":1}`+"\n")
	p := NewTailer(Options{Path: out, Format: FormatVTC, PlanPath: plan, Shard: 0}).Poll()
	kinds := map[string]string{}
	for _, task := range p.Tasks {
		kinds[task.Name] = task.Kind
	}
	if kinds["m/a"] != model.TaskTarget || kinds["m/b TestX"] != model.TaskTarget || kinds["m/b TestY"] != model.TaskTest {
		t.Fatalf("kinds = %+v", kinds)
	}
}

func TestTaskDrainKeepsSlowest(t *testing.T) {
	t.Parallel()
	var b taskBuffer
	for i := 0; i < 3*maxTasksPerPoll; i++ {
		b.add(model.Task{Name: "t", DurationS: float64(i)})
	}
	out := b.drain()
	if len(out) != maxTasksPerPoll || out[0].DurationS != float64(3*maxTasksPerPoll-1) {
		t.Fatalf("len %d first %+v", len(out), out[0])
	}
	if len(b.drain()) != 0 {
		t.Fatal("buffer not emptied")
	}
}
