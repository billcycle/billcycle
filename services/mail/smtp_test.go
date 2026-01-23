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
	"io"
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
	// greeting is what it says first, in place of its own; silent, it says
	// nothing at all, as a port that waits for its client to speak first.
	greeting string
	silent   bool
	// queued is its answer once it has the email, in place of its own, such
	// as "554 5.7.1 Rejected as spam".
	queued string
	// hangUpAt is the command it hangs up at without a word, and stallAt the
	// one it stops answering at, which it says on stalled (when set) before
	// it waits for the sender to give up.
	hangUpAt, stallAt string
	stalled           chan struct{}

	mu    sync.Mutex
	got   []received
	hello string
	// said are the commands it was sent, by their first word, in turn.
	said []string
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

// conversation is the commands f was sent, in turn, as one line.
func (f *fakeSMTP) conversation() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.said, " ")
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
	if f.silent {
		// Until the sender gives up and closes, which ends the read.
		_, _ = tp.ReadLine()
		return
	}
	greeting := "220 fake.test ESMTP"
	if f.greeting != "" {
		greeting = f.greeting
	}
	say("%s", greeting)
	var cur received
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		if !isText(line) {
			// Not SMTP, such as TLS spoken to a port that does not speak
			// it, whose random bytes could otherwise now and then make a
			// line that looks like a command. Nothing it says is kept or
			// answered, and it is not hung up on either: closing with what
			// it sent unread would reset the connection, and the sender
			// might see that in place of the greeting.
			_, _ = io.Copy(io.Discard, tp.R)
			return
		}
		verb := strings.ToUpper(strings.Fields(line + " x")[0])
		// Kept before it is answered, so that the sender, which waits for
		// every answer, has had each one kept by the time it returns.
		f.mu.Lock()
		f.said = append(f.said, verb)
		f.mu.Unlock()
		switch verb {
		case f.hangUpAt:
			return
		case f.stallAt:
			if f.stalled != nil {
				close(f.stalled)
			}
			_, _ = tp.ReadLine()
			return
		}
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
			if f.queued != "" {
				say("%s", f.queued)
				cur = received{signedIn: cur.signedIn}
				continue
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

// isText is whether line could be an SMTP command: printable ASCII and
// nothing else, which every command a sender writes is. "*", how a sender
// calls off a sign-in, is one too.
func isText(line string) bool {
	for i := range len(line) {
		if line[i] < ' ' || line[i] > '~' {
			return false
		}
	}
	return true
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
