// Package s3 is the blob adapter for Amazon S3 and S3-compatible stores, built on the AWS SDK for Go v2.
package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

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
	if c.PartSize != 0 && c.PartSize < minPartSize {
		return fmt.Errorf("s3: part size must be at least %d bytes", minPartSize)
	}
	return nil
}

// Store is a blob.Store over one bucket and key prefix.
type Store struct {
	client  *awss3.Client
	presign *awss3.PresignClient
	bucket  string
	prefix  string
	sse     types.ServerSideEncryption
	kms     *string
	part    int64
}

var _ blob.Store = (*Store)(nil)

// New builds the client; the credential chain is resolved lazily, so New does not reach the network.
func New(ctx context.Context, c Config) (*Store, error) {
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
	attempts := c.MaxAttempts
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	opts := []func(*config.LoadOptions) error{config.WithRegion(region), config.WithRetryMaxAttempts(attempts)}
	if c.HTTPClient != nil {
		opts = append(opts, config.WithHTTPClient(c.HTTPClient))
	}
	if c.Credentials == CredentialsStatic {
		id, secret := getenv(c.AccessKeyIDEnv), getenv(c.SecretAccessKeyEnv)
		if id == "" || secret == "" {
			return nil, fmt.Errorf("s3: static credentials: %s and %s must both be set", c.AccessKeyIDEnv, c.SecretAccessKeyEnv)
		}
		opts = append(opts, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(id, secret, "")))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("s3: load config: %w", err)
	}
	client := awss3.NewFromConfig(cfg, func(o *awss3.Options) {
		o.UsePathStyle = c.PathStyle
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
		}
	})
	s := &Store{client: client, presign: awss3.NewPresignClient(client), bucket: c.Bucket, part: c.PartSize}
	if s.part == 0 {
		s.part = defaultPartSize
	}
	if p := strings.Trim(c.Prefix, "/"); p != "" {
		s.prefix = p + "/"
	}
	switch c.SSE {
	case SSES3:
		s.sse = types.ServerSideEncryptionAes256
	case SSEKMS:
		s.sse = types.ServerSideEncryptionAwsKms
		if c.KMSKeyID != "" {
			s.kms = aws.String(c.KMSKeyID)
		}
	}
	return s, nil
}

func (s *Store) objectKey(key string) (string, error) {
	if err := blob.ValidKey(key); err != nil {
		return "", err
	}
	return s.prefix + key, nil
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	var noKey *types.NoSuchKey
	var notFound *types.NotFound
	if errors.As(err, &noKey) || errors.As(err, &notFound) {
		return blob.ErrNotFound
	}
	var api smithy.APIError
	if errors.As(err, &api) {
		switch api.ErrorCode() {
		case "NoSuchKey", "NotFound":
			return blob.ErrNotFound
		case "InvalidRange":
			return blob.ErrRange
		}
	}
	var re *awshttp.ResponseError
	if errors.As(err, &re) {
		switch re.HTTPStatusCode() {
		case http.StatusNotFound:
			return blob.ErrNotFound
		case http.StatusRequestedRangeNotSatisfiable:
			return blob.ErrRange
		}
	}
	return err
}

func (s *Store) putInput(key string, opt blob.PutOptions) *awss3.PutObjectInput {
	in := &awss3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), ServerSideEncryption: s.sse, SSEKMSKeyId: s.kms}
	if opt.ContentType != "" {
		in.ContentType = aws.String(opt.ContentType)
	}
	return in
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
		in := s.putInput(ok, opt)
		in.Body = bytes.NewReader(buf[:n])
		in.ContentLength = aws.Int64(int64(n))
		if _, err := s.client.PutObject(ctx, in); err != nil {
			return blob.Info{}, mapErr(err)
		}
		return blob.Info{Key: key, Size: int64(n), ModTime: time.Now().UTC()}, nil
	case err != nil:
		return blob.Info{}, err
	}
	size, err := s.multipart(ctx, ok, opt, buf, r)
	if err != nil {
		return blob.Info{}, err
	}
	return blob.Info{Key: key, Size: size, ModTime: time.Now().UTC()}, nil
}

