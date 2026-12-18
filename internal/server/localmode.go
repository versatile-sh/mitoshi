package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/local"
	"github.com/versatile-sh/versatile-actions/internal/model"
)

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
			repo := local.Provider + "/" + e.Name()
			if e.IsDir() && validRepo(repo) {
				out = append(out, repo)
			}
		}
		return out, nil
	}
}

func tokenDir(getenv func(string) string, uid int) string {
	if xdg := getenv("XDG_RUNTIME_DIR"); xdg != "" {
		return filepath.Join(xdg, "versatile-actions")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("versatile-actions-%d", uid))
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
	if fi.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func publishToken(getenv func(string) string, uid int, token string) (string, func(), error) {
	dir := tokenDir(getenv, uid)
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
