package s3

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type countingProvider struct {
	calls  atomic.Int32
	expiry func(n int32) time.Time
	err    atomic.Bool
}

func (p *countingProvider) retrieve(context.Context) (credentials, error) {
	n := p.calls.Add(1)
	if p.err.Load() {
		return credentials{}, errors.New("boom")
	}
	return credentials{AccessKeyID: fmt.Sprintf("id%d", n), SecretAccessKey: "s", Expiry: p.expiry(n)}, nil
}

func TestCachedCredentialsRefreshBeforeExpiry(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	p := &countingProvider{expiry: func(int32) time.Time { return clock.now().Add(time.Hour) }}
	c := &cachedCredentials{p: p, now: clock.now}
	ctx := context.Background()
	first, err := c.get(ctx)
	if err != nil || first.AccessKeyID != "id1" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	clock.advance(30 * time.Minute)
	if got, _ := c.get(ctx); got.AccessKeyID != "id1" || p.calls.Load() != 1 {
		t.Fatalf("a fresh credential was fetched again: %+v, %d calls", got, p.calls.Load())
	}
	clock.advance(26 * time.Minute)
	if got, _ := c.get(ctx); got.AccessKeyID != "id2" {
		t.Fatalf("a credential inside the refresh window was reused: %+v", got)
	}
}

func TestCachedCredentialsKeepServingWhileARefreshFailsUntilExpiry(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	p := &countingProvider{expiry: func(int32) time.Time { return clock.now().Add(time.Hour) }}
	c := &cachedCredentials{p: p, now: clock.now}
	ctx := context.Background()
	if _, err := c.get(ctx); err != nil {
		t.Fatal(err)
	}
	p.err.Store(true)
	clock.advance(58 * time.Minute)
	if got, err := c.get(ctx); err != nil || got.AccessKeyID != "id1" {
		t.Fatalf("get = %+v, %v; want the old credential while it is valid", got, err)
	}
	clock.advance(5 * time.Minute)
	if _, err := c.get(ctx); err == nil {
		t.Fatal("an expired credential was served after the refresh failed")
	}
}

func TestStaticCredentialsNeverExpire(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{t: time.Now()}
	c := &cachedCredentials{p: staticProvider{credentials{AccessKeyID: "a", SecretAccessKey: "b"}}, now: clock.now}
	clock.advance(1000 * time.Hour)
	if got, err := c.get(context.Background()); err != nil || got.AccessKeyID != "a" {
		t.Fatalf("get = %+v, %v", got, err)
	}
}

const stsBody = `<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleWithWebIdentityResult>` +
	`<Credentials><AccessKeyId>ASIAWEB</AccessKeyId><SecretAccessKey>websecret</SecretAccessKey><SessionToken>webtoken</SessionToken>` +
	`<Expiration>2026-12-01T11:00:00Z</Expiration></Credentials></AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`

func TestWebIdentityAssumesTheRoleWithTheTokenFile(t *testing.T) {
	t.Parallel()
	var form map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form = map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		_, _ = fmt.Fprint(w, stsBody)
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("jwt-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := envOf(map[string]string{"AWS_WEB_IDENTITY_TOKEN_FILE": file, "AWS_ROLE_ARN": "arn:aws:iam::1:role/mitoshi"})
	p := chainProvider(Config{STSEndpoint: srv.URL}, env, srv.Client(), "eu-west-1", time.Now)
	got, err := p.retrieve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessKeyID != "ASIAWEB" || got.SecretAccessKey != "websecret" || got.SessionToken != "webtoken" || got.Expiry.IsZero() {
		t.Fatalf("credentials = %+v", got)
	}
	if form["Action"] != "AssumeRoleWithWebIdentity" || form["RoleArn"] != "arn:aws:iam::1:role/mitoshi" || form["WebIdentityToken"] != "jwt-value" || form["RoleSessionName"] == "" {
		t.Fatalf("request form = %v", form)
	}
}

func TestWebIdentityErrorNamesTheCodeAndNeverTheToken(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `<ErrorResponse><Error><Code>AccessDenied</Code><Message>not allowed</Message></Error></ErrorResponse>`)
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "token")
	_ = os.WriteFile(file, []byte("secret-jwt"), 0o600)
	env := envOf(map[string]string{"AWS_WEB_IDENTITY_TOKEN_FILE": file, "AWS_ROLE_ARN": "arn:r"})
	_, err := chainProvider(Config{STSEndpoint: srv.URL}, env, srv.Client(), "us-east-1", time.Now).retrieve(context.Background())
	if err == nil || !strings.Contains(err.Error(), "AccessDenied") || strings.Contains(err.Error(), "secret-jwt") {
		t.Fatalf("err = %v", err)
	}
}

func TestIMDSv2FetchesATokenThenTheRoleCredentials(t *testing.T) {
	t.Parallel()
	var steps []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		steps = append(steps, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/latest/api/token":
			if r.Header.Get("X-aws-ec2-metadata-token-ttl-seconds") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = fmt.Fprint(w, "imds-token")
		case r.Header.Get("X-aws-ec2-metadata-token") != "imds-token":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/latest/meta-data/iam/security-credentials/":
			_, _ = fmt.Fprint(w, "mitoshi-role\n")
		case r.URL.Path == "/latest/meta-data/iam/security-credentials/mitoshi-role":
			_, _ = fmt.Fprint(w, `{"Code":"Success","AccessKeyId":"ASIAIMDS","SecretAccessKey":"imdssecret","Token":"imdstoken","Expiration":"2026-12-01T11:00:00Z"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	env := envOf(map[string]string{"AWS_EC2_METADATA_SERVICE_ENDPOINT": srv.URL})
	got, err := chainProvider(Config{}, env, srv.Client(), "us-east-1", time.Now).retrieve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessKeyID != "ASIAIMDS" || got.SessionToken != "imdstoken" || got.Expiry.IsZero() {
		t.Fatalf("credentials = %+v", got)
	}
	if len(steps) != 3 || steps[0] != "PUT /latest/api/token" {
		t.Fatalf("steps = %v", steps)
	}
}

func TestChainPrefersEnvironmentKeysThenWebIdentityThenIMDS(t *testing.T) {
	t.Parallel()
	web := map[string]string{"AWS_WEB_IDENTITY_TOKEN_FILE": "/t", "AWS_ROLE_ARN": "arn:r"}
	withKeys := map[string]string{"AWS_ACCESS_KEY_ID": "id", "AWS_SECRET_ACCESS_KEY": "s", "AWS_SESSION_TOKEN": "tok", "AWS_WEB_IDENTITY_TOKEN_FILE": "/t", "AWS_ROLE_ARN": "arn:r"}
	hc := http.DefaultClient
	if _, ok := chainProvider(Config{}, envOf(withKeys), hc, "r", time.Now).(staticProvider); !ok {
		t.Error("environment keys did not win")
	}
	if _, ok := chainProvider(Config{}, envOf(web), hc, "r", time.Now).(webIdentityProvider); !ok {
		t.Error("web identity was not selected")
	}
	if _, ok := chainProvider(Config{}, envOf(nil), hc, "r", time.Now).(imdsProvider); !ok {
		t.Error("instance metadata was not the fallback")
	}
	if _, err := chainProvider(Config{}, envOf(map[string]string{"AWS_EC2_METADATA_DISABLED": "true"}), hc, "r", time.Now).retrieve(context.Background()); err == nil {
		t.Error("disabled instance metadata still resolved")
	}
}
