package model

// TellsUsual reports whether the time of a run says how long its workflow usually takes: it passed or failed, and it was not started again.
// A later attempt often runs only the jobs that failed before, and a list of runs does not say which ones it ran.
func TellsUsual(attempt int, c Conclusion, seconds float64) bool {
	return attempt <= 1 && seconds > 0 && (c == ConclusionSuccess || c.Failed())
}
