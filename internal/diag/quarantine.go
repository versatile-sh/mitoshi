package diag

import "github.com/versatile-sh/mitoshi/internal/model"

// MarkQuarantined returns the failures with Quarantined set on the ones that name a quarantined test; the input is left untouched.
func MarkQuarantined(failures []model.Failure, quarantine []model.QuarantineEntry) []model.Failure {
	if len(quarantine) == 0 || len(failures) == 0 {
		return failures
	}
	out := make([]model.Failure, len(failures))
	copy(out, failures)
	for i := range out {
		if out[i].Test == "" {
			continue
		}
		for _, q := range quarantine {
			if q.Matches(out[i].Test) {
				out[i].Quarantined = true
				break
			}
		}
	}
	return out
}
