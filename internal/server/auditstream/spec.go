// Package auditstream sends the audit log to other systems as it is written: at least once, and in the order of each chain.
//
// The audit log itself is the buffer. A stream keeps one mark per tenant chain, the last row that the other side took,
// so nothing is held in memory while that side is down, and what is late is bounded by the retention of the audit log.
package auditstream

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// The kinds of a stream.
const (
	KindSyslog = "syslog"
	KindHTTPS  = "https"
	KindOTLP   = "otlp"
)

// Where a new stream begins: at the newest row, or at the oldest one that the server still has.
const (
	FromNow   = "now"
	FromStart = "start"
)

// MaxStreams is the most streams a server runs.
const MaxStreams = 5

const maxAddress = 512

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	schemePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,31}$`)
)

// Spec is one stream of the configuration file; the token is in a variable or a file, never here.
type Spec struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Address   string `json:"address"`
	TokenEnv  string `json:"token_env"`
	TokenFile string `json:"token_file"`
	Scheme    string `json:"scheme"`
	CAFile    string `json:"ca_file"`
	CertFile  string `json:"cert_file"`
	KeyFile   string `json:"key_file"`
	From      string `json:"from"`
}

// Target is the host of the other side, all that a page or a log says about the address.
func (s Spec) Target() string {
	if s.Kind == KindSyslog {
		return s.Address
	}
	if u, err := url.Parse(s.Address); err == nil {
		return u.Host
	}
	return ""
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

func (s Spec) checkAddress() error {
	if s.Address == "" || len(s.Address) > maxAddress {
		return fmt.Errorf("address is empty or longer than %d characters", maxAddress)
	}
	if s.Kind == KindSyslog {
		host, port, err := net.SplitHostPort(s.Address)
		if n, perr := strconv.Atoi(port); err != nil || perr != nil || host == "" || n < 1 || n > 65535 || strings.ContainsAny(host, "/@ ") {
			return errors.New("address must be host:port, as in siem.example.org:6514")
		}
		return nil
	}
	u, err := url.Parse(s.Address)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("address must be a URL without credentials, query or fragment")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return errors.New("address must be an https URL; http is only for this machine")
	}
	return nil
}

// Validate checks one stream without reading a variable or a file.
func (s Spec) Validate() error {
	if !idPattern.MatchString(s.ID) {
		return errors.New("id must be 1 to 32 lowercase letters, digits or dashes")
	}
	switch s.Kind {
	case KindSyslog, KindHTTPS, KindOTLP:
	default:
		return errors.New(`kind must be "syslog", "https" or "otlp"`)
	}
	if err := s.checkAddress(); err != nil {
		return err
	}
	if s.From != "" && s.From != FromNow && s.From != FromStart {
		return errors.New(`from must be "now" or "start"`)
	}
	if (s.CertFile == "") != (s.KeyFile == "") {
		return errors.New("cert_file and key_file must be set together")
	}
	if s.Kind == KindSyslog && (s.TokenEnv != "" || s.TokenFile != "" || s.Scheme != "") {
		return errors.New("syslog has no token; use cert_file and key_file")
	}
	if s.Kind == KindHTTPS && s.TokenEnv == "" && s.TokenFile == "" {
		return errors.New("https needs token_env or token_file")
	}
	if s.Scheme != "" && !schemePattern.MatchString(s.Scheme) {
		return errors.New("scheme must be one word, as in Bearer")
	}
	return nil
}

// ValidateAll checks every stream and that no two have the same id.
func ValidateAll(list []Spec) error {
	if len(list) > MaxStreams {
		return fmt.Errorf("at most %d streams", MaxStreams)
	}
	seen := map[string]bool{}
	for i, s := range list {
		if err := s.Validate(); err != nil {
			return fmt.Errorf("stream %d: %w", i+1, err)
		}
		if seen[s.ID] {
			return fmt.Errorf("stream %d: the id %q is taken", i+1, s.ID)
		}
		seen[s.ID] = true
	}
	return nil
}
