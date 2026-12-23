package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const listedMerges = 76

func (w *world) PullRequests(_ context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	page, err := w.PullRequestsPage(context.Background(), repo, state, limit, "")
	return page.PRs, err
}

func (w *world) PullRequestsPage(_ context.Context, repo, state string, limit int, _ string) (model.PRPage, error) {
	r := w.repo(repo)
	if r == nil {
		return model.PRPage{}, errUnknown
	}
	out := model.PRPage{PRs: []model.PRSummary{}}
	for _, p := range r.pulls() {
		open := p.state == model.PRStateOpen
		if state == "open" && !open || state == "closed" && open {
			continue
		}
		if len(out.PRs) == limit {
			out.HasMore, out.Next = true, "more"
			break
		}
		s, _ := w.pull(r, p)
		out.PRs = append(out.PRs, w.listed(s, p))
	}
	return out, nil
}

func (w *world) PullRequest(_ context.Context, repo string, number int) (model.PRSummary, error) {
	s, _, err := w.PullRequestDetail(context.Background(), repo, number)
	return s, err
}

func (w *world) PullRequestDetail(_ context.Context, repo string, number int) (model.PRSummary, []model.Check, error) {
	r := w.repo(repo)
	if r == nil {
		return model.PRSummary{}, nil, errUnknown
	}
	for _, p := range r.pulls() {
		if p.number == number {
			s, checks := w.pull(r, p)
			return s, checks, nil
		}
	}
	return model.PRSummary{}, nil, errUnknown
}

func (w *world) Checks(_ context.Context, repo, sha, _ string) ([]model.Check, error) {
	return w.checksOf(repo, sha), nil
}

func (w *world) OpenPRCount(_ context.Context, repo string) (int, error) {
	c, err := w.PRCounts(context.Background(), repo)
	return c.Open, err
}

func (w *world) PRCounts(_ context.Context, repo string) (model.PRCounts, error) {
	r := w.repo(repo)
	if r == nil {
		return model.PRCounts{}, errUnknown
	}
	c := model.PRCounts{}
	for _, p := range r.pulls() {
		c.All++
		if p.state == model.PRStateOpen {
			c.Open++
		} else {
			c.Closed++
		}
	}
	return c, nil
}

func (w *world) DefaultBranch(context.Context, string) (string, error) { return "main", nil }

func (r *simRepo) pulls() []prSpec {
	out := slices.Clone(r.spec.prs)
	for _, m := range r.spec.merges {
		if m.merged > listedMerges {
			continue
		}
		out = append(out, prSpec{
			number: m.number, title: m.title, author: m.author, branch: m.branch, state: model.PRStateMerged, review: "APPROVED", merge: "UNKNOWN",
			opened: m.merged + 20, updated: m.merged, pushes: m.pushes, sha: shaOf(r.full, m.branch, "0"),
		})
	}
	for _, c := range r.spec.closed {
		c.state = model.PRStateClosed
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b prSpec) int {
		switch {
		case a.updated < b.updated:
			return -1
		case a.updated > b.updated:
			return 1
		}
		return 0
	})
	return out
}

func (w *world) pull(r *simRepo, p prSpec) (model.PRSummary, []model.Check) {
	sha := r.headOf(p)
	checks := w.checksOf(r.full, sha)
	s := model.PRSummary{
		Repo: r.full, Number: p.number, Title: p.title, Author: p.author, Branch: p.branch, Base: "main", State: p.state, Draft: p.draft,
		URL: fmt.Sprintf("https://github.com/%s/pull/%d", r.full, p.number), UpdatedAt: ago(p.updated), HeadSHA: sha, Checks: model.Rollup(checks),
	}
	return s, checks
}

func (w *world) listed(s model.PRSummary, p prSpec) model.PRSummary {
	opened := ago(p.opened)
	s.CreatedAt, s.ReviewDecision, s.Mergeable = &opened, p.review, "MERGEABLE"
	if c, ok := w.contexts[p.number]; ok {
		s.CreatedAt, s.ReviewDecision, s.Mergeable = c.CreatedAt, c.ReviewDecision, c.Mergeable
	}
	if s.ReviewDecision == "" {
		s.ReviewDecision = "NONE"
	}
	return s
}

