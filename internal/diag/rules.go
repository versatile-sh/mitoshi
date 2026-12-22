package diag

import (
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type rule struct {
	re    *regexp.Regexp
	kind  string
	tool  string
	title string
	hint  string
}

var infraRules = []rule{
	{regexp.MustCompile(`(?i)The runner has received a shutdown signal`), model.FailInfra, "runner", "Runner received a shutdown signal",
		"The runner was preempted or recycled while the job ran: rerun the job; on self-hosted or spot runners check the autoscaler and the machine logs."},
	{regexp.MustCompile(`(?i)(lost communication with the server|hosted runner lost connection|runner lost connection)`), model.FailInfra, "runner", "Runner lost communication with GitHub",
		"The runner stopped answering: usually an out-of-memory kill, a full disk or a machine restart. Check memory and disk in the sampler view, then rerun."},
	{regexp.MustCompile(`(?i)(no space left on device|ENOSPC|You are running out of disk space)`), model.FailInfra, "runner", "Runner ran out of disk space",
		"Free disk before the heavy step (remove unused toolchains, run docker system prune, drop build caches) or use a larger runner; the sampler view shows disk_free by step."},
	{regexp.MustCompile(`(?i)(exit code 137|^Killed$|signal: killed|OOMKilled|out of memory|oom-kill)`), model.FailInfra, "runner", "Process killed, likely out of memory",
		"Exit 137 is SIGKILL, most often the kernel out-of-memory killer: compare the memory peak of this step in the sampler view with the runner size, lower parallelism or use a larger runner."},
	{regexp.MustCompile(`(?i)(API rate limit exceeded|secondary rate limit|You have exceeded a secondary rate limit)`), model.FailInfra, "github", "GitHub API rate limit hit",
		"Authenticate the call with the job token (GITHUB_TOKEN) instead of anonymous access, reduce parallel calls, or wait for the limit to reset."},
	{regexp.MustCompile(`(?i)toomanyrequests`), model.FailInfra, "registry", "Container registry rate limit hit",
		"Log in to the registry before pulling, or pull from a mirror; anonymous pulls share a small hourly budget."},
	{regexp.MustCompile(`(?i)(Received request to deprovision|runner has been deprovisioned)`), model.FailInfra, "runner", "Runner was deprovisioned during the job",
		"The ephemeral runner was removed while the job ran: rerun the job and check the runner autoscaler."},
	{regexp.MustCompile(`(?i)(Failed to download action|Unable to download action|Error: Unable to process file command)`), model.FailInfra, "github", "Action download failed",
		"GitHub could not fetch an action: rerun the job; if it repeats, check the action reference and the allow-list of actions."},
	{regexp.MustCompile(`(?i)(i/o timeout|connection reset by peer|TLS handshake timeout|Could not resolve host|Temporary failure in name resolution|503 Service Unavailable|502 Bad Gateway)`), model.FailDependency, "network", "Network error while fetching a dependency",
		"A download failed on the network: rerun the job, and add retries or a mirror to the step that fetches it."},
}

var permRules = []rule{
	{regexp.MustCompile(`Resource not accessible by integration`), model.FailPermission, "github", "Token lacks a permission",
		"Grant the scope this call needs under `permissions:` in the workflow or job (for example contents: write or pull-requests: write); tokens of pull requests from forks are read-only."},
	{regexp.MustCompile(`(?i)bad credentials`), model.FailPermission, "github", "Credentials rejected",
		"The token is invalid, expired or revoked: refresh the secret, and check it is not an empty value from a fork or a Dependabot run."},
	{regexp.MustCompile(`(?i)(\bHTTP/?\S* 403\b|status(?: code)?[: ]+403\b|error[: ]+403\b|403 Forbidden|403 \(Forbidden\))`), model.FailPermission, "github", "Request forbidden (403)",
		"The server refused this identity: check the token scopes, the organization SSO authorization of the token and the repository settings for Actions."},
	{regexp.MustCompile(`(?i)permission denied \(publickey\)`), model.FailPermission, "git", "SSH key rejected",
		"Add the deploy key or SSH key to the repository and load it with an ssh-agent step before the git call."},
	{regexp.MustCompile(`(?i)remote: permission to \S+ denied`), model.FailPermission, "git", "Push denied",
		"The token cannot write to that repository: grant contents: write to the job, or use a token with access to the target repository."},
	{regexp.MustCompile(`(?i)(denied: permission_denied|requested access to the resource is denied|unauthorized: authentication required|denied: installation not allowed)`), model.FailPermission, "registry", "Registry access denied",
		"Log in to the registry before the push or pull, and give the job packages: write when it pushes to GHCR."},
	{regexp.MustCompile(`(?i)Input required and not supplied`), model.FailPermission, "actions", "Required action input is empty",
		"An input came from a secret that is empty here: secrets are not passed to workflows from forks or to Dependabot runs unless defined for them."},
	{regexp.MustCompile(`(?i)refusing to allow a GitHub App to create or update workflow`), model.FailPermission, "github", "Token may not change workflow files",
		"Pushing under .github/workflows needs a token with the workflows permission; GITHUB_TOKEN cannot have it, use a GitHub App or a PAT."},
	{regexp.MustCompile(`(?i)could not read Username for 'https://github.com'`), model.FailPermission, "git", "Git has no credentials",
		"Check out with a token (actions/checkout token input) or configure a credential helper before this git call."},
}

var timeoutRule = rule{regexp.MustCompile(`(?i)exceeded the maximum execution time of \d`), model.FailTimeout, "runner", "Job exceeded its time limit",
	"Find the slowest step in the step view and fix it; raise timeout-minutes only if the work is legitimately long."}

func applyRules(seg Segment, rs []rule) []model.Failure {
	var out []model.Failure
	for _, r := range rs {
		for i, l := range seg.Lines {
			if !r.re.MatchString(l) {
				continue
			}
			out = append(out, model.Failure{
				Kind: r.kind, Tool: r.tool, Title: r.title, Message: strings.TrimSpace(unprefix(l)),
				Excerpt: window(seg.Lines, i-5, i+6), LogLine: seg.First + i, Hint: r.hint,
			})
			break
		}
	}
	return out
}

func parseInfra(seg Segment) []model.Failure { return applyRules(seg, infraRules) }

func parsePermission(seg Segment) []model.Failure { return applyRules(seg, permRules) }

func cutStep(j model.Job) int {
	for _, s := range j.Steps {
		if s.Conclusion == model.ConclusionCancelled && s.StartedAt != nil {
			return s.Number
		}
	}
	return 0
}

func fromAnnotations(in Input) []model.Failure {
	var out []model.Failure
	all := append(append(append([]rule(nil), infraRules...), permRules...), timeoutRule)
	n := 0
	for _, a := range in.Annotations {
		if a.Level != "failure" || n >= 10 {
			continue
		}
		n++
		msg := a.Message
		for _, r := range all {
			if !r.re.MatchString(msg) && !r.re.MatchString(a.Title) {
				continue
			}
			f := model.Failure{Kind: r.kind, Tool: r.tool, Title: r.title, Message: msg, Excerpt: strings.Split(msg, "\n"), Hint: r.hint}
			if r.kind == model.FailTimeout {
				f.StepNumber = cutStep(in.Job)
			}
			out = append(out, f)
			break
		}
	}
	return out
}
