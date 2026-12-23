package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	rowsKind   = "hub-runs"
	syncedKind = "hub-synced"
	rowsKept   = 30
)

func (s *standIn) modelRun(of *repo, x run, jobs bool) (model.Run, error) {
	head, err := json.Marshal(s.runDoc(of, x))
	if err != nil {
		return model.Run{}, err
	}
	var body []byte
	if jobs {
		if body, err = json.Marshal(s.jobsDoc(of, x)); err != nil {
			return model.Run{}, err
		}
	}
	return github.ConvertRun(head, body, s.now())
}

func fill(ctx context.Context, st model.Store, s *standIn, history bool) error {
	cache, ok := st.(model.Cache)
	if !ok {
		return errors.New("this store keeps no answers")
	}
	eng := engine.New(nil, nil)
	eng.Now = s.now
	eng.DefaultBranch = func(name string) string { return s.c.byName[strings.ToLower(name)].branch }
	todo := make(chan *repo)
	failed := make([]error, runtime.GOMAXPROCS(0))
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	for i := range failed {
		wg.Go(func() {
			for of := range todo {
				if failed[i] == nil {
					failed[i] = fillRepo(ctx, st, cache, eng, s, of, history)
				}
				if failed[i] != nil {
					stop()
				}
			}
		})
	}
	for _, of := range s.c.repos {
		todo <- of
	}
	close(todo)
	wg.Wait()
	return errors.Join(failed...)
}

func fillRepo(ctx context.Context, st model.Store, cache model.Cache, eng *engine.Engine, s *standIn, of *repo, history bool) error {
	known := of.known(s.now())
	rows := []model.RunSummary{}
	for i := len(known) - 1; i >= 0; i-- {
		listed := len(known)-1-i < rowsKept
		if !listed && !history {
			break
		}
		got, err := s.modelRun(of, known[i], listed)
		if err != nil {
			return err
		}
		if listed {
			rows = append(rows, eng.Summary(got))
		}
		if history {
			if err := st.PutRun(ctx, got); err != nil {
				return fmt.Errorf("%s: %w", of.full(), err)
			}
		}
	}
	if err := keep(ctx, cache, rowsKind, of.full(), rows, s.now()); err != nil {
		return err
	}
	return keep(ctx, cache, syncedKind, of.full(), s.now(), s.now())
}

func keep(ctx context.Context, cache model.Cache, kind, key string, v any, at time.Time) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return cache.PutCache(ctx, kind, key, model.CacheEntry{Body: raw, At: at})
}
