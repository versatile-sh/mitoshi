package config

import (
	"path/filepath"
	"regexp"

	"github.com/versatile-sh/mitoshi/internal/secret"
)

// The names of the default folders of the extensions and of the secrets that they name, side by side.
const (
	ExtensionsFolder       = "extensions"
	ExtensionSecretsFolder = "extension-secrets"
)

var (
	extensionName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	pinDigest     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Extensions says where the extensions are and what they may do. Programs is nil when the file does not say whether they may bring programs, and Pins
// holds the digest that the extension of a name must have.
type Extensions struct {
	Off        bool
	Dir        string
	Secrets    string
	Programs   *bool
	Pins       map[string]string
	PinnedOnly bool
}

func (e Extensions) zero() bool {
	return !e.Off && e.Dir == "" && e.Secrets == "" && e.Programs == nil && len(e.Pins) == 0 && !e.PinnedOnly
}

// ExtensionName reports whether name can be the name of an extension: a lower-case letter, then at most 31 letters, digits or dashes.
func ExtensionName(name string) bool { return extensionName.MatchString(name) }

// ExtensionDir returns the folder of the extensions, or "" when they are off or have no place: the one of the file, else extensions beside the configuration
// of the user, or beside the file itself on a team server. It is never beside a file that was found in a repository.
func (c *Config) ExtensionDir(env Env, team bool) string {
	switch {
	case c.Extensions.Off:
		return ""
	case c.Extensions.Dir != "":
		return secret.Resolve(c.Dir(), c.Extensions.Dir)
	case !team:
		if p := UserPath(env); p != "" {
			return filepath.Join(filepath.Dir(p), ExtensionsFolder)
		}
	case c.Path != "":
		return filepath.Join(c.Dir(), ExtensionsFolder)
	}
	return ""
}

// ExtensionSecrets returns the folder whose files an extension may name: the one of the file, else extension-secrets beside dir, the folder of the extensions.
func (c *Config) ExtensionSecrets(dir string) string {
	if c.Extensions.Secrets == "" && dir != "" {
		return filepath.Join(filepath.Dir(dir), ExtensionSecretsFolder)
	}
	return secret.Resolve(c.Dir(), c.Extensions.Secrets)
}

func (d *decoder) extensions(p pair, c *Config) {
	f := d.fields(p.val, "extensions", "enabled", "dir", "secrets", "programs", "pins", "pinned_only")
	if ep, ok := f["enabled"]; ok {
		if v, ok := d.boolean(ep, "extensions.enabled"); ok {
			c.Extensions.Off = !v
		}
	}
	for key, dst := range map[string]*string{"dir": &c.Extensions.Dir, "secrets": &c.Extensions.Secrets} {
		if fp, ok := f[key]; ok {
			if v, ok := d.text(fp, "extensions."+key); ok {
				*dst = v
			}
		}
	}
	if fp, ok := f["programs"]; ok {
		if v, ok := d.boolean(fp, "extensions.programs"); ok {
			c.Extensions.Programs = &v
		}
	}
	if fp, ok := f["pinned_only"]; ok {
		if v, ok := d.boolean(fp, "extensions.pinned_only"); ok {
			c.Extensions.PinnedOnly = v
		}
	}
	pp, ok := f["pins"]
	if !ok {
		return
	}
	c.Extensions.Pins = map[string]string{}
	for name, fp := range d.fields(pp.val, "extensions.pins", keysOf(pp.val)...) {
		v, ok := d.text(fp, "extensions.pins."+name)
		switch {
		case !ok:
		case !ExtensionName(name):
			d.fail(fp.line, "extensions.pins: %q cannot be the name of an extension", name)
		case !pinDigest.MatchString(v):
			d.fail(fp.line, "extensions.pins.%s must be sha256: and 64 hex digits, as mitoshi extension list prints it", name)
		default:
			c.Extensions.Pins[name] = v
		}
	}
}
