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
	"bytes"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/testsupport"
)

// envelope is a test email from Fjord Works to one of its customers.
func envelope() Envelope {
	return Envelope{
		From:    mail.Address{Name: "Fjord Works", Address: "billing@fjord.example"},
		To:      mail.Address{Name: "Ana Ruiz", Address: "ana@harborpine.example"},
		Subject: "A test from BillCycle",
		Text:    "Your email is working.\n",
		HTML:    "<p>Your email is working.</p>",
	}
}

func TestBuild(t *testing.T) {
	e := envelope()
	e.From.Name, e.ReplyTo, e.Subject = "Café Ruiz", "replies@fjord.example", "Ünïcode subject"
	e.Text = strings.Repeat("A long line of text that goes on. ", 10) + "\n"
	at := time.Date(2026, 12, 7, 15, 4, 5, 0, time.UTC)
	raw, err := Build(e, "<42@fjord.example>", at)
	if err != nil {
		t.Fatal(err)
	}

	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	dec := new(mime.WordDecoder)
	subject, _ := dec.DecodeHeader(msg.Header.Get("Subject"))
	from, _ := msg.Header.AddressList("From")
	if subject != e.Subject || len(from) != 1 || from[0].Name != "Café Ruiz" ||
		msg.Header.Get("Reply-To") != "<replies@fjord.example>" || msg.Header.Get("Message-ID") != "<42@fjord.example>" ||
		msg.Header.Get("Auto-Submitted") != "auto-generated" || msg.Header.Get("Date") != "Mon, 07 Dec 2026 15:04:05 +0000" {
		t.Fatalf("headers: %v", msg.Header)
	}

	// Both parts, decoded, are what was written.
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	var parts []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		// Multipart decodes quoted-printable itself. Mail's lines end in
		// CRLF, whatever the template wrote.
		b, _ := io.ReadAll(p)
		parts = append(parts, p.Header.Get("Content-Type")+"|"+strings.ReplaceAll(string(b), "\r\n", "\n"))
	}
	if len(parts) != 2 || parts[0] != "text/plain; charset=utf-8|"+e.Text || parts[1] != "text/html; charset=utf-8|"+e.HTML {
		t.Fatalf("parts: %q", parts)
	}

	// Nothing is written into a header that could start another.
	for name, change := range map[string]func(*Envelope){
		"a subject":             func(e *Envelope) { e.Subject = "Hi\r\nBcc: someone@example.com" },
		"a name":                func(e *Envelope) { e.To.Name = "Ana\nBcc: x@example.com" },
		"an address":            func(e *Envelope) { e.To.Address = "ana" },
		"a reply-to":            func(e *Envelope) { e.ReplyTo = "not an address" },
		"a from with no domain": func(e *Envelope) { e.From.Address = "billing@" },
	} {
		e := envelope()
		change(&e)
		if _, err := Build(e, "<1@x>", at); err == nil {
			t.Errorf("%s that is not one was built", name)
		}
	}
}

func TestLogSender(t *testing.T) {
	var buf bytes.Buffer
	r, err := LogSender{Log: slog.New(slog.NewTextHandler(&buf, nil))}.Send(t.Context(), envelope())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(r.MessageID, "@fjord.example>") || !strings.Contains(r.Reply, "MAIL_SENDER=log") {
		t.Fatalf("receipt = %+v", r)
	}
	if got := buf.String(); !strings.Contains(got, "ana@harborpine.example") || !strings.Contains(got, "Your email is working") {
		t.Fatalf("logged %q", got)
	}
}

