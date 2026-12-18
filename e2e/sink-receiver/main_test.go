package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

var fixed = time.Unix(1_800_000_000, 0)

func sign(secret, ts, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "." + body))
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func post(t *testing.T, h http.Handler, path, body string, hdr map[string]string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST %s: %d", path, rec.Code)
	}
}

func events(t *testing.T, h http.Handler) []event {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events", nil))
	var evs []event
	if err := json.Unmarshal(rec.Body.Bytes(), &evs); err != nil {
		t.Fatal(err)
	}
	return evs
}

func TestWebhookSignatureIsChecked(t *testing.T) {
	t.Parallel()
	r := &receiver{secret: []byte("s3"), now: func() time.Time { return fixed }}
	h := r.routes()
	body := `{"schema":"mitoshi/notify/1"}`
	ts := strconv.FormatInt(fixed.Unix(), 10)
	post(t, h, "/hook", body, map[string]string{"X-Versatile-Timestamp": ts, "X-Versatile-Signature": sign("s3", ts, body), "X-Versatile-Delivery": "d1", "X-Versatile-Event": "failure"})
	post(t, h, "/hook", body, map[string]string{"X-Versatile-Timestamp": ts, "X-Versatile-Signature": sign("other", ts, body)})
	old := strconv.FormatInt(fixed.Add(-time.Hour).Unix(), 10)
	post(t, h, "/hook", body, map[string]string{"X-Versatile-Timestamp": old, "X-Versatile-Signature": sign("s3", old, body)})
	evs := events(t, h)
	if len(evs) != 3 || !evs[0].SignatureOK || evs[1].SignatureOK || evs[2].SignatureOK {
		t.Fatalf("events = %+v", evs)
	}
	if evs[0].Schema != "mitoshi/notify/1" || evs[0].Delivery != "d1" || evs[0].Event != "failure" {
		t.Fatalf("first event = %+v", evs[0])
	}
}

func TestSlackAndGenericAreRecordedAndReset(t *testing.T) {
	t.Parallel()
	r := &receiver{secret: []byte("s3"), now: func() time.Time { return fixed }}
	h := r.routes()
	post(t, h, "/slack", `{"text":"run 7 failed"}`, nil)
	post(t, h, "/generic", `{"schema":"mitoshi/notify/1"}`, nil)
	evs := events(t, h)
	if len(evs) != 2 || evs[0].Text != "run 7 failed" || evs[1].Path != "/generic" {
		t.Fatalf("events = %+v", evs)
	}
	post(t, h, "/reset", "", nil)
	if len(events(t, h)) != 0 {
		t.Fatal("reset must clear the events")
	}
}
