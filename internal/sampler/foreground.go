package sampler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/progress"
)

// JobIDEnv names the variable that gives the job id when the sampler cannot look it up on GitHub, for example on a self-hosted or local run.
const JobIDEnv = "MITOSHI_JOB_ID"

const finishWait = 8 * time.Second

func runForeground(ctx context.Context, cfg config, getenv func(string) string, stderr io.Writer) error {
	pidPath := cfg.pidFile(getenv)
	_ = os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o600)
	defer os.Remove(pidPath)
	file, err := os.OpenFile(cfg.out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	now := time.Now
	since := now()
	var api *github.Client
	apiURL := github.APIURL("", getenv)
	if token, err := github.Token(ctx, apiURL); err == nil && token != "" {
		api = github.NewClient(token, apiURL)
	}
	jobID, _ := strconv.ParseInt(getenv(JobIDEnv), 10, 64)
	if jobID <= 0 && api != nil {
		jobID = ResolveJobID(ctx, api, getenv("GITHUB_REPOSITORY"), getenv("GITHUB_RUN_ID"), getenv("GITHUB_RUN_ATTEMPT"), getenv("RUNNER_NAME"), time.Sleep)
	}
	relay := buildRelay(ctx, cfg, getenv, api, jobID, now, stderr)
	l := &loop{
		col: newCollector(getenv("GITHUB_WORKSPACE")), file: file, relay: relay, jobID: jobID,
		stopFile: cfg.stopFile(getenv), markFile: cfg.markFile(getenv), now: now, warn: stderr, self: selfOverhead,
	}
	l.w = bufio.NewWriterSize(file, 16<<10)
	l.enc = json.NewEncoder(l.w)
	if cfg.progressFile != "" {
		l.tail = progress.NewTailer(progress.Options{
			Path: cfg.progressFile, Format: cfg.progressFormat, Total: cfg.progressTotal, PlanPath: cfg.progressPlan, Shard: cfg.progressShard, Since: since,
		})
	}
	ticker := time.NewTicker(cfg.interval)
	defer ticker.Stop()
	l.run(ctx, ticker.C)
	fctx, cancel := context.WithTimeout(context.Background(), finishWait)
	defer cancel()
	l.finish(fctx)
	_ = os.Remove(l.stopFile)
	_ = os.Remove(l.markFile)
	return nil
}

func buildRelay(ctx context.Context, cfg config, getenv func(string) string, api *github.Client, jobID int64, now func() time.Time, warn io.Writer) Relay {
	switch cfg.relay {
	case "checkrun":
		repo, sha := getenv("GITHUB_REPOSITORY"), headSHA(getenv, os.ReadFile)
		if api == nil || repo == "" || sha == "" {
			warnf(warn, "check-run relay needs GITHUB_TOKEN, GITHUB_REPOSITORY and a commit SHA; using the artifact only")
			return noneRelay{}
		}
		job := getenv("GITHUB_JOB")
		ext := fmt.Sprintf("%s/%s/%d/%s", getenv("GITHUB_RUN_ID"), getenv("GITHUB_RUN_ATTEMPT"), jobID, job)
		return NewCheckRunRelay(ctx, api, CheckRunParams{Repo: repo, SHA: sha, Job: job, ExternalID: ext}, now, warn)
	case "otlp":
		if cfg.endpoint == "" {
			warnf(warn, "--endpoint is required for the otlp relay; using the artifact only")
			return noneRelay{}
		}
		client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: outbound.NoRedirect}
		tokens, err := NewTokenSource(getenv, client, now, cfg.audience)
		if err != nil {
			warnf(warn, "%v; using the artifact only", err)
			return noneRelay{}
		}
		return NewIngestRelayFor(cfg.endpoint, runQuery(getenv), tokens, client, now, warn)
	}
	return noneRelay{}
}

func runQuery(getenv func(string) string) string {
	if getenv(IngestTokenEnv) == "" {
		return ""
	}
	repo, id, attempt := getenv("GITHUB_REPOSITORY"), getenv("GITHUB_RUN_ID"), getenv("GITHUB_RUN_ATTEMPT")
	if repo == "" || id == "" || attempt == "" {
		return ""
	}
	return "?" + url.Values{"repo": {repo}, "run_id": {id}, "run_attempt": {attempt}}.Encode()
}

func headSHA(getenv func(string) string, readFile func(string) ([]byte, error)) string {
	if strings.HasPrefix(getenv("GITHUB_EVENT_NAME"), "pull_request") {
		if b, err := readFile(getenv("GITHUB_EVENT_PATH")); err == nil {
			var ev struct {
				PullRequest struct {
					Head struct {
						SHA string `json:"sha"`
					} `json:"head"`
				} `json:"pull_request"`
			}
			if json.Unmarshal(b, &ev) == nil && ev.PullRequest.Head.SHA != "" {
				return ev.PullRequest.Head.SHA
			}
		}
	}
	return getenv("GITHUB_SHA")
}
