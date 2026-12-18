package github

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var deliveryNow = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func deliveryJSON(id int64, at time.Time, code int, event string) map[string]any {
	return map[string]any{"id": id, "guid": fmt.Sprintf("guid-%d", id), "delivered_at": at.Format(time.RFC3339), "status_code": code, "status": "x", "event": event, "action": "opened"}
}

func newApp(t *testing.T, h http.Handler) (*AppTokens, *atomic.Int32) {
	t.Helper()
	key := testKey(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := checkJWT(r.Header.Get("Authorization"), &key.PublicKey, deliveryNow); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	a := &AppTokens{
		AppID: 12, InstallationID: 77, APIURL: srv.URL,
		PrivateKeyPEM: pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
	}
	a.now = func() time.Time { return deliveryNow }
	return a, &calls
}

func TestAppDeliveriesPaginatesUntilSince(t *testing.T) {
	t.Parallel()
	a, calls := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/hook/deliveries" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("cursor") == "" {
			w.Header().Set("Link", `<http://`+r.Host+`/app/hook/deliveries?per_page=100&cursor=2>; rel="next"`)
			_ = json.NewEncoder(w).Encode([]any{
				deliveryJSON(3, deliveryNow.Add(-1*time.Minute), 502, "push"),
				deliveryJSON(2, deliveryNow.Add(-5*time.Minute), 200, "push"),
			})
			return
		}
		_ = json.NewEncoder(w).Encode([]any{
			deliveryJSON(1, deliveryNow.Add(-30*time.Minute), 500, "push"),
			deliveryJSON(0, deliveryNow.Add(-3*time.Hour), 500, "push"),
		})
	}))
	got, err := a.Deliveries(context.Background(), deliveryNow.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != 3 || got[2].ID != 1 {
		t.Fatalf("deliveries = %+v", got)
	}
	if calls.Load() != 2 {
		t.Errorf("pages read = %d, want 2", calls.Load())
	}
}

func TestAppDeliveriesStopsAtFirstPageWhenAllOld(t *testing.T) {
	t.Parallel()
	a, calls := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<`+"http://unused.invalid"+`/x>; rel="next"`)
		_ = json.NewEncoder(w).Encode([]any{deliveryJSON(1, deliveryNow.Add(-5*time.Hour), 500, "push")})
	}))
	got, err := a.Deliveries(context.Background(), deliveryNow.Add(-time.Hour))
	if err != nil || len(got) != 0 || calls.Load() != 1 {
		t.Fatalf("got %+v err %v calls %d", got, err, calls.Load())
	}
}

func TestDeliveryIssues(t *testing.T) {
	t.Parallel()
	ds := []Delivery{
		{ID: 1, GUID: "g1", DeliveredAt: deliveryNow.Add(-2 * time.Minute), StatusCode: 502, Event: "push"},
		{ID: 2, GUID: "g2", DeliveredAt: deliveryNow.Add(-3 * time.Minute), StatusCode: 200, Event: "push"},
		{ID: 3, GUID: "g3", DeliveredAt: deliveryNow.Add(-4 * time.Minute), Status: "Timed out", Event: "pull_request", Action: "synchronize", Redelivery: true},
		{ID: 4, GUID: "g4", DeliveredAt: deliveryNow.Add(-5 * time.Minute), StatusCode: 500, Event: "star"},
		{ID: 5, GUID: "g5", DeliveredAt: deliveryNow.Add(-2 * time.Hour), StatusCode: 500, Event: "push"},
		{ID: 6, GUID: "g6", DeliveredAt: deliveryNow.Add(time.Hour), StatusCode: 500, Event: "push"},
	}
	got := DeliveryIssues(ds, deliveryNow.Add(-time.Hour), deliveryNow)
	if len(got) != 2 {
		t.Fatalf("issues = %+v", got)
	}
	if got[0].Kind != model.DeliveryWebhookFailed || got[0].DeliveryID != "g1" || got[0].Detail != "event push was answered with HTTP 502" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].DeliveryID != "g3" || got[1].Detail != "event pull_request.synchronize failed: timed out (redelivery)" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestDiagSourceDeliveriesNeedsAnApp(t *testing.T) {
	t.Parallel()
	d := NewDiagSource(nopSource{}, NewClient("t", "http://unused.invalid"), nil)
	if d.HasApp() {
		t.Fatal("no app configured")
	}
	got, err := d.Deliveries(context.Background(), deliveryNow.Add(-time.Hour), deliveryNow)
	if err != nil || got != nil {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestDiagSourceDeliveriesAreCachedBriefly(t *testing.T) {
	t.Parallel()
	a, calls := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]any{deliveryJSON(1, deliveryNow.Add(-2*time.Minute), 502, "push")})
	}))
	d := NewDiagSource(nopSource{}, NewClient("t", a.APIURL), a)
	d.now = func() time.Time { return deliveryNow }
	if !d.HasApp() {
		t.Fatal("app configured")
	}
	from := deliveryNow.Add(-time.Hour)
	for i := 0; i < 3; i++ {
		got, err := d.Deliveries(context.Background(), from, deliveryNow)
		if err != nil || len(got) != 1 || got[0].DeliveryID != "guid-1" {
			t.Fatalf("got %+v err %v", got, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
	if _, err := d.Deliveries(context.Background(), deliveryNow.Add(-5*time.Hour), deliveryNow); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("an earlier window must refetch, calls = %d", calls.Load())
	}
}

func TestAppDeliveriesRejectsBadKey(t *testing.T) {
	t.Parallel()
	a := &AppTokens{AppID: 1, PrivateKeyPEM: []byte("nope")}
	if _, err := a.Deliveries(context.Background(), deliveryNow); err == nil {
		t.Fatal("want an error")
	}
}
