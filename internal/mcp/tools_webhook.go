package mcp

import (
	"context"
	"encoding/json"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// WebhookHealthReader returns the webhook delivery health of one repository or, with an empty repo, of every repository the caller may read.
type WebhookHealthReader interface {
	WebhookHealth(ctx context.Context, repo string) ([]model.WebhookHealth, error)
}

func init() {
	Register(Spec{
		Name:        "get_webhook_health",
		Description: "Get the webhook health of one repository or of every repository you can read: whether deliveries arrive, the last delivery time, accepted and rejected counts, signature mismatches and the current polling interval.",
		Schema:      objectSchema(nil, map[string]any{"repo": prop("string", "Repository as owner/name. Default: every repository you can read.")}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getWebhookHealth)
}

func getWebhookHealth(ctx context.Context, b WebhookHealthReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo string `json:"repo"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, false); err != nil {
		return nil, err
	}
	rows, err := b.WebhookHealth(ctx, a.Repo)
	if err != nil {
		return nil, err
	}
	return map[string]any{"repos": rows}, nil
}