func TestSMTPSends(t *testing.T) {
	tlsCfg, pool := testCert(t)
	tests := []struct {
		name     string
		server   *fakeSMTP
		security string
	}{
		{"to a relay that needs no sign-in", &fakeSMTP{}, "none"},
		{"signed in", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse"}, "none"},
		{"with STARTTLS", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse", tlsCfg: tlsCfg}, "starttls"},
		{"over TLS", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse", tlsCfg: tlsCfg, implicit: true}, "tls"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := startSMTP(t, tt.server)
			cfg := f.config(tt.security)
			cfg.rootCAs = pool
			r, err := NewSMTPSender(cfg).Send(t.Context(), envelope())
			if err != nil {
				t.Fatal(err)
			}
			if r.Reply != "250 2.0.0 Ok: queued as FAKE42" || !strings.HasSuffix(r.MessageID, "@fjord.example>") {
				t.Fatalf("receipt = %+v", r)
			}
			got := f.received()
			if len(got) != 1 || got[0].from != "billing@fjord.example" || got[0].to != "ana@harborpine.example" ||
				!strings.Contains(got[0].data, "Subject: A test from BillCycle") ||
				got[0].signedIn != (tt.server.user != "") || got[0].private != (tt.security != "none") {
				t.Fatalf("received %+v", got)
			}
			if f.hello != "billing.fjord.example" {
				t.Fatalf("greeted as %q", f.hello)
			}
		})
	}
}

func TestSMTPFailures(t *testing.T) {
	tlsCfg, _ := testCert(t)
	closed, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()

	tests := []struct {
		name      string
		server    *fakeSMTP // nil: nothing listening
		security  string
		says      string
		permanent bool
		down      bool
		step      string
	}{
		{"nothing listening", nil, "none", "the connection was refused", false, true, stepConnect},
		{"the wrong password", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse"}, "none",
			"refused the sign-in: 535 5.7.8 Authentication failed", false, true, stepSignIn},
		{"no STARTTLS offered", &fakeSMTP{}, "starttls", "does not offer STARTTLS", false, true, stepPrivate},
		{"a certificate not trusted", &fakeSMTP{tlsCfg: tlsCfg, implicit: true}, "tls", "certificate cannot be trusted",
			false, true, stepPrivate},
		{"TLS to a port that does not speak it", &fakeSMTP{}, "tls", "could not reach", false, true, stepPrivate},
		{"the from address refused", &fakeSMTP{replies: map[string]string{"MAIL": "553 5.7.1 Sender not allowed"}}, "none",
			"refused the from address billing@fjord.example: 553", false, true, stepFrom},
		{"no such address", &fakeSMTP{replies: map[string]string{"RCPT": "550 5.1.1 No such user"}}, "none",
			"refused the address ana@harborpine.example: 550 5.1.1 No such user", true, false, stepTo},
		{"a mailbox full for now", &fakeSMTP{replies: map[string]string{"RCPT": "452 4.2.2 Mailbox full"}}, "none",
			"452 4.2.2 Mailbox full", false, false, stepTo},
		{"the email refused", &fakeSMTP{replies: map[string]string{"DATA": "552 5.3.4 Message too big"}}, "none",
			"refused the email: 552 5.3.4 Message too big", true, false, stepData},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := SMTPConfig{Host: "127.0.0.1", Port: nobody, Security: tt.security, Timeout: 5 * time.Second}
			if tt.server != nil {
				f := startSMTP(t, tt.server)
				cfg = f.config(tt.security)
				if tt.server.user != "" {
					cfg.Password = "the wrong one"
				}
			}
			_, err := NewSMTPSender(cfg).Send(t.Context(), envelope())
			if err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want it to say %q", err, tt.says)
			}
			if isPermanent(err) != tt.permanent || isServerError(err) != tt.down || stepOf(err) != tt.step {
				t.Fatalf("permanent %v, the server's %v, at %q: %v", isPermanent(err), isServerError(err), stepOf(err), err)
			}
		})
	}
}

// The delivery follows MAIL_SENDER and the settings.
func TestDeliveryFor(t *testing.T) {
	v := fjordWorks()
	log := testsupport.Logger()
	if d := DeliveryFor(config.MailSMTP, "https://billing.fjord.example", v, log); d.Sender != nil || d.ready() {
		t.Fatalf("with no server: %+v", d)
	}
	if d := DeliveryFor(config.MailLog, "https://billing.fjord.example", v, log); !d.ready() {
		t.Fatalf("to the log: %+v", d)
	}
	v.Mail.SMTPHost, v.Mail.ReplyTo = "mail.fjord.example", "replies@fjord.example"
	d := DeliveryFor(config.MailSMTP, "https://billing.fjord.example:8443", v, log)
	s, ok := d.Sender.(*SMTPSender)
	if !ok || s.cfg.Host != "mail.fjord.example" || s.cfg.Port != 587 || s.cfg.HelloName != "billing.fjord.example" ||
		d.From.Address != "billing@fjord.example" || d.ReplyTo != "replies@fjord.example" || d.KeepTrying != 24*time.Hour {
		t.Fatalf("through the server: %+v", d)
	}
}
