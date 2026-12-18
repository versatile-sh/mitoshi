package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// VerifyWebhook reports whether signature (X-Hub-Signature-256) matches body under secret.
func VerifyWebhook(secret, body []byte, signature string) bool {
	hexSig, ok := strings.CutPrefix(signature, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// WebhookRun returns the run a workflow_run or workflow_job delivery refers to.
func WebhookRun(event string, body []byte) (ref model.RunRef, ok bool) {
	var p struct {
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		WorkflowRun *struct {
			ID      int64 `json:"id"`
			Attempt int   `json:"run_attempt"`
		} `json:"workflow_run"`
		WorkflowJob *struct {
			RunID   int64 `json:"run_id"`
			Attempt int   `json:"run_attempt"`
		} `json:"workflow_job"`
	}
	if err := json.Unmarshal(body, &p); err != nil || p.Repository.FullName == "" {
		return model.RunRef{}, false
	}
	ref = model.RunRef{Provider: "github", Repo: p.Repository.FullName}
	switch event {
	case "workflow_run":
		if p.WorkflowRun == nil || p.WorkflowRun.ID == 0 {
			return model.RunRef{}, false
		}
		ref.ID, ref.Attempt = p.WorkflowRun.ID, p.WorkflowRun.Attempt
	case "workflow_job":
		if p.WorkflowJob == nil || p.WorkflowJob.RunID == 0 {
			return model.RunRef{}, false
		}
		ref.ID, ref.Attempt = p.WorkflowJob.RunID, p.WorkflowJob.Attempt
	default:
		return model.RunRef{}, false
	}
	return ref, true
}

// ParseRunURL extracts owner/name, run id and attempt from a GitHub Actions run URL; attempt is 0 when absent.
func ParseRunURL(raw string) (repo string, id int64, attempt int, err error) {
	u, perr := url.Parse(strings.TrimSpace(raw))
	if perr != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", 0, 0, errBadRunURL
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 5 || segs[0] == "" || segs[1] == "" || segs[2] != "actions" || segs[3] != "runs" {
		return "", 0, 0, errBadRunURL
	}
	id, perr = strconv.ParseInt(segs[4], 10, 64)
	if perr != nil || id <= 0 {
		return "", 0, 0, errBadRunURL
	}
	rest := segs[5:]
	switch {
	case len(rest) == 0:
	case len(rest) == 2 && rest[0] == "attempts":
		n, aerr := strconv.Atoi(rest[1])
		if aerr != nil || n <= 0 {
			return "", 0, 0, errBadRunURL
		}
		attempt = n
	case len(rest) == 2 && rest[0] == "job":
		if n, jerr := strconv.ParseInt(rest[1], 10, 64); jerr != nil || n <= 0 {
			return "", 0, 0, errBadRunURL
		}
	default:
		return "", 0, 0, errBadRunURL
	}
	return segs[0] + "/" + segs[1], id, attempt, nil
}

var errBadRunURL = errors.New("github: not a GitHub Actions run URL")
