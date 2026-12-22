package github

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strconv"
)

const (
	cacheKindTests   = "artifact-tests-13"
	maxSavedArtifact = 8 << 20
)

var savedJSON = json.JoinOptions(
	json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(true), jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true),
)

func (d *DiagSource) testsKey(repo string, id int64) string {
	return d.c.base + "/" + repo + "#" + strconv.FormatInt(id, 10)
}

func (d *DiagSource) savedTests(ctx context.Context, repo string, id int64, may permit) (got artifactRead, ok bool) {
	raw, ok := d.c.Saved(ctx, cacheKindTests, d.testsKey(repo, id))
	if !ok || may.decode(ctx) != nil {
		return artifactRead{}, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil || json.UnmarshalRead(zr, &got, savedJSON) != nil || (got.E2E != nil && got.E2E.Unpack() != nil) {
		return artifactRead{}, false
	}
	d.c.read("/repos/"+repo+"/", ReadCached)
	return got, true
}

func (d *DiagSource) saveTests(ctx context.Context, repo string, id int64, got artifactRead) {
	if got.E2E != nil {
		got.E2E.Pack()
		defer func() { _ = got.E2E.Unpack() }()
	}
	var out bytes.Buffer
	zw, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil || json.MarshalWrite(zw, got, savedJSON) != nil || zw.Close() != nil || out.Len() > maxSavedArtifact {
		return
	}
	d.c.Save(ctx, cacheKindTests, d.testsKey(repo, id), out.Bytes())
}
