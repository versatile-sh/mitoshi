package store

import (
	"bytes"
	"context"
	"io"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type countedReads struct {
	io.ReaderAt
	n int
}

func (c *countedReads) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.ReaderAt.ReadAt(p, off)
	c.n += n
	return n, err
}

func headOf(t testing.TB, rec model.E2ERecord) []byte {
	t.Helper()
	var out bytes.Buffer
	head, _ := splitE2E(rec)
	if err := writeE2EHead(&out, rec, head); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func sectionOf(raw []byte) (*io.SectionReader, *countedReads) {
	c := &countedReads{ReaderAt: bytes.NewReader(raw)}
	return io.NewSectionReader(c, 0, int64(len(raw))), c
}

func factsOf(t *testing.T, raw []byte, w model.E2EWindow) []model.E2ETestFact {
	t.Helper()
	file, _ := sectionOf(raw)
	rec, _, err := e2eRowsIn(file, w, nil)
	if err != nil {
		t.Fatal(err)
	}
	facts := e2eFacts{window: w}
	for _, r := range rec.Runs {
		for _, test := range r.Run.Tests {
			facts.add(rec, r.Run.Framework, test)
		}
	}
	return facts.list
}

func TestTheRowsOfAFewTestsAreTheOnesOfTheWholeResult(t *testing.T) {
	t.Parallel()
	rec := largeE2E("acme/web", 7, 400, "text")
	other := largeE2E("acme/web", 7, 300, "").Runs[0]
	other.Run.Framework = model.E2ECypress
	for i := range other.Run.Tests {
		other.Run.Tests[i].Project, other.Run.Tests[i].Tags = "firefox", []string{"smoke"}
	}
	rec.Runs, rec.RunNumber, rec.RefClass = append(rec.Runs, other), 41, "default"
	raw := headOf(t, rec)
	old := raw[:len(raw)-rowsFoot-700*rowSize]
	for name, w := range map[string]model.E2EWindow{
		"one test of both tools":  {Tests: []string{"t5"}},
		"the last of each":        {Tests: []string{"t299", "t399"}},
		"one that is not in it":   {Tests: []string{"nothing"}},
		"one tool":                {Tests: []string{"t1", "t2"}, Framework: model.E2ECypress},
		"a tag":                   {Tests: []string{"t1"}, Tag: "smoke"},
		"a project":               {Tests: []string{"t1"}, Project: "firefox"},
		"another branch":          {Tests: []string{"t1"}, Branch: "nobody"},
		"more than a read allows": {Tests: []string{"t1", "t2", "t3"}, Whole: true},
	} {
		got, want := factsOf(t, raw, w), factsOf(t, old, w)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %d results, and %d of the whole file: %+v, want %+v", name, len(got), len(want), got, want)
		}
	}
	if n := len(factsOf(t, raw, model.E2EWindow{Tests: []string{"t5"}})); n != 2 {
		t.Errorf("%d results of a test that both tools ran", n)
	}
	if n := len(factsOf(t, raw, model.E2EWindow{})); n != 700 {
		t.Errorf("%d results of a window without names", n)
	}
}

func TestTheResultsOfOneTestAreReadWithoutTheOthers(t *testing.T) {
	t.Parallel()
	const tests, most = 10_000, 16*10_000 + 24_000
	raw := headOf(t, largeE2E("acme/web", 1, tests, "text"))
	file, read := sectionOf(raw)
	rec, _, err := e2eRowsIn(file, model.E2EWindow{Tests: []string{"t9876"}}, nil)
	if err != nil || len(rec.Runs) != 1 || len(rec.Runs[0].Run.Tests) != 1 || rec.Runs[0].Run.Tests[0].ID != "t9876" {
		t.Fatalf("%d runs, %v", len(rec.Runs), err)
	}
	if read.n > most || len(raw) < 8*most {
		t.Errorf("%d bytes read of %d, want at most %d", read.n, len(raw), most)
	}
}

func TestADamagedPlaceOfARowIsNoResult(t *testing.T) {
	t.Parallel()
	raw := headOf(t, largeE2E("acme/web", 1, 100, ""))
	for name, cut := range map[string][]byte{
		"cut in its foot": raw[:len(raw)-3],
		"nothing":         {},
		"too many rows":   append(append(bytes.Clone(raw[:len(raw)-rowsFoot]), 0, 0, 1, 0, 0, 0, 0, 0), rowsMark...),
	} {
		file, _ := sectionOf(cut)
		if rows, ok, err := readE2ERows(file, nil); ok || err != nil {
			t.Errorf("%s: %d bytes of rows, %v, %v", name, len(rows), ok, err)
		}
	}
}

func TestPostgresKeepsTheHistoryOfOneTestOfALargeSuite(t *testing.T) {
	p, owner := openAppRoleStore(t), freshOwner()
	repo := owner + "/App"
	for id := range int64(3) {
		must(t, p.PutE2E(t.Context(), largeE2E(repo, id+1, 4, "")))
	}
	must(t, p.withTenant(t.Context(), owner, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "UPDATE e2e_runs SET tests = $1", maxE2EFacts/2+1)
		return err
	}))
	for name, c := range map[string]struct {
		tests   []string
		results int
		more    bool
	}{
		"one test":  {[]string{"t1"}, 3, false},
		"every one": {nil, 4, true},
	} {
		facts, more, err := p.E2EFacts(t.Context(), repo, model.E2EWindow{Tests: c.tests})
		must(t, err)
		if len(facts) != c.results || more != c.more {
			t.Errorf("%s: %d results, more %v", name, len(facts), more)
		}
	}
}

func BenchmarkTheHistoryOfOneTest(b *testing.B) {
	const runs, tests = 20, 10_000
	raw := headOf(b, largeE2E("acme/web", 1, tests, "text"))
	for name, file := range map[string][]byte{"with the place of each row": raw, "as written before": raw[:len(raw)-rowsFoot-tests*rowSize]} {
		b.Run(name, func(b *testing.B) {
			st, err := Open("file:" + b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			es := st.(model.E2EStore)
			for id := range int64(runs) {
				rec := largeE2E("acme/web", id+1, 1, "")
				if err := es.PutE2E(b.Context(), rec); err != nil {
					b.Fatal(err)
				}
				path, err := st.(*fileStore).e2ePath(rec.Ref, e2eHead)
				if err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(path, file, 0o600); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				facts, _, err := es.E2EFacts(context.Background(), "acme/web", model.E2EWindow{Tests: []string{"t" + strconv.Itoa(tests-1)}, Runs: runs})
				if err != nil || len(facts) != runs {
					b.Fatalf("%d results, %v", len(facts), err)
				}
			}
		})
	}
}
