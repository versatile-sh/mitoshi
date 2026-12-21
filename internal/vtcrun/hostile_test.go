package vtcrun

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"
)

func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestARepeatedArrayNeverGrowsPastTheBudget(t *testing.T) {
	const size, budget = 2 << 20, 64 << 20
	head := `{"schema":"vtc.run/1",`
	for name, h := range map[string]struct{ open, unit, end string }{
		"tests":    {`"tests":[`, `{},`, `{}]}`},
		"named":    {`"tests":[`, `{"name":"a.b","package":"a"},`, `{}]}`},
		"packages": {`"packages":[`, `{},`, `{}]}`},
		"flaky":    {`"flaky":[`, `{},`, `{}]}`},
		"hints":    {`"hints":[`, `{},`, `{}]}`},
		"unknown":  {`"else":[`, `{"a":[{}]},`, `{}]}`},
		"nested":   {`"tests":`, `[`, ``},
	} {
		doc := []byte(head + h.open + strings.Repeat(h.unit, size/len(h.unit)) + h.end)
		var rec Record
		var err error
		if used := allocated(func() { rec, err = Decode(doc) }); used > budget {
			t.Errorf("%s: %d MB allocated for a record of %d MB", name, used>>20, len(doc)>>20)
		}
		if (err != nil) != (name == "nested") || len(rec.Cases) > MaxUnits || len(rec.Run.Units) > MaxUnits || len(rec.Run.Hints) > maxHints {
			t.Errorf("%s: %d cases, %d units, %d hints, %v", name, len(rec.Cases), len(rec.Run.Units), len(rec.Run.Hints), err)
		}
	}
}

func TestDecodeKeepsTestsBeforePackagesAndReadsLateLabels(t *testing.T) {
	t.Parallel()
	doc := `{"schema":"vtc.run/1","start":"2026-12-19T10:10:10.5+02:00","packages":[` + strings.TrimSuffix(strings.Repeat(`{"name":"p","outcome":"ok"},`, 100), ",") +
		`],"tests":[` + strings.Repeat(`{"name":"p.T","package":"p","outcome":"pass"},`, MaxUnits-50) + `{"name":".Late","outcome":"pass"}],"flaky":[{"name":"Late","label":"flaky"}]}`
	rec, err := Decode([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Cases) != MaxUnits-49 || len(rec.Run.Units) != MaxUnits || rec.Run.Units[0].Key != "p T" || !rec.Run.Units[MaxUnits-1].Package {
		t.Errorf("%d cases, %d units, first %+v, last %+v", len(rec.Cases), len(rec.Run.Units), rec.Run.Units[0], rec.Run.Units[MaxUnits-1])
	}
	if last := rec.Cases[len(rec.Cases)-1]; !last.Flaky || rec.Cases[0].Flaky {
		t.Errorf("last = %+v", last)
	}
	if want := time.Date(2026, 12, 19, 8, 10, 10, 500e6, time.UTC); !rec.Run.Start.Equal(want) {
		t.Errorf("start = %s", rec.Run.Start)
	}
}

func TestDecodeRefusesWrongTypes(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"tests is text": `"tests":"many"`, "name is a number": `"tests":[{"name":5}]`, "start is no time": `"start":"yesterday"`, "cut": `"tests":[{"name":"a"}`,
	} {
		if _, err := Decode([]byte(`{"schema":"vtc.run/1",` + body + `}`)); err == nil || errors.Is(err, ErrSchema) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := Decode([]byte(`{"schema":"vtc.run/1","tests":null,"start":null,"shard":null,"else":[1]}`)); err != nil {
		t.Errorf("null: %v", err)
	}
}
