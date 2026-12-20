package github

import (
	"context"
	"net/url"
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
	pr, err := p.pullRequest(ctx, repo, number)
	if err != nil {
		return model.PRFiles{}, err
	}
	key := repo + "\x00" + pr.HeadSHA
	if v, ok := p.files.get(key); ok {
		return v, nil
	}
	root, err := repoPath(repo)
	if err != nil {
		return model.PRFiles{}, err
	}
	out := model.PRFiles{HeadSHA: pr.HeadSHA, Files: []model.PRFile{}}
	total := 0
	for page := 1; page <= maxPRFiles/filesPerPage+1 && !out.Truncated; page++ {
		q := url.Values{"per_page": {strconv.Itoa(filesPerPage)}, "page": {strconv.Itoa(page)}, "head": {pr.HeadSHA}}
		var raw []wireFile
		if err := p.c.GetJSON(ctx, root+"/pulls/"+strconv.Itoa(number)+"/files?"+q.Encode(), &raw); err != nil {
			return model.PRFiles{}, err
		}
		for _, w := range raw {
			if len(out.Files) >= maxPRFiles {
				out.Truncated = true
				break
			}
			f := model.PRFile{Filename: w.Filename, Status: w.Status, Additions: w.Additions, Deletions: w.Deletions, Changes: w.Changes, PreviousFilename: w.PreviousFilename}
			patch, cut := capPatch(w.Patch)
			if total+len(patch) > maxTotalPatchBytes {
				patch, cut = "", w.Patch != ""
			}
			total += len(patch)
			f.Patch, f.PatchTruncated = patch, cut
			out.Files = append(out.Files, f)
		}
		if len(raw) < filesPerPage {
			break
		}
	}
	if commitRef.MatchString(pr.HeadSHA) {
		p.files.put(key, out)
	}
	return out, nil
}
