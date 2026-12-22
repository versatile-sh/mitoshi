package sources

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const localUserTimeout = 5 * time.Second

// LocalUser returns the login the token resolves to, or "" when it cannot be read.
func LocalUser(ctx context.Context, c core.RepoReader) string {
	ctx, cancel := context.WithTimeout(ctx, localUserTimeout)
	defer cancel()
	var u struct {
		Login string `json:"login"`
	}
	if err := c.GetJSON(ctx, "/user", &u); err != nil || len(u.Login) > 100 {
		return ""
	}
	return u.Login
}

// IsLocalRepo reports whether repo belongs to the local provider.
func IsLocalRepo(repo string) bool {
	return strings.HasPrefix(strings.ToLower(repo), local.Provider+"/")
}

// ProviderOf returns the provider of repo: local only when local runs are on and repo is local.
func ProviderOf(repo string, localRuns bool) string {
	if localRuns && IsLocalRepo(repo) {
		return local.Provider
	}
	return "github"
}

// Mux routes each repository to the local or the remote source.
type Mux struct{ Local, Remote model.Source }

// Pick returns the source that serves repo.
func (m Mux) Pick(repo string) model.Source {
	if IsLocalRepo(repo) {
		return m.Local
	}
	return m.Remote
}

// Provider reports the remote provider.
func (m Mux) Provider() string { return m.Remote.Provider() }

// ListRuns lists runs from the source that serves repo.
func (m Mux) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	return m.Pick(repo).ListRuns(ctx, repo, opt)
}

// GetRun fetches a run from the source that serves its repo.
func (m Mux) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return m.Pick(repo).GetRun(ctx, repo, id, attempt)
}

// History returns the earlier runs of a run from the source that serves its repo.
func (m Mux) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	return m.Pick(run.Repo).History(ctx, run, n)
}

// HasWorkflows reports whether repo defines workflows, or errors.ErrUnsupported without a probe.
func (m Mux) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	p, ok := m.Pick(repo).(live.ActivityProbe)
	if !ok {
		return false, errors.ErrUnsupported
	}
	return p.HasWorkflows(ctx, repo)
}

// PushedAt returns the last push time of repo, or errors.ErrUnsupported without a probe.
func (m Mux) PushedAt(ctx context.Context, repo string) (time.Time, error) {
	p, ok := m.Pick(repo).(live.ActivityProbe)
	if !ok {
		return time.Time{}, errors.ErrUnsupported
	}
	return p.PushedAt(ctx, repo)
}

// CountRuns counts the runs of repo since a time, or errors.ErrUnsupported without a counter.
func (m Mux) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	c, ok := m.Pick(repo).(model.RunCounter)
	if !ok {
		return model.RunCount{}, errors.ErrUnsupported
	}
	return c.CountRuns(ctx, repo, since)
}

// Runners lists the runners of repo, or errors.ErrUnsupported when its source cannot.
func (m Mux) Runners(ctx context.Context, repo string) ([]model.RunnerInfo, error) {
	r, ok := m.Pick(repo).(model.RunnerSource)
	if !ok {
		return nil, errors.ErrUnsupported
	}
	return r.Runners(ctx, repo)
}

// RepoWorkflows lists the workflows of repo, or errors.ErrUnsupported when its source cannot.
func (m Mux) RepoWorkflows(ctx context.Context, repo string) ([]model.RepoWorkflow, error) {
	w, ok := m.Pick(repo).(model.RepoWorkflowSource)
	if !ok {
		return nil, errors.ErrUnsupported
	}
	return w.RepoWorkflows(ctx, repo)
}

// JobLog returns a job log, or model.ErrLogGone when the source keeps none.
func (m Mux) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	d, ok := m.Pick(repo).(DiagSource)
	if !ok {
		return model.JobLog{}, model.ErrLogGone
	}
	return d.JobLog(ctx, repo, jobID, completed)
}

// Annotations returns the annotations of a job, none when the source keeps none.
func (m Mux) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	d, ok := m.Pick(repo).(DiagSource)
	if !ok {
		return nil, nil
	}
	return d.Annotations(ctx, repo, jobID)
}

// SampleMux routes the samples of each run to the local or the remote sample source.
type SampleMux struct{ Local, Remote model.SampleSource }

// Samples reads the samples of a run from the source that owns its provider or repo.
func (m SampleMux) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	if run.Provider == local.Provider || IsLocalRepo(run.Repo) {
		return m.Local.Samples(ctx, run)
	}
	return m.Remote.Samples(ctx, run)
}

// LocalRepoLister lists the valid local repositories found under the state directory.
func LocalRepoLister(stateDir string) func(context.Context) ([]string, error) {
	return func(context.Context) ([]string, error) {
		entries, err := os.ReadDir(filepath.Join(stateDir, local.Provider))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var out []string
		for _, e := range entries {
			repo := local.NormalizeRepo(local.Provider + "/" + e.Name())
			if e.IsDir() && httpx.ValidRepo(repo) {
				out = append(out, repo)
			}
		}
		return out, nil
	}
}

// NormalizeLocalRepo rewrites the repo query parameter to its canonical local spelling.
func NormalizeLocalRepo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if repo := q.Get("repo"); repo != "" {
			if n := local.NormalizeRepo(repo); n != repo {
				q.Set("repo", n)
				r.URL.RawQuery = q.Encode()
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ErrGitHubDisabled is returned by DisabledSource for every read.
var ErrGitHubDisabled = errors.New("github source disabled: no token")

// DisabledSource is the GitHub source used when no token is configured; every read fails.
type DisabledSource struct{}

// Provider reports the github provider.
func (DisabledSource) Provider() string { return "github" }

// ListRuns fails with ErrGitHubDisabled.
func (DisabledSource) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return nil, ErrGitHubDisabled
}

// GetRun fails with ErrGitHubDisabled.
func (DisabledSource) GetRun(context.Context, string, int64, int) (model.Run, error) {
	return model.Run{}, ErrGitHubDisabled
}

// History fails with ErrGitHubDisabled.
func (DisabledSource) History(context.Context, model.Run, int) ([]model.Run, error) {
	return nil, ErrGitHubDisabled
}

// Samples fails with ErrGitHubDisabled.
func (DisabledSource) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	return nil, ErrGitHubDisabled
}

// PrivateDir creates dir with mode 0700 and refuses one the current user does not own.
func PrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if !ownedByCurrentUser(fi) {
		return fmt.Errorf("%s is not owned by the current user", dir)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// TokenFile is the private file where a local server leaves its ingest token for the other commands of the same person.
type TokenFile struct {
	Path  string
	mu    sync.Mutex
	token string
}

// NewTokenFile returns the token file of the local server on this port.
func NewTokenFile(getenv func(string) string, uid int, port string) *TokenFile {
	return &TokenFile{Path: local.IngestTokenPath(getenv, uid, port)}
}

// Publish writes the token to the file, in a directory that only its owner can read.
func (f *TokenFile) Publish(token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := PrivateDir(filepath.Dir(f.Path)); err != nil {
		return err
	}
	_ = os.Remove(f.Path)
	fh, err := os.OpenFile(f.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = fh.WriteString(token + "\n")
	if err = errors.Join(err, fh.Close()); err != nil {
		_ = os.Remove(f.Path)
		return err
	}
	f.token = token
	return nil
}

// Remove deletes the file, unless a server that started since then has written its own token to it.
func (f *TokenFile) Remove() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if raw, err := os.ReadFile(f.Path); err == nil && f.token != "" && strings.TrimSpace(string(raw)) == f.token {
		_ = os.Remove(f.Path)
	}
}
