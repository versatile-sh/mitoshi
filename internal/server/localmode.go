package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const localUserTimeout = 5 * time.Second

func localUser(ctx context.Context, c core.RepoReader) string {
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

func isLocalRepo(repo string) bool {
	return strings.HasPrefix(strings.ToLower(repo), local.Provider+"/")
}

func providerOf(repo string, localRuns bool) string {
	if localRuns && isLocalRepo(repo) {
		return local.Provider
	}
	return "github"
}

type sourceMux struct{ local, remote model.Source }

func (m sourceMux) pick(repo string) model.Source {
	if isLocalRepo(repo) {
		return m.local
	}
	return m.remote
}

func (m sourceMux) Provider() string { return m.remote.Provider() }

func (m sourceMux) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	return m.pick(repo).ListRuns(ctx, repo, opt)
}

func (m sourceMux) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return m.pick(repo).GetRun(ctx, repo, id, attempt)
}

func (m sourceMux) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	return m.pick(run.Repo).History(ctx, run, n)
}

func (m sourceMux) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	p, ok := m.pick(repo).(live.ActivityProbe)
	if !ok {
		return false, errors.ErrUnsupported
	}
	return p.HasWorkflows(ctx, repo)
}

func (m sourceMux) PushedAt(ctx context.Context, repo string) (time.Time, error) {
	p, ok := m.pick(repo).(live.ActivityProbe)
	if !ok {
		return time.Time{}, errors.ErrUnsupported
	}
	return p.PushedAt(ctx, repo)
}

func (m sourceMux) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	c, ok := m.pick(repo).(model.RunCounter)
	if !ok {
		return model.RunCount{}, errors.ErrUnsupported
	}
	return c.CountRuns(ctx, repo, since)
}

func (m sourceMux) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	d, ok := m.pick(repo).(diagSource)
	if !ok {
		return model.JobLog{}, model.ErrLogGone
	}
	return d.JobLog(ctx, repo, jobID, completed)
}

func (m sourceMux) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	d, ok := m.pick(repo).(diagSource)
	if !ok {
		return nil, nil
	}
	return d.Annotations(ctx, repo, jobID)
}

type sampleMux struct{ local, remote model.SampleSource }

func (m sampleMux) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	if run.Provider == local.Provider || isLocalRepo(run.Repo) {
		return m.local.Samples(ctx, run)
	}
	return m.remote.Samples(ctx, run)
}

func localRepoLister(stateDir string) func(context.Context) ([]string, error) {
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

func normalizeLocalRepo(next http.Handler) http.Handler {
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

var errGitHubDisabled = errors.New("github source disabled: no token")

type disabledSource struct{}

func (disabledSource) Provider() string { return "github" }

func (disabledSource) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return nil, errGitHubDisabled
}

func (disabledSource) GetRun(context.Context, string, int64, int) (model.Run, error) {
	return model.Run{}, errGitHubDisabled
}

func (disabledSource) History(context.Context, model.Run, int) ([]model.Run, error) {
	return nil, errGitHubDisabled
}

func (disabledSource) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	return nil, errGitHubDisabled
}

func privateDir(dir string) error {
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

func publishToken(getenv func(string) string, uid int, token string) (string, func(), error) {
	dir := local.IngestTokenDir(getenv, uid)
	if err := privateDir(dir); err != nil {
		return "", func() {}, err
	}
	path := filepath.Join(dir, "ingest-token")
	_ = os.Remove(path)
	fh, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", func() {}, err
	}
	_, err = fh.WriteString(token + "\n")
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", func() {}, err
	}
	return path, func() { _ = os.Remove(path) }, nil
}
