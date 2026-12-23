// Package s3 is the blob adapter for Amazon S3 and S3-compatible stores, a standard-library client with SigV4 signing.
package s3

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

// Credential sources and server-side encryption modes of Config.
const (
	CredentialsChain  = "chain"
	CredentialsStatic = "static"
	SSENone           = "none"
	SSES3             = "s3"
	SSEKMS            = "kms"
)

// Presign limits in seconds: the default lifetime of a signed URL and the longest one the adapter signs.
const (
	DefaultPresignTTL = 120
	MaxPresignTTL     = 300
)

const (
	minPartSize     = 5 << 20
	defaultPartSize = 8 << 20
	maxParts        = 10000
	defaultAttempts = 5
	maxErrorBody    = 64 << 10
	maxListBody     = 16 << 20
	baseBackoff     = 100 * time.Millisecond
	maxBackoff      = 2 * time.Second
	abortTimeout    = 30 * time.Second
	defaultRegion   = "us-east-1"
)

// Config selects the bucket, the credentials and the encryption of one S3 store; secrets are environment variable names.
type Config struct {
	Bucket             string
	Prefix             string
	Region             string
	Endpoint           string
	PathStyle          bool
	Credentials        string
	AccessKeyIDEnv     string
	SecretAccessKeyEnv string
	SSE                string
	KMSKeyID           string
	PartSize           int64
	STSEndpoint        string
	MaxAttempts        int
	HTTPClient         *http.Client
	Getenv             func(string) string
}

// Validate checks a Config the same way New does, without reaching the network or the environment.
func (c Config) Validate() error {
	if c.Bucket == "" {
		return errors.New("s3: bucket is required")
	}
	if c.Prefix != "" {
		if err := blob.ValidKey(strings.Trim(c.Prefix, "/")); err != nil {
			return errors.New("s3: prefix holds a forbidden character")
		}
	}
	switch c.Credentials {
	case "", CredentialsChain:
		if c.AccessKeyIDEnv != "" || c.SecretAccessKeyEnv != "" {
			return errors.New("s3: credentials chain takes no access key variables")
		}
	case CredentialsStatic:
		if c.AccessKeyIDEnv == "" || c.SecretAccessKeyEnv == "" {
			return errors.New("s3: static credentials need access_key_id_env and secret_access_key_env")
		}
	default:
		return fmt.Errorf("s3: credentials must be chain or static, got %q", c.Credentials)
	}
	switch c.SSE {
	case "", SSENone, SSES3:
		if c.KMSKeyID != "" {
			return errors.New("s3: kms_key_id needs sse: kms")
		}
	case SSEKMS:
	default:
		return fmt.Errorf("s3: sse must be none, s3 or kms, got %q", c.SSE)
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return errors.New("s3: endpoint must be an http(s) URL without credentials")
		}
	}
	if c.PartSize != 0 && c.PartSize < minPartSize {
		return fmt.Errorf("s3: part size must be at least %d bytes", minPartSize)
	}
	return nil
}

// Store is a blob.Store over one bucket and key prefix.
type Store struct {
	hc       *http.Client
	creds    *cachedCredentials
	base     *url.URL
	virtual  bool
	bucket   string
	prefix   string
	region   string
	sse      string
	kms      string
	part     int64
	attempts int
	now      func() time.Time
}

var _ blob.Store = (*Store)(nil)

// New builds the client; credentials are resolved on first use, so New does not reach the network.
func New(_ context.Context, c Config) (*Store, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	getenv := c.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	region := c.Region
	if region == "" {
		region = defaultRegion
	}
	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Transport: defaultTransport(), CheckRedirect: outbound.NoRedirect}
	}
	s := &Store{hc: hc, bucket: c.Bucket, region: region, part: c.PartSize, attempts: c.MaxAttempts, now: time.Now}
	if s.part == 0 {
		s.part = defaultPartSize
	}
	if s.attempts <= 0 {
		s.attempts = defaultAttempts
	}
	if p := strings.Trim(c.Prefix, "/"); p != "" {
		s.prefix = p + "/"
	}
	switch c.SSE {
	case SSES3:
		s.sse = "AES256"
	case SSEKMS:
		s.sse, s.kms = "aws:kms", c.KMSKeyID
	}
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = "https://s3." + region + ".amazonaws.com"
	}
	base, err := url.Parse(endpoint)
	if err != nil {
		return nil, errors.New("s3: endpoint is not a URL")
	}
	s.base = base
	s.virtual = !c.PathStyle && dnsBucket(c.Bucket) && !isLocalHost(base.Hostname())
	var p provider
	if c.Credentials == CredentialsStatic {
		id, secret := getenv(c.AccessKeyIDEnv), getenv(c.SecretAccessKeyEnv)
		if id == "" || secret == "" {
			return nil, fmt.Errorf("s3: static credentials: %s and %s must both be set", c.AccessKeyIDEnv, c.SecretAccessKeyEnv)
		}
		p = staticProvider{credentials{AccessKeyID: id, SecretAccessKey: secret}}
	} else {
		p = chainProvider(c, getenv, hc, region, s.clock)
	}
	s.creds = &cachedCredentials{p: p, now: s.clock}
	return s, nil
}

