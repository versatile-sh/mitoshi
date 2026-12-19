package srvconfig

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/s3"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

const (
	blobsNone            = "none"
	blobsFile            = "file"
	blobsS3              = "s3"
	defaultProxyMaxBytes = 8 << 20
)

// BlobsConfig selects where large objects such as raw job logs live: nowhere (none, the default), a directory (file) or an S3-compatible bucket (s3).
type BlobsConfig struct {
	Kind string         `json:"kind"`
	File BlobFileConfig `json:"file"`
	S3   BlobS3Config   `json:"s3"`
}

// BlobFileConfig names the directory of the file adapter.
type BlobFileConfig struct {
	Dir string `json:"dir"`
}

// BlobS3Config configures the S3 adapter; credentials are environment variable names, never values.
type BlobS3Config struct {
	Bucket             string `json:"bucket"`
	Prefix             string `json:"prefix"`
	Region             string `json:"region"`
	Endpoint           string `json:"endpoint"`
	PathStyle          bool   `json:"path_style"`
	Credentials        string `json:"credentials"`
	AccessKeyIDEnv     string `json:"access_key_id_env"`
	SecretAccessKeyEnv string `json:"secret_access_key_env"`
	SSE                string `json:"sse"`
	KMSKeyID           string `json:"kms_key_id"`
	PresignTTLS        int    `json:"presign_ttl_s"`
	ProxyMaxBytes      int64  `json:"proxy_max_bytes"`
}

// LogsConfig sets which completed jobs have their log stored and indexed: failed (the default), all or off.
type LogsConfig struct {
	Index string `json:"index"`
}

// Enabled reports whether a blob store is configured.
func (b BlobsConfig) Enabled() bool { return b.Kind == blobsFile || b.Kind == blobsS3 }

func (b BlobsConfig) s3Config(getenv func(string) string) s3.Config {
	c := b.S3
	return s3.Config{
		Bucket: c.Bucket, Prefix: c.Prefix, Region: c.Region, Endpoint: c.Endpoint, PathStyle: c.PathStyle,
		Credentials: c.Credentials, AccessKeyIDEnv: c.AccessKeyIDEnv, SecretAccessKeyEnv: c.SecretAccessKeyEnv,
		SSE: c.SSE, KMSKeyID: c.KMSKeyID, Getenv: getenv,
	}
}

func (b BlobsConfig) validate(postgres bool) error {
	switch b.Kind {
	case "", blobsNone:
		if b.File != (BlobFileConfig{}) || b.S3 != (BlobS3Config{}) {
			return errors.New("config: platform.blobs.file and platform.blobs.s3 need platform.blobs.kind")
		}
		return nil
	case blobsFile:
		if b.S3 != (BlobS3Config{}) {
			return errors.New("config: platform.blobs.s3 needs platform.blobs.kind: s3")
		}
		if b.File.Dir == "" {
			return errors.New("config: platform.blobs.file.dir is required")
		}
	case blobsS3:
		if b.File != (BlobFileConfig{}) {
			return errors.New("config: platform.blobs.file needs platform.blobs.kind: file")
		}
		if err := b.validateS3(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("config: platform.blobs.kind must be none, file or s3, got %q", b.Kind)
	}
	if !postgres {
		return errors.New("config: platform.blobs needs a postgres:// store")
	}
	return nil
}

func (b BlobsConfig) validateS3() error {
	c := b.S3
	if err := b.s3Config(nil).Validate(); err != nil {
		return fmt.Errorf("config: platform.blobs.%w", err)
	}
	for name, v := range map[string]string{"access_key_id_env": c.AccessKeyIDEnv, "secret_access_key_env": c.SecretAccessKeyEnv} {
		if v != "" && !core.EnvName.MatchString(v) {
			return fmt.Errorf("config: platform.blobs.s3.%s must be an environment variable name", name)
		}
	}
	if c.PresignTTLS < 0 || c.PresignTTLS > s3.MaxPresignTTL {
		return fmt.Errorf("config: platform.blobs.s3.presign_ttl_s must be between 0 and %d", s3.MaxPresignTTL)
	}
	if c.ProxyMaxBytes < 0 {
		return errors.New("config: platform.blobs.s3.proxy_max_bytes cannot be negative")
	}
	return nil
}

func (l LogsConfig) validate(postgres, blobs bool) error {
	mode, err := logs.ParseMode(l.Index)
	if err != nil {
		return fmt.Errorf("config: platform.logs.index must be failed, all or off, got %q", l.Index)
	}
	if l.Index != "" && mode != logs.ModeOff {
		if !postgres {
			return errors.New("config: platform.logs.index needs a postgres:// store")
		}
		if !blobs {
			return errors.New("config: platform.logs.index needs platform.blobs.kind: file or s3")
		}
	}
	return nil
}

// LogMode resolves the job-log storage mode from the logs and blobs settings.
func (p PlatformConfig) LogMode() logs.Mode {
	if !p.Blobs.Enabled() {
		return logs.ModeOff
	}
	mode, _ := logs.ParseMode(p.Logs.Index)
	return mode
}

// Open builds the configured blob store, reading secrets through getenv.
func (b BlobsConfig) Open(ctx context.Context, getenv func(string) string) (blob.Store, error) {
	switch b.Kind {
	case blobsFile:
		return file.New(b.File.Dir)
	case blobsS3:
		return s3.New(ctx, b.s3Config(getenv))
	}
	return nil, nil
}

// PresignTTL is the lifetime of a signed download URL.
func (b BlobsConfig) PresignTTL() time.Duration {
	if b.S3.PresignTTLS <= 0 {
		return s3.DefaultPresignTTL * time.Second
	}
	return time.Duration(b.S3.PresignTTLS) * time.Second
}

// ProxyMax is the size above which a download may be redirected to the store.
func (b BlobsConfig) ProxyMax() int64 {
	if b.S3.ProxyMaxBytes <= 0 {
		return defaultProxyMaxBytes
	}
	return b.S3.ProxyMaxBytes
}
