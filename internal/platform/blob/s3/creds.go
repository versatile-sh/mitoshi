package s3

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	refreshSkew       = 5 * time.Minute
	metadataTimeout   = 2 * time.Second
	defaultIMDS       = "http://169.254.169.254"
	maxCredentialBody = 1 << 20
	stsVersion        = "2011-06-15"
	stsDuration       = "3600"
)

type provider interface {
	retrieve(ctx context.Context) (credentials, error)
}

type cachedCredentials struct {
	p   provider
	now func() time.Time
	mu  sync.Mutex
	cur credentials
	ok  bool
}

func (c *cachedCredentials) get(ctx context.Context) (credentials, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ok && (c.cur.Expiry.IsZero() || c.now().Add(refreshSkew).Before(c.cur.Expiry)) {
		return c.cur, nil
	}
	cur, err := c.p.retrieve(ctx)
	if err != nil {
		if c.ok && c.now().Before(c.cur.Expiry) {
			return c.cur, nil
		}
		return credentials{}, err
	}
	c.cur, c.ok = cur, true
	return cur, nil
}

type staticProvider struct{ c credentials }

func (s staticProvider) retrieve(context.Context) (credentials, error) { return s.c, nil }

type webIdentityProvider struct {
	hc          *http.Client
	endpoint    string
	tokenFile   string
	roleARN     string
	sessionName string
	now         func() time.Time
}

type stsResponse struct {
	Credentials struct {
		AccessKeyID     string `xml:"AccessKeyId"`
		SecretAccessKey string `xml:"SecretAccessKey"`
		SessionToken    string `xml:"SessionToken"`
		Expiration      string `xml:"Expiration"`
	} `xml:"AssumeRoleWithWebIdentityResult>Credentials"`
}

type stsError struct {
	Code    string `xml:"Error>Code"`
	Message string `xml:"Error>Message"`
}

func (w webIdentityProvider) retrieve(ctx context.Context) (credentials, error) {
	token, err := os.ReadFile(w.tokenFile)
	if err != nil {
		return credentials{}, errors.New("s3: web identity token file is not readable")
	}
	form := url.Values{
		"Action": {"AssumeRoleWithWebIdentity"}, "Version": {stsVersion}, "RoleArn": {w.roleARN},
		"RoleSessionName": {w.sessionName}, "WebIdentityToken": {strings.TrimSpace(string(token))}, "DurationSeconds": {stsDuration},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return credentials{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := w.hc.Do(req)
	if err != nil {
		return credentials{}, fmt.Errorf("s3: sts request failed: %w", scrubURLError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCredentialBody))
	if err != nil {
		return credentials{}, err
	}
	if resp.StatusCode != http.StatusOK {
		var e stsError
		_ = xml.Unmarshal(body, &e)
		return credentials{}, fmt.Errorf("s3: assume role with web identity: status %d code %s", resp.StatusCode, e.Code)
	}
	var out stsResponse
	if err := xml.Unmarshal(body, &out); err != nil || out.Credentials.AccessKeyID == "" || out.Credentials.SecretAccessKey == "" {
		return credentials{}, errors.New("s3: assume role with web identity: unreadable response")
	}
	exp, err := time.Parse(time.RFC3339, out.Credentials.Expiration)
	if err != nil {
		exp = w.now().Add(time.Hour)
	}
	return credentials{AccessKeyID: out.Credentials.AccessKeyID, SecretAccessKey: out.Credentials.SecretAccessKey, SessionToken: out.Credentials.SessionToken, Expiry: exp}, nil
}

type imdsProvider struct {
	hc       *http.Client
	endpoint string
}

type imdsCredentials struct {
	Code            string
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string
	Token           string
	Expiration      time.Time
}

func (m imdsProvider) call(ctx context.Context, method, path, token string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, m.endpoint+path, nil)
	if err != nil {
		return "", err
	}
	if method == http.MethodPut {
		req.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")
	} else {
		req.Header.Set("X-aws-ec2-metadata-token", token)
	}
	resp, err := m.hc.Do(req)
	if err != nil {
		return "", errors.New("s3: instance metadata service is not reachable")
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCredentialBody))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("s3: instance metadata service: status %d", resp.StatusCode)
	}
	return string(body), nil
}

func (m imdsProvider) retrieve(ctx context.Context) (credentials, error) {
	token, err := m.call(ctx, http.MethodPut, "/latest/api/token", "")
	if err != nil {
		return credentials{}, err
	}
	roles, err := m.call(ctx, http.MethodGet, "/latest/meta-data/iam/security-credentials/", token)
	if err != nil {
		return credentials{}, err
	}
	role, _, _ := strings.Cut(strings.TrimSpace(roles), "\n")
	if role == "" {
		return credentials{}, errors.New("s3: instance metadata service: no role attached")
	}
	raw, err := m.call(ctx, http.MethodGet, "/latest/meta-data/iam/security-credentials/"+url.PathEscape(strings.TrimSpace(role)), token)
	if err != nil {
		return credentials{}, err
	}
	var out imdsCredentials
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out.AccessKeyID == "" || out.SecretAccessKey == "" || (out.Code != "" && out.Code != "Success") {
		return credentials{}, errors.New("s3: instance metadata service: unreadable credentials")
	}
	return credentials{AccessKeyID: out.AccessKeyID, SecretAccessKey: out.SecretAccessKey, SessionToken: out.Token, Expiry: out.Expiration}, nil
}

func scrubURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func chainProvider(c Config, getenv func(string) string, hc *http.Client, region string, now func() time.Time) provider {
	if id, secret := getenv("AWS_ACCESS_KEY_ID"), getenv("AWS_SECRET_ACCESS_KEY"); id != "" && secret != "" {
		return staticProvider{credentials{AccessKeyID: id, SecretAccessKey: secret, SessionToken: getenv("AWS_SESSION_TOKEN")}}
	}
	if file, role := getenv("AWS_WEB_IDENTITY_TOKEN_FILE"), getenv("AWS_ROLE_ARN"); file != "" && role != "" {
		name := getenv("AWS_ROLE_SESSION_NAME")
		if name == "" {
			name = "mitoshi"
		}
		endpoint := c.STSEndpoint
		if endpoint == "" {
			endpoint = "https://sts." + region + ".amazonaws.com"
		}
		return webIdentityProvider{hc: hc, endpoint: endpoint, tokenFile: file, roleARN: role, sessionName: name, now: now}
	}
	if strings.EqualFold(getenv("AWS_EC2_METADATA_DISABLED"), "true") {
		return failingProvider{errors.New("s3: no credentials: set the web identity variables, static credentials or enable instance metadata")}
	}
	endpoint := getenv("AWS_EC2_METADATA_SERVICE_ENDPOINT")
	if endpoint == "" {
		endpoint = defaultIMDS
	}
	return imdsProvider{hc: hc, endpoint: strings.TrimRight(endpoint, "/")}
}

type failingProvider struct{ err error }

func (f failingProvider) retrieve(context.Context) (credentials, error) { return credentials{}, f.err }