func (s *Store) clock() time.Time { return s.now() }

func defaultTransport() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = time.Minute
	return t
}

func dnsBucket(b string) bool {
	if len(b) < 3 || len(b) > 63 {
		return false
	}
	for _, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return b[0] != '-' && b[len(b)-1] != '-'
}

func isLocalHost(h string) bool {
	return h == "localhost" || net.ParseIP(h) != nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func (s *Store) objectKey(key string) (string, error) {
	if err := blob.ValidKey(key); err != nil {
		return "", err
	}
	return s.prefix + key, nil
}

func (s *Store) target(objKey string, q url.Values) *url.URL {
	u := *s.base
	path := ""
	if s.virtual {
		u.Host = s.bucket + "." + s.base.Host
		path = "/" + objKey
	} else {
		path = "/" + s.bucket
		if objKey != "" {
			path += "/" + objKey
		}
	}
	u.Path, u.RawPath = path, uriEncode(path, false)
	u.RawQuery = canonicalQuery(q)
	return &u
}

type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("s3: status %d", e.Status)
	}
	return fmt.Sprintf("s3: status %d: %s: %s", e.Status, e.Code, e.Message)
}

func parseAPIError(status int, body []byte) *apiError {
	e := &apiError{Status: status}
	var x struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if xml.Unmarshal(body, &x) == nil {
		e.Code, e.Message = x.Code, x.Message
	}
	return e
}

func mapErr(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.Code == "NoSuchKey" || ae.Code == "NotFound" || (ae.Status == http.StatusNotFound && ae.Code == ""):
		return blob.ErrNotFound
	case ae.Status == http.StatusRequestedRangeNotSatisfiable || ae.Code == "InvalidRange":
		return blob.ErrRange
	}
	return err
}

func retryable(err error, status int) bool {
	if err != nil {
		return true
	}
	return status == http.StatusTooManyRequests || status >= 500 || status == http.StatusRequestTimeout
}

func backoff(attempt int) time.Duration {
	d := baseBackoff << min(attempt, 5)
	d = min(d, maxBackoff)
	var b [2]byte
	_, _ = rand.Read(b[:])
	return d/2 + time.Duration(binary.BigEndian.Uint16(b[:]))*(d/2)/65536
}

type call struct {
	method string
	key    string
	query  url.Values
	header http.Header
	body   []byte
}

func (s *Store) do(ctx context.Context, c call) (*http.Response, error) {
	var last error
	for attempt := 0; attempt < s.attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		resp, err := s.once(ctx, c)
		if err == nil && resp.StatusCode < 300 {
			return resp, nil
		}
		status := 0
		if err == nil {
			status = resp.StatusCode
			body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
			_ = resp.Body.Close()
			err = parseAPIError(status, body)
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var pe *permanentError
		if errors.As(err, &pe) {
			return nil, err
		}
		last = err
		if !retryable(nil, status) && status != 0 {
			return nil, err
		}
	}
	return nil, last
}

func (s *Store) once(ctx context.Context, c call) (*http.Response, error) {
	creds, err := s.creds.get(ctx)
	if err != nil {
		return nil, &permanentError{err}
	}
	var body io.Reader
	if c.body != nil {
		body = bytes.NewReader(c.body)
	}
	req, err := http.NewRequestWithContext(ctx, c.method, s.target(c.key, c.query).String(), body)
	if err != nil {
		return nil, err
	}
	for k, vs := range c.header {
		req.Header[k] = append([]string(nil), vs...)
	}
	if c.body != nil {
		req.ContentLength = int64(len(c.body))
	}
	hash := emptyHash
	if len(c.body) > 0 {
		hash = hashHex(c.body)
	}
	signRequest(req, hash, creds, s.region, s.now())
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, scrubURLError(err)
	}
	return resp, nil
}

type permanentError struct{ error }

func (e *permanentError) Unwrap() error { return e.error }

func (s *Store) encryptionHeaders(h http.Header) {
	if s.sse == "" {
		return
	}
	h.Set("X-Amz-Server-Side-Encryption", s.sse)
	if s.kms != "" {
		h.Set("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id", s.kms)
	}
}

