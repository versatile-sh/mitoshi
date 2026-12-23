//go:build unix

package extension

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func init() { grace = 50 * time.Millisecond }

const hosts = `schema: mitoshi.extension/1
name: hosts
version: 1.0.0
description: Looks at the names of the jobs.
detectors:
  - {id: look, exec: ./look.sh, args: [medium]}
readers:
  - {id: rows, files: "*.rows", exec: bin/rows.sh}
`

const (
	lookProgram = "#!/bin/sh\nread -r line\necho \"$MITOSHI_EXTERNAL $HOME\" > \"$0.seen\"\nprintf '{\"title\":\"%s\",\"target\":\"test\",\"severity\":\"%s\",\"detector\":\"ANY\"}\\n' \"$(cat title.txt)\" \"$1\"\n"
	rowsProgram = "#!/bin/sh\nwhile IFS=, read -r name status; do printf '{\"name\":\"%s\",\"status\":\"%s\",\"suite\":\"%s\"}\\n' \"$name\" \"$status\" \"$MITOSHI_REPORT_NAME\"; done\n"
)

func gone(path string) bool {
	for range 200 {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestProgramsRunFromACopyThatNobodyChanges(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, map[string]string{"HOME": "/home/ana"}), Policy{Dir: t.TempDir(), Programs: true}
	drop(t, p.Dir, "hosts", map[string]string{"extension.yaml": hosts, "look.sh": lookProgram, "bin/rows.sh": rowsProgram, "title.txt": "one"})
	if got := keep(h, p); got != "loaded hosts" {
		t.Fatalf("events = %s", got)
	}
	first := h.Current()
	if got := findingsOf(first); got != "hosts:look medium one" {
		t.Errorf("findings = %q", got)
	}
	home := h.entries["hosts"].live.home.dir
	if seen, _ := os.ReadFile(filepath.Join(home, "look.sh.seen")); strings.TrimSpace(string(seen)) != "1" {
		t.Errorf("the environment of the program holds %q", seen)
	}
	got, err := first.Read(context.Background(), model.ReportFile{Repo: "o/r", Name: "a.rows", Content: []byte("x,passed\ny,failed\n")})
	if err != nil || len(got) != 2 || got[1].Status != model.TestFailed || got[0].Suite != "a.rows" {
		t.Errorf("results = %+v, %v", got, err)
	}
	drop(t, p.Dir, "hosts", map[string]string{"title.txt": "two"})
	if got := findingsOf(first); got != "hosts:look medium one" {
		t.Errorf("a file that was changed on the disk reached the version in force: %q", got)
	}
	if got := keep(h, p); got != "changed hosts" {
		t.Fatalf("events = %s", got)
	}
	if got := findingsOf(h.Current()); got != "hosts:look medium two" {
		t.Errorf("findings = %q", got)
	}
	if !gone(home) {
		t.Error("the copy of the old version is still there")
	}
	if fs := first.Extra.Detectors[0].Detect(Sample()); len(fs) != 1 || !strings.Contains(fs[0].Happened, "was replaced") {
		t.Errorf("a version that is gone answered %+v", fs)
	}
	home = h.entries["hosts"].live.home.dir
	if err := os.RemoveAll(filepath.Join(p.Dir, "hosts")); err != nil {
		t.Fatal(err)
	}
	if got := keep(h, p); got != "removed hosts" || !gone(home) {
		t.Errorf("events = %s", got)
	}
	work := h.work
	h.Close()
	if !gone(work) {
		t.Error("the copies outlive the host")
	}
}

func TestAProgramThatFailsSaysWhy(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir(), Programs: true}
	drop(t, p.Dir, "hosts", map[string]string{"extension.yaml": hosts, "look.sh": "#!/bin/sh\necho 'no such table' >&2\nexit 3\n", "bin/rows.sh": "#!/bin/sh\necho nothing\n"})
	keep(h, p)
	s, in := h.Current(), Sample()
	for range 3 {
		if fs := s.Extra.Detectors[0].Detect(in); len(fs) != 1 || fs[0].Severity != model.SeverityInfo || !strings.Contains(fs[0].Happened, "exit status 3") || strings.Contains(fs[0].Title+fs[0].Happened, "table") {
			t.Errorf("findings = %+v", fs)
		}
	}
	running := in
	running.Run.Status, running.Run.ID = model.StatusInProgress, 9
	s.Extra.Detectors[0].Detect(running)
	if _, err := s.Read(context.Background(), model.ReportFile{Name: "a.rows", Content: []byte("x")}); err == nil {
		t.Error("lines that are no results were read")
	}
	did := h.View().List[0].Did
	if did.Runs != 1 || did.Findings != 0 || did.Errors != 2 || did.Reports != 1 || len(did.Recent) != 2 || did.Recent[1].Error != "exit status 3: no such table" {
		t.Errorf("did = %+v", did)
	}
}

func TestProgramsNeedThePermissionOfTheOperator(t *testing.T) {
	t.Parallel()
	h, p := hostOf(t, nil), Policy{Dir: t.TempDir()}
	files := map[string]string{"extension.yaml": hosts, "look.sh": lookProgram, "bin/rows.sh": rowsProgram}
	drop(t, p.Dir, "hosts", files)
	if got := keep(h, p); !strings.Contains(got, "refused hosts: it brings programs") || h.work != "" || len(h.Current().Extra.Detectors) != 0 {
		t.Errorf("events = %s", got)
	}
	p.Programs = true
	if got := keep(h, p); got != "loaded hosts" {
		t.Errorf("events = %s", got)
	}
	p.Programs = false
	if got := keep(h, p); !strings.HasPrefix(got, "refused hosts") || len(h.Current().Extra.Detectors) != 0 {
		t.Errorf("a permission that was taken back: %s", got)
	}
	p.Programs = true
	if err := os.Chmod(filepath.Join(p.Dir, "hosts", "look.sh"), 0o777); err != nil {
		t.Fatal(err)
	}
	if got := keep(h, p); !strings.Contains(got, "every user of this machine may write to look.sh") {
		t.Errorf("events = %s", got)
	}
	if err := os.Chmod(filepath.Join(p.Dir, "hosts", "look.sh"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := keep(h, p); !strings.Contains(got, "look.sh cannot be executed; run chmod +x on it") {
		t.Errorf("events = %s", got)
	}
}

func TestOldCopiesAreSweptAndNewOnesAreNot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old, fresh, other := filepath.Join(dir, "mitoshi-extensions-1"), filepath.Join(dir, "mitoshi-extensions-2"), filepath.Join(dir, "notes")
	for _, d := range []string{old, fresh, other} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-3 * 24 * time.Hour)
	for _, d := range []string{old, other} {
		if err := os.Chtimes(d, past, past); err != nil {
			t.Fatal(err)
		}
	}
	h := New(Options{Work: dir, Now: time.Now})
	defer h.Close()
	if _, err := h.place(true); err != nil {
		t.Fatal(err)
	}
	for d, want := range map[string]bool{old: false, fresh: true, other: true} {
		if _, err := os.Stat(d); (err == nil) != want {
			t.Errorf("%s: %v", d, err)
		}
	}
}
