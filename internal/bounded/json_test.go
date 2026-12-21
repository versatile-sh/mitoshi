package bounded

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type repeating string

func (r repeating) Read(p []byte) (int, error) {
	n := 0
	for n+len(r) <= len(p) {
		n += copy(p[n:], r)
	}
	return n, nil
}

func after(head, unit string) io.Reader {
	return io.MultiReader(strings.NewReader(head), repeating(unit))
}

func TestLongStringsAreCutAndTheDocumentStaysValid(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", maxString)
	for name, s := range map[string]string{
		"short": "a\"b\\c", "exact": long, "over": long + "tail", "escape at the cut": long[1:] + "\"\\\"\\", "emoji": strings.Repeat("\u2028😀\n", 30000),
	} {
		raw, err := json.Marshal([]string{s, "after"})
		if err != nil {
			t.Fatal(err)
		}
		short, err := io.ReadAll(newElider(strings.NewReader(string(raw)), false, nil))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := json.Unmarshal(short, &got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got[1] != "after" || len(short) > maxString*6+20 || (len(s) <= maxString/2 && got[0] != s) || (name == "exact" && got[0] != s) {
			t.Errorf("%s: kept %d bytes, after = %q", name, len(got[0]), got[1])
		}
	}
}

func TestEndlessDocumentsStop(t *testing.T) {
	t.Parallel()
	const left = 2 << 20
	for name, in := range map[string]struct {
		r    io.Reader
		most int64
	}{
		"one huge value": {after("[", "1,"), left},
		"values":         {after("[", "{},"), left},
		"string":         {after(`"`, "aa"), maxString + 2},
		"white space":    {after("[", " "), 3},
		"number":         {after("[", "1"), maxLiteral + 2},
	} {
		e := newElider(in.r, false, nil)
		e.raw, e.size = maxRaw-2*left, maxSize-left
		if n, err := io.Copy(io.Discard, e); !errors.Is(err, ErrTooLarge) || n > in.most {
			t.Errorf("%s: kept %d, %v", name, n, err)
		}
	}
	var shared int64
	if _, err := io.Copy(io.Discard, newElider(strings.NewReader("[1,2,3]"), false, &shared)); err != nil || shared != 3 {
		t.Errorf("counted %d values, %v", shared, err)
	}
	shared = maxValues
	if _, err := io.Copy(io.Discard, newElider(strings.NewReader("[1,2,3]"), false, &shared)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a second document past the shared limit: %v", err)
	}
}

func TestLinesHaveTheirOwnLimit(t *testing.T) {
	t.Parallel()
	line := `["` + strings.Repeat("a", 60<<10) + `"]` + "\n"
	size := int64(len(line)) * 60
	for _, lines := range []bool{true, false} {
		e := newElider(io.LimitReader(repeating(line), size), lines, nil)
		e.size = maxSize - size/2
		if n, err := io.Copy(io.Discard, e); (lines && (err != nil || n != size)) || (!lines && !errors.Is(err, ErrTooLarge)) {
			t.Errorf("lines %v: kept %d of %d, %v", lines, n, size, err)
		}
	}
}

func TestWalkReadsWhatIsAskedAndSkipsTheRest(t *testing.T) {
	t.Parallel()
	doc := `{"later":[1,{"a":[2]}],"name":"a\u00e9\ud83d","n":12.9,"huge":1e300,"list":[{"id":"x"},null,{"id":"y","more":{"id":"no"}}],"yes":true,"no":false,"none":null,"name":"last"}`
	j := NewJSON(strings.NewReader(doc), false, nil)
	var names, ids []string
	n, huge, yes, no, none := 0, 0, false, true, "unset"
	j.Object(func(name []byte) {
		switch string(name) {
		case "name":
			names = append(names, j.Text(100))
		case "n":
			n = j.Integer()
		case "huge":
			huge = j.Integer()
		case "list":
			j.List(func() {
				j.Object(func(name []byte) {
					if string(name) == "id" {
						ids = append(ids, j.Text(100))
					}
				})
			})
		case "yes":
			yes = j.Bool()
		case "no":
			no = j.Bool()
		case "none":
			if !j.Null() {
				t.Error("null is not reported as null")
			}
			none = j.Text(100)
		}
	})
	if err := j.Failure(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"aé\ufffd", "last"}) || !slices.Equal(ids, []string{"x", "y"}) || n != 12 || huge != maxNumber || !yes || no || none != "" {
		t.Errorf("names %q, ids %q, n %d, huge %d, yes %v, no %v, none %q", names, ids, n, huge, yes, no, none)
	}
}

func TestWalkReportsOddShapesAndBrokenDocuments(t *testing.T) {
	t.Parallel()
	read := func(doc string) (string, error) {
		j := NewJSON(strings.NewReader(doc), false, nil)
		got := ""
		j.Object(func(name []byte) {
			switch string(name) {
			case "text":
				got = j.Text(4)
			case "list":
				j.List(func() { _ = j.Number() })
			case "flag":
				_ = j.Bool()
			}
		})
		return got, j.Failure()
	}
	for doc, want := range map[string]error{
		`{"text":"ok"}`: nil, `{"text":5}`: ErrShape, `{"list":{}}`: ErrShape, `{"list":["a"]}`: ErrShape, `{"flag":"a"}`: ErrShape, `[]`: ErrShape, `null`: nil,
		`{"text":"ok"`: io.ErrUnexpectedEOF, ``: io.EOF,
	} {
		if _, err := read(doc); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", doc, err, want)
		}
	}
	if _, err := read(`{"text":}`); err == nil || errors.Is(err, ErrShape) {
		t.Errorf("bad syntax: %v", err)
	}
	if got, err := read(`{"list":0,"text":"` + strings.Repeat("é", 20) + `"}`); got != "éééé" || !errors.Is(err, ErrShape) {
		t.Errorf("after an odd field: %q, %v", got, err)
	}
}

func allocated(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestWalkingAnArrayAllocatesNothingPerElement(t *testing.T) {
	for _, unit := range []string{`{},`, `"",`, `[],`, `1,`, `{"a":"b"},`} {
		doc := "[" + strings.Repeat(unit, (1<<20)/len(unit)) + "0]"
		seen := 0
		used := allocated(func() {
			j := NewJSON(strings.NewReader(doc), false, nil)
			j.List(func() { seen++ })
			if j.Err != nil {
				t.Error(j.Err)
			}
		})
		if seen != (1<<20)/len(unit)+1 || used > 256<<10 {
			t.Errorf("%s: %d elements, %d KB allocated", unit, seen, used>>10)
		}
	}
}

func ExampleJSON() {
	j := NewJSON(strings.NewReader(`{"tests":[{"title":"adds","tags":["a"]},{"title":"removes"}]}`), false, nil)
	j.Object(func(name []byte) {
		if string(name) != "tests" {
			return
		}
		j.List(func() {
			j.Object(func(name []byte) {
				if string(name) == "title" {
					fmt.Println(j.Text(100))
				}
			})
		})
	})
	// Output:
	// adds
	// removes
}
