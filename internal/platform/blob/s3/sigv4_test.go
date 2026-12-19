package s3

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

const (
	docAccessKey = "AKIAIOSFODNN7EXAMPLE"
	docSecretKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
)

var docTime = time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)

func docCreds() credentials {
	return credentials{AccessKeyID: docAccessKey, SecretAccessKey: docSecretKey}
}

func TestSigningKeyMatchesTheAWSDocumentationVector(t *testing.T) {
	t.Parallel()
	got := signingKey("wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "20150830", "us-east-1", "iam")
	if hex := hashHexBytes(got); hex != "c4afb1cc5771d871763a393e44b703571b55cc28424d1a5e86da6ed3c154a4b9" {
		t.Fatalf("signing key = %s", hex)
	}
}

func TestSignRequestMatchesTheS3GetObjectRangeVector(t *testing.T) {
	t.Parallel()
	req, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-9")
	signRequest(req, emptyHash, docCreds(), "us-east-1", docTime)
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, " +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization = %s\nwant %s", got, want)
	}
}

func TestSignRequestMatchesTheS3PutObjectVector(t *testing.T) {
	t.Parallel()
	body := "Welcome to Amazon S3."
	req, err := http.NewRequest(http.MethodPut, "https://examplebucket.s3.amazonaws.com/test%24file.text", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Date", "Fri, 24 May 2013 00:00:00 GMT")
	req.Header.Set("X-Amz-Storage-Class", "REDUCED_REDUNDANCY")
	signRequest(req, hashHex([]byte(body)), docCreds(), "us-east-1", docTime)
	if got := req.Header.Get("X-Amz-Content-Sha256"); got != "44ce7dd67c959e0d3524ffac1771dfbba87d2b6b4b4e99e42034a8b803f8b072" {
		t.Fatalf("payload hash = %s", got)
	}
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=date;host;x-amz-content-sha256;x-amz-date;x-amz-storage-class, " +
		"Signature=98ad721746da40c64f1a55b78f14c238d841ea1380cd77a1b5971af0ece108bd"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization = %s\nwant %s", got, want)
	}
}

func TestPresignMatchesTheS3QueryStringVector(t *testing.T) {
	t.Parallel()
	u, err := url.Parse("https://examplebucket.s3.amazonaws.com/test.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := presign(http.MethodGet, u, nil, docCreds(), "us-east-1", docTime, 86400*time.Second)
	want := "https://examplebucket.s3.amazonaws.com/test.txt?X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F20130524%2Fus-east-1%2Fs3%2Faws4_request" +
		"&X-Amz-Date=20130524T000000Z&X-Amz-Expires=86400&X-Amz-SignedHeaders=host" +
		"&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if got != want {
		t.Fatalf("presigned URL = %s\nwant %s", got, want)
	}
}

func TestPresignSignsTheSessionTokenAndTheExtraQuery(t *testing.T) {
	t.Parallel()
	u, _ := url.Parse("https://b.s3.eu-west-1.amazonaws.com/k")
	c := docCreds()
	c.SessionToken = "tok/en+1"
	got := presign(http.MethodGet, u, url.Values{"response-content-type": {"text/plain"}}, c, "eu-west-1", docTime, 120*time.Second)
	for _, want := range []string{"X-Amz-Security-Token=tok%2Fen%2B1", "response-content-type=text%2Fplain", "X-Amz-Expires=120"} {
		if !strings.Contains(got, want) {
			t.Errorf("presigned URL lacks %q: %s", want, got)
		}
	}
	if strings.Contains(got, docSecretKey) {
		t.Error("the URL leaks the secret key")
	}
}

func TestURIEncodeFollowsTheSigV4Rules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in    string
		slash bool
		want  string
	}{
		{"a b/c~d", false, "a%20b/c~d"},
		{"a b/c~d", true, "a%20b%2Fc~d"},
		{"test$file.text", false, "test%24file.text"},
		{"é+*", true, "%C3%A9%2B%2A"},
	}
	for _, c := range cases {
		if got := uriEncode(c.in, c.slash); got != c.want {
			t.Errorf("uriEncode(%q, %v) = %q, want %q", c.in, c.slash, got, c.want)
		}
	}
}

func TestCanonicalQuerySortsAndEncodesBothSides(t *testing.T) {
	t.Parallel()
	got := canonicalQuery(url.Values{"b": {"2 3"}, "a": {"1", "0"}, "uploads": {""}})
	if want := "a=0&a=1&b=2%203&uploads="; got != want {
		t.Fatalf("canonicalQuery = %q, want %q", got, want)
	}
}

func hashHexBytes(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&15])
	}
	return string(out)
}
