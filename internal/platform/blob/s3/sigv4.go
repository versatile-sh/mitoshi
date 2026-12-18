package s3

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	algorithm       = "AWS4-HMAC-SHA256"
	service         = "s3"
	amzDate         = "20060102T150405Z"
	shortDate       = "20060102"
	unsignedPayload = "UNSIGNED-PAYLOAD"
	emptyHash       = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

type credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	Expiry          time.Time
}

func hashHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

func signingKey(secret, date, region, svc string) []byte {
	k := hmacSHA256([]byte("AWS4"+secret), date)
	k = hmacSHA256(k, region)
	k = hmacSHA256(k, svc)
	return hmacSHA256(k, "aws4_request")
}

func uriEncode(s string, encodeSlash bool) string {
	const hexUpper = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && !encodeSlash:
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hexUpper[c>>4])
			b.WriteByte(hexUpper[c&15])
		}
	}
	return b.String()
}

func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	type pair struct{ k, v string }
	var ps []pair
	for k, vs := range q {
		for _, v := range vs {
			ps = append(ps, pair{uriEncode(k, true), uriEncode(v, true)})
		}
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].k != ps[j].k {
			return ps[i].k < ps[j].k
		}
		return ps[i].v < ps[j].v
	})
	parts := make([]string, len(ps))
	for i, p := range ps {
		parts[i] = p.k + "=" + p.v
	}
	return strings.Join(parts, "&")
}

func signedHeaderNames(h http.Header) []string {
	names := []string{"host"}
	for k := range h {
		lk := strings.ToLower(k)
		switch {
		case lk == "host":
		case lk == "content-type", lk == "content-md5", lk == "range", lk == "date", strings.HasPrefix(lk, "x-amz-"):
			names = append(names, lk)
		}
	}
	sort.Strings(names)
	return names
}

func canonicalHeaders(host string, h http.Header, names []string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n)
		b.WriteByte(':')
		if n == "host" {
			b.WriteString(host)
		} else {
			vals := h.Values(http.CanonicalHeaderKey(n))
			for i, v := range vals {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(strings.Join(strings.Fields(v), " "))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func stringToSign(now time.Time, scope, canonical string) string {
	return algorithm + "\n" + now.Format(amzDate) + "\n" + scope + "\n" + hashHex([]byte(canonical))
}

func scopeOf(now time.Time, region string) string {
	return now.Format(shortDate) + "/" + region + "/" + service + "/aws4_request"
}

func signRequest(req *http.Request, payloadHash string, c credentials, region string, now time.Time) {
	now = now.UTC()
	req.Header.Set("X-Amz-Date", now.Format(amzDate))
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if c.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", c.SessionToken)
	}
	host := req.URL.Host
	names := signedHeaderNames(req.Header)
	canonical := strings.Join([]string{
		req.Method, req.URL.EscapedPath(), req.URL.RawQuery,
		canonicalHeaders(host, req.Header, names), strings.Join(names, ";"), payloadHash,
	}, "\n")
	scope := scopeOf(now, region)
	sig := hex.EncodeToString(hmacSHA256(signingKey(c.SecretAccessKey, now.Format(shortDate), region, service), stringToSign(now, scope, canonical)))
	req.Header.Set("Authorization", algorithm+" Credential="+c.AccessKeyID+"/"+scope+", SignedHeaders="+strings.Join(names, ";")+", Signature="+sig)
}

func presign(method string, u *url.URL, extra url.Values, c credentials, region string, now time.Time, ttl time.Duration) string {
	now = now.UTC()
	scope := scopeOf(now, region)
	q := url.Values{}
	for k, vs := range extra {
		q[k] = append([]string(nil), vs...)
	}
	q.Set("X-Amz-Algorithm", algorithm)
	q.Set("X-Amz-Credential", c.AccessKeyID+"/"+scope)
	q.Set("X-Amz-Date", now.Format(amzDate))
	q.Set("X-Amz-Expires", itoa(int64(ttl/time.Second)))
	q.Set("X-Amz-SignedHeaders", "host")
	if c.SessionToken != "" {
		q.Set("X-Amz-Security-Token", c.SessionToken)
	}
	cq := canonicalQuery(q)
	canonical := strings.Join([]string{method, u.EscapedPath(), cq, "host:" + u.Host + "\n", "host", unsignedPayload}, "\n")
	sig := hex.EncodeToString(hmacSHA256(signingKey(c.SecretAccessKey, now.Format(shortDate), region, service), stringToSign(now, scope, canonical)))
	out := *u
	out.RawQuery = cq + "&X-Amz-Signature=" + sig
	return out.String()
}
