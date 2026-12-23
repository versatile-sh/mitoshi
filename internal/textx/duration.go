package textx

import "fmt"

// Duration writes seconds as people read them, `34s`, `27m 29s` or `1h 05m`, the same text as `duration` of the web app.
func Duration(seconds float64) string {
	n := int(max(seconds, 0) + 0.5)
	switch {
	case n < 60:
		return fmt.Sprintf("%ds", n)
	case n < 3600:
		return fmt.Sprintf("%dm %02ds", n/60, n%60)
	}
	return fmt.Sprintf("%dh %02dm", n/3600, n%3600/60)
}