func (s *Store) send(ctx context.Context, c call) (*http.Response, error) {
	resp, err := s.do(ctx, c)
	if err != nil {
		var pe *permanentError
		if errors.As(err, &pe) {
			return nil, pe.error
		}
		return nil, mapErr(err)
	}
	return resp, nil
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
}

// Put stores the object in one request when it fits in a part and as a multipart upload otherwise.
func (s *Store) Put(ctx context.Context, key string, r io.Reader, opt blob.PutOptions) (blob.Info, error) {
	ok, err := s.objectKey(key)
	if err != nil {
		return blob.Info{}, err
	}
	buf := make([]byte, s.part)
	n, err := io.ReadFull(r, buf)
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		h := http.Header{}
		s.encryptionHeaders(h)
		if opt.ContentType != "" {
			h.Set("Content-Type", opt.ContentType)
		}
		body := buf[:n]
		if n == 0 {
			body = []byte{}
		}
		resp, err := s.send(ctx, call{method: http.MethodPut, key: ok, header: h, body: body})
		if err != nil {
			return blob.Info{}, err
		}
		drain(resp)
		return blob.Info{Key: key, Size: int64(n), ModTime: s.now().UTC()}, nil
	case err != nil:
		return blob.Info{}, err
	}
	size, err := s.multipart(ctx, ok, opt, buf, r)
	if err != nil {
		return blob.Info{}, err
	}
	return blob.Info{Key: key, Size: size, ModTime: s.now().UTC()}, nil
}

type completedPart struct {
	XMLName    xml.Name `xml:"Part"`
	PartNumber int      `xml:"PartNumber"`
	ETag       string   `xml:"ETag"`
}

type completeUpload struct {
	XMLName xml.Name `xml:"CompleteMultipartUpload"`
	Parts   []completedPart
}

func (s *Store) multipart(ctx context.Context, key string, opt blob.PutOptions, first []byte, r io.Reader) (int64, error) {
	h := http.Header{}
	s.encryptionHeaders(h)
	if opt.ContentType != "" {
		h.Set("Content-Type", opt.ContentType)
	}
	resp, err := s.send(ctx, call{method: http.MethodPost, key: key, query: url.Values{"uploads": {""}}, header: h})
	if err != nil {
		return 0, err
	}
	var created struct {
		UploadID string `xml:"UploadId"`
	}
	err = xml.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&created)
	drain(resp)
	if err != nil || created.UploadID == "" {
		return 0, errors.New("s3: multipart upload: unreadable response")
	}
	id := created.UploadID
	abort := func() {
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
		defer cancel()
		if resp, err := s.do(actx, call{method: http.MethodDelete, key: key, query: url.Values{"uploadId": {id}}}); err == nil {
			drain(resp)
		}
	}
	var parts []completedPart
	var total int64
	upload := func(num int, data []byte) error {
		q := url.Values{"partNumber": {strconv.Itoa(num)}, "uploadId": {id}}
		resp, err := s.send(ctx, call{method: http.MethodPut, key: key, query: q, body: data})
		if err != nil {
			return err
		}
		etag := resp.Header.Get("ETag")
		drain(resp)
		parts = append(parts, completedPart{PartNumber: num, ETag: etag})
		total += int64(len(data))
		return nil
	}
	if err := upload(1, first); err != nil {
		abort()
		return 0, err
	}
	buf := first[:cap(first)]
	for num := 2; ; num++ {
		if num > maxParts {
			abort()
			return 0, errors.New("s3: object needs more than 10000 parts; raise the part size")
		}
		n, rerr := io.ReadFull(r, buf)
		if n > 0 {
			if err := upload(num, buf[:n]); err != nil {
				abort()
				return 0, err
			}
		}
		if rerr == nil {
			continue
		}
		if !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
			abort()
			return 0, rerr
		}
		break
	}
	payload, err := xml.Marshal(completeUpload{Parts: parts})
	if err != nil {
		abort()
		return 0, err
	}
	resp, err = s.send(ctx, call{method: http.MethodPost, key: key, query: url.Values{"uploadId": {id}}, body: payload})
	if err != nil {
		abort()
		return 0, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
	if bytes.Contains(body, []byte("<Error>")) {
		abort()
		return 0, parseAPIError(http.StatusInternalServerError, body)
	}
	return total, nil
}

func rangeHeader(rg blob.Range) (string, error) {
	if rg.Off < 0 || rg.Len < 0 {
		return "", blob.ErrRange
	}
	switch {
	case rg.Off == 0 && rg.Len == 0:
		return "", nil
	case rg.Len == 0:
		return "bytes=" + itoa(rg.Off) + "-", nil
	}
	return "bytes=" + itoa(rg.Off) + "-" + itoa(rg.Off+rg.Len-1), nil
}

