package config

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

// SinksHere returns the sinks whose secrets can be read now, and an error with its line for each of the others.
func (c *Config) SinksHere(getenv Env) (here []notify.Spec, missing []error) {
	for i, s := range c.SinkSpecs() {
		s.Name = s.Label(i)
		if err := s.Ready(getenv); s.Extension == "" && err != nil {
			missing = append(missing, c.At("sinks."+strconv.Itoa(i), fmt.Errorf("sink %s: %w", s.Name, err)))
			continue
		}
		here = append(here, s)
	}
	return here, missing
}

// Missing says what the file names and this machine does not have: the program of a detector, the secret of a sink or of an export.
func (c *Config) Missing(getenv Env) []error {
	var out []error
	for i, e := range c.Detectors {
		if _, err := exec.LookPath(programPath(c.Dir(), e.Exec)); err != nil {
			out = append(out, c.At("detectors."+strconv.Itoa(i), fmt.Errorf("detector %s: there is no program %s", e.ID, e.Exec)))
		}
	}
	_, sinks := c.SinksHere(getenv)
	out = append(out, sinks...)
	if err := c.Exports.In(c.Dir()).Ready(getenv); err != nil {
		out = append(out, c.At("exports", err))
	}
	return out
}

func programPath(dir, name string) string {
	if strings.ContainsAny(name, `/`+string(filepath.Separator)) && !filepath.IsAbs(name) {
		return filepath.Join(dir, name)
	}
	return name
}
