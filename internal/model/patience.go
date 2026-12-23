package model

import "context"

type patientKey struct{}

// WithPatience marks ctx for a reading that nobody waits for: a part of it that has a time of its own may then take as long as ctx lasts.
func WithPatience(ctx context.Context) context.Context {
	return context.WithValue(ctx, patientKey{}, true)
}

// Patient reports whether ctx was made by WithPatience.
func Patient(ctx context.Context) bool {
	v, _ := ctx.Value(patientKey{}).(bool)
	return v
}
