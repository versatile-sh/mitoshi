package srvconfig

import (
	"errors"
	"fmt"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

// AuditConfig says where the audit log goes besides the store of the server.
type AuditConfig struct {
	Streams []auditstream.Spec `json:"streams"`
}

func (a AuditConfig) validate() error {
	if err := auditstream.ValidateAll(a.Streams); err != nil {
		return fmt.Errorf("config: audit.streams: %w", err)
	}
	for _, s := range a.Streams {
		if s.TokenEnv == "" && s.TokenFile == "" {
			continue
		}
		if err := checkSecretRef("audit.streams."+s.ID+".token", s.TokenEnv, s.TokenFile); err != nil {
			return err
		}
	}
	return nil
}

func (a AuditConfig) tokens(getenv func(string) string) (map[string]*secrets.Value, error) {
	out := map[string]*secrets.Value{}
	for _, s := range a.Streams {
		if s.TokenEnv == "" && s.TokenFile == "" {
			continue
		}
		v, err := readSecret(getenv, "audit.streams."+s.ID+".token", s.TokenEnv, s.TokenFile, func(text string) error {
			if strings.ContainsAny(text, "\r\n") {
				return errors.New("the token holds more than one line")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		out[s.ID] = v
	}
	return out, nil
}
