package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const defaultRunnerTTL = time.Minute

type runnerEntry struct {
	at      time.Time
	runners []model.RunnerInfo
	err     error
}

type runnerCache struct {
	mu      sync.Mutex
	entries map[string]runnerEntry
}

var _ model.RunnerSource = (*source)(nil)

func (s *source) runnerTTL() time.Duration {
	if p := s.c.PollInterval(); p > 0 {
		return p
	}
	return defaultRunnerTTL
}

func (s *source) listRunners(ctx context.Context, path string) ([]model.RunnerInfo, error) {
	var out []model.RunnerInfo
	err := s.c.GetPages(ctx, path+"?per_page=100", func(body []byte) error {
		var page struct {
			Runners []struct {
				ID     int64  `json:"id"`
				Name   string `json:"name"`
				Status string `json:"status"`
				Busy   bool   `json:"busy"`
				Labels []struct {
					Name string `json:"name"`
				} `json:"labels"`
			} `json:"runners"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding runners failed")
		}
		for _, r := range page.Runners {
			info := model.RunnerInfo{ID: r.ID, Name: r.Name, Online: r.Status == "online", Busy: r.Busy}
			for _, l := range r.Labels {
				info.Labels = append(info.Labels, l.Name)
			}
			out = append(out, info)
		}
		return nil
	})
	return out, err
}

func (s *source) cachedRunners(ctx context.Context, key, path string) ([]model.RunnerInfo, error) {
	s.runners.mu.Lock()
	if e, ok := s.runners.entries[key]; ok && s.now().Sub(e.at) < s.runnerTTL() {
		s.runners.mu.Unlock()
		return e.runners, e.err
	}
	s.runners.mu.Unlock()
	runners, err := s.listRunners(ctx, path)
	var rate *RateLimitError
	if errors.As(err, &rate) {
		return nil, err
	}
	s.runners.mu.Lock()
	if s.runners.entries == nil {
		s.runners.entries = map[string]runnerEntry{}
	}
	s.runners.entries[key] = runnerEntry{at: s.now(), runners: runners, err: err}
	s.runners.mu.Unlock()
	return runners, err
}

func unreadable(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Status == 403 || api.Status == 404)
}

// Runners lists the self-hosted runners of the repository and of its organization, each answer cached for the poll interval GitHub asked for.
// It fails with the repository error only when neither list could be read; a refusal (403, 404) of one of them leaves the other.
func (s *source) Runners(ctx context.Context, repo string) ([]model.RunnerInfo, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	owner, _, _ := strings.Cut(repo, "/")
	own, ownErr := s.cachedRunners(ctx, "repo:"+repo, base+"/actions/runners")
	org, orgErr := s.cachedRunners(ctx, "org:"+owner, "/orgs/"+url.PathEscape(owner)+"/actions/runners")
	if ownErr != nil && orgErr != nil {
		if unreadable(ownErr) && !unreadable(orgErr) {
			return nil, orgErr
		}
		return nil, ownErr
	}
	seen := map[int64]bool{}
	var all []model.RunnerInfo
	for _, r := range append(own, org...) {
		if !seen[r.ID] {
			seen[r.ID] = true
			all = append(all, r)
		}
	}
	return all, nil
}
