package github

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	contextTTL       = 90 * time.Second
	maxBodyBytes     = 16 << 10
	maxBodyHTMLBytes = 128 << 10
	maxLabels        = 20
	maxLabelBytes    = 100
)

var labelColor = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

var _ model.PRContextSource = (*prSource)(nil)

const prContextQuery = `query($o: String!, $n: String!, $num: Int!) { repository(owner: $o, name: $n) { pullRequest(number: $num) {
reviewDecision mergeable mergeStateStatus body bodyHTML createdAt additions deletions changedFiles
commits { totalCount }
labels(first: 20) { nodes { name color } }
closingIssuesReferences(first: 10) { nodes { number title state url } }
latestReviews(first: 10) { nodes { state author { login } } }
} } }`

type gqlPRContext struct {
	Repository *struct {
		PullRequest *struct {
			ReviewDecision   string     `json:"reviewDecision"`
			Mergeable        string     `json:"mergeable"`
			MergeStateStatus string     `json:"mergeStateStatus"`
			Body             string     `json:"body"`
			BodyHTML         string     `json:"bodyHTML"`
			CreatedAt        *time.Time `json:"createdAt"`
			Additions        int        `json:"additions"`
			Deletions        int        `json:"deletions"`
			ChangedFiles     int        `json:"changedFiles"`
			Commits          struct {
				TotalCount int `json:"totalCount"`
			} `json:"commits"`
			Labels struct {
				Nodes []model.PRLabel `json:"nodes"`
			} `json:"labels"`
			ClosingIssuesReferences struct {
				Nodes []model.PRIssueRef `json:"nodes"`
			} `json:"closingIssuesReferences"`
			LatestReviews struct {
				Nodes []struct {
					State  string `json:"state"`
					Author *struct {
						Login string `json:"login"`
					} `json:"author"`
				} `json:"nodes"`
			} `json:"latestReviews"`
		} `json:"pullRequest"`
	} `json:"repository"`
}

var errNoContext = errors.New("github: pull request context unavailable")

func (p *prSource) PullRequestContext(ctx context.Context, repo string, number int) (model.PRContext, error) {
	root, err := repoPath(repo)
	if err != nil {
		return model.PRContext{}, err
	}
	v, err := keep(ctx, p.c, kept[model.PRContext]{
		key: "pull-context|" + strings.ToLower(repo) + "#" + strconv.Itoa(number), repo: repo, every: contextTTL, young: true,
		slower: func(at time.Time) time.Duration { return p.holdsFor(ctx, root, number, at) },
		ask:    func(ctx context.Context) (model.PRContext, error) { return p.readContext(ctx, repo, number) },
	})
	if errors.Is(err, errNoContext) {
		return model.PRContext{Closing: []model.PRIssueRef{}, Reviews: []model.PRReview{}, Labels: []model.PRLabel{}}, nil
	}
	return v, err
}

// holdsFor returns how long a context read at the given time holds: an hour when the pull request was closed by then, as nothing it shows is expected to change until it is opened again.
func (p *prSource) holdsFor(ctx context.Context, root string, number int, at time.Time) time.Duration {
	u, err := p.c.resolve(root + "/pulls/" + strconv.Itoa(number))
	if err != nil {
		return contextTTL
	}
	var pr wirePR
	e, held := p.c.lookup(ctx, u)
	if held && json.Unmarshal(e.body, &pr) == nil && pr.State == "closed" && pr.ClosedAt != nil && at.After(*pr.ClosedAt) {
		return quietGap
	}
	return contextTTL
}

func (p *prSource) readContext(ctx context.Context, repo string, number int) (model.PRContext, error) {
	owner, name, _ := strings.Cut(repo, "/")
	if p.graphQLOff(owner) {
		return model.PRContext{}, errNoContext
	}
	var data gqlPRContext
	_, err := p.c.GraphQL(withOwner(ctx, owner), prContextQuery, map[string]any{"o": owner, "n": name, "num": number}, &data)
	if err != nil {
		var rl *RateLimitError
		if errors.As(err, &rl) || ctx.Err() != nil {
			return model.PRContext{}, err
		}
		p.graphQLFailed(owner, err)
		return model.PRContext{}, errNoContext
	}
	if data.Repository == nil || data.Repository.PullRequest == nil {
		return model.PRContext{}, &APIError{Status: 404, Message: "Not Found"}
	}
	g := data.Repository.PullRequest
	body, cut := cleanBody(g.Body)
	out := model.PRContext{
		Available: true, ReviewDecision: g.ReviewDecision, Mergeable: g.Mergeable, MergeState: g.MergeStateStatus,
		Closing: append([]model.PRIssueRef{}, g.ClosingIssuesReferences.Nodes...), Reviews: []model.PRReview{},
		Body: body, BodyTruncated: cut, BodyHTML: boundedHTML(g.BodyHTML), Labels: cleanLabels(g.Labels.Nodes), Commits: g.Commits.TotalCount,
		Additions: g.Additions, Deletions: g.Deletions, ChangedFiles: g.ChangedFiles, CreatedAt: g.CreatedAt,
	}
	for _, r := range g.LatestReviews.Nodes {
		if r.Author != nil {
			out.Reviews = append(out.Reviews, model.PRReview{Author: r.Author.Login, State: r.State})
		}
	}
	return out, nil
}

// cleanBody drops control characters other than newline and tab and cuts the text at maxBodyBytes on a rune edge.
func cleanBody(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if len(s) <= maxBodyBytes {
		return s, false
	}
	s = s[:maxBodyBytes]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s, true
}

// boundedHTML returns the body GitHub rendered, or empty when it is larger than maxBodyHTMLBytes.
func boundedHTML(s string) string {
	if len(s) > maxBodyHTMLBytes || !utf8.ValidString(s) {
		return ""
	}
	return s
}

// cleanLabels keeps at most maxLabels labels with a bounded name and a six-digit hex color, else none.
func cleanLabels(in []model.PRLabel) []model.PRLabel {
	out := make([]model.PRLabel, 0, min(len(in), maxLabels))
	for _, l := range in {
		if len(out) == maxLabels {
			break
		}
		name, _ := cleanBody(l.Name)
		name = strings.Join(strings.Fields(name), " ")
		if name == "" {
			continue
		}
		if len(name) > maxLabelBytes {
			name = strings.ToValidUTF8(name[:maxLabelBytes], "")
		}
		color := ""
		if labelColor.MatchString(l.Color) {
			color = strings.ToLower(l.Color)
		}
		out = append(out, model.PRLabel{Name: name, Color: color})
	}
	return out
}
