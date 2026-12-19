package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/blobtest"
)

type seen struct {
	method string
	path   string
	query  url.Values
	header http.Header
	body   int
}

type stub struct {
	mu   sync.Mutex
	reqs []seen
	srv  *httptest.Server
}

func newStub(t *testing.T) *stub {
	t.Helper()
	st := &stub{}
	st.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		st.mu.Lock()
		st.reqs = append(st.reqs, seen{method: r.Method, path: r.URL.Path, query: r.URL.Query(), header: r.Header.Clone(), body: int(n)})
		st.mu.Unlock()
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && q.Has("uploads"):
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><InitiateMultipartUploadResult><Bucket>b</Bucket><Key>k</Key><UploadId>up1</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == http.MethodPut && q.Has("partNumber"):
			w.Header().Set("ETag", `"etag`+q.Get("partNumber")+`"`)
		case r.Method == http.MethodPost && q.Has("uploadId"):
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><CompleteMultipartUploadResult><Bucket>b</Bucket><Key>k</Key><ETag>"x"</ETag></CompleteMultipartUploadResult>`)
		case r.Method == http.MethodGet && !q.Has("list-type"):
			w.Header().Set("Content-Range", "bytes 2-5/10")
			w.Header().Set("Content-Length", "4")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, "2345")
		case r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>pre/t/o/k/a</Key><Size>3</Size></Contents><Contents><Key>pre/bad key</Key><Size>1</Size></Contents></ListBucketResult>`)
		case r.Method == http.MethodHead:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(st.srv.Close)
	return st
}

func (st *stub) all() []seen {
	st.mu.Lock()
	defer st.mu.Unlock()
	return append([]seen(nil), st.reqs...)
}

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func newStore(t *testing.T, st *stub, c Config) *Store {
	t.Helper()
	c.Bucket, c.Endpoint, c.PathStyle, c.Region = "b", st.srv.URL, true, "eu-west-1"
	if c.Credentials == "" {
		c.Credentials = CredentialsStatic
		c.AccessKeyIDEnv, c.SecretAccessKeyEnv = "AK", "SK"
		c.Getenv = envOf(map[string]string{"AK": "AKIDTESTEXAMPLE", "SK": "super-secret-value"})
	}
	s, err := New(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPutSendsTheKMSHeadersWhenSSEIsKMS(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{SSE: SSEKMS, KMSKeyID: "alias/mitoshi", Prefix: "pre"})
	if _, err := s.Put(context.Background(), "t/o/k/a", strings.NewReader("abc"), blob.PutOptions{ContentType: "text/plain"}); err != nil {
		t.Fatal(err)
	}
	reqs := st.all()
	if len(reqs) != 1 || reqs[0].method != http.MethodPut {
		t.Fatalf("requests = %+v", reqs)
	}
	h := reqs[0].header
	if got := h.Get("X-Amz-Server-Side-Encryption"); got != "aws:kms" {
		t.Errorf("encryption header = %q", got)
	}
	if got := h.Get("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id"); got != "alias/mitoshi" {
		t.Errorf("kms key header = %q", got)
	}
	if reqs[0].path != "/b/pre/t/o/k/a" {
		t.Errorf("path = %q, want the prefix applied", reqs[0].path)
	}
	if got := h.Get("Content-Type"); got != "text/plain" {
		t.Errorf("content type = %q", got)
	}
}

func TestPutSendsAES256ForSSES3AndNothingForNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ sse, want string }{{SSES3, "AES256"}, {SSENone, ""}, {"", ""}} {
		st := newStub(t)
		s := newStore(t, st, Config{SSE: c.sse})
		if _, err := s.Put(context.Background(), "t/o/k/a", strings.NewReader("abc"), blob.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		if got := st.all()[0].header.Get("X-Amz-Server-Side-Encryption"); got != c.want {
			t.Errorf("sse %q: header %q, want %q", c.sse, got, c.want)
		}
		if got := st.all()[0].header.Get("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id"); got != "" {
			t.Errorf("sse %q: unexpected key id %q", c.sse, got)
		}
	}
}

