package mcp

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/replay"
)

const (
	defaultReplaySteps = 20
	maxReplaySteps     = 50
	maxReplayProblems  = 20
	maxReplayPlain     = 10
	maxReplayErrors    = 3
	clipReplayName     = 160
	maxReplayRetry     = 100
	lastRecorded       = -1
)

// E2EReplay is the recording of one attempt of a browser test, and which attempt that is.
type E2EReplay struct {
	Retry int `json:"retry"`
	replay.Replay
}

// E2EReplayReader reads the recording of one attempt; a retry below 0 is the last attempt that has one.
type E2EReplayReader interface {
	E2EReplay(ctx context.Context, repo string, id int64, attempt int, test string, retry int) (E2EReplay, error)
}

type replayStepRow struct {
	Step       int               `json:"step"`
	Kind       string            `json:"kind"`
	StartMS    int64             `json:"start_ms"`
	DurationMS *int64            `json:"duration_ms"`
	Failed     bool              `json:"failed,omitempty"`
	Untrusted  map[string]string `json:"untrusted"`
}

type replayLineRow struct {
	AtMS      int64             `json:"at_ms"`
	Level     string            `json:"level"`
	Uncaught  bool              `json:"uncaught,omitempty"`
	Untrusted map[string]string `json:"untrusted"`
}

type replayRequestRow struct {
	AtMS       int64             `json:"at_ms"`
	DurationMS int64             `json:"duration_ms"`
	Status     int               `json:"status"`
	Untrusted  map[string]string `json:"untrusted"`
}

func pageURL(r *replay.Replay, page int) string {
	if page < 1 || page > len(r.Pages) {
		return ""
	}
	return clipText(r.Pages[page-1].URL, clipReplayName)
}

func replaySteps(r *replay.Replay, end, limit int) []replayStepRow {
	rows := make([]replayStepRow, 0, limit)
	shown := ""
	for i := max(0, end-limit); i < end; i++ {
		s := r.Steps[i]
		row := replayStepRow{Step: i + 1, Kind: s.Kind, StartMS: s.StartMS, Failed: s.Error != "", Untrusted: map[string]string{"name": clipText(s.Name, clipReplayName)}}
		if !s.Open {
			took := s.EndMS - s.StartMS
			row.DurationMS = &took
		}
		if s.Target != "" {
			row.Untrusted["target"] = clipText(s.Target, clipReplayName)
		}
		if i+1 == r.Failed {
			row.Untrusted["error"] = clipText(s.Error, clipMessage)
		}
		if url := pageURL(r, s.After); url != "" && url != shown {
			row.Untrusted["page"], shown = url, url
		}
		rows = append(rows, row)
	}
	return rows
}

func replayConsole(lines []replay.Line, until int64) []replayLineRow {
	rows := []replayLineRow{}
	problems, plain := 0, 0
	for _, l := range slices.Backward(lines) {
		if l.AtMS > until {
			continue
		}
		kept, most := &plain, maxReplayPlain
		if l.Level == "error" || l.Level == "warn" {
			kept, most = &problems, maxReplayProblems
		}
		if *kept == most {
			continue
		}
		*kept++
		rows = append(rows, replayLineRow{AtMS: l.AtMS, Level: l.Level, Uncaught: l.Uncaught, Untrusted: map[string]string{"text": clipText(l.Text, clipLine), "where": clipText(l.Where, clipReplayName)}})
	}
	slices.Reverse(rows)
	return rows
}

func replayFailures(requests []replay.Request, until int64) (rows []replayRequestRow, total int) {
	rows = []replayRequestRow{}
	for _, q := range slices.Backward(requests) {
		if q.Failure == "" && q.Status < 400 {
			continue
		}
		total++
		if q.AtMS > until || len(rows) == maxReplayProblems {
			continue
		}
		row := replayRequestRow{AtMS: q.AtMS, DurationMS: q.DurationMS, Status: q.Status, Untrusted: map[string]string{"method": clipText(q.Method, 20), "url": clipText(q.URL, clipLine)}}
		if q.Failure != "" {
			row.Untrusted["failure"] = clipText(q.Failure, clipReplayName)
		}
		rows = append(rows, row)
	}
	slices.Reverse(rows)
	return rows, total
}

func getE2EReplay(ctx context.Context, b E2EReplayReader, args json.RawMessage) (any, error) {
	var a struct {
		e2eRunArgs
		Retry *int `json:"retry"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	if err := checkTestID(a.Test); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultReplaySteps, maxReplaySteps)
	if err != nil {
		return nil, err
	}
	retry := lastRecorded
	if a.Retry != nil {
		if *a.Retry < 0 || *a.Retry > maxReplayRetry {
			return nil, badArgs("retry counts from 0, the first attempt")
		}
		retry = *a.Retry
	}
	found, err := b.E2EReplay(ctx, a.Repo, a.RunID, a.Attempt, a.Test, retry)
	if err != nil {
		return nil, err
	}
	r := &found.Replay
	end, until := len(r.Steps), r.DurationMS
	if r.Failed > 0 && r.Failed <= end {
		end = r.Failed
		until = r.Steps[end-1].EndMS
	}
	texts := make([]string, 0, maxReplayErrors)
	for _, e := range r.Errors[:min(len(r.Errors), maxReplayErrors)] {
		texts = append(texts, clipText(e, clipMessage))
	}
	failed, failedTotal := replayFailures(r.Requests, until)
	return map[string]any{
		"repo": a.Repo, "run_id": a.RunID, "test": a.Test, "retry": found.Retry, "tool": r.Tool, "duration_ms": r.DurationMS,
		"failed_step": r.Failed, "steps": replaySteps(r, end, limit), "steps_total": len(r.Steps),
		"console": replayConsole(r.Console, until), "console_total": len(r.Console),
		"failed_requests": failed, "failed_requests_total": failedTotal, "requests_total": len(r.Requests),
		"missing": r.Missing, "cut": r.Cut, "untrusted": map[string]any{"errors": texts}, "notice": UntrustedNotice,
	}, nil
}

func init() {
	Register(Spec{
		Name:        "get_e2e_replay",
		Description: "Read the recording of one attempt of a browser test up to the step that failed: the last steps with their times and what they acted on, the error, the console and the requests that failed until then. failed_step counts from 1 and is 0 when no step failed; at_ms and start_ms are on one time line. missing names what the recording does not have and cut what it has only in part. Use it when the error of get_e2e_test does not say why.",
		Schema: objectSchema([]string{"repo", "run_id", "test"}, map[string]any{
			"repo":        prop("string", "Repository as owner/name."),
			"run_id":      prop("integer", "GitHub Actions run id."),
			"run_attempt": prop("integer", "Run attempt. Default: the latest."),
			"test":        prop("string", "Test id from get_e2e_run."),
			"retry":       prop("integer", "Attempt of the test, 0 for the first. Default: the last one that was recorded."),
			"limit":       prop("integer", "Maximum steps before and with the failure, 1 to 50. Default 20."),
		}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassDiagnostics},
	}, getE2EReplay)
}
