package github

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const (
	maxDeliveryPages  = 5
	maxDeliveryIssues = 10
)

// Delivery is one webhook delivery attempt of a GitHub App, as listed by GET /app/hook/deliveries.
type Delivery struct {
	ID          int64     `json:"id"`
	GUID        string    `json:"guid"`
	DeliveredAt time.Time `json:"delivered_at"`
	Redelivery  bool      `json:"redelivery"`
	Status      string    `json:"status"`
	StatusCode  int       `json:"status_code"`
	Event       string    `json:"event"`
	Action      string    `json:"action"`
}

func (a *AppTokens) jwt() (string, error) {
	key, err := parseKey(a.PrivateKeyPEM)
	if err != nil {
		return "", err
	}
	return a.signed(key)
}

func (a *AppTokens) signed(key *rsa.PrivateKey) (string, error) {
	now := time.Now
	if a.now != nil {
		now = a.now
	}
	return signJWT(key, a.AppID, now())
}

// Deliveries lists the app webhook deliveries newer than since, newest first, with at most five pages read.
func (a *AppTokens) Deliveries(ctx context.Context, since time.Time) ([]Delivery, error) {
	token, err := a.jwt()
	if err != nil {
		return nil, err
	}
	c := NewClient(token, a.APIURL)
	if a.hc != nil {
		c.hc = a.hc
	}
	var out []Delivery
	pages := 0
	err = c.GetPages(ctx, "/app/hook/deliveries?per_page=100", func(body []byte) error {
		var page []Delivery
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding deliveries failed")
		}
		pages++
		for _, d := range page {
			if d.DeliveredAt.Before(since) {
				return errStopPages
			}
			out = append(out, d)
		}
		if pages >= maxDeliveryPages {
			return errStopPages
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStopPages) {
		return nil, err
	}
	return out, nil
}

func deliveryRelevant(event string) bool {
	switch event {
	case "push", "pull_request", "workflow_run", "workflow_job", "check_suite", "check_run", "create", "delete":
		return true
	}
	return false
}

// DeliveryIssues turns the failed deliveries delivered in [from, to] of events that drive runs into webhook_failed issues, newest first.
func DeliveryIssues(ds []Delivery, from, to time.Time) []model.DeliveryIssue {
	var out []model.DeliveryIssue
	for _, d := range ds {
		if d.DeliveredAt.Before(from) || d.DeliveredAt.After(to) || !deliveryRelevant(d.Event) || (d.StatusCode >= 200 && d.StatusCode < 300) {
			continue
		}
		detail := "event " + d.Event
		if d.Action != "" {
			detail += "." + d.Action
		}
		switch {
		case d.StatusCode > 0:
			detail += " was answered with HTTP " + strconv.Itoa(d.StatusCode)
		case d.Status != "":
			detail += " failed: " + strings.ToLower(d.Status)
		default:
			detail += " failed"
		}
		if d.Redelivery {
			detail += " (redelivery)"
		}
		out = append(out, model.DeliveryIssue{Kind: model.DeliveryWebhookFailed, Detail: detail, At: d.DeliveredAt, DeliveryID: d.GUID})
		if len(out) >= maxDeliveryIssues {
			break
		}
	}
	return out
}

// HasApp reports whether a GitHub App is configured, which is what webhook deliveries need.
func (d *DiagSource) HasApp() bool {
	return d.app != nil && d.app.AppID != 0 && len(d.app.PrivateKeyPEM) > 0
}

// Deliveries returns the failed webhook deliveries between from and to; it returns nil, nil when no GitHub App is configured.
func (d *DiagSource) Deliveries(ctx context.Context, from, to time.Time) ([]model.DeliveryIssue, error) {
	if !d.HasApp() {
		return nil, nil
	}
	d.dmu.Lock()
	fresh := d.dCache != nil && d.now().Sub(d.dFetched) < deliveriesTTL && !from.Add(-time.Minute).Before(d.dSince)
	cached := d.dCache
	d.dmu.Unlock()
	if !fresh {
		since := from.Add(-time.Minute)
		got, err := d.app.Deliveries(ctx, since)
		if err != nil {
			return nil, err
		}
		d.dmu.Lock()
		d.dCache, d.dFetched, d.dSince = append([]Delivery{}, got...), d.now(), since
		d.dmu.Unlock()
		cached = got
	}
	return DeliveryIssues(cached, from, to), nil
}
