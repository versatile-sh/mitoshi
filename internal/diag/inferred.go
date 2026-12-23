package diag

import (
	"fmt"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// QueuedTooLong is how long a run or job may wait for a runner before it is reported.
const QueuedTooLong = 10 * time.Minute

const maxInferred = 8

func humanAge(d time.Duration) string {
	if d >= time.Hour {
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

func selfHostedJob(j model.Job) bool {
	for _, l := range j.Labels {
		if strings.EqualFold(l, "self-hosted") {
			return true
		}
	}
	return false
}

// Inferred returns the delivery issues that can be deduced without the GitHub App: runs and jobs queued too long, check suites that never produced a run, and an exhausted API budget.
// Every issue it returns has Inferred set.
func Inferred(run model.Run, suites []model.CheckSuite, now time.Time, rateLimited bool) []model.DeliveryIssue {
	var out []model.DeliveryIssue
	add := func(i model.DeliveryIssue) {
		i.Inferred = true
		if len(out) < maxInferred {
			out = append(out, i)
		}
	}
	if rateLimited {
		add(model.DeliveryIssue{Kind: model.DeliveryRateLimited, Detail: "this server has used up its requests to GitHub for now, so these pages may be behind", At: now})
	}
	if run.Status == model.StatusQueued && len(run.Jobs) == 0 && now.Sub(run.CreatedAt) > QueuedTooLong {
		add(model.DeliveryIssue{Kind: model.DeliveryQueuedTooLong, Detail: "the run has waited for " + humanAge(now.Sub(run.CreatedAt)) + " and has no job yet", At: run.CreatedAt})
	}
	for _, j := range run.Jobs {
		if j.Status != model.StatusQueued || j.CreatedAt.IsZero() || now.Sub(j.CreatedAt) <= QueuedTooLong {
			continue
		}
		kind := model.DeliveryQueuedTooLong
		detail := "a job has waited for " + humanAge(now.Sub(j.CreatedAt)) + " for a machine"
		if selfHostedJob(j) {
			kind = model.DeliveryRunnerOffline
			detail = "a job has waited for " + humanAge(now.Sub(j.CreatedAt)) + " for one of your own machines: none that fits is online and free"
		}
		add(model.DeliveryIssue{Kind: kind, Detail: detail, At: j.CreatedAt})
	}
	for _, s := range suites {
		if s.App != "github-actions" || s.Status != "queued" || s.RunCount > 0 || now.Sub(s.CreatedAt) <= QueuedTooLong {
			continue
		}
		add(model.DeliveryIssue{
			Kind: model.DeliveryWebhookMissing, At: s.CreatedAt,
			Detail: "GitHub started no run for check suite " + fmt.Sprint(s.ID) + " within " + humanAge(now.Sub(s.CreatedAt)) + ": the event may not have reached Actions",
		})
	}
	return out
}
