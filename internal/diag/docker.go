package diag

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	reDockerSolve  = regexp.MustCompile(`^(?:ERROR: )?failed to solve: (.*)$`)
	reDockerStep   = regexp.MustCompile(`^#(\d+) ERROR: (.*)$`)
	reDockerProc   = regexp.MustCompile(`process "(?:/bin/sh -c )?(.*?)" did not complete successfully: exit code: (\d+)`)
	reDockerFile   = regexp.MustCompile(`^(\S*Dockerfile\S*):(\d+)\s*$`)
	reDockerDaemon = regexp.MustCompile(`^docker: (Error response from daemon: .*)$`)
)

func parseDocker(seg Segment) []model.Failure {
	var out []model.Failure
	solve := -1
	for i, raw := range seg.Lines {
		l := unprefix(raw)
		if reDockerSolve.MatchString(l) {
			solve = i
			break
		}
	}
	if solve >= 0 {
		l := unprefix(seg.Lines[solve])
		msg := reDockerSolve.FindStringSubmatch(l)[1]
		f := model.Failure{
			Kind: model.FailBuild, Tool: "docker", Title: "Docker build failed", Message: msg, LogLine: seg.First + solve,
			Hint: "Reproduce with `docker build .` using the same Dockerfile and build args; the failing instruction is the line marked >>> in the excerpt.",
		}
		if m := reDockerProc.FindStringSubmatch(msg); m != nil {
			f.Title = "Docker build failed: `" + shortMsg(m[1]) + "` exited " + m[2]
			f.Hint = "Run `" + shortMsg(m[1]) + "` inside the base image of that stage locally; exit " + m[2] + " is the command's own failure, the lines before it in the excerpt show why."
		}
		for _, l := range seg.Lines[:solve] {
			if m := reDockerFile.FindStringSubmatch(l); m != nil {
				f.File = m[1]
				f.Line, _ = strconv.Atoi(m[2])
			}
		}
		f.Excerpt = dockerExcerpt(seg.Lines, solve)
		out = append(out, f)
		return out
	}
	for i, l := range seg.Lines {
		if m := reDockerStep.FindStringSubmatch(l); m != nil {
			out = append(out, model.Failure{
				Kind: model.FailBuild, Tool: "docker", Title: "Docker build step failed", Message: m[2],
				Excerpt: dockerExcerpt(seg.Lines, i), LogLine: seg.First + i,
				Hint: "Reproduce with `docker build .`; the failing instruction is in the excerpt.",
			})
			break
		}
		if m := reDockerDaemon.FindStringSubmatch(l); m != nil {
			out = append(out, model.Failure{
				Kind: model.FailBuild, Tool: "docker", Title: "Docker daemon error", Message: m[1],
				Excerpt: window(seg.Lines, i-3, i+4), LogLine: seg.First + i,
				Hint: "Check the image name and tag, the registry login and that the daemon on the runner is running.",
			})
			break
		}
	}
	return out
}

func dockerExcerpt(lines []string, end int) []string {
	var picked []string
	for i := end; i >= 0 && len(picked) < maxExcerpt; i-- {
		l := lines[i]
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "-----") {
			continue
		}
		picked = append(picked, l)
	}
	for i, j := 0, len(picked)-1; i < j; i, j = i+1, j-1 {
		picked[i], picked[j] = picked[j], picked[i]
	}
	return picked
}