func (w *world) checksOf(repo, sha string) []model.Check {
	out := []model.Check{}
	if slices.ContainsFunc(w.repo(repo).spec.prs, func(p prSpec) bool { return p.stuck == sha }) {
		out = append(out, model.Check{ID: 70101, Name: "license/cla", App: "CLA assistant", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, DurationS: 1, URL: "https://github.com/" + repo + "/runs/70101"})
	}
	for _, s := range w.repo(repo).runs {
		if s.run.SHA != sha {
			continue
		}
		for _, j := range s.run.Jobs {
			c := model.Check{
				ID: j.ID, Name: j.Name, App: "GitHub Actions", Status: j.Status, Conclusion: j.Conclusion, StartedAt: j.StartedAt, CompletedAt: j.CompletedAt,
				URL: j.URL, RunID: s.run.ID, JobID: j.ID, Required: !strings.HasPrefix(j.Name, "bundle") && !strings.Contains(j.Name, "preview"),
			}
			if j.StartedAt != nil && j.CompletedAt != nil {
				c.DurationS = j.CompletedAt.Sub(*j.StartedAt).Seconds()
			}
			if j.Conclusion == model.ConclusionFailure {
				c.AnnotationsCount = 1
			}
			out = append(out, c)
		}
	}
	return out
}

func (w *world) PullRequestContext(_ context.Context, repo string, number int) (model.PRContext, error) {
	r := w.repo(repo)
	if r == nil {
		return model.PRContext{}, errUnknown
	}
	for _, p := range r.pulls() {
		if p.number != number {
			continue
		}
		opened := ago(p.opened)
		files := patchesOf(r, p)
		out := model.PRContext{
			Available: true, ReviewDecision: p.review, Mergeable: "MERGEABLE", MergeState: p.merge, Closing: []model.PRIssueRef{}, Reviews: []model.PRReview{},
			Body: bodyOf(p), Labels: []model.PRLabel{}, Commits: p.pushes, ChangedFiles: len(files), CreatedAt: &opened,
		}
		for _, f := range files {
			out.Additions += f.Additions
			out.Deletions += f.Deletions
		}
		for _, who := range p.approved {
			out.Reviews = append(out.Reviews, model.PRReview{Author: who, State: "APPROVED"})
		}
		if p.review == "CHANGES_REQUESTED" && len(p.reviewers) > 0 {
			out.Reviews = append(out.Reviews, model.PRReview{Author: p.reviewers[0], State: "CHANGES_REQUESTED"})
		}
		for _, l := range p.labels {
			out.Labels = append(out.Labels, model.PRLabel{Name: l, Color: "0366d6"})
		}
		return out, nil
	}
	return model.PRContext{}, errUnknown
}

func (w *world) PullRequestFiles(_ context.Context, repo string, number int, _ string) (model.PRFiles, error) {
	r := w.repo(repo)
	if r == nil {
		return model.PRFiles{}, errUnknown
	}
	for _, p := range r.pulls() {
		if p.number == number {
			return model.PRFiles{HeadSHA: r.headOf(p), Files: patchesOf(r, p)}, nil
		}
	}
	return model.PRFiles{}, errUnknown
}

