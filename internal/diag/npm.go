package diag

import (
	"regexp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	reNPMCode  = regexp.MustCompile(`^npm (?:ERR!|error) code (\w+)`)
	rePNPMCode = regexp.MustCompile(`^\s*(ERR_PNPM_\w+)\s+(.*)$`)
	reYarnErr  = regexp.MustCompile(`^error (An unexpected error occurred: .*|Couldn't find package .*|There appears to be trouble with your network connection.*)$`)
	reNPMLine  = regexp.MustCompile(`^npm (?:ERR!|error)`)
)

type npmCode struct {
	kind string
	hint string
}

var npmCodes = map[string]npmCode{
	"ERESOLVE":                           {model.FailDependency, "Peer dependencies conflict: align the versions, or pass --legacy-peer-deps only as a stopgap; read the Found and Could not resolve lines in the excerpt."},
	"ETIMEDOUT":                          {model.FailDependency, "The registry did not answer in time: rerun the job, and set a registry mirror or a retry (npm config set fetch-retries 5) if it repeats."},
	"ECONNRESET":                         {model.FailDependency, "The connection to the registry dropped: rerun the job, and set npm config fetch-retries if it repeats."},
	"ENOTFOUND":                          {model.FailDependency, "The registry host did not resolve: check the registry URL in .npmrc and the network of the machine, then run the job again."},
	"EAI_AGAIN":                          {model.FailDependency, "The machine could not look up the address of the registry for a moment (DNS): run the job again."},
	"E404":                               {model.FailDependency, "A package or version does not exist in the registry: check the name and version, and the token for a private scope."},
	"E401":                               {model.FailDependency, "The registry rejected the credentials: check the auth token secret and the .npmrc scope."},
	"E403":                               {model.FailDependency, "The registry forbids this package: check token permissions and the package scope."},
	"ETARGET":                            {model.FailDependency, "No version matches the requested range: relax the range or publish the version."},
	"EINTEGRITY":                         {model.FailDependency, "A downloaded tarball does not match the lockfile hash: regenerate the lockfile entry or clear the cache."},
	"EBADENGINE":                         {model.FailDependency, "A dependency requires another Node version: change the node-version of the job or the dependency."},
	"ELIFECYCLE":                         {model.FailUnknown, "A package script exited non-zero; the cause is in the output above this line."},
	"ENOENT":                             {model.FailBuild, "A file or directory the command needs is missing: check the working directory and that the previous step produced it."},
	"EUSAGE":                             {model.FailDependency, "npm ci needs package.json and the lockfile in sync: run npm install locally and commit the lockfile."},
	"EJSONPARSE":                         {model.FailBuild, "package.json or the lockfile is not valid JSON: fix the syntax at the reported position."},
	"ERR_PNPM_OUTDATED_LOCKFILE":         {model.FailDependency, "pnpm-lock.yaml is out of date with package.json: run pnpm install locally and commit the lockfile."},
	"ERR_PNPM_NO_MATCHING_VERSION":       {model.FailDependency, "No published version matches: check the range, or the registry for a private package."},
	"ERR_PNPM_PEER_DEP_ISSUES":           {model.FailDependency, "Peer dependencies are unmet: add them or set the peer rules in .npmrc."},
	"ERR_PNPM_FETCH_404":                 {model.FailDependency, "A tarball was not found: check the package version and the registry auth."},
	"ERR_PNPM_FETCH_401":                 {model.FailDependency, "The registry rejected the credentials: check the auth token secret."},
	"ERR_PNPM_META_FETCH_FAIL":           {model.FailDependency, "The registry metadata fetch failed: rerun the job; set a mirror if it repeats."},
	"ERR_PNPM_RECURSIVE_RUN_FIRST_FAIL":  {model.FailUnknown, "A workspace script failed; the cause is in the output above this line."},
	"ERR_PNPM_RECURSIVE_EXEC_FIRST_FAIL": {model.FailUnknown, "A workspace command failed; the cause is in the output above this line."},
	"ERR_PNPM_LOCKFILE_CONFIG_MISMATCH":  {model.FailDependency, "The lockfile was made with other settings: regenerate it with the same pnpm version."},
}

func parseNPM(seg Segment) []model.Failure {
	var out []model.Failure
	seen := map[string]bool{}
	for i, raw := range seg.Lines {
		if m := reNPMCode.FindStringSubmatch(raw); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			c, ok := npmCodes[m[1]]
			if !ok {
				c = npmCode{model.FailDependency, "npm failed with this code: read the lines around it in the excerpt and rerun `npm ci` locally."}
			}
			var block []string
			for _, l := range seg.Lines[i:min(i+maxExcerpt*2, len(seg.Lines))] {
				if !reNPMLine.MatchString(l) {
					break
				}
				block = append(block, l)
			}
			msg := m[1]
			if len(block) > 1 {
				msg = m[1] + ": " + strings.TrimSpace(reNPMLine.ReplaceAllString(block[1], ""))
			}
			out = append(out, model.Failure{
				Kind: c.kind, Tool: "npm", Title: "npm failed: " + m[1], Message: msg, Excerpt: block, LogLine: seg.First + i, Hint: c.hint,
			})
			continue
		}
		if m := rePNPMCode.FindStringSubmatch(raw); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			c, ok := npmCodes[m[1]]
			if !ok {
				c = npmCode{model.FailDependency, "pnpm failed with this code: read the message and rerun `pnpm install --frozen-lockfile` locally."}
			}
			out = append(out, model.Failure{
				Kind: c.kind, Tool: "pnpm", Title: "pnpm failed: " + m[1], Message: m[2], Excerpt: window(seg.Lines, i, i+10), LogLine: seg.First + i, Hint: c.hint,
			})
			continue
		}
		if m := reYarnErr.FindStringSubmatch(raw); m != nil && !seen["yarn"] {
			seen["yarn"] = true
			out = append(out, model.Failure{
				Kind: model.FailDependency, Tool: "yarn", Title: "yarn failed: " + shortMsg(m[1]), Message: m[1], Excerpt: window(seg.Lines, i, i+10), LogLine: seg.First + i,
				Hint: "Rerun the job for a network error; for a missing package check the name, version and registry auth.",
			})
		}
	}
	return out
}
