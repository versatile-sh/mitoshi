package mcp

import (
	"context"
	"encoding/json"

	"github.com/versatile-sh/mitoshi/internal/cost"
)

const (
	defaultCostRows = 25
	maxCostRows     = 100
	maxCostDays     = 100
)

// CostReader rolls the billable minutes and cost of the completed runs of a window up, for one repository or every readable one when repo is empty.
type CostReader interface {
	Cost(ctx context.Context, repo, since, until string) (cost.Response, error)
}

func init() {
	Register(Spec{
		Name:        "get_cost",
		Description: "Get the CI billable minutes and cost of a time window: totals, per repository, workflow and runner class, a daily trend and the jobs that spend the most. Money is an integer count of micro-USD (see micros_per_unit); self-hosted minutes are kept apart. Optional repository; default window 7d.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":  prop("string", "Repository as owner/name. Default: every repository you can read."),
			"limit": prop("integer", "Maximum rows per list, 1 to 100. Default 25."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getCost)
}

type costRow struct {
	Repo                 string         `json:"repo,omitempty"`
	Runner               string         `json:"runner,omitempty"`
	Jobs                 int            `json:"jobs"`
	Minutes              int            `json:"minutes"`
	BillableMinutes      int            `json:"billable_minutes"`
	CostMicros           int64          `json:"cost_micros"`
	SelfHostedMinutes    int            `json:"self_hosted_minutes"`
	SelfHostedCostMicros int64          `json:"self_hosted_cost_micros"`
	ShareBps             int            `json:"share_bps,omitempty"`
	Untrusted            map[string]any `json:"untrusted,omitempty"`
}

func costRowOf(r cost.Row, share int) costRow {
	out := costRow{
		Repo: r.Repo, Runner: r.Runner, Jobs: r.Jobs, Minutes: r.Minutes, BillableMinutes: r.BillableMinutes, CostMicros: r.CostMicros,
		SelfHostedMinutes: r.SelfHostedMinutes, SelfHostedCostMicros: r.SelfHostedCostMicros, ShareBps: share,
	}
	if r.Workflow != "" || r.Job != "" {
		out.Untrusted = map[string]any{"workflow": clipText(r.Workflow, clipLine)}
		if r.Job != "" {
			out.Untrusted["job"] = clipText(r.Job, clipLine)
		}
	}
	return out
}

func getCost(ctx context.Context, b CostReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo  string `json:"repo"`
		Since string `json:"since"`
		Until string `json:"until"`
		Limit int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, false); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultCostRows, maxCostRows)
	if err != nil {
		return nil, err
	}
	if a.Since == "" {
		a.Since = defaultWindow
	}
	rep, err := b.Cost(ctx, a.Repo, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	rows := func(in []cost.Row) []costRow {
		out := make([]costRow, 0, min(len(in), limit))
		for _, r := range in[:min(len(in), limit)] {
			out = append(out, costRowOf(r, 0))
		}
		return out
	}
	drivers := make([]costRow, 0, min(len(rep.Drivers), limit))
	for _, d := range rep.Drivers[:min(len(rep.Drivers), limit)] {
		drivers = append(drivers, costRowOf(d.Row, d.ShareBps))
	}
	trend := make([]map[string]any, 0, min(len(rep.Trend), maxCostDays))
	for _, p := range rep.Trend[max(0, len(rep.Trend)-maxCostDays):] {
		trend = append(trend, map[string]any{
			"day": p.Day, "billable_minutes": p.BillableMinutes, "cost_micros": p.CostMicros,
			"self_hosted_minutes": p.SelfHostedMinutes, "self_hosted_cost_micros": p.SelfHostedCostMicros,
		})
	}
	return map[string]any{
		"currency":        rep.Currency,
		"micros_per_unit": rep.MicrosPerUnit,
		"prices_version":  rep.PricesVersion,
		"totals":          costRowOf(rep.Totals, 0),
		"repositories":    rows(rep.Repositories),
		"workflows":       rows(rep.Workflows),
		"runners":         rows(rep.Runners),
		"drivers":         drivers,
		"trend":           trend,
		"coverage":        rep.Coverage,
		"notice":          UntrustedNotice,
	}, nil
}
