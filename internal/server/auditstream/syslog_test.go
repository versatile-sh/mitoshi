package auditstream

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func newServerTLS(pair tls.Certificate, clients *x509.Certificate) *tls.Config {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	if clients != nil {
		cfg.ClientCAs, cfg.ClientAuth = x509.NewCertPool(), tls.RequireAndVerifyClientCert
		cfg.ClientCAs.AddCert(clients)
	}
	return cfg
}

var rfc5424 = regexp.MustCompile(`^<(\d{1,3})>1 (\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{6}Z) ([!-~]{1,255}) mitoshi - audit - (\{.*\})$`)

type syslogServer struct {
	inbox
	t     *testing.T
	ln    net.Listener
	conns atomic.Int32
	limit func(conn int32) int
}

func newSyslogServer(t *testing.T, cfg *tls.Config, limit func(conn int32) int) *syslogServer {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := &syslogServer{t: t, ln: ln, limit: limit}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c, s.conns.Add(1))
		}
	}()
	return s
}

func (s *syslogServer) serve(c net.Conn, n int32) {
	defer func() { _ = c.Close() }()
	in := bufio.NewReader(c)
	for read := 0; s.limit == nil || read < s.limit(n); read++ {
		size, err := in.ReadString(' ')
		if err != nil {
			return
		}
		length, err := strconv.Atoi(strings.TrimSpace(size))
		if err != nil || length < 1 || length > 1<<20 {
			s.t.Errorf("the frame begins with %q", size)
			return
		}
		line := make([]byte, length)
		if _, err := io.ReadFull(in, line); err != nil {
			return
		}
		m := rfc5424.FindSubmatch(line)
		var r Record
		if m == nil || json.Unmarshal(m[4], &r) != nil || string(m[2]) != r.Time || string(m[3]) != "mitoshi.example.org" {
			s.t.Errorf("the message is %q", line)
			return
		}
		if want := map[bool]string{false: "110", true: "108"}[r.refused()]; string(m[1]) != want {
			s.t.Errorf("priority %s for %+v", m[1], r)
		}
		s.add(r)
	}
}

func syslogSpec(s *syslogServer, ca *authority) Spec {
	return Spec{ID: "siem", Kind: KindSyslog, Address: s.ln.Addr().String(), CAFile: ca.file, From: FromStart}
}

func TestSyslogOverTLSSurvivesABrokenConnection(t *testing.T) {
	t.Parallel()
	ca := newAuthority(t)
	_, _, pair := ca.issue(t, "syslog")
	srv := newSyslogServer(t, newServerTLS(pair, nil), func(conn int32) int {
		if conn < 4 {
			return 130
		}
		return 1 << 30
	})
	s, tail := openStore(t, "memory")
	write(t, s, "acme", 0, 400)
	start(t, tail, "", syslogSpec(srv, ca))
	until(t, "all arrive", func() bool { return len(distinct(srv.of("acme"))) == 400 })
	assertChain(t, "acme", srv.of("acme"), 400)
	if srv.conns.Load() < 4 {
		t.Errorf("only %d connections", srv.conns.Load())
	}
}

func TestSyslogNeedsBothSidesToTrustEachOther(t *testing.T) {
	t.Parallel()
	ca, stranger := newAuthority(t), newAuthority(t)
	_, _, pair := ca.issue(t, "syslog")
	certFile, keyFile, _ := ca.issue(t, "mitoshi")
	badCert, badKey, _ := stranger.issue(t, "mitoshi")
	tests := []struct {
		name string
		edit func(*Spec)
		ok   bool
	}{
		{"a client certificate that the server knows", func(s *Spec) { s.CertFile, s.KeyFile = certFile, keyFile }, true},
		{"no client certificate", func(*Spec) {}, false},
		{"a client certificate of somebody else", func(s *Spec) { s.CertFile, s.KeyFile = badCert, badKey }, false},
		{"a server that this side does not know", func(s *Spec) { s.CertFile, s.KeyFile, s.CAFile = certFile, keyFile, stranger.file }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newSyslogServer(t, newServerTLS(pair, ca.cert), nil)
			s, tail := openStore(t, "memory")
			write(t, s, "acme", 0, 3)
			spec := syslogSpec(srv, ca)
			tc.edit(&spec)
			st := start(t, tail, "", spec)
			if tc.ok {
				until(t, "all arrive", func() bool { return len(srv.of("acme")) == 3 })
				return
			}
			until(t, "the stream says that it waits", func() bool {
				list, _ := st.Look(t.Context())
				return len(list) == 1 && list[0].State == StateFailing && list[0].Rows == 3
			})
			if got := srv.of("acme"); len(got) != 0 {
				t.Errorf("%d records left", len(got))
			}
		})
	}
}

func TestHostileTextStaysInsideItsMessage(t *testing.T) {
	t.Parallel()
	hostile := "allow \n<0>1 - forged\r\n\x00\x1b[31m \xff" + strings.Repeat("é", maxField)
	r := Record{Server: "bad host\n", Tenant: "acme", Seq: 1, T: noon, Time: noon.Format(timeShape), Actor: "x\"} {\"a\":1", Action: "read_runs", Detail: hostile}
	clipped, cut := clip(r.Detail)
	if !cut || len(clipped) > maxField {
		t.Fatalf("clip = %d bytes, %v", len(clipped), cut)
	}
	r.Detail = clipped
	s := newSyslog("127.0.0.1:1", r.Server, nil)
	frame := string(s.frame(nil, r))
	size, line, _ := strings.Cut(frame, " ")
	if strings.ContainsAny(line, "\r\n\x00\x1b") || size != fmt.Sprint(len(line)) || !rfc5424.MatchString(line) {
		t.Fatalf("frame = %.200q", frame)
	}
	body, err := collectorBody([]Record{r})
	if err != nil || strings.Count(string(body), "\n") != 1 || !json.Valid(body) {
		t.Fatalf("%v %.200q", err, body)
	}
}
