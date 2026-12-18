package detect

func defaultPrices() map[string]float64 {
	return map[string]float64{
		"linux":   0.008,
		"windows": 0.016,
		"macos":   0.08,
	}
}
