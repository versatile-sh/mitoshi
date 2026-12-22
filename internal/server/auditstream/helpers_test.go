package auditstream

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

var noon = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func openStore(t *testing.T, address string) (model.Store, store.AuditTail) {
	t.Helper()
	s, err := store.Open(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, s.(store.AuditTail)
}

func write(t *testing.T, s model.Store, tenant string, from, to int) {
	t.Helper()
	for i := from; i < to; i++ {
		e := model.AuditEntry{T: noon.Add(time.Duration(i) * time.Second), Actor: "ada", Action: "read_runs", Target: tenant + "/site", Detail: fmt.Sprintf("allow rule=r n=%d", i)}
		if err := s.Audit(store.WithTenant(context.Background(), tenant), e); err != nil {
			t.Fatal(err)
		}
	}
}

func start(t *testing.T, tail store.AuditTail, token string, specs ...Spec) *Streamer {
	t.Helper()
	s, err := New(Options{Tail: tail, Specs: specs, Server: "mitoshi.example.org", Token: func(string) string { return token }, Log: newLog(), Now: func() time.Time { return noon.Add(time.Hour) }})
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range s.streams {
		one.poll, one.first, one.settle = 5*time.Millisecond, 5*time.Millisecond, 400*time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = s.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return s
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(3 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

type inbox struct {
	sync.Mutex
	got []Record
}

func (b *inbox) add(list ...Record) {
	b.Lock()
	b.got = append(b.got, list...)
	b.Unlock()
}

func (b *inbox) of(tenant string) []Record {
	b.Lock()
	defer b.Unlock()
	var out []Record
	for _, r := range b.got {
		if r.Tenant == tenant {
			out = append(out, r)
		}
	}
	return out
}

func distinct(list []Record) []Record {
	var out []Record
	seen := map[string]bool{}
	for _, r := range list {
		key := fmt.Sprint(r.Action, r.Seq, r.Hash, r.Detail)
		if !seen[key] {
			out, seen[key] = append(out, r), true
		}
	}
	return out
}

func assertChain(t *testing.T, tenant string, list []Record, want int) {
	t.Helper()
	list = distinct(list)
	if len(list) != want {
		t.Fatalf("%s: %d different records, want %d", tenant, len(list), want)
	}
	prev := list[0].Prev
	for i, r := range list {
		at, err := time.Parse(timeShape, r.Time)
		if err != nil {
			t.Fatal(err)
		}
		actor := r.Actor
		if r.ActorRef != "" {
			actor = "ref:" + r.ActorRef
		}
		if r.Prev != prev || store.ChainHash(r.Prev, r.Tenant, model.AuditEntry{T: at, Actor: actor, Action: r.Action, Target: r.Target, Detail: r.Detail}) != r.Hash {
			t.Fatalf("%s: record %d does not follow the one before it: %+v", tenant, i, r)
		}
		prev = r.Hash
	}
}

type authority struct {
	dir  string
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	file string
}

func newAuthority(t *testing.T) *authority {
	t.Helper()
	a := &authority{dir: t.TempDir()}
	a.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	doc := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test authority"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, doc, doc, &a.key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	a.cert, _ = x509.ParseCertificate(der)
	a.file = a.save(t, "ca.pem", "CERTIFICATE", der)
	return a
}

func (a *authority) save(t *testing.T, name, kind string, der []byte) string {
	t.Helper()
	path := filepath.Join(a.dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (a *authority) issue(t *testing.T, name string) (certFile, keyFile string, pair tls.Certificate) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	doc := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, doc, a.cert, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := x509.MarshalPKCS8PrivateKey(key)
	certFile, keyFile = a.save(t, name+".pem", "CERTIFICATE", der), a.save(t, name+".key", "PRIVATE KEY", raw)
	if pair, err = tls.LoadX509KeyPair(certFile, keyFile); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile, pair
}

func newLog() *slog.Logger { return slog.New(slog.DiscardHandler) }
