package github

import (
	"context"
	"sync"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const workflowTextCacheLimit = 32

var _ model.WorkflowTextSource = (*source)(nil)

type textCache struct {
	mu    sync.Mutex
	items map[string]string
	order []string
}

func (c *textCache) get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	return v, ok
}

func (c *textCache) put(key, v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]string{}
	}
	if _, ok := c.items[key]; !ok {
		if len(c.order) >= workflowTextCacheLimit {
			delete(c.items, c.order[0])
			c.order = c.order[1:]
		}
		c.order = append(c.order, key)
	}
	c.items[key] = v
}

func (s *source) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	key := run.Repo + "\x00" + run.WorkflowPath + "\x00" + run.SHA
	if v, ok := s.txt.get(key); ok {
		return v, nil
	}
	v, err := s.fetchRaw(ctx, run)
	if err != nil {
		return "", err
	}
	s.txt.put(key, v)
	return v, nil
}
