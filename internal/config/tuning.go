package config

import (
	"math"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/delivery"
)

const (
	maxMonthlyUSD = 10_000_000
	maxDeliveries = 500
)

// DeliveryFor returns what the file names as the deploy of repo, and false when it names nothing.
func (c *Config) DeliveryFor(repo string) (delivery.Definition, bool) {
	if c == nil {
		return delivery.Definition{}, false
	}
	d, ok := c.Deliveries[repo]
	return d, ok
}

// Budget returns the monthly budget of the file for repo, or for everything together when repo is empty, in micro-USD; zero is none.
func (c *Config) Budget(repo string) int64 {
	if c == nil {
		return 0
	}
	return c.MonthlyBudget.Of(repo)
}

func (d *decoder) budget(p pair, c *Config) {
	f := d.fields(p.val, "cost.budget", "monthly_usd", "repos")
	b := &cost.Budget{}
	if mp, ok := f["monthly_usd"]; ok {
		b.MonthlyMicros, _ = d.usd(mp, "cost.budget.monthly_usd")
	}
	if rp, ok := f["repos"]; ok {
		b.Repositories = map[string]int64{}
		for _, kp := range d.fields(rp.val, "cost.budget.repos", keysOf(rp.val)...) {
			if !repoName.MatchString(kp.key) {
				d.fail(kp.line, "cost.budget.repos: %q must be one repository, as owner/name", kp.key)
				continue
			}
			if v, ok := d.usd(kp, "cost.budget.repos."+kp.key); ok {
				b.Repositories[kp.key] = v
			}
		}
	}
	c.MonthlyBudget = b
}

func (d *decoder) usd(p pair, ctx string) (int64, bool) {
	v, ok := d.number(p, ctx)
	if !ok {
		return 0, false
	}
	if v < 0 || v > maxMonthlyUSD {
		d.fail(p.line, "%s must be between 0 and %d", ctx, maxMonthlyUSD)
		return 0, false
	}
	return int64(math.Round(v * cost.MicrosPerUnit)), true
}

func (d *decoder) delivery(p pair, c *Config) {
	keys := keysOf(p.val)
	if len(keys) > maxDeliveries {
		d.fail(p.line, "delivery holds %d repositories, the limit is %d", len(keys), maxDeliveries)
		return
	}
	c.Deliveries = map[string]delivery.Definition{}
	for _, kp := range d.fields(p.val, "delivery", keys...) {
		text, ok := d.text(kp, "delivery."+kp.key)
		if !ok {
			continue
		}
		def, ok := delivery.ParseDefinition(text)
		switch {
		case !repoName.MatchString(kp.key):
			d.fail(kp.line, "delivery: %q must be one repository, as owner/name", kp.key)
		case !ok:
			d.fail(kp.line, "delivery.%s must be environment:NAME, workflow:NAME or branch:NAME", kp.key)
		default:
			c.Deliveries[kp.key] = def
		}
	}
}
