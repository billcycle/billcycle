// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package mail

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a mail server for the tests, on loopback, which answers as it
// is told and keeps what it is given.
type fakeSMTP struct {
	port int
	// user and pass are the sign-in it asks for; empty, it offers none.
	user, pass string
	// tlsCfg, when set, is offered with STARTTLS, or from the first byte
	// when implicit.
	tlsCfg   *tls.Config
	implicit bool
	// replies are answers in place of its own, by the command's first word,
	// such as "RCPT": "550 5.1.1 No such user".
	replies map[string]string

	mu    sync.Mutex
	got   []received
	hello string
}

// received is one email the fake server took.
type received struct {
	from, to, data string
	signedIn       bool
	private        bool
}

// startSMTP starts f, and stops it when the test ends.
func startSMTP(t *testing.T, f *fakeSMTP) *fakeSMTP {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	f.port = ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

// config is how the sender reaches f.
func (f *fakeSMTP) config(security string) SMTPConfig {
	return SMTPConfig{Host: "127.0.0.1", Port: f.port, Security: security, Timeout: 5 * time.Second,
		Username: f.user, Password: f.pass, HelloName: "billing.fjord.example"}
}

func (f *fakeSMTP) received() []received {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]received(nil), f.got...)
}

func (f *fakeSMTP) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	private := false
	if f.implicit {
		conn, private = tls.Server(conn, f.tlsCfg), true
	}
	tp := textproto.NewConn(conn)
	say := func(format string, args ...any) { _ = tp.PrintfLine(format, args...) }
	say("220 fake.test ESMTP")
	var cur received
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		verb := strings.ToUpper(strings.Fields(line + " x")[0])
		if r, ok := f.replies[verb]; ok {
			say("%s", r)
			continue
		}
		switch verb {
		case "EHLO", "HELO":
			f.mu.Lock()
			f.hello = strings.TrimSpace(line[4:])
			f.mu.Unlock()
			lines := []string{"fake.test"}
			if f.tlsCfg != nil && !private {
				lines = append(lines, "STARTTLS")
			}
			if f.user != "" {
				lines = append(lines, "AUTH PLAIN")
			}
			for i, l := range lines {
				sep := "-"
				if i == len(lines)-1 {
					sep = " "
				}
				say("250%s%s", sep, l)
			}
		case "STARTTLS":
			say("220 2.0.0 Go ahead")
			tc := tls.Server(conn, f.tlsCfg)
			if err := tc.HandshakeContext(context.Background()); err != nil {
				return
			}
			conn, tp, private = tc, textproto.NewConn(tc), true
			say = func(format string, args ...any) { _ = tp.PrintfLine(format, args...) }
		case "AUTH":
			fields := strings.Fields(line)
			plain := ""
			if len(fields) == 3 {
				b, _ := base64.StdEncoding.DecodeString(fields[2])
				plain = string(b)
			}
			if f.user != "" && plain == "\x00"+f.user+"\x00"+f.pass {
				cur.signedIn = true
				say("235 2.7.0 Authentication successful")
			} else {
				say("535 5.7.8 Authentication failed")
			}
		case "MAIL":
			cur.from = between(line, "<", ">")
			say("250 2.1.0 Ok")
		case "RCPT":
			cur.to = between(line, "<", ">")
			say("250 2.1.5 Ok")
		case "DATA":
			say("354 End data with <CR><LF>.<CR><LF>")
			b, err := tp.ReadDotBytes()
			if err != nil {
				return
			}
			cur.data, cur.private = string(b), private
			f.mu.Lock()
			f.got = append(f.got, cur)
			f.mu.Unlock()
			cur = received{signedIn: cur.signedIn}
			say("250 2.0.0 Ok: queued as FAKE42")
		case "RSET", "NOOP":
			say("250 2.0.0 Ok")
		case "QUIT":
			say("221 2.0.0 Bye")
			return
		default:
			say("502 5.5.2 Command not recognized")
		}
	}
}

func between(s, open, closing string) string {
	_, after, _ := strings.Cut(s, open)
	before, _, _ := strings.Cut(after, closing)
	return before
}

// testCert is a certificate for 127.0.0.1, and the pool that trusts it.
func testCert(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fake.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:        true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion: tls.VersionTLS12}, pool
}
