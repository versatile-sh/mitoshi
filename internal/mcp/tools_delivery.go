package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/versatile-sh/mitoshi/internal/delivery"
)

const (
	defaultDeliveryRows = 20
	maxDeliveryRows     = 100
)

// DeliveryReader measures the deploys of one repository, or of every readable one when repo is empty; deploy names what counts as one and may be empty.
type DeliveryReader interface {
	Delivery(ctx context.Context, repo, deploy, since, until string) (delivery.Fleet, error)
}

func init() {
	Register(Spec{
		Name: "get_delivery",
		Description: "Get how the repositories deliver: deployment frequency, lead time for changes, change failure rate and time to restore, with the definition of a deploy each figure used and, for one repository, the deploys and changes it was counted from. " +
			"A figure that cannot be counted is null, never 0. Optional repository; default window 7d.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":   prop("string", "Repository as owner/name. Default: every repository you can read."),
			"deploy": prop("string", "What counts as a deploy, with repo: environment:NAME, workflow:NAME or branch:NAME. Default: the configuration, else the GitHub deployments."),
			"limit":  prop("integer", "Maximum rows per list, 1 to 100. Default 20."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getDelivery)
}

func getDelivery(ctx context.Context, b DeliveryReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo   string `json:"repo"`
		Deploy string `json:"deploy"`
		Since  string `json:"since"`
		Until  string `json:"until"`
		Limit  int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, a.Deploy != ""); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultDeliveryRows, maxDeliveryRows)
	if err != nil {
		return nil, err
	}
	if len(a.Deploy) > maxTuningText {
		return nil, Public(fmt.Sprintf("deploy must be at most %d characters", maxTuningText))
	}
	if a.Since == "" {
		a.Since = defaultWindow
	}
	f, err := b.Delivery(ctx, a.Repo, a.Deploy, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	repos := make([]map[string]any, 0, min(len(f.Repositories), limit))
	for _, r := range f.Repositories[:min(len(f.Repositories), limit)] {
		repos = append(repos, deliveryRow(r, limit))
	}
	return map[string]any{
		"now": f.Now, "before": f.Before, "measured": f.Measured, "repositories": repos, "repositories_total": len(f.Repositories),
		"reads": f.Reads, "pull_reads": f.PullReads, "notice": UntrustedNotice,
	}, nil
}

func deliveryRow(r delivery.Report, limit int) map[string]any {
	text := map[string]any{"deploy": clipText(r.Definition.String(), clipLine)}
	if options := make([]string, 0, len(r.Options)); r.Definition.Kind == "" {
		for _, o := range r.Options[:min(len(r.Options), limit)] {
			options = append(options, clipText(o.Kind+":"+o.Name, clipLine))
		}
		text["deploy_options"] = options
	}
	deploys := make([]map[string]any, 0, min(len(r.Deploys), limit))
	for _, d := range r.Deploys[:min(len(r.Deploys), limit)] {
		deploys = append(deploys, map[string]any{"at": d.At, "done_at": d.DoneAt, "outcome": d.Outcome, "changes": d.Changes, "restore_s": d.RestoreS, "untrusted": map[string]any{"sha": clipText(d.SHA, clipLine), "ref": clipText(d.Ref, clipLine)}})
	}
	changes := make([]map[string]any, 0, min(len(r.Changes), limit))
	for _, c := range r.Changes[:min(len(r.Changes), limit)] {
		changes = append(changes, map[string]any{"number": c.Number, "merged_at": c.MergedAt, "deployed_at": c.DeployAt, "lead_s": c.LeadS, "merge_s": c.MergeS, "untrusted": map[string]any{"title": clipText(c.Title, clipLine), "author": clipText(c.Author, clipLine)}})
	}
	return map[string]any{
		"repo": r.Repo, "deploy_kind": r.Definition.Kind, "deploy_found_by_itself": r.Definition.Auto, "no_figures": r.Reason, "now": r.Now, "before": r.Before, "merged": r.Merged, "partial_before": r.PartialBefore,
		"deployments_unread": r.Unread, "deploys": deploys, "changes": changes, "untrusted": text,
	}
}