func TestLargePutIsMultipartWithKMSOnTheCreateCall(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{SSE: SSEKMS, KMSKeyID: "k1", PartSize: minPartSize})
	info, err := s.Put(context.Background(), "t/o/k/big", bytes.NewReader(make([]byte, minPartSize+10)), blob.PutOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != minPartSize+10 {
		t.Fatalf("size = %d", info.Size)
	}
	var create, parts, complete int
	for _, r := range st.all() {
		switch {
		case r.method == http.MethodPost && r.query.Has("uploads"):
			create++
			if r.header.Get("X-Amz-Server-Side-Encryption") != "aws:kms" || r.header.Get("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id") != "k1" {
				t.Errorf("multipart create lacks the KMS headers: %v", r.header)
			}
		case r.method == http.MethodPut && r.query.Has("partNumber"):
			parts++
		case r.method == http.MethodPost && r.query.Has("uploadId"):
			complete++
		}
	}
	if create != 1 || parts != 2 || complete != 1 {
		t.Fatalf("create=%d parts=%d complete=%d, want 1, 2, 1", create, parts, complete)
	}
}

func TestPutOfExactlyOnePartIsASingleMultipartPart(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{PartSize: minPartSize})
	if _, err := s.Put(context.Background(), "t/o/k/exact", bytes.NewReader(make([]byte, minPartSize)), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	parts := 0
	for _, r := range st.all() {
		if r.method == http.MethodPut && r.query.Has("partNumber") {
			parts++
		}
	}
	if parts != 1 {
		t.Fatalf("parts = %d, want 1", parts)
	}
}

func TestGetSendsARangeAndReadsTheTotalSize(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{})
	rc, info, err := s.Get(context.Background(), "t/o/k/a", blob.Range{Off: 2, Len: 4})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "2345" || info.Size != 10 {
		t.Fatalf("got %q size %d", b, info.Size)
	}
	if got := st.all()[0].header.Get("Range"); got != "bytes=2-5" {
		t.Fatalf("Range = %q", got)
	}
}

func TestHeadOfAMissingKeyIsNotFound(t *testing.T) {
	t.Parallel()
	s := newStore(t, newStub(t), Config{})
	if _, err := s.Head(context.Background(), "t/o/k/none"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("Head = %v", err)
	}
}

func TestListStripsThePrefixAndSkipsKeysTheStoreCouldNotWrite(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{Prefix: "/pre/"})
	var keys []string
	for info, err := range s.List(context.Background(), "t/o/") {
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, info.Key)
	}
	if len(keys) != 1 || keys[0] != "t/o/k/a" {
		t.Fatalf("keys = %v", keys)
	}
	if got := st.all()[0].query.Get("prefix"); got != "pre/t/o/" {
		t.Fatalf("prefix = %q", got)
	}
}

