package detect

import "github.com/versatile-sh/versatile-actions/internal/model"

// DefaultConfig returns the documented default thresholds and prices.
func DefaultConfig() model.Config {
	return model.Config{
		ShardRatio:        1.25,
		ShardMinGapS:      30,
		TimeoutRatio:      0.85,
		DominantStepRatio: 0.5,
		QueueMinS:         60,
		RegressionPct:     15,
		RegressionMinS:    20,
		HistoryRuns:       10,
		PricePerMinute:    defaultPrices(),
		BudgetUSD:         0,
	}
}

// Resolve fills every zero field of c with its default and merges price overrides over the default table.
func Resolve(c model.Config) model.Config {
	d := DefaultConfig()
	if c.ShardRatio == 0 {
		c.ShardRatio = d.ShardRatio
	}
	if c.ShardMinGapS == 0 {
		c.ShardMinGapS = d.ShardMinGapS
	}
	if c.TimeoutRatio == 0 {
		c.TimeoutRatio = d.TimeoutRatio
	}
	if c.DominantStepRatio == 0 {
		c.DominantStepRatio = d.DominantStepRatio
	}
	if c.QueueMinS == 0 {
		c.QueueMinS = d.QueueMinS
	}
	if c.RegressionPct == 0 {
		c.RegressionPct = d.RegressionPct
	}
	if c.RegressionMinS == 0 {
		c.RegressionMinS = d.RegressionMinS
	}
	if c.HistoryRuns == 0 {
		c.HistoryRuns = d.HistoryRuns
	}
	prices := d.PricePerMinute
	for k, v := range c.PricePerMinute {
		prices[k] = v
	}
	c.PricePerMinute = prices
	return c
}
