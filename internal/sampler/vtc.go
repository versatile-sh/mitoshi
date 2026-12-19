package sampler

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/vtcrun"
)

const (
	maxVTCRecords    = 16
	maxVTCTotalBytes = 32 << 20
)

var vtcRunName = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[a-z0-9][a-z0-9-]*$`)

func (c config) startFile(getenv func(string) string) string {
	return filepath.Join(tempDir(getenv), "mitoshi-sampler.started")
}

func writeStart(path string, at time.Time) {
	_ = os.WriteFile(path, []byte(at.UTC().Format(time.RFC3339Nano)), 0o600)
}

func readStart(path string) (time.Time, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(b)))
	return t, err == nil
}

// collectVTCRecords copies the vtc run records written since start (`.vtc/runs/<id>/run.json` under workspace) into <dest>/<id>/run.json and returns how many.
// It takes regular files only, at most 16 records of at most vtcrun.MaxRecordBytes and 32 MiB in all, and never fails the job.
func collectVTCRecords(workspace, dest string, start time.Time) int {
	if workspace == "" {
		return 0
	}
	root := filepath.Join(workspace, ".vtc", "runs")
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	copied, total := 0, int64(0)
	for i := len(entries) - 1; i >= 0 && copied < maxVTCRecords; i-- {
		e := entries[i]
		if !e.IsDir() || !vtcRunName.MatchString(e.Name()) {
			continue
		}
		src := filepath.Join(root, e.Name(), vtcrun.File)
		info, err := os.Lstat(src)
		if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(start) || info.Size() > vtcrun.MaxRecordBytes || total+info.Size() > maxVTCTotalBytes {
			continue
		}
		if copyRecord(src, filepath.Join(dest, e.Name())) == nil {
			copied++
			total += info.Size()
		}
	}
	return copied
}

func copyRecord(src, dir string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Join(dir, vtcrun.File), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, vtcrun.MaxRecordBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
