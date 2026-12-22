package github

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	filesPerPage       = 100
	maxPRFiles         = 300
	maxFilePatchBytes  = 100 << 10
	maxTotalPatchBytes = 1500 << 10
	filesCacheLimit    = 24
)

var _ model.PRFilesSource = (*prSource)(nil)

type wireFile struct {
	Filename         string `json:"filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Changes          int    `json:"changes"`
	Patch            string `json:"patch"`
	PreviousFilename string `json:"previous_filename"`
}

type filesCache struct {
	mu    sync.Mutex
	items map[string]model.PRFiles
	order []string
}

func (c *filesCache) get(key string) (model.PRFiles, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[key]
	return v, ok
}

func (c *filesCache) put(key string, v model.PRFiles) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]model.PRFiles{}
	}
	if _, ok := c.items[key]; !ok {
		if len(c.order) >= filesCacheLimit {
			delete(c.items, c.order[0])
			c.order = c.order[1:]
		}
		c.order = append(c.order, key)
	}
	c.items[key] = v
}

func capPatch(patch string) (string, bool) {
	if len(patch) <= maxFilePatchBytes {
		return patch, false
	}
	cut := patch[:maxFilePatchBytes]
	if i := strings.LastIndexByte(cut, '\n'); i > 0 {
		cut = cut[:i]
	}
	return cut, true
}

func (p *prSource) PullRequestFiles(ctx context.Context, repo string, number int, head string) (model.PRFiles, error) {
	if commitRef.MatchString(head) {
		if v, ok := p.files.get(repo + "\x00" + head); ok {
			return v, nil
		}
	}
	pr, err := p.readPR(ctx, repo, number)
	if err != nil {
		return model.PRFiles{}, err
	}
	key := repo + "\x00" + pr.Head.SHA
	if v, ok := p.files.get(key); ok {
		return v, nil
	}
	raw, err := p.filePages(ctx, repo, number, pr)
	if err != nil {
		return model.PRFiles{}, err
	}
	out := model.PRFiles{HeadSHA: pr.Head.SHA, Files: make([]model.PRFile, 0, len(raw)), Truncated: pr.ChangedFiles > maxPRFiles}
	total := 0
	for _, w := range raw {
		f := model.PRFile{Filename: w.Filename, Status: w.Status, Additions: w.Additions, Deletions: w.Deletions, Changes: w.Changes, PreviousFilename: w.PreviousFilename}
		patch, cut := capPatch(w.Patch)
		if total+len(patch) > maxTotalPatchBytes {
			patch, cut = "", w.Patch != ""
		}
		total += len(patch)
		f.Patch, f.PatchTruncated = patch, cut
		out.Files = append(out.Files, f)
	}
	if commitRef.MatchString(pr.Head.SHA) {
		p.files.put(key, out)
	}
	return out, nil
}

// filePages reads the pages of the files Mitoshi shows all at once and returns the files in the order of GitHub.
func (p *prSource) filePages(ctx context.Context, repo string, number int, pr wirePR) ([]wireFile, error) {
	root, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	pages := make([][]wireFile, max(1, (min(pr.ChangedFiles, maxPRFiles)+filesPerPage-1)/filesPerPage))
	var wg sync.WaitGroup
	for i := range pages {
		wg.Go(func() {
			q := url.Values{"per_page": {strconv.Itoa(filesPerPage)}, "page": {strconv.Itoa(i + 1)}, "head": {pr.Head.SHA}}
			if err := p.c.GetJSON(ctx, root+"/pulls/"+strconv.Itoa(number)+"/files?"+q.Encode(), &pages[i]); err != nil {
				stop(err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return slices.Concat(pages...), nil
}
