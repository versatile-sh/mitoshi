package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	stamp    = "2006-01-02T15:04:05.0000000Z"
	maxLines = 60
)

func body(repo string, run model.Run, j model.Job, step model.Step) []string {
	if said, ok := vtcSays(j, step); ok && repo == owner+rootRepo {
		return said
	}
	name := strings.TrimPrefix(step.Name, "Run ")
	short := strings.TrimPrefix(repo, owner)
	seconds := 0.0
	if step.StartedAt != nil && step.CompletedAt != nil {
		seconds = step.CompletedAt.Sub(*step.StartedAt).Seconds()
	}
	switch {
	case step.Name == "Set up job":
		return []string{"Current runner version: '2.335.1'", "Runner Image Provisioner", "Prepare all required actions", "Getting action download info", "Complete job name: " + run.Workflow}
	case strings.HasPrefix(name, "actions/checkout"):
		return []string{"Syncing repository: " + repo, "Fetching the repository", "HEAD is now at " + run.SHA[:7] + " " + run.Title}
	case strings.HasPrefix(name, "actions/setup-node"):
		return []string{"Attempting to resolve LTS alias from manifest...", "Found in cache @ /opt/hostedtoolcache/node/24.12.0/x64", "node: v24.12.0"}
	case strings.HasPrefix(name, "actions/setup-go"):
		return []string{"Setup go version spec 1.27.5", "Found in cache @ /opt/hostedtoolcache/go/1.27.5/x64", "Cache restored successfully"}
	case name == "npm ci":
		return []string{"npm warn deprecated glob@8.1.0: Glob versions prior to v9 are no longer supported", fmt.Sprintf("added %d packages, and audited %d packages in %.0fs", 700+int(seconds)*9, 701+int(seconds)*9, seconds), "found 0 vulnerabilities"}
	case strings.HasPrefix(name, "go test"):
		return []string{
			fmt.Sprintf("ok  \tgithub.com/%s/internal/config\t0.%03ds", repo, 100+int(seconds)%800),
			fmt.Sprintf("ok  \tgithub.com/%s/internal/store\t%.3fs", repo, 1.2+seconds/90),
			fmt.Sprintf("ok  \tgithub.com/%s/internal/server\t%.3fs", repo, 3.4+seconds/40),
			fmt.Sprintf("ok  \tgithub.com/%s/cmd/%s\t0.412s", repo, short),
		}
	case strings.HasPrefix(name, "go build"):
		return []string{"go: downloading golang.org/x/sync v0.20.0", fmt.Sprintf("built in %.1fs", seconds)}
	case strings.Contains(name, "playwright install"):
		return []string{"Downloading Chromium 147.0.7709.4", "Chromium 147.0.7709.4 downloaded to /home/runner/.cache/ms-playwright/chromium-1217"}
	case strings.Contains(name, "lint"), strings.HasPrefix(name, "go vet"), strings.Contains(name, "tsc"):
		return []string{"0 problems"}
	case strings.HasPrefix(name, "docker"):
		return []string{"#1 [internal] load build definition from Dockerfile", "#5 [build 2/6] COPY go.mod go.sum ./", "#11 exporting layers done"}
	case strings.Contains(name, "deploy"):
		return []string{"Uploading 214 files", "warning: 3 files are larger than 500 kB", "The preview is ready"}
	case strings.Contains(name, "xcodebuild"):
		return []string{"warning: 'keyWindow' was deprecated in iOS 13.0", "** TEST SUCCEEDED **"}
	case strings.Contains(name, "gradlew"):
		return []string{"> Task :app:compileReleaseKotlin", "> Task :app:lintVitalRelease", fmt.Sprintf("BUILD SUCCESSFUL in %.0fs", seconds)}
	case strings.Contains(name, "test"):
		return []string{"PASS src/lib/format.test.ts", "PASS src/list/List.test.tsx", "PASS src/form/Form.test.tsx", fmt.Sprintf("Time:        %.1f s", seconds)}
	case strings.Contains(name, "build"):
		return []string{"Creating an optimized production build", "warning: the search page is 212 kB, over the 200 kB budget", fmt.Sprintf("Compiled in %.1fs", seconds)}
	}
	return []string{fmt.Sprintf("done in %.1fs", seconds)}
}

func logOf(repo string, run model.Run, j model.Job, cause *causeSpec) string {
	if j.StartedAt == nil {
		return ""
	}
	var b strings.Builder
	n := 0
	write := func(t time.Time, text string) {
		if n++; n <= maxLines {
			b.WriteString(t.UTC().Format(stamp) + " " + text + "\n")
		}
	}
	for _, step := range j.Steps {
		if step.StartedAt == nil || step.Conclusion == model.ConclusionSkipped {
			continue
		}
		t := *step.StartedAt
		if strings.HasPrefix(step.Name, "Post ") {
			write(t, "Post job cleanup.")
			continue
		}
		if step.Name == "Complete job" {
			continue
		}
		if step.Name != "Set up job" {
			write(t, "##[group]Run "+strings.TrimPrefix(step.Name, "Run "))
			write(t, "##[endgroup]")
		}
		end := now
		if step.CompletedAt != nil {
			end = *step.CompletedAt
		}
		if step.Conclusion == model.ConclusionFailure || step.Conclusion == model.ConclusionTimedOut {
			for _, l := range cause.log {
				write(end.Add(-time.Second), l)
			}
			if step.Conclusion == model.ConclusionFailure {
				write(end, "##[error]Process completed with exit code 1.")
			}
			continue
		}
		if step.Conclusion == model.ConclusionCancelled {
			write(end, "##[error]The operation was canceled.")
			continue
		}
		lines := body(repo, run, j, step)
		for i, l := range lines {
			write(t.Add(end.Sub(t)*time.Duration(i+1)/time.Duration(len(lines)+1)), l)
		}
	}
	return b.String()
}
