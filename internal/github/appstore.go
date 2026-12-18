package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	appMetaFile = "app.json"
	appKeyFile  = "app.pem"
)

// AppCredentials identify a GitHub App; the private key is never serialised into the metadata file.
type AppCredentials struct {
	AppID         int64  `json:"app_id"`
	Slug          string `json:"slug"`
	PrivateKeyPEM []byte `json:"-"`
}

// String omits the key so a credential value is safe to log.
func (c AppCredentials) String() string {
	return fmt.Sprintf("app %d (%s)", c.AppID, c.Slug)
}

// SaveAppCredentials writes the app metadata and key under dir, both with mode 0600, replacing any earlier pair.
func SaveAppCredentials(dir string, c AppCredentials) error {
	if c.AppID <= 0 {
		return errors.New("github: app id is required")
	}
	if _, err := parseKey(c.PrivateKeyPEM); err != nil {
		return err
	}
	meta, err := json.Marshal(c)
	if err != nil {
		return errors.New("github: encoding app metadata failed")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("github: creating %s: %w", dir, err)
	}
	if err := writePrivate(filepath.Join(dir, appKeyFile), c.PrivateKeyPEM); err != nil {
		return err
	}
	return writePrivate(filepath.Join(dir, appMetaFile), meta)
}

func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".app-*")
	if err != nil {
		return fmt.Errorf("github: writing %s: %w", filepath.Base(path), err)
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return fmt.Errorf("github: writing %s: %w", filepath.Base(path), err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("github: writing %s: %w", filepath.Base(path), err)
	}
	return nil
}

// LoadAppCredentials reads the stored app; ok is false when none was created. It refuses a key readable by others.
func LoadAppCredentials(dir string) (c AppCredentials, ok bool, err error) {
	keyPath := filepath.Join(dir, appKeyFile)
	metaRaw, err := os.ReadFile(filepath.Join(dir, appMetaFile))
	if errors.Is(err, os.ErrNotExist) {
		return AppCredentials{}, false, nil
	}
	if err != nil {
		return AppCredentials{}, false, fmt.Errorf("github: reading app metadata: %w", err)
	}
	if err := json.Unmarshal(metaRaw, &c); err != nil || c.AppID <= 0 {
		return AppCredentials{}, false, errors.New("github: app metadata is invalid")
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		return AppCredentials{}, false, fmt.Errorf("github: reading app key: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return AppCredentials{}, false, fmt.Errorf("github: %s must not be readable by group or others (chmod 600)", keyPath)
	}
	pemBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return AppCredentials{}, false, fmt.Errorf("github: reading app key: %w", err)
	}
	if _, err := parseKey(pemBytes); err != nil {
		return AppCredentials{}, false, err
	}
	c.PrivateKeyPEM = pemBytes
	return c, true, nil
}
