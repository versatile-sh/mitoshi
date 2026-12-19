package srvconfig

import (
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

const pgStore = "postgres://owner@db/mitoshi"

func TestPlatformBlobKeysDecodeAndDefault(t *testing.T) {
	t.Parallel()
	c, err := withPlatform(t, pgStore, `{"blobs": {"kind": "s3", "s3": {
		"bucket": "mitoshi-prod", "prefix": "team", "region": "eu-west-1", "path_style": true, "sse": "kms", "kms_key_id": "alias/mitoshi",
		"credentials": "static", "access_key_id_env": "S3_KEY", "secret_access_key_env": "S3_SECRET", "presign_ttl_s": 90, "proxy_max_bytes": 1048576}},
		"logs": {"index": "all"}}`)
	if err != nil {
		t.Fatal(err)
	}
	b := c.Platform.Blobs
	if !b.Enabled() || b.PresignTTL() != 90*time.Second || b.ProxyMax() != 1<<20 {
		t.Fatalf("blobs = %+v ttl %v max %d", b, b.PresignTTL(), b.ProxyMax())
	}
	if c.Platform.LogMode() != logs.ModeAll {
		t.Fatalf("log mode = %q", c.Platform.LogMode())
	}
	def, err := withPlatform(t, pgStore, `{"blobs": {"kind": "file", "file": {"dir": "/var/lib/mitoshi/blobs"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if def.Platform.Blobs.PresignTTL() != 120*time.Second || def.Platform.Blobs.ProxyMax() != defaultProxyMaxBytes || def.Platform.LogMode() != logs.ModeFailed {
		t.Fatalf("defaults: ttl %v max %d mode %q", def.Platform.Blobs.PresignTTL(), def.Platform.Blobs.ProxyMax(), def.Platform.LogMode())
	}
}

func TestLogsAreOffWithoutABlobStore(t *testing.T) {
	t.Parallel()
	c, err := withPlatform(t, pgStore, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Platform.LogMode() != logs.ModeOff || c.Platform.Blobs.Enabled() {
		t.Fatalf("an empty platform section enabled something: %+v", c.Platform)
	}
}

func TestPlatformBlobsRefuseBadValues(t *testing.T) {
	t.Parallel()
	s3 := func(body string) string { return `{"blobs": {"kind": "s3", "s3": {` + body + `}}}` }
	tests := []struct{ name, store, platform, want string }{
		{"unknown kind", pgStore, `{"blobs": {"kind": "gcs"}}`, "kind"},
		{"file without dir", pgStore, `{"blobs": {"kind": "file"}}`, "file.dir"},
		{"file settings without kind", pgStore, `{"blobs": {"file": {"dir": "/x"}}}`, "kind"},
		{"s3 settings on a file store", pgStore, `{"blobs": {"kind": "file", "file": {"dir": "/x"}, "s3": {"bucket": "b"}}}`, "kind: s3"},
		{"s3 without bucket", pgStore, s3(`"region": "x"`), "bucket"},
		{"unknown sse", pgStore, s3(`"bucket": "b", "sse": "rot13"`), "sse"},
		{"kms key without kms", pgStore, s3(`"bucket": "b", "sse": "s3", "kms_key_id": "k"`), "kms_key_id"},
		{"static without names", pgStore, s3(`"bucket": "b", "credentials": "static"`), "access_key_id_env"},
		{"secret value instead of a name", pgStore, s3(`"bucket": "b", "credentials": "static", "access_key_id_env": "AKIA", "secret_access_key_env": "abc/def+ghi"`), "secret_access_key_env"},
		{"presign ttl above the maximum", pgStore, s3(`"bucket": "b", "presign_ttl_s": 301`), "presign_ttl_s"},
		{"negative proxy size", pgStore, s3(`"bucket": "b", "proxy_max_bytes": -1`), "proxy_max_bytes"},
		{"unknown s3 key", pgStore, s3(`"bucket": "b", "secret": "x"`), "secret"},
		{"blobs on a memory store", "memory", `{"blobs": {"kind": "file", "file": {"dir": "/x"}}}`, "postgres:// store"},
		{"logs index without blobs", pgStore, `{"logs": {"index": "all"}}`, "platform.blobs"},
		{"logs index on a memory store", "memory", `{"logs": {"index": "failed"}}`, "postgres:// store"},
		{"unknown logs index", pgStore, `{"blobs": {"kind": "file", "file": {"dir": "/x"}}, "logs": {"index": "some"}}`, "index"},
	}
	for _, tc := range tests {
		_, err := withPlatform(t, tc.store, tc.platform)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

func TestLogsIndexOffIsAlwaysValid(t *testing.T) {
	t.Parallel()
	if _, err := withPlatform(t, "memory", `{"logs": {"index": "off"}}`); err != nil {
		t.Fatalf("index off on a memory store: %v", err)
	}
}
