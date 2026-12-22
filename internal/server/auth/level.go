package auth

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	maxLevelValues = 16
	levelSkew      = 60 * time.Second
)

// LevelConfig is how strongly a person must have signed in at a provider; an empty value asks for nothing.
type LevelConfig struct {
	ACR           []string `json:"acr,omitempty"`
	AMR           []string `json:"amr,omitempty"`
	MaxAgeMinutes int      `json:"max_age_minutes,omitempty"`
}

// Level is a LevelConfig ready to be checked against a verified identity.
type Level struct {
	ACR    []string
	AMR    []string
	MaxAge time.Duration
}

// IsZero reports whether nothing is asked.
func (c LevelConfig) IsZero() bool {
	return len(c.ACR) == 0 && len(c.AMR) == 0 && c.MaxAgeMinutes == 0
}

// Level is the rule that the configuration describes.
func (c LevelConfig) Level() Level {
	return Level{ACR: c.ACR, AMR: c.AMR, MaxAge: time.Duration(c.MaxAgeMinutes) * time.Minute}
}

// Validate refuses a rule that no sign-in could meet or that is not written as one.
func (c LevelConfig) Validate() error {
	if limit := int(maxIDPAge / time.Minute); c.MaxAgeMinutes < 0 || c.MaxAgeMinutes > limit {
		return fmt.Errorf("require.max_age_minutes must be between 1 and %d", limit)
	}
	for name, list := range map[string][]string{"acr": c.ACR, "amr": c.AMR} {
		if len(list) > maxLevelValues {
			return fmt.Errorf("require.%s holds at most %d values", name, maxLevelValues)
		}
		for _, v := range list {
			if v == "" || len(v) > 256 || strings.ContainsAny(v, " \t\r\n") {
				return errors.New("require." + name + " holds a value that is empty, has a space or is too long")
			}
		}
	}
	return nil
}

// Holds reports whether an authentication with acr and amr satisfies the level; each list asks for any one of its values.
func (l Level) Holds(acr string, amr []string) bool {
	if len(l.ACR) > 0 && !slices.Contains(l.ACR, acr) {
		return false
	}
	return len(l.AMR) == 0 || slices.ContainsFunc(l.AMR, func(want string) bool { return slices.Contains(amr, want) })
}

// Life is how long a session may last after the person signed in at the provider.
func (l Level) Life() time.Duration {
	if l.MaxAge > 0 {
		return min(l.MaxAge, maxIDPAge)
	}
	return maxIDPAge
}

// Stale reports whether a sign-in at the provider at that time is too old at now.
func (l Level) Stale(at, now time.Time) bool { return now.Sub(at) > l.Life()+levelSkew }

// Check refuses an identity that was authenticated too weakly or too long ago.
func (l Level) Check(id Identity, now time.Time) error {
	if !l.Holds(id.ACR, id.AMR) {
		return &Refusal{Code: ReasonLevel, Detail: fmt.Sprintf("the provider reports acr %q and amr %q", id.ACR, id.AMR)}
	}
	if l.Stale(id.AuthTime, now) {
		return &Refusal{Code: ReasonTooOld, Detail: fmt.Sprintf("the person signed in at the provider more than %s ago", l.Life())}
	}
	return nil
}
