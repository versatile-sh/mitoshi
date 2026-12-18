// Command webhook-replay replays recorded workflow_run and workflow_job deliveries to a server.
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type step struct {
	label     string
	file      string
	event     string
	secret    string
	delivery  string
	wantCode  int
	wantState string
}

type outcome struct {
	label string
	code  int
	state string
	ok    bool
}

func main() {
	target := flag.String("url", "http://127.0.0.1:8080/api/webhook", "webhook URL of the server")
	dir := flag.String("testdata", "e2e/webhook-replay/testdata", "folder with workflow_run.json and workflow_job.json")
	secretEnv := flag.String("secret-env", "MITOSHI_WEBHOOK_SECRET", "environment variable that holds the webhook secret")
	flag.Parse()
	secret := os.Getenv(*secretEnv)
	if secret == "" {
		fmt.Fprintf(os.Stderr, "webhook-replay: %s is empty\n", *secretEnv)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	failed := false
	for _, o := range replay(ctx, http.DefaultClient, *target, *dir, secret, newID()) {
		verdict := "ok"
		if !o.ok {
			verdict, failed = "MISMATCH", true
		}
		fmt.Printf("%-28s HTTP %d %-9s %s\n", o.label, o.code, o.state, verdict)
	}
	if failed {
		os.Exit(1)
	}
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func plan(secret, id string) []step {
	return []step{
		{"workflow_run valid", "workflow_run.json", "workflow_run", secret, "mitoshi-e2e-run-" + id, 202, "accepted"},
		{"workflow_job valid", "workflow_job.json", "workflow_job", secret, "mitoshi-e2e-job-" + id, 202, "accepted"},
		{"workflow_run bad signature", "workflow_run.json", "workflow_run", secret + "-wrong", "mitoshi-e2e-bad-" + id, 401, ""},
		{"workflow_run duplicate", "workflow_run.json", "workflow_run", secret, "mitoshi-e2e-run-" + id, 202, "duplicate"},
	}
}

func replay(ctx context.Context, hc *http.Client, target, dir, secret, id string) []outcome {
	var out []outcome
	root, rerr := os.OpenRoot(dir)
	if rerr != nil {
		return []outcome{{label: "testdata", state: "unreadable"}}
	}
	defer root.Close()
	for _, s := range plan(secret, id) {
		o := outcome{label: s.label}
		body, err := root.ReadFile(s.file)
		if err != nil {
			o.state = "unreadable"
			out = append(out, o)
			continue
		}
		o.code, o.state = send(ctx, hc, target, s, body)
		o.ok = o.code == s.wantCode && o.state == s.wantState
		out = append(out, o)
	}
	return out
}

func sign(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func send(ctx context.Context, hc *http.Client, target string, s step, body []byte) (int, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return 0, "request"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Event", s.event)
	req.Header.Set("X-GitHub-Delivery", s.delivery)
	req.Header.Set("X-Hub-Signature-256", sign(s.secret, body))
	resp, err := hc.Do(req)
	if err != nil {
		return 0, "unreachable"
	}
	defer resp.Body.Close()
	var b struct {
		Status string `json:"status"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&b)
	return resp.StatusCode, b.Status
}