func TestPresignIsBoundToItsKeyAndExpires(t *testing.T) {
	t.Parallel()
	s := newStore(t, newStub(t), Config{})
	ctx := context.Background()
	opt := blob.PresignOptions{ContentType: "text/plain", Filename: "run 1/../log.txt"}
	u1, err := s.Presign(ctx, "t/o/k/a", 0, opt)
	if err != nil {
		t.Fatal(err)
	}
	u2, err := s.Presign(ctx, "t/o/k/b", 0, opt)
	if err != nil {
		t.Fatal(err)
	}
	p1, _ := url.Parse(u1)
	p2, _ := url.Parse(u2)
	if !strings.HasSuffix(p1.Path, "/t/o/k/a") || !strings.HasSuffix(p2.Path, "/t/o/k/b") {
		t.Fatalf("paths %q %q", p1.Path, p2.Path)
	}
	q := p1.Query()
	if q.Get("X-Amz-Expires") != "120" {
		t.Errorf("default ttl = %q, want 120", q.Get("X-Amz-Expires"))
	}
	if q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Signature") == p2.Query().Get("X-Amz-Signature") {
		t.Error("the signature is missing or shared between two keys")
	}
	if got := q.Get("response-content-type"); got != "text/plain" {
		t.Errorf("response-content-type = %q", got)
	}
	if got := q.Get("response-content-disposition"); got != `attachment; filename="run_1_.._log.txt"` {
		t.Errorf("response-content-disposition = %q", got)
	}
	if strings.Contains(u1, "super-secret-value") {
		t.Error("the URL leaks the secret key")
	}
	tooLong, err := s.Presign(ctx, "t/o/k/a", time.Hour, opt)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustQuery(t, tooLong).Get("X-Amz-Expires"); got != "300" {
		t.Errorf("ttl above the maximum signed as %q, want 300", got)
	}
	short, err := s.Presign(ctx, "t/o/k/a", 30*time.Second, blob.PresignOptions{})
	if err != nil {
		t.Fatal(err)
	}
	q = mustQuery(t, short)
	if q.Get("X-Amz-Expires") != "30" || q.Get("response-content-type") != "application/octet-stream" {
		t.Errorf("short presign query = %v", q)
	}
	if _, err := s.Presign(ctx, "../x", 0, opt); !errors.Is(err, blob.ErrInvalidKey) {
		t.Errorf("Presign of an invalid key: %v", err)
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func TestStaticCredentialsComeFromTheNamedVariablesAndStayOutOfErrors(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{})
	if _, err := s.Put(context.Background(), "t/o/k/a", strings.NewReader("x"), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	auth := st.all()[0].header.Get("Authorization")
	if !strings.Contains(auth, "Credential=AKIDTESTEXAMPLE/") {
		t.Errorf("Authorization = %q, want the access key id from the named variable", auth)
	}
	if strings.Contains(auth, "super-secret-value") {
		t.Error("the secret key appears in the Authorization header")
	}
	_, err := New(context.Background(), Config{
		Bucket: "b", Credentials: CredentialsStatic, AccessKeyIDEnv: "MY_AK", SecretAccessKeyEnv: "MY_SK",
		Getenv: envOf(map[string]string{"MY_AK": "visible-id"}),
	})
	if err == nil || !strings.Contains(err.Error(), "MY_SK") {
		t.Fatalf("missing variable: %v, want an error naming MY_SK", err)
	}
	if strings.Contains(err.Error(), "visible-id") {
		t.Errorf("the error leaks the access key id: %v", err)
	}
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	good := Config{Bucket: "b"}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]Config{
		"no bucket":            {},
		"bad prefix":           {Bucket: "b", Prefix: "a/../b"},
		"unknown credentials":  {Bucket: "b", Credentials: "magic"},
		"chain with key names": {Bucket: "b", Credentials: CredentialsChain, AccessKeyIDEnv: "A"},
		"static without names": {Bucket: "b", Credentials: CredentialsStatic},
		"unknown sse":          {Bucket: "b", SSE: "rot13"},
		"kms key without kms":  {Bucket: "b", SSE: SSES3, KMSKeyID: "k"},
		"tiny part":            {Bucket: "b", PartSize: 1024},
	}
	for name, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestS3StoreMeetsTheContractAgainstAnEmulator(t *testing.T) {
	endpoint := os.Getenv("MITOSHI_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("MITOSHI_TEST_S3_ENDPOINT not set")
	}
	bucket := os.Getenv("MITOSHI_TEST_S3_BUCKET")
	if bucket == "" {
		bucket = "mitoshi-test"
	}
	blobtest.Run(t, func(t *testing.T) blob.Store {
		s, err := New(context.Background(), Config{
			Bucket: bucket, Endpoint: endpoint, PathStyle: true, Region: os.Getenv("MITOSHI_TEST_S3_REGION"),
			Credentials: CredentialsStatic, AccessKeyIDEnv: "MITOSHI_TEST_S3_ACCESS_KEY_ID", SecretAccessKeyEnv: "MITOSHI_TEST_S3_SECRET_ACCESS_KEY",
			SSE: SSENone, PartSize: minPartSize, Prefix: fmt.Sprintf("contract-%d", time.Now().UnixNano()),
		})
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func TestRequestsRetryOnServerErrorsAndStopOnClientErrors(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		switch {
		case r.URL.Path == "/b/t/o/k/flaky" && n < 3:
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.URL.Path == "/b/t/o/k/denied":
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>no</Message></Error>`)
		}
	}))
	defer srv.Close()
	s := newStore(t, &stub{srv: srv}, Config{})
	if _, err := s.Put(context.Background(), "t/o/k/flaky", strings.NewReader("x"), blob.PutOptions{}); err != nil {
		t.Fatalf("flaky put: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("hits = %d, want 3 (two 503 then success)", hits.Load())
	}
	hits.Store(0)
	_, err := s.Put(context.Background(), "t/o/k/denied", strings.NewReader("x"), blob.PutOptions{})
	if err == nil || !strings.Contains(err.Error(), "AccessDenied") || hits.Load() != 1 {
		t.Fatalf("denied put: err %v after %d hits", err, hits.Load())
	}
}

func TestVirtualHostedAddressingPutsTheBucketInTheHost(t *testing.T) {
	t.Parallel()
	s, err := New(context.Background(), Config{
		Bucket: "my-bucket", Region: "eu-west-1", Credentials: CredentialsStatic, AccessKeyIDEnv: "AK", SecretAccessKeyEnv: "SK",
		Getenv: envOf(map[string]string{"AK": "id", "SK": "secret"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.Presign(context.Background(), "t/o/k/a", 0, blob.PresignOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "https://my-bucket.s3.eu-west-1.amazonaws.com/t/o/k/a?") {
		t.Fatalf("virtual-hosted URL = %s", u)
	}
	dotted, err := New(context.Background(), Config{
		Bucket: "my.bucket", Region: "eu-west-1", Credentials: CredentialsStatic, AccessKeyIDEnv: "AK", SecretAccessKeyEnv: "SK",
		Getenv: envOf(map[string]string{"AK": "id", "SK": "secret"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	u, _ = dotted.Presign(context.Background(), "t/o/k/a", 0, blob.PresignOptions{})
	if !strings.HasPrefix(u, "https://s3.eu-west-1.amazonaws.com/my.bucket/t/o/k/a?") {
		t.Fatalf("a dotted bucket must use path style: %s", u)
	}
	custom, err := New(context.Background(), Config{
		Bucket: "assets", Endpoint: "https://acct.r2.example.com", Region: "auto", PathStyle: true, Credentials: CredentialsStatic,
		AccessKeyIDEnv: "AK", SecretAccessKeyEnv: "SK", Getenv: envOf(map[string]string{"AK": "id", "SK": "secret"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	u, _ = custom.Presign(context.Background(), "t/o/k/a", 0, blob.PresignOptions{})
	if !strings.HasPrefix(u, "https://acct.r2.example.com/assets/t/o/k/a?") {
		t.Fatalf("custom endpoint URL = %s", u)
	}
}

func TestCompleteMultipartErrorInsideA200BodyFailsThePut(t *testing.T) {
	t.Parallel()
	var aborted atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		_, _ = io.Copy(io.Discard, r.Body)
		switch {
		case r.Method == http.MethodPost && q.Has("uploads"):
			_, _ = io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>u</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == http.MethodPut:
			w.Header().Set("ETag", `"e"`)
		case r.Method == http.MethodPost:
			_, _ = io.WriteString(w, `<Error><Code>InternalError</Code><Message>try again</Message></Error>`)
		case r.Method == http.MethodDelete:
			aborted.Store(true)
		}
	}))
	defer srv.Close()
	s := newStore(t, &stub{srv: srv}, Config{PartSize: minPartSize})
	_, err := s.Put(context.Background(), "t/o/k/big", bytes.NewReader(make([]byte, minPartSize+1)), blob.PutOptions{})
	if err == nil || !strings.Contains(err.Error(), "InternalError") || !aborted.Load() {
		t.Fatalf("err = %v, aborted = %v", err, aborted.Load())
	}
}

func TestSessionTokenIsSignedIntoRequests(t *testing.T) {
	t.Parallel()
	st := newStub(t)
	s := newStore(t, st, Config{})
	s.creds = &cachedCredentials{p: staticProvider{credentials{AccessKeyID: "ASIA", SecretAccessKey: "s", SessionToken: "sess"}}, now: time.Now}
	if _, err := s.Put(context.Background(), "t/o/k/a", strings.NewReader("x"), blob.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	h := st.all()[0].header
	if h.Get("X-Amz-Security-Token") != "sess" || !strings.Contains(h.Get("Authorization"), "x-amz-security-token") {
		t.Fatalf("headers = %v", h)
	}
}
