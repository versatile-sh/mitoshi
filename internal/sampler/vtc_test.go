package sampler

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/vtcrun"
)

func writeRecord(t *testing.T, ws, name, body string, mtime time.Time) {
	t.Helper()
	dir := filepath.Join(ws, ".vtc", "runs", name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, vtcrun.File)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestCollectVTCRecordsTakesOnlyRecordsOfThisJob(t *testing.T) {
	t.Parallel()
	ws, dest := t.TempDir(), filepath.Join(t.TempDir(), "vtc")
	start := time.Now().Add(-time.Minute)
	writeRecord(t, ws, "20261219T101010Z-ci", `{"schema":"vtc.run/1"}`, time.Now())
	writeRecord(t, ws, "20261218T101010Z-old", `{"schema":"vtc.run/1"}`, start.Add(-time.Hour))
	writeRecord(t, ws, "not-a-run-name", `{}`, time.Now())
	if got := collectVTCRecords(ws, dest, start); got != 1 {
		t.Fatalf("copied %d", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "20261219T101010Z-ci", vtcrun.File)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "20261218T101010Z-old")); err == nil {
		t.Fatal("an old record was copied")
	}
}

func TestCollectVTCRecordsSkipsSymlinksOversizeAndCapsTheCount(t *testing.T) {
	t.Parallel()
	ws, dest := t.TempDir(), filepath.Join(t.TempDir(), "vtc")
	start := time.Now().Add(-time.Minute)
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, ".vtc", "runs", "20261219T000000Z-link")
	if err := os.MkdirAll(link, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(link, vtcrun.File)); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, vtcrun.MaxRecordBytes+1)
	writeRecord(t, ws, "20261219T000001Z-big", string(big), time.Now())
	for i := 0; i < maxVTCRecords+4; i++ {
		writeRecord(t, ws, time.Date(2026, 12, 19, 1, 0, i, 0, time.UTC).Format("20060102T150405Z")+"-n", `{}`, time.Now())
	}
	if got := collectVTCRecords(ws, dest, start); got != maxVTCRecords {
		t.Fatalf("copied %d, want %d", got, maxVTCRecords)
	}
	entries, _ := os.ReadDir(dest)
	for _, e := range entries {
		if e.Name() == "20261219T000000Z-link" || e.Name() == "20261219T000001Z-big" {
			t.Fatalf("%s was copied", e.Name())
		}
	}
	if collectVTCRecords("", dest, start) != 0 || collectVTCRecords(t.TempDir(), dest, start) != 0 {
		t.Fatal("no workspace or no .vtc must copy nothing")
	}
}

func TestStartMarkRoundTrips(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "started")
	at := time.Date(2026, 12, 19, 10, 0, 0, 5, time.UTC)
	writeStart(p, at)
	if got, ok := readStart(p); !ok || !got.Equal(at) {
		t.Fatalf("got %v %v", got, ok)
	}
	if _, ok := readStart(p + "x"); ok {
		t.Fatal("missing file read as a start")
	}
}
