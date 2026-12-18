package detect

import "github.com/versatile-sh/mitoshi/internal/model"

// DefaultConfig returns the documented default thresholds; prices come from internal/cost unless PricePerMinute overrides them.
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
		BudgetUSD:         0,
	}
}

// Resolve fills every zero field of c with its default.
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
	return c
}
