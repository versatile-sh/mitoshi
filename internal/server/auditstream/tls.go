package auditstream

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

const maxCAFile = 1 << 20

func (s Spec) tlsConfig() (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if s.Kind == KindSyslog {
		host, _, err := net.SplitHostPort(s.Address)
		if err != nil {
			return nil, err
		}
		cfg.ServerName = host
	}
	if s.CAFile != "" {
		info, err := os.Stat(s.CAFile)
		if err != nil || info.Size() > maxCAFile {
			return nil, errors.New("ca_file cannot be read")
		}
		pem, err := os.ReadFile(s.CAFile)
		if err != nil {
			return nil, errors.New("ca_file cannot be read")
		}
		cfg.RootCAs = x509.NewCertPool()
		if !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("ca_file holds no certificate")
		}
	}
	if s.CertFile != "" {
		cfg.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			pair, err := tls.LoadX509KeyPair(s.CertFile, s.KeyFile)
			if err != nil {
				return nil, errors.New("cert_file and key_file cannot be used")
			}
			return &pair, nil
		}
		if _, err := cfg.GetClientCertificate(nil); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func (s Spec) transport() (http.RoundTripper, error) {
	cfg, err := s.tlsConfig()
	if err != nil {
		return nil, fmt.Errorf("audit stream %s: %w", s.ID, err)
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment, TLSClientConfig: cfg, ForceAttemptHTTP2: true, MaxIdleConns: 2, IdleConnTimeout: 90 * time.Second,
		TLSHandshakeTimeout: dialTimeout, DialContext: (&net.Dialer{Timeout: dialTimeout}).DialContext,
	}, nil
}
