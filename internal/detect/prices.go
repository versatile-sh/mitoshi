package detect

// defaultPrices is the USD per minute list price of GitHub standard hosted runners by OS family.
// Source: https://docs.github.com/en/billing/reference/actions-runner-pricing (private repositories; public ones are free).
func defaultPrices() map[string]float64 {
	return map[string]float64{
		"linux":   0.008,
		"windows": 0.016,
		"macos":   0.08,
	}
}