func totalOf(resp *http.Response) int64 {
	if _, total, ok := strings.Cut(resp.Header.Get("Content-Range"), "/"); ok {
		if n, err := strconv.ParseInt(total, 10, 64); err == nil {
			return n
		}
	}
	return resp.ContentLength
}

func infoOf(key string, resp *http.Response, size int64) blob.Info {
	mod, _ := http.ParseTime(resp.Header.Get("Last-Modified"))
	return blob.Info{Key: key, Size: size, ModTime: mod.UTC()}
}

// Get reads the object or the byte range of it.
func (s *Store) Get(ctx context.Context, key string, rg blob.Range) (io.ReadCloser, blob.Info, error) {
	ok, err := s.objectKey(key)
	if err != nil {
		return nil, blob.Info{}, err
	}
	hdr, err := rangeHeader(rg)
	if err != nil {
		return nil, blob.Info{}, err
	}
	h := http.Header{}
	if hdr != "" {
		h.Set("Range", hdr)
	}
	resp, err := s.send(ctx, call{method: http.MethodGet, key: ok, header: h})
	if err != nil {
		return nil, blob.Info{}, err
	}
	return resp.Body, infoOf(key, resp, totalOf(resp)), nil
}

// Head reports the size and modification time of the object.
func (s *Store) Head(ctx context.Context, key string) (blob.Info, error) {
	ok, err := s.objectKey(key)
	if err != nil {
		return blob.Info{}, err
	}
	resp, err := s.send(ctx, call{method: http.MethodHead, key: ok})
	if err != nil {
		return blob.Info{}, err
	}
	drain(resp)
	return infoOf(key, resp, resp.ContentLength), nil
}

// Delete removes the object; S3 answers success for a missing key and so does this method.
func (s *Store) Delete(ctx context.Context, key string) error {
	ok, err := s.objectKey(key)
	if err != nil {
		return err
	}
	resp, err := s.send(ctx, call{method: http.MethodDelete, key: ok})
	if err != nil {
		if errors.Is(err, blob.ErrNotFound) {
			return nil
		}
		return err
	}
	drain(resp)
	return nil
}

type listPage struct {
	Truncated bool   `xml:"IsTruncated"`
	NextToken string `xml:"NextContinuationToken"`
	Contents  []struct {
		Key          string `xml:"Key"`
		Size         int64  `xml:"Size"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
}

// List yields every object whose key starts with prefix, in key order, page by page.
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[blob.Info, error] {
	return func(yield func(blob.Info, error) bool) {
		if err := blob.ValidPrefix(prefix); err != nil {
			yield(blob.Info{}, err)
			return
		}
		token := ""
		for {
			q := url.Values{"list-type": {"2"}, "prefix": {s.prefix + prefix}}
			if token != "" {
				q.Set("continuation-token", token)
			}
			resp, err := s.send(ctx, call{method: http.MethodGet, query: q})
			if err != nil {
				yield(blob.Info{}, err)
				return
			}
			var page listPage
			err = xml.NewDecoder(io.LimitReader(resp.Body, maxListBody)).Decode(&page)
			drain(resp)
			if err != nil {
				yield(blob.Info{}, errors.New("s3: list: unreadable response"))
				return
			}
			for _, o := range page.Contents {
				key := strings.TrimPrefix(o.Key, s.prefix)
				if blob.ValidKey(key) != nil {
					continue
				}
				mod, _ := time.Parse(time.RFC3339, o.LastModified)
				if !yield(blob.Info{Key: key, Size: o.Size, ModTime: mod.UTC()}, nil) {
					return
				}
			}
			if !page.Truncated || page.NextToken == "" {
				return
			}
			token = page.NextToken
		}
	}
}

func safeFilename(name string) string {
	var b strings.Builder
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
			b.WriteRune(c)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "download"
	}
	return b.String()
}

// Presign signs a GET of the object that lives ttl (default 120 s, at most 300 s); the response content type and attachment disposition are fixed in the signature.
func (s *Store) Presign(ctx context.Context, key string, ttl time.Duration, opt blob.PresignOptions) (string, error) {
	ok, err := s.objectKey(key)
	if err != nil {
		return "", err
	}
	switch {
	case ttl <= 0:
		ttl = DefaultPresignTTL * time.Second
	case ttl > MaxPresignTTL*time.Second:
		ttl = MaxPresignTTL * time.Second
	}
	ctype := opt.ContentType
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	creds, err := s.creds.get(ctx)
	if err != nil {
		return "", err
	}
	extra := url.Values{
		"response-content-type":        {ctype},
		"response-content-disposition": {`attachment; filename="` + safeFilename(opt.Filename) + `"`},
	}
	return presign(http.MethodGet, s.target(ok, nil), extra, creds, s.region, s.now(), ttl), nil
}
