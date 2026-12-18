// Command sink-receiver is a loopback endpoint for the sinks of e2e/config/mitoshi.e2e.yaml: it checks the signature of webhook deliveries and lists what arrived.
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	maxBody   = 1 << 20
	maxEvents = 1000
	maxSkew   = 5 * time.Minute
)

type event struct {
	Path        string `json:"path"`
	SignatureOK bool   `json:"signature_ok"`
	Event       string `json:"event"`
	Delivery    string `json:"delivery"`
	Schema      string `json:"schema"`
	Text        string `json:"text"`
	At          string `json:"at"`
}

type receiver struct {
	secret []byte
	now    func() time.Time
	mu     sync.Mutex
	events []event
}

func signatureOK(secret []byte, ts string, body []byte, got string, now time.Time) bool {
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	age := now.Sub(time.Unix(sec, 0))
	if age > maxSkew || age < -maxSkew {
		return false
	}
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(ts + "."))
	m.Write(body)
	return hmac.Equal([]byte("sha256="+hex.EncodeToString(m.Sum(nil))), []byte(got))
}

func (r *receiver) handle(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, maxBody))
	if err != nil {
		http.Error(w, "read", http.StatusBadRequest)
		return
	}
	var doc struct {
		Schema string `json:"schema"`
		Text   string `json:"text"`
	}
	_ = json.Unmarshal(body, &doc)
	ev := event{
		Path:     req.URL.Path,
		Event:    req.Header.Get("X-Versatile-Event"),
		Delivery: req.Header.Get("X-Versatile-Delivery"),
		Schema:   doc.Schema,
		Text:     doc.Text,
		At:       r.now().UTC().Format(time.RFC3339),
	}
	if req.URL.Path == "/hook" {
		ev.SignatureOK = signatureOK(r.secret, req.Header.Get("X-Versatile-Timestamp"), body, req.Header.Get("X-Versatile-Signature"), r.now())
	}
	r.mu.Lock()
	if len(r.events) < maxEvents {
		r.events = append(r.events, ev)
	}
	r.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (r *receiver) list(w http.ResponseWriter, _ *http.Request) {
	r.mu.Lock()
	out := append([]event{}, r.events...)
	r.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (r *receiver) reset(w http.ResponseWriter, _ *http.Request) {
	r.mu.Lock()
	r.events = nil
	r.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (r *receiver) routes() http.Handler {
	mux := http.NewServeMux()
	for _, p := range []string{"/hook", "/slack", "/generic"} {
		mux.HandleFunc("POST "+p, r.handle)
	}
	mux.HandleFunc("GET /events", r.list)
	mux.HandleFunc("POST /reset", r.reset)
	return mux
}

func main() {
	addr := flag.String("addr", "127.0.0.1:9099", "listen address, loopback only")
	secretEnv := flag.String("secret-env", "MITOSHI_E2E_HOOK_SECRET", "environment variable with the signing secret of the webhook sink")
	flag.Parse()
	secret := os.Getenv(*secretEnv)
	if secret == "" {
		fmt.Fprintf(os.Stderr, "sink-receiver: %s is empty\n", *secretEnv)
		os.Exit(2)
	}
	rc := &receiver{secret: []byte(secret), now: time.Now}
	srv := &http.Server{Addr: *addr, Handler: rc.routes(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("sink-receiver listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
