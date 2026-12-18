package server

import (
	"errors"
	"fmt"
	"strings"
)

const (
	platformSingle   = "single"
	platformHA       = "ha"
	settingsFile     = "file"
	settingsDatabase = "database"
)

func (p PlatformConfig) sharedState() bool { return p.Mode == platformHA }

func (p PlatformConfig) settingsInDatabase() bool {
	return p.Mode == platformHA || p.Settings == settingsDatabase
}

func (c Config) validatePlatformMode() error {
	p := c.Platform
	switch p.Mode {
	case "", platformSingle, platformHA:
	default:
		return fmt.Errorf("config: platform.mode must be single or ha, got %q", p.Mode)
	}
	switch p.Settings {
	case "", settingsFile, settingsDatabase:
	default:
		return fmt.Errorf("config: platform.settings must be file or database, got %q", p.Settings)
	}
	postgres := strings.HasPrefix(c.Store, "postgres://") || strings.HasPrefix(c.Store, "postgresql://")
	if p.settingsInDatabase() && !postgres {
		return errors.New("config: platform.settings database and platform.mode ha need a postgres:// store")
	}
	if p.Mode == platformHA {
		if !p.Bus.Enabled {
			return errors.New("config: platform.mode ha needs platform.bus.enabled: replicas learn of a revoked session and a changed setting through the bus")
		}
		if c.Auth.BindingsFile != "" {
			return errors.New("config: platform.mode ha refuses auth.bindings_file: bindings are versioned in Postgres; remove it and list the first bindings under auth.bindings to seed them")
		}
		if p.Settings == settingsFile {
			return errors.New("config: platform.mode ha refuses platform.settings file: the settings file is rewritten per replica; settings are edited in Postgres (settings_versions)")
		}
	}
	if p.SessionKeyPreviousEnv != "" && !envName.MatchString(p.SessionKeyPreviousEnv) {
		return errors.New("config: platform.session_key_previous_env must name an environment variable, never hold the secret")
	}
	return nil
}
