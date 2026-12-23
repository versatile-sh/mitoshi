// Package remote reads a mitoshi team server with the session that mitoshi login keeps on disk.
package remote

import (
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
)

var hostFile = regexp.MustCompile(`[^a-z0-9._-]+`)

// Credential is the session a CLI keeps for one team server.
type Credential struct {
	Server    string    `json:"server"`
	Login     string    `json:"login"`
	Session   string    `json:"session"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Expired reports whether the session is past its expiry at now.
func (c Credential) Expired(now time.Time) bool { return !now.Before(c.ExpiresAt) }

// CredentialDir is where the CLI keeps sessions: mitoshi/keyring under XDG_CONFIG_HOME, else ~/.config.
func CredentialDir(getenv func(string) string, home func() (string, error)) (string, error) {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		h, err := home()
		if err != nil {
			return "", err
		}
		base = filepath.Join(h, ".config")
	}
	return filepath.Join(base, "mitoshi", "keyring"), nil
}

// NormalizeServer validates a team server base URL and returns it as scheme://host.
func NormalizeServer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.ContainsAny(raw, "/@ ") {
		return "", errors.New("--server takes the whole address: --server " + cli.Address(raw))
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return "", errors.New("--server takes the address of a server and nothing behind it, such as https://mitoshi.example.com")
	}
	ip, perr := netip.ParseAddr(u.Hostname())
	loopback := u.Hostname() == "localhost" || (perr == nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return "", errors.New("--server must use https, so write https://" + u.Host + "; http is for a server on this machine")
	}
	return u.Scheme + "://" + u.Host, nil
}

// CredentialFile is the file that holds the session of one normalized server inside dir.
func CredentialFile(dir, server string) string {
	u, _ := url.Parse(server)
	return filepath.Join(dir, hostFile.ReplaceAllString(strings.ToLower(u.Scheme+"_"+u.Host), "_")+".json")
}

// LoadCredential reads the stored session of one server; it refuses a file other users can read.
func LoadCredential(dir, server string) (Credential, error) {
	server, err := NormalizeServer(server)
	if err != nil {
		return Credential{}, err
	}
	file := CredentialFile(dir, server)
	fi, err := os.Stat(file)
	if err != nil {
		return Credential{}, err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return Credential{}, errors.New("credential file is readable by others; run mitoshi login again")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return Credential{}, err
	}
	var c Credential
	if err := json.Unmarshal(b, &c); err != nil {
		return Credential{}, err
	}
	return c, nil
}

// DeleteCredential removes the stored session of one server; a missing file is not an error.
func DeleteCredential(dir, server string) error {
	server, err := NormalizeServer(server)
	if err != nil {
		return err
	}
	if err := os.Remove(CredentialFile(dir, server)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
