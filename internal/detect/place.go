package detect

import (
	"cmp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	wholeRun = "run"
	noAnswer = "detector"
)

// Place says where a finding is, in the names of the workflow: its job and step, its file, or its chain of jobs. It is empty for the whole run.
func Place(f model.Finding) string {
	said := f.Untrusted
	if path := said["path"]; path != "" {
		return strings.ReplaceAll(path, " > ", ", then ")
	}
	if job := cmp.Or(said["slowest_job"], said["worst_job"]); job != "" {
		return job
	}
	parts := []string{cmp.Or(said["jobs"], said["job"]), cmp.Or(said["step"], said["file"], said["subject"], said["label"])}
	if at := strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " › "); at != "" {
		return at
	}
	if f.Target == wholeRun || f.Target == noAnswer || said["detail"] != "" {
		return ""
	}
	return f.Target
}
