package vtcrun

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const sample = `{
 "schema":"vtc.run/1","id":"20261219T101010Z-ci","kind":"shard","gate":"test","task":"unit",
 "shard":{"index":1,"of":4},"git":{"commit":"abc","branch":"main"},"start":"2026-12-19T10:10:10Z",
 "wall_ms":9000,"cpu_ms":30000,"peak_rss_kib":2048,"status":"passed",
 "packages":[{"name":"ex/a","step":"s","outcome":"pass","ms":400,"cached":true,"saved_ms_est":300}],
 "tests":[
  {"name":"ex/a.TestOne","package":"ex/a","step":"s","outcome":"pass","ms":120},
  {"name":"ex/a.TestTwo","package":"ex/a","step":"s","outcome":"pass","ms":50,"cached":true},
  {"name":"ex/b.TestFlip","package":"ex/b","step":"s","outcome":"pass","ms":70,"retries":3,"flaky":"flaky"}],
 "cache":{"units":4,"hits":1,"misses":3,"hit_rate":0.25,"saved_ms_est":300},
 "flaky":[{"name":"ex/b.TestFlip","package":"ex/b","label":"flaky","passed":2,"failed":1}],
 "hints":[{"kind":"slow-package","subject":"ex/a","impact_ms":4000,"detail":"long"}]}`

func TestDecodeMapsRecord(t *testing.T) {
	t.Parallel()
	rec, err := Decode([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	r := rec.Run
	if r.ShardIndex != 1 || r.ShardOf != 4 || r.WallMS != 9000 || r.CacheHits != 1 || r.CacheSavedMS != 300 || len(r.Hints) != 1 || r.Branch != "main" {
		t.Fatalf("run = %+v", r)
	}
	if len(rec.Cases) != 3 {
		t.Fatalf("cases = %+v", rec.Cases)
	}
	one, two, flip := rec.Cases[0], rec.Cases[1], rec.Cases[2]
	if one.Suite != "ex/a" || one.Name != "TestOne" || one.DurationS != 0.12 || one.Source != model.SourceVTC {
		t.Fatalf("one = %+v", one)
	}
	if !two.Cached || !flip.Flaky || flip.Retries != 3 {
		t.Fatalf("two=%+v flip=%+v", two, flip)
	}
	keys := map[string]bool{}
	for _, u := range r.Units {
		keys[u.Key] = true
	}
	if !keys["ex/a TestOne"] || !keys["ex/a"] || !keys["ex/b TestFlip"] {
		t.Fatalf("unit keys = %v", keys)
	}
}

func TestDecodeAcceptsLegacySchemaAndRefusesUnknown(t *testing.T) {
	t.Parallel()
	if _, err := Decode([]byte(`{"schema":"shinsoku.run/1","id":"x"}`)); err != nil {
		t.Fatalf("legacy: %v", err)
	}
	if _, err := Decode([]byte(`{"schema":"vtc.run/2"}`)); !errors.Is(err, ErrSchema) {
		t.Fatalf("v2: %v", err)
	}
	if _, err := Decode(bytes.Repeat([]byte(" "), MaxRecordBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("large: %v", err)
	}
}

func TestDecodeClampsHostileNumbersAndText(t *testing.T) {
	t.Parallel()
	rec, err := Decode([]byte(`{"schema":"vtc.run/1","wall_ms":-5,"shard":{"index":9,"of":2},"tests":[{"name":"` + strings.Repeat("a", 5000) + `","ms":-1,"outcome":"pass","retries":-2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Run.WallMS != 0 || rec.Run.ShardOf != 0 || len(rec.Cases[0].Name) > maxText || rec.Cases[0].DurationS != 0 || rec.Cases[0].Retries != 0 {
		t.Fatalf("not clamped: %+v %+v", rec.Run, rec.Cases[0])
	}
}

func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseZipReadsOnlySafeRecordsAndSkipsUnknownSchemas(t *testing.T) {
	t.Parallel()
	raw := archive(t, map[string]string{
		"vtc/20261219T101010Z-ci/run.json": sample,
		"vtc/other/run.json":               `{"schema":"vtc.run/9"}`,
		"vtc/bad/run.json":                 `not json`,
		"elsewhere/run.json":               sample,
		"vtc/../x/run.json":                sample,
		"mitoshi-samples.ndjson":           `{}`,
	})
	recs, err := ParseZip(raw)
	if err != nil || len(recs) != 1 || recs[0].Run.ID != "20261219T101010Z-ci" {
		t.Fatalf("recs=%d err=%v", len(recs), err)
	}
	if _, err := ParseZip([]byte("nope")); err == nil {
		t.Fatal("garbage archive must fail")
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte(`{"schema":"vtc.run/1","tests":[{"name":null,"ms":1e999}]}`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		rec, err := Decode(data)
		if err != nil {
			return
		}
		if rec.Run.WallMS < 0 || len(rec.Cases) > MaxUnits || len(rec.Run.Units) > MaxUnits {
			t.Fatalf("bound broken: %+v", rec.Run)
		}
	})
}

func FuzzParseZip(f *testing.F) {
	f.Add([]byte("PK"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseZip(data)
	})
}

func TestMergeCasesCountsOneTestOnceAcrossSources(t *testing.T) {
	t.Parallel()
	junit := model.TestCase{Suite: "ex/a", Name: "TestOne", DurationS: 1, Status: model.TestPassed}
	vtc := model.TestCase{Suite: "ex/a", Name: "TestOne", DurationS: 0.5, Status: model.TestPassed, Cached: true, Retries: 2, Flaky: true, Source: model.SourceVTC}
	got := MergeCases([]model.TestCase{junit, vtc, {Suite: "ex/b", Name: "TestX", Status: model.TestPassed}})
	if len(got) != 2 {
		t.Fatalf("got = %+v", got)
	}
	m := got[0]
	if m.Source != model.SourceVTC || !m.Cached || m.Retries != 2 || !m.Flaky || m.DurationS != 1 {
		t.Fatalf("merged = %+v", m)
	}
	failed := MergeCases([]model.TestCase{{Suite: "s", Name: "n", Status: model.TestFailed}, {Suite: "s", Name: "n", Status: model.TestPassed, Flaky: true, Source: model.SourceVTC}})
	if len(failed) != 1 || failed[0].Status != model.TestFailed || failed[0].Flaky {
		t.Fatalf("failed = %+v", failed)
	}
	twice := MergeCases([]model.TestCase{{Suite: "s", Name: "n"}, {Suite: "s", Name: "n"}})
	if len(twice) != 2 {
		t.Fatalf("two junit cases must stay for the junit merge: %+v", twice)
	}
}
