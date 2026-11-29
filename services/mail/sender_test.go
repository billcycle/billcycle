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
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"syscall"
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

// An email that carries a file is a mixed message: its two parts first, as
// an email without one has them, then the file in base64, in lines of 76
// characters, under its name, written both ways for a name beyond ASCII.
func TestBuildWithAnAttachment(t *testing.T) {
	e := envelope()
	pdf := bytes.Repeat([]byte("%PDF-1.7 pages and fonts "), 20)
	e.Attachments = []Attachment{{Name: "INV-2026-0007 Café Łódź.pdf", Type: "application/pdf", Data: pdf, Pages: 1}}
	raw, err := Build(e, "<42@fjord.example>", time.Date(2026, 12, 7, 15, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/mixed" {
		t.Fatalf("the message is %q, %v", kind, err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	first, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	kind, inner, err := mime.ParseMediaType(first.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" {
		t.Fatalf("its first part is %q, %v", kind, err)
	}
	var texts []string
	ir := multipart.NewReader(first, inner["boundary"])
	for {
		p, err := ir.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, p.Header.Get("Content-Type"))
	}
	if strings.Join(texts, ", ") != "text/plain; charset=utf-8, text/html; charset=utf-8" {
		t.Errorf("its texts are %q", texts)
	}
	file, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	_, named, _ := mime.ParseMediaType(file.Header.Get("Content-Type"))
	disposition, saved, _ := mime.ParseMediaType(file.Header.Get("Content-Disposition"))
	if !strings.HasPrefix(file.Header.Get("Content-Type"), "application/pdf;") || named["name"] != e.Attachments[0].Name ||
		disposition != "attachment" || saved["filename"] != e.Attachments[0].Name || file.Header.Get("Content-Transfer-Encoding") != "base64" {
		t.Errorf("the file's headers are %v", file.Header)
	}
	body, _ := io.ReadAll(file)
	lines := strings.Split(strings.TrimRight(string(body), "\r\n"), "\r\n")
	for i, l := range lines {
		if len(l) > 76 || (i < len(lines)-1 && len(l) != 76) {
			t.Fatalf("line %d of the file is %d characters", i, len(l))
		}
	}
	if got, err := base64.StdEncoding.DecodeString(strings.Join(lines, "")); err != nil || !bytes.Equal(got, pdf) {
		t.Errorf("the file decodes to %q, %v", got, err)
	}
	if _, err := mr.NextPart(); err != io.EOF {
		t.Errorf("after the file, %v", err)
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

	// What an email carries is logged by name.
	buf.Reset()
	e := envelope()
	e.Attachments = []Attachment{{Name: "INV-2026-0007.pdf", Type: "application/pdf", Data: []byte("%PDF-1.7")}}
	if _, err := (LogSender{Log: slog.New(slog.NewTextHandler(&buf, nil))}).Send(t.Context(), e); err != nil ||
		!strings.Contains(buf.String(), "attachments=[INV-2026-0007.pdf]") {
		t.Fatalf("logged %q, %v", buf.String(), err)
	}

	// An address that can never exist is refused for good, and nothing is
	// written.
	buf.Reset()
	e = envelope()
	e.To.Address = "dana@harborpine.INVALID"
	_, err = LogSender{Log: slog.New(slog.NewTextHandler(&buf, nil))}.Send(t.Context(), e)
	if !isPermanent(err) || !strings.HasPrefix(err.Error(), "550 5.1.2 harborpine.INVALID does not exist") {
		t.Fatalf("err = %v, want it refused for good", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("logged %q", buf.String())
	}
}

func TestSMTPSends(t *testing.T) {
	tlsCfg, pool := testCert(t)
	tests := []struct {
		name     string
		server   *fakeSMTP
		security string
		change   func(*SMTPConfig)
		// said is what the server was sent, in turn.
		said string
	}{
		{"to a relay that needs no sign-in", &fakeSMTP{}, "none", nil, "EHLO MAIL RCPT DATA QUIT"},
		{"signed in", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse"}, "none", nil,
			"EHLO AUTH MAIL RCPT DATA QUIT"},
		{"with STARTTLS", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse", tlsCfg: tlsCfg}, "starttls", nil,
			"EHLO STARTTLS EHLO AUTH MAIL RCPT DATA QUIT"},
		{"over TLS", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse", tlsCfg: tlsCfg, implicit: true}, "tls", nil,
			"EHLO AUTH MAIL RCPT DATA QUIT"},
		// A timeout of none would set every deadline in the past, and fail
		// each send before it began.
		{"with no timeout set", &fakeSMTP{}, "none", func(c *SMTPConfig) { c.Timeout = 0 }, "EHLO MAIL RCPT DATA QUIT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := startSMTP(t, tt.server)
			cfg := f.config(tt.security)
			cfg.rootCAs = pool
			if tt.change != nil {
				tt.change(&cfg)
			}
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
			if got := f.conversation(); got != tt.said {
				t.Fatalf("the server was sent %q, want %q", got, tt.said)
			}
		})
	}
}

// A sender told no timeout waits as long as a mail server may take to answer.
func TestSMTPSenderTimeout(t *testing.T) {
	tests := []struct {
		name  string
		given time.Duration
		want  time.Duration
	}{
		{"none", 0, 15 * time.Second},
		{"less than none", -time.Second, 15 * time.Second},
		{"its own", 30 * time.Second, 30 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewSMTPSender(SMTPConfig{Timeout: tt.given}).cfg.Timeout; got != tt.want {
				t.Fatalf("waits %s, want %s", got, tt.want)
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

	// long is an email too long to wait in the connection's buffer, so that
	// some of it is written while the rest is still being handed over.
	long := func(e *Envelope) { e.Text = strings.Repeat("A line of the email, one of many.\n", 200) }
	refuse := func(verb, reply string) *fakeSMTP { return &fakeSMTP{replies: map[string]string{verb: reply}} }

	tests := []struct {
		name     string
		server   *fakeSMTP // nil: nothing listening
		security string
		change   func(*SMTPConfig)
		envelope func(*Envelope)
		says     string
		// permanent is a failure no try again would change, and down one of
		// the server's that every email would meet.
		permanent, down bool
		step            string
		// said is what the server was sent, in turn, before it ended.
		said string
	}{
		{"nothing listening", nil, "none", nil, nil, "the connection was refused", false, true, stepConnect, ""},
		// A host name no resolver would look up, so that no network is asked.
		{"no such host", nil, "none", func(c *SMTPConfig) { c.Host = "smtp..example.com" }, nil,
			"there is no such host", false, true, stepConnect, ""},
		{"turned away at the greeting", &fakeSMTP{greeting: "554 5.3.2 No mail service here"}, "none", nil, nil,
			"did not answer as a mail server does: 554 5.3.2 No mail service here", false, true, stepConnect, ""},
		{"a port that says nothing", &fakeSMTP{silent: true}, "none", func(c *SMTPConfig) { c.Timeout = 200 * time.Millisecond },
			nil, "did not answer as a mail server does: it did not answer in time", false, true, stepConnect, ""},
		{"not welcome", &fakeSMTP{replies: map[string]string{"EHLO": "550 5.7.1 Not welcome", "HELO": "550 5.7.1 Not welcome"}},
			"none", nil, nil, "did not answer as a mail server does: 550 5.7.1 Not welcome", false, true, stepConnect, "EHLO HELO"},
		{"the wrong password", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse"}, "none", nil, nil,
			"refused the sign-in: 535 5.7.8 Authentication failed", false, true, stepSignIn, "EHLO AUTH * QUIT"},
		{"no STARTTLS offered", &fakeSMTP{}, "starttls", nil, nil, "does not offer STARTTLS", false, true, stepPrivate, "EHLO"},
		{"STARTTLS to a certificate not trusted", &fakeSMTP{tlsCfg: tlsCfg}, "starttls", nil, nil,
			"private: its certificate cannot be trusted", false, true, stepPrivate, "EHLO STARTTLS"},
		{"a certificate not trusted", &fakeSMTP{tlsCfg: tlsCfg, implicit: true}, "tls", nil, nil,
			"certificate cannot be trusted", false, true, stepPrivate, ""},
		{"TLS to a port that does not speak it", &fakeSMTP{}, "tls", nil, nil, "could not reach", false, true, stepPrivate, ""},
		{"the from address refused", refuse("MAIL", "553 5.7.1 Sender not allowed"), "none", nil, nil,
			"refused the from address billing@fjord.example: 553", false, true, stepFrom, "EHLO MAIL"},
		{"the address bounced email goes to refused", refuse("MAIL", "553 5.7.1 Sender not allowed"), "none", nil,
			func(e *Envelope) { e.BounceTo = "bounces@fjord.example" },
			"refused the address bounced email goes to, bounces@fjord.example: 553", false, true, stepBounce, "EHLO MAIL"},
		// A server that hangs up refuses nothing: it says nothing of the
		// address or the email, so the failure points to no setting, and is
		// worth trying again.
		{"hung up on at the from address", &fakeSMTP{hangUpAt: "MAIL"}, "none", nil, nil,
			"hung up before saying it had taken the email", false, true, "", "EHLO MAIL"},
		{"hung up on at the sign-in", &fakeSMTP{user: "billing@fjord.example", pass: "correct horse", hangUpAt: "AUTH"}, "none", nil, nil,
			"hung up during the sign-in", false, true, stepSignIn, "EHLO AUTH"},
		{"no such address", refuse("RCPT", "550 5.1.1 No such user"), "none", nil, nil,
			"refused the address ana@harborpine.example: 550 5.1.1 No such user", true, false, stepTo, "EHLO MAIL RCPT"},
		{"a mailbox full for now", refuse("RCPT", "452 4.2.2 Mailbox full"), "none", nil, nil,
			"452 4.2.2 Mailbox full", false, false, stepTo, "EHLO MAIL RCPT"},
		{"hung up on at the address", &fakeSMTP{hangUpAt: "RCPT"}, "none", nil, nil,
			"hung up before saying it had taken the email", false, false, "", "EHLO MAIL RCPT"},
		{"the email refused", refuse("DATA", "552 5.3.4 Message too big"), "none", nil, nil,
			"refused the email: 552 5.3.4 Message too big", true, false, stepData, "EHLO MAIL RCPT DATA"},
		{"the email refused once it was in", &fakeSMTP{queued: "554 5.7.1 Rejected as spam"}, "none", nil, nil,
			"refused the email: 554 5.7.1 Rejected as spam", true, false, stepData, "EHLO MAIL RCPT DATA"},
		{"the email put off once it was in", &fakeSMTP{queued: "451 4.7.1 Try again later"}, "none", nil, nil,
			"refused the email: 451 4.7.1 Try again later", false, false, stepData, "EHLO MAIL RCPT DATA"},
		// A connection lost while the email is handed over is worth trying
		// again, wherever it was lost.
		{"the connection lost at DATA", &fakeSMTP{}, "none", breakAt("DATA\r\n"), nil,
			"broke before saying it had taken the email: write tcp: broken pipe", false, false, "", "EHLO MAIL RCPT"},
		{"the connection lost in the email", &fakeSMTP{}, "none", breakAt("Subject: "), long,
			"broke before saying it had taken the email: write tcp: broken pipe", false, false, "", "EHLO MAIL RCPT DATA"},
		{"the connection lost at the email's end", &fakeSMTP{}, "none", breakAt("Subject: "), nil,
			"broke before saying it had taken the email: write tcp: broken pipe", false, false, "", "EHLO MAIL RCPT DATA"},
		// An email that cannot be written goes nowhere: no server could take
		// it, so none is asked.
		{"an address that is not one", &fakeSMTP{}, "none", nil, func(e *Envelope) { e.To.Address = "ana" },
			`"ana" is not an address`, true, false, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := SMTPConfig{Host: "127.0.0.1", Port: nobody, Security: tt.security, Timeout: 5 * time.Second}
			f := &fakeSMTP{}
			if tt.server != nil {
				f = startSMTP(t, tt.server)
				cfg = f.config(tt.security)
				if tt.server.user != "" {
					cfg.Password = "the wrong one"
				}
			}
			if tt.change != nil {
				tt.change(&cfg)
			}
			e := envelope()
			if tt.envelope != nil {
				tt.envelope(&e)
			}
			_, err := NewSMTPSender(cfg).Send(t.Context(), e)
			if err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want it to say %q", err, tt.says)
			}
			if isPermanent(err) != tt.permanent || isServerError(err) != tt.down || stepOf(err) != tt.step {
				t.Fatalf("permanent %v, the server's %v, at %q: %v", isPermanent(err), isServerError(err), stepOf(err), err)
			}
			if got := f.conversation(); got != tt.said {
				t.Fatalf("the server was sent %q, want %q", got, tt.said)
			}
			if got := f.received(); len(got) != 0 {
				t.Fatalf("the server has %d emails, want none", len(got))
			}
		})
	}
}

// A send under way ends when the server shuts down, rather than waiting out
// its timeout: the connection is closed under it.
func TestSMTPStopsWhenTheServerDoes(t *testing.T) {
	f := startSMTP(t, &fakeSMTP{stallAt: "EHLO", stalled: make(chan struct{})})
	cfg := f.config("none")
	cfg.Timeout = time.Minute
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := NewSMTPSender(cfg).Send(ctx, envelope())
		done <- err
	}()
	select {
	case <-f.stalled:
	case err := <-done:
		t.Fatalf("the send ended before the server stopped answering: %v", err)
	}

	stop()
	// Well inside the fake server's own deadline of ten seconds, which would
	// otherwise be what ended it.
	select {
	case err := <-done:
		if !isServerError(err) || stepOf(err) != stepConnect || !strings.Contains(err.Error(), "did not answer as a mail server does") {
			t.Fatalf("err = %v, want the server's, at connecting", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the send went on after the server shut down")
	}
}

// errBroken is what a connection that breaks says.
var errBroken = &net.OpError{Op: "write", Net: "tcp", Err: syscall.EPIPE}

// breaks is a connection that breaks at the first write holding at, and
// stays broken: one lost in the middle of an email, at a moment no real
// server can be timed to.
type breaks struct {
	net.Conn
	at     string
	broken bool
}

func (b *breaks) Write(p []byte) (int, error) {
	if b.broken || bytes.Contains(p, []byte(b.at)) {
		b.broken = true
		return 0, errBroken
	}
	return b.Conn.Write(p)
}

// breakAt has the sender's connection break at the first write holding at.
// Nothing reaches the server from that write on.
func breakAt(at string) func(*SMTPConfig) {
	return func(c *SMTPConfig) {
		c.wrap = func(conn net.Conn) net.Conn { return &breaks{Conn: conn, at: at} }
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
	v.Mail.BounceAddress = "bounces@fjord.example"
	d := DeliveryFor(config.MailSMTP, "https://billing.fjord.example:8443", v, log)
	s, ok := d.Sender.(*SMTPSender)
	if !ok || s.cfg.Host != "mail.fjord.example" || s.cfg.Port != 587 || s.cfg.HelloName != "billing.fjord.example" ||
		d.From.Address != "billing@fjord.example" || d.ReplyTo != "replies@fjord.example" ||
		d.BounceTo != "bounces@fjord.example" || d.KeepTrying != 24*time.Hour {
		t.Fatalf("through the server: %+v", d)
	}
}

// What a server refused is quoted from its reply; any other answer it gave
// that is no reply, such as the mail client refusing to send a line, is
// passed on as it came, still a refusal at its step.
func TestRefusedWithoutAReply(t *testing.T) {
	err := refused("mail.harborpine.example", stepTo, "the address ana@harborpine.example", errors.New("smtp: a line must not hold a line break"))
	if got := err.Error(); got != "mail.harborpine.example refused the address ana@harborpine.example: smtp: a line must not hold a line break" ||
		stepOf(err) != stepTo {
		t.Fatalf("refused = %q at %q", got, stepOf(err))
	}
}
