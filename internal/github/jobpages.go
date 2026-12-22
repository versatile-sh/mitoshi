package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	jobsPerPage      = 100
	fewerJobsPerPage = 30
	wholePagePause   = 1500 * time.Millisecond
)

var errFewJobs = errors.New("github: the jobs fit in one small page")

type jobsPage struct {
	Total int               `json:"total_count"`
	Jobs  []json.RawMessage `json:"jobs"`
}

type jobsAnswer struct {
	jobs []json.RawMessage
	err  error
}

func workflowKey(repo, workflow string) string { return repo + "\n" + workflow }

func jobPageCount(jobs int) int {
	return 1 + max(0, min((jobs-1)/fewerJobsPerPage, maxPages))
}

func gaveUp(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Status == http.StatusBadGateway || api.Status == http.StatusGatewayTimeout)
}

// jobs returns every job of an attempt. GitHub takes up to 0.2 s for each job of a page and gives up at 10 s, so the runs of
// a workflow that once needed small pages are read in small ones, all at once.
func (s *source) jobs(ctx context.Context, repo, workflow string, id int64, attempt int) ([]byte, error) {
	base, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	path := base + "/actions/runs/" + strconv.FormatInt(id, 10) + "/attempts/" + strconv.Itoa(attempt) + "/jobs?per_page="
	key := workflowKey(repo, workflow)
	var all []json.RawMessage
	if pages := s.knownPages(key); pages > 1 {
		if all, err = s.smallJobPages(ctx, path, pages); err == nil {
			s.pages.Store(key, max(2, jobPageCount(len(all))))
		}
	} else {
		all, err = s.eitherJobPages(ctx, key, path)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Jobs []json.RawMessage `json:"jobs"`
	}{all})
}

func (s *source) knownPages(key string) int {
	pages, _ := s.pages.Load(key)
	n, _ := pages.(int)
	return n
}

func askJobs(read func() ([]json.RawMessage, error)) <-chan jobsAnswer {
	out := make(chan jobsAnswer, 1)
	go func() {
		jobs, err := read()
		out <- jobsAnswer{jobs, err}
	}()
	return out
}

// eitherJobPages asks for whole pages and, once GitHub is slow to answer or gives up, for small ones too; the first complete list
// wins. What it learns about the workflow, how many small pages its jobs fill, spares the next run the wait or the extra question.
func (s *source) eitherJobPages(ctx context.Context, key, path string) ([]json.RawMessage, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var refused error
	var slow <-chan time.Time
	if s.knownPages(key) == 0 {
		slow = time.After(wholePagePause)
	}
	whole := askJobs(func() ([]json.RawMessage, error) { return s.jobPages(ctx, path+strconv.Itoa(jobsPerPage)) })
	select {
	case got := <-whole:
		if !gaveUp(got.err) {
			return got.jobs, got.err
		}
		whole, refused = nil, got.err
	case <-slow:
	}
	small := askJobs(func() ([]json.RawMessage, error) { return s.countedJobPages(ctx, path) })
	for {
		select {
		case got := <-whole:
			if small == nil || !gaveUp(got.err) {
				return got.jobs, got.err
			}
			whole, refused = nil, got.err
		case got := <-small:
			switch {
			case got.err == nil:
				s.pages.Store(key, jobPageCount(len(got.jobs)))
				return got.jobs, nil
			case errors.Is(got.err, errFewJobs):
				s.pages.Store(key, 1)
				got.err = refused
			}
			if whole == nil {
				return nil, got.err
			}
			small = nil
		}
	}
}

func (s *source) jobPages(ctx context.Context, path string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	err := s.c.GetPages(ctx, path, func(body []byte) error {
		var page jobsPage
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding jobs failed")
		}
		all = append(all, page.Jobs...)
		return nil
	})
	return all, err
}

func (s *source) countedJobPages(ctx context.Context, path string) ([]json.RawMessage, error) {
	var count jobsPage
	if err := s.c.GetJSON(ctx, path+"1", &count); err != nil {
		return nil, err
	}
	if count.Total <= fewerJobsPerPage {
		return nil, errFewJobs
	}
	return s.smallJobPages(ctx, path, jobPageCount(count.Total))
}

// smallJobPages reads the jobs in small pages, all at once: as many pages as guessed, then the ones the first says are left.
func (s *source) smallJobPages(ctx context.Context, path string, guess int) ([]json.RawMessage, error) {
	path += strconv.Itoa(fewerJobsPerPage)
	pages, err := s.askJobPages(ctx, path, 0, guess)
	if err != nil {
		return nil, err
	}
	if n := jobPageCount(pages[0].Total); n > guess {
		more, err := s.askJobPages(ctx, path, guess, n)
		if err != nil {
			return nil, err
		}
		pages = append(pages, more...)
	}
	var all []json.RawMessage
	for _, p := range pages {
		all = append(all, p.Jobs...)
	}
	return all, nil
}

func (s *source) askJobPages(ctx context.Context, path string, from, to int) ([]jobsPage, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	pages := make([]jobsPage, to-from)
	var wg sync.WaitGroup
	for i := range pages {
		wg.Go(func() {
			ask := path
			if n := from + i; n > 0 {
				ask += "&page=" + strconv.Itoa(n+1)
			}
			if err := s.c.GetJSON(ctx, ask, &pages[i]); err != nil {
				stop(err)
			}
		})
	}
	wg.Wait()
	return pages, context.Cause(ctx)
}