func (w *world) PullRequestBranch(_ context.Context, repo string, number int) (model.PRBranch, error) {
	r := w.repo(repo)
	if r == nil {
		return model.PRBranch{}, errUnknown
	}
	for _, p := range r.pulls() {
		if p.number != number {
			continue
		}
		out := model.PRBranch{Name: p.branch, HeadSHA: r.headOf(p), Subjects: map[string]string{}}
		for i := range p.pushes {
			out.Subjects[r.pushed(p, i)] = subjectOf(p, i)
		}
		for _, s := range r.runs {
			if s.run.Branch == p.branch {
				out.Runs = append(out.Runs, s.run)
			}
		}
		for _, b := range p.beside {
			out.Runs = append(out.Runs, b.run(out.Runs[0]))
		}
		slices.SortStableFunc(out.Runs, func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
		return out, nil
	}
	return model.PRBranch{}, errUnknown
}

func (b besideRun) run(of model.Run) model.Run {
	at := of.CreatedAt.Add(-time.Duration(b.earlier) * time.Second)
	end := at.Add(time.Duration(b.lasted) * time.Second)
	of.ID, of.Number, of.Attempt, of.Workflow, of.WorkflowPath = b.id, b.number, 1, b.workflow, ".github/workflows/"+b.workflow+".yml"
	of.URL = fmt.Sprintf("https://github.com/%s/actions/runs/%d", of.Repo, b.id)
	of.Status, of.Conclusion, of.CreatedAt, of.StartedAt, of.UpdatedAt, of.CompletedAt = model.StatusCompleted, b.conclusion, at, &at, end, &end
	of.Jobs = []model.Job{{ID: b.id * 100, Name: b.workflow, Status: model.StatusCompleted, Conclusion: b.conclusion, CreatedAt: at, StartedAt: &at, CompletedAt: &end}}
	return of
}

var laterPushes = []string{"Fix what the review found", "Add a test for the empty case", "Name it as the rest of the code does", "Say why in the message"}

func subjectOf(p prSpec, before int) string {
	switch {
	case before < len(p.subjects):
		return p.subjects[before]
	case before == p.pushes-1:
		return p.title
	}
	return laterPushes[(p.number+before)%len(laterPushes)]
}

func (w *world) CommitRuns(_ context.Context, repo, sha string) ([]model.Run, error) {
	r := w.repo(repo)
	if r == nil {
		return nil, errUnknown
	}
	var out []model.Run
	for _, s := range r.runs {
		if s.run.SHA == sha {
			out = append(out, s.run)
		}
	}
	return out, nil
}

func bodyOf(p prSpec) string {
	if p.body != "" {
		return p.body
	}
	if strings.HasPrefix(p.author, "dependabot") {
		return p.title + ".\n\nThe release notes list bug fixes and no breaking change."
	}
	return "## Why\n\n" + p.title + ".\n\n## How it was checked\n\n- [x] Tests of the changed files\n- [ ] Read by a second person"
}

type patch struct {
	file  string
	text  string
	added bool
}

var goPatches = []patch{
	{file: "internal/config/config.go", text: "@@ -31,7 +31,10 @@ func Load(path string) (Config, error) {\n \tdefer f.Close()\n-\tdata, err := io.ReadAll(f)\n+\tdata, err := io.ReadAll(io.LimitReader(f, maxSize+1))\n \tif err != nil {\n \t\treturn Config{}, err\n \t}\n+\tif len(data) > maxSize {\n+\t\treturn Config{}, errTooLarge\n+\t}\n \treturn parse(data)"},
	{file: "internal/store/store.go", text: "@@ -88,6 +88,9 @@ func (s *Store) Close() error {\n \ts.mu.Lock()\n \tdefer s.mu.Unlock()\n+\tif s.closed {\n+\t\treturn nil\n+\t}\n \ts.closed = true\n \treturn s.db.Close()"},
	{file: "internal/server/routes.go", text: "@@ -14,5 +14,6 @@ func routes(mux *http.ServeMux) {\n \tmux.HandleFunc(\"GET /healthz\", healthy)\n-\tmux.HandleFunc(\"GET /list\", list)\n+\tmux.HandleFunc(\"GET /v1/list\", list)\n+\tmux.HandleFunc(\"GET /v1/list/{id}\", one)\n }"},
	{file: "internal/server/routes_test.go", text: "@@ -40,3 +40,12 @@ func TestList(t *testing.T) {\n+func TestOneIsNotFound(t *testing.T) {\n+\trec := get(t, \"/v1/list/none\")\n+\tif rec.Code != http.StatusNotFound {\n+\t\tt.Fatalf(\"code = %d\", rec.Code)\n+\t}\n+}\n+"},
}

var webPatches = []patch{
	{file: "src/list/List.tsx", text: "@@ -12,7 +12,9 @@ export const List = ({ rows }: Props) => {\n-  const shown = rows.slice(0, 20)\n+  const [open, setOpen] = useState(false)\n+  const shown = open ? rows : rows.slice(0, 20)\n   return (\n     <ul>\n       {shown.map((r) => (\n         <Row key={r.id} row={r} />\n       ))}"},
	{file: "src/list/List.test.tsx", text: "@@ -20,3 +20,9 @@ describe('List', () => {\n+  it('shows twenty rows before it is opened', () => {\n+    render(<List rows={many(40)} />)\n+    expect(screen.getAllByRole('listitem')).toHaveLength(20)\n+  })\n+"},
	{file: "src/form/validate.ts", text: "@@ -5,6 +5,8 @@ export const validate = (v: Values) => {\n   const errors: Errors = {}\n-  if (!v.name) errors.name = 'required'\n+  if (!v.name.trim()) errors.name = 'required'\n+  if (v.name.length > 80) errors.name = 'too long'\n   return errors\n }"},
	{file: "package.json", text: "@@ -18,5 +18,5 @@\n   \"scripts\": {\n     \"build\": \"vite build\",\n-    \"test\": \"vitest\"\n+    \"test\": \"vitest run\"\n   },"},
}

func patchesOf(r *simRepo, p prSpec) []model.PRFile {
	pool := webPatches
	switch r.spec.name {
	case "vtc", "vxc", "shinsoku", "orders-api", "mitoshi":
		pool = goPatches
	}
	rng := rngOf(r.full, "files", p.branch)
	n := 1 + rng.IntN(len(pool))
	order := rng.Perm(len(pool))[:n]
	if p.patches != nil {
		pool, order = p.patches, rng.Perm(len(p.patches))
	}
	out := make([]model.PRFile, 0, len(order))
	for _, i := range order {
		f := model.PRFile{Filename: pool[i].file, Status: "modified", Patch: pool[i].text}
		if pool[i].added {
			f.Status = "added"
		}
		for _, line := range strings.Split(pool[i].text, "\n") {
			switch {
			case strings.HasPrefix(line, "+"):
				f.Additions++
			case strings.HasPrefix(line, "-"):
				f.Deletions++
			}
		}
		f.Changes = f.Additions + f.Deletions
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b model.PRFile) int { return strings.Compare(a.Filename, b.Filename) })
	return out
}
