package model

import "context"

type logsWantedKey struct{}

// LogsWanted names the jobs of one run attempt, given with all its jobs, whose logs a reader needs together.
type LogsWanted struct {
	Run  Run
	Jobs []int64
}

// WithLogsWanted tells the reads of job logs under ctx that they belong together, so that a source may fetch them in one request.
func WithLogsWanted(ctx context.Context, want LogsWanted) context.Context {
	return context.WithValue(ctx, logsWantedKey{}, want)
}

// LogsWantedBy returns what was given to WithLogsWanted; ok is false when a log is read for itself.
func LogsWantedBy(ctx context.Context) (want LogsWanted, ok bool) {
	want, ok = ctx.Value(logsWantedKey{}).(LogsWanted)
	return want, ok
}