func (s *Store) multipart(ctx context.Context, key string, opt blob.PutOptions, first []byte, r io.Reader) (int64, error) {
	create := &awss3.CreateMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key), ServerSideEncryption: s.sse, SSEKMSKeyId: s.kms}
	if opt.ContentType != "" {
		create.ContentType = aws.String(opt.ContentType)
	}
	up, err := s.client.CreateMultipartUpload(ctx, create)
	if err != nil {
		return 0, mapErr(err)
	}
	abort := func() {
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
		defer cancel()
		_, _ = s.client.AbortMultipartUpload(actx, &awss3.AbortMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: up.UploadId})
	}
	var parts []types.CompletedPart
	var total int64
	upload := func(num int32, data []byte) error {
		out, err := s.client.UploadPart(ctx, &awss3.UploadPartInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: up.UploadId,
			PartNumber: aws.Int32(num), Body: bytes.NewReader(data), ContentLength: aws.Int64(int64(len(data))),
		})
		if err != nil {
			return mapErr(err)
		}
		parts = append(parts, types.CompletedPart{ETag: out.ETag, PartNumber: aws.Int32(num)})
		total += int64(len(data))
		return nil
	}
	if err := upload(1, first); err != nil {
		abort()
		return 0, err
	}
	buf := first[:cap(first)]
	for num := int32(2); ; num++ {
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
	if _, err := s.client.CompleteMultipartUpload(ctx, &awss3.CompleteMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: up.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	}); err != nil {
		abort()
		return 0, mapErr(err)
	}
	return total, nil
}

func rangeHeader(rg blob.Range) (*string, error) {
	if rg.Off < 0 || rg.Len < 0 {
		return nil, blob.ErrRange
	}
	switch {
	case rg.Off == 0 && rg.Len == 0:
		return nil, nil
	case rg.Len == 0:
		return aws.String("bytes=" + strconv.FormatInt(rg.Off, 10) + "-"), nil
	}
	return aws.String("bytes=" + strconv.FormatInt(rg.Off, 10) + "-" + strconv.FormatInt(rg.Off+rg.Len-1, 10)), nil
}

func totalOf(contentRange *string, length *int64) int64 {
	if contentRange != nil {
		if _, total, ok := strings.Cut(*contentRange, "/"); ok {
			if n, err := strconv.ParseInt(total, 10, 64); err == nil {
				return n
			}
		}
	}
	return aws.ToInt64(length)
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
	out, err := s.client.GetObject(ctx, &awss3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(ok), Range: hdr})
	if err != nil {
		return nil, blob.Info{}, mapErr(err)
	}
	info := blob.Info{Key: key, Size: totalOf(out.ContentRange, out.ContentLength), ModTime: aws.ToTime(out.LastModified).UTC()}
	return out.Body, info, nil
}

// Head reports the size and modification time of the object.
func (s *Store) Head(ctx context.Context, key string) (blob.Info, error) {
	ok, err := s.objectKey(key)
	if err != nil {
		return blob.Info{}, err
	}
	out, err := s.client.HeadObject(ctx, &awss3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(ok)})
	if err != nil {
		return blob.Info{}, mapErr(err)
	}
	return blob.Info{Key: key, Size: aws.ToInt64(out.ContentLength), ModTime: aws.ToTime(out.LastModified).UTC()}, nil
}

// Delete removes the object; S3 answers success for a missing key and so does this method.
func (s *Store) Delete(ctx context.Context, key string) error {
	ok, err := s.objectKey(key)
	if err != nil {
		return err
	}
	if _, err := s.client.DeleteObject(ctx, &awss3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(ok)}); err != nil {
		if errors.Is(mapErr(err), blob.ErrNotFound) {
			return nil
		}
		return mapErr(err)
	}
	return nil
}

// List yields every object whose key starts with prefix, in key order, page by page.
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[blob.Info, error] {
	return func(yield func(blob.Info, error) bool) {
		if err := blob.ValidPrefix(prefix); err != nil {
			yield(blob.Info{}, err)
			return
		}
		pager := awss3.NewListObjectsV2Paginator(s.client, &awss3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(s.prefix + prefix)})
		for pager.HasMorePages() {
			page, err := pager.NextPage(ctx)
			if err != nil {
				yield(blob.Info{}, mapErr(err))
				return
			}
			for _, o := range page.Contents {
				key := strings.TrimPrefix(aws.ToString(o.Key), s.prefix)
				if blob.ValidKey(key) != nil {
					continue
				}
				if !yield(blob.Info{Key: key, Size: aws.ToInt64(o.Size), ModTime: aws.ToTime(o.LastModified).UTC()}, nil) {
					return
				}
			}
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
	out, err := s.presign.PresignGetObject(ctx, &awss3.GetObjectInput{
		Bucket:                     aws.String(s.bucket),
		Key:                        aws.String(ok),
		ResponseContentType:        aws.String(ctype),
		ResponseContentDisposition: aws.String(`attachment; filename="` + safeFilename(opt.Filename) + `"`),
	}, awss3.WithPresignExpires(ttl))
	if err != nil {
		return "", mapErr(err)
	}
	return out.URL, nil
}
