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
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/services/settings"
)

// Envelope is one email, written and ready to hand to the mail server.
type Envelope struct {
	From mail.Address
	// ReplyTo is where replies go, or "" for the from address.
	ReplyTo string
	// BounceTo is where a server that cannot deliver the email sends its
	// notice, or "" for the from address.
	BounceTo string
	To       mail.Address
	// CopyFor is the address a blind copy is handed to the server for, in
	// place of To, which its headers still name; "" for an email itself.
	CopyFor string
	Subject string
	Text    string
	HTML    string
	// Attachments are the files the email carries: its document's PDF, when
	// it carries one.
	Attachments []Attachment
}

// recipient is the address the email is handed to the server for.
func (e Envelope) recipient() string {
	if e.CopyFor != "" {
		return e.CopyFor
	}
	return e.To.Address
}

// Attachment is a file an email carries: its name and media type, what it
// holds, and how many pages it has, for a document's PDF.
type Attachment struct {
	Name  string
	Type  string
	Data  []byte
	Pages int
}

// Receipt is what the mail server said when it took an email.
type Receipt struct {
	// MessageID is the Message-ID the email went with.
	MessageID string
	// Reply is the server's answer, such as "250 2.0.0 Ok: queued as 4F3B2",
	// which names the email in the server's own logs.
	Reply string
}

// Sender hands an email to whatever delivers it.
type Sender interface {
	Send(ctx context.Context, e Envelope) (Receipt, error)
}

// permanentError is a failure no try again would change: the server said the
// address does not exist, or will never take this email.
type permanentError struct{ err error }

func (p permanentError) Error() string { return p.err.Error() }
func (p permanentError) Unwrap() error { return p.err }

func permanent(err error) error { return permanentError{err: err} }

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

// serverError is a failure before any address was named: of the connection,
// the server, or the sign-in. Every email would meet it, so the worker stops
// trying others until its next look.
type serverError struct{ err error }

func (s serverError) Error() string { return s.err.Error() }
func (s serverError) Unwrap() error { return s.err }

func isServerError(err error) bool {
	var s serverError
	return errors.As(err, &s)
}

// The steps of handing an email over, for saying which setting a failure
// points to.
const (
	// stepConnect is reaching the server and its greeting.
	stepConnect = "connect"
	// stepPrivate is making the connection private: STARTTLS, or TLS from
	// the first byte.
	stepPrivate = "private"
	stepSignIn  = "sign_in"
	stepFrom    = "from"
	// stepBounce is stepFrom when bounced email goes to an address of its
	// own, which is the one the server is told email comes from.
	stepBounce = "bounce"
	stepTo     = "to"
	stepData   = "data"
)

// stepError is a failure at one step.
type stepError struct {
	step string
	err  error
}

func (s stepError) Error() string { return s.err.Error() }
func (s stepError) Unwrap() error { return s.err }

// at is err as a failure at step.
func at(step string, err error) error { return stepError{step: step, err: err} }

// stepOf is the step err failed at, or "" for one at none.
func stepOf(err error) string {
	var s stepError
	if errors.As(err, &s) {
		return s.step
	}
	return ""
}

// LogSender writes each email to the log instead of sending it, for
// development: the text, links and all, is how a developer follows them.
// Configuration refuses it in production.
//
// An address at .invalid, the domain kept for addresses that can never
// exist, is refused for good, as a mail server would refuse it: that is how
// a developer, or a test, sees what a failed email looks like and is dealt
// with, without a mail server to refuse one.
type LogSender struct {
	Log *slog.Logger
}

// Send logs the email, or refuses it when it is to nowhere.
func (l LogSender) Send(_ context.Context, e Envelope) (Receipt, error) {
	if _, domain, _ := strings.Cut(e.recipient(), "@"); strings.HasSuffix(strings.ToLower(domain), ".invalid") {
		return Receipt{}, permanent(fmt.Errorf("550 5.1.2 %s does not exist: MAIL_SENDER=log refuses .invalid, as a mail server would", domain))
	}
	id := messageID(e.From.Address)
	attrs := []any{"to", e.To.Address, "subject", e.Subject, "message_id", id, "text", e.Text}
	if e.CopyFor != "" {
		attrs = append(attrs, "copy_for", e.CopyFor)
	}
	if len(e.Attachments) > 0 {
		// What it carries, by name, for a developer to see it went.
		names := make([]string, len(e.Attachments))
		for i, a := range e.Attachments {
			names[i] = a.Name
		}
		attrs = append(attrs, "attachments", names)
	}
	l.Log.Info("email written to the log, not sent (MAIL_SENDER=log)", attrs...)
	return Receipt{MessageID: id, Reply: apierr.English("Written to the server's log, as MAIL_SENDER=log says")}, nil
}

// SMTPConfig is how to reach the mail server.
type SMTPConfig struct {
	Host string
	Port int
	// Security is "starttls", "tls" or "none".
	Security string
	Username string
	Password string
	// Timeout is how long to wait for the server to answer.
	Timeout time.Duration
	// HelloName is the name BillCycle gives itself when it greets the
	// server: the host it is reached at. Empty, "localhost", which some
	// servers refuse.
	HelloName string

	// rootCAs are the authorities the server's certificate must come from,
	// in place of the system's, for tests.
	rootCAs *x509.CertPool
	// wrap, when set, is put around the connection once it is made, for tests
	// to break it where no server can be timed to: between two writes the
	// sender makes one after the other.
	wrap func(net.Conn) net.Conn
}

// SMTPConfigFor is the mail server Settings › Sending mail names, greeted as
// the host of publicURL.
func SMTPConfigFor(m settings.Mail, publicURL string) SMTPConfig {
	hello := strings.TrimPrefix(strings.TrimPrefix(publicURL, "https://"), "http://")
	if host, _, err := net.SplitHostPort(hello); err == nil {
		hello = host
	}
	return SMTPConfig{
		Host: m.SMTPHost, Port: m.SMTPPort, Security: m.SMTPSecurity,
		Username: m.SMTPUsername, Password: m.SMTPPassword, Timeout: m.SMTPTimeout, HelloName: hello,
	}
}

// DeliveryFor is how email leaves under the settings v: to the log under
// MAIL_SENDER=log, through the server Sending mail names otherwise, and held
// in the outbox while it names none.
func DeliveryFor(sender, publicURL string, v settings.Values, log *slog.Logger) Delivery {
	d := Delivery{From: v.From(), ReplyTo: v.Mail.ReplyTo, BounceTo: v.Mail.BounceAddress, CopyTo: v.Mail.CopyTo,
		KeepTrying: v.Mail.KeepTrying}
	switch {
	case sender == config.MailLog:
		d.Sender = LogSender{Log: log.With("component", "mail")}
	case v.Mail.HasServer():
		d.Sender = NewSMTPSender(SMTPConfigFor(v.Mail, publicURL))
	}
	return d
}

// SMTPSender hands email to a mail server over SMTP.
type SMTPSender struct {
	cfg SMTPConfig
}

// NewSMTPSender returns a sender for cfg.
func NewSMTPSender(cfg SMTPConfig) *SMTPSender {
	if cfg.Timeout <= 0 {
		// A zero timeout would set every deadline in the past.
		cfg.Timeout = 15 * time.Second
	}
	return &SMTPSender{cfg: cfg}
}

// Send hands e to the server.
func (s *SMTPSender) Send(ctx context.Context, e Envelope) (Receipt, error) {
	id := messageID(e.From.Address)
	body, err := Build(e, id, time.Now())
	if err != nil {
		return Receipt{}, permanent(err)
	}
	c, closeConn, err := s.open(ctx)
	if err != nil {
		return Receipt{}, err
	}
	defer closeConn()

	host := s.cfg.Host
	step, sender, what := stepFrom, e.From.Address, apierr.English("the from address %s", e.From.Address)
	if e.BounceTo != "" {
		step, sender, what = stepBounce, e.BounceTo,
			apierr.English("the address bounced email goes to, %s", e.BounceTo)
	}
	if err := c.Mail(sender); err != nil {
		return Receipt{}, serverError{refused(host, step, what, err)}
	}
	if err := c.Rcpt(e.recipient()); err != nil {
		return Receipt{}, byReply(refused(host, stepTo, apierr.English("the address %s", e.recipient()), err))
	}
	reply, err := data(c, body)
	if err != nil {
		return Receipt{}, byReply(refused(host, stepData, apierr.English("the email"), err))
	}
	// Taken: a server that does not say goodbye has the email all the same.
	_ = c.Quit()
	return Receipt{MessageID: id, Reply: reply}, nil
}

// open connects to the server, greets it, makes the connection private and
// signs in, as the settings say, and returns the client with what closes it.
// Anything that goes wrong here is the server's or the connection's, which
// every email would meet.
func (s *SMTPSender) open(ctx context.Context) (*smtp.Client, func(), error) {
	host := s.cfg.Host
	addr := net.JoinHostPort(host, strconv.Itoa(s.cfg.Port))
	dialer := &net.Dialer{Timeout: s.cfg.Timeout}
	tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: s.cfg.rootCAs}
	var conn net.Conn
	var err error
	if s.cfg.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		// TLS from the first byte that fails is the security setting's
		// to answer for: a certificate not trusted, or a port that does not
		// speak TLS.
		step := stepConnect
		var certErr *tls.CertificateVerificationError
		var recordErr tls.RecordHeaderError
		if s.cfg.Security == "tls" && (errors.As(err, &certErr) || errors.As(err, &recordErr)) {
			step = stepPrivate
		}
		return nil, nil, serverError{at(step, wrong("could not reach %s: %s", addr, Why(err)))}
	}
	if s.cfg.wrap != nil {
		conn = s.cfg.wrap(conn)
	}
	// One deadline for the whole conversation, and the connection closed
	// when the server shuts down, rather than waited out.
	_ = conn.SetDeadline(time.Now().Add(s.cfg.Timeout))
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		stop()
		_ = conn.Close()
		return nil, nil, serverError{at(stepConnect, wrong("%s did not answer as a mail server does: %s", addr, Why(err)))}
	}
	closeConn := func() {
		stop()
		_ = c.Close()
	}
	fail := func(step string, err error) (*smtp.Client, func(), error) {
		closeConn()
		return nil, nil, serverError{at(step, err)}
	}
	if s.cfg.HelloName != "" {
		if err := c.Hello(s.cfg.HelloName); err != nil {
			return fail(stepConnect, wrong("%s did not answer as a mail server does: %s", addr, Why(err)))
		}
	}
	if s.cfg.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fail(stepPrivate, wrong("%s does not offer STARTTLS: choose TLS for it, or another port", addr))
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fail(stepPrivate, wrong("could not make the connection to %s private: %s", addr, Why(err)))
		}
	}
	if s.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, host)); err != nil {
			if lost(err) {
				return fail(stepSignIn, hungUp(host, apierr.English("during the sign-in"), err))
			}
			return fail(stepSignIn, wrong("%s refused the sign-in: %s", host, Why(err)))
		}
	}
	return c, closeConn, nil
}

// data sends the email's body, and returns what the server answered when it
// took it, which net/smtp's own Data does not give back.
func data(c *smtp.Client, body []byte) (string, error) {
	id, err := c.Text.Cmd("DATA")
	if err != nil {
		return "", err
	}
	c.Text.StartResponse(id)
	_, _, err = c.Text.ReadResponse(354)
	c.Text.EndResponse(id)
	if err != nil {
		return "", err
	}
	w := c.Text.DotWriter()
	if _, err := w.Write(body); err != nil {
		_ = w.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	code, msg, err := c.Text.ReadResponse(250)
	if err != nil {
		return "", err
	}
	return replyText(code, msg), nil
}

// refused is a failure at step, worded by what the server did: it refused
// what, with a reply quoted after it, or it answered nothing, having hung up
// or the connection having broken. That is no refusal: it says nothing of
// the address or the email, so it points to no setting, and the email is
// worth trying again.
func refused(host, step, what string, err error) error {
	if lost(err) {
		return hungUp(host, apierr.English("before saying it had taken the email"), err)
	}
	return at(step, wrong("%s refused %s: %w", host, what, said(err)))
}

// wrong is what went wrong in handing an email over, as format says it with
// args, in English, which the Emails page and the Try on Settings › Sending
// mail tell in the reader's language (apierr.Retold).
func wrong(format string, args ...any) error { return fmt.Errorf(format, args...) }

// hungUp words a failure of the connection's, at when: the server hung up,
// or the connection broke or timed out.
func hungUp(host, when string, err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return wrong("%s hung up %s", host, when)
	}
	return wrong("the connection to %s broke %s: %s", host, when, Why(err))
}

// lost reports whether err is the connection's rather than an answer: the
// server hung up, or the connection broke or timed out.
func lost(err error) bool {
	var netErr net.Error
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) || errors.As(err, &netErr)
}

// said is err with a server's reply in it written as the server wrote it,
// rather than quoted, as textproto writes it.
func said(err error) error {
	var r *textproto.Error
	if errors.As(err, &r) {
		return reply{r}
	}
	return err
}

// reply is a server's answer that was not the one hoped for.
type reply struct{ r *textproto.Error }

func (e reply) Error() string { return replyText(e.r.Code, e.r.Msg) }
func (e reply) Unwrap() error { return e.r }

// replyText is a reply on one line: one of several lines is joined to the
// others.
func replyText(code int, msg string) string {
	return fmt.Sprintf("%03d %s", code, strings.ReplaceAll(msg, "\n", " "))
}

// byReply is err as the server's reply makes it: a 5xx is the server saying
// it will never take this, a 4xx to try later.
func byReply(err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code >= 500 {
		return permanent(err)
	}
	return err
}

// Why is what went wrong reaching a server, in words.
func Why(err error) string {
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var netErr net.Error
	var r *textproto.Error
	switch {
	case errors.As(err, &r):
		return replyText(r.Code, r.Msg)
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		return apierr.English("there is no such host")
	case errors.As(err, &certErr):
		return apierr.English("its certificate cannot be trusted (%s)", certErr.Err)
	case errors.Is(err, syscall.ECONNREFUSED):
		return apierr.English("the connection was refused")
	case errors.As(err, &netErr) && netErr.Timeout():
		return apierr.English("it did not answer in time")
	}
	return err.Error()
}

// EmailHeader is a header of BillCycle's own that says an email's Message-ID
// again. Some relays give each email they take a Message-ID of their own, and
// a notice that it could not be delivered then names it by one BillCycle
// never saw; this one they leave as it is.
const EmailHeader = "X-BillCycle-Email"

// Build writes an email as MIME: a plain-text part and an HTML part,
// quoted-printable, its headers encoded for anything beyond ASCII; and the
// files it carries after them, each in base64 under its own name, the two
// parts then being the first of a mixed message.
func Build(e Envelope, id string, date time.Time) ([]byte, error) {
	if strings.ContainsAny(e.From.Name+e.From.Address+e.To.Name+e.To.Address+e.ReplyTo+e.Subject, "\r\n") {
		return nil, errors.New("a header holds a line break")
	}
	// Through net/mail, so a name beyond ASCII is encoded and an address
	// that is not one is refused rather than written into a header.
	for _, a := range []string{e.From.Address, e.To.Address} {
		if _, err := mail.ParseAddress(a); err != nil {
			return nil, fmt.Errorf("%q is not an address: %w", a, err)
		}
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	header := func(k, v string) { fmt.Fprintf(&buf, "%s: %s\r\n", k, v) }
	header("From", e.From.String())
	header("To", e.To.String())
	if e.ReplyTo != "" {
		replyTo, err := mail.ParseAddress(e.ReplyTo)
		if err != nil {
			return nil, fmt.Errorf("the reply-to address: %w", err)
		}
		header("Reply-To", replyTo.String())
	}
	header("Subject", mime.QEncoding.Encode("utf-8", e.Subject))
	header("Date", date.UTC().Format(time.RFC1123Z))
	header("Message-ID", id)
	header(EmailHeader, id)
	header("MIME-Version", "1.0")
	// Sent by BillCycle itself, so that out-of-office replies stay quiet.
	header("Auto-Submitted", "auto-generated")
	if len(e.Attachments) == 0 {
		header("Content-Type", `multipart/alternative; boundary="`+mw.Boundary()+`"`)
		buf.WriteString("\r\n")
		texts(mw, e)
		_ = mw.Close()
		return buf.Bytes(), nil
	}
	header("Content-Type", `multipart/mixed; boundary="`+mw.Boundary()+`"`)
	buf.WriteString("\r\n")
	// The parts are written to buffers too, which never fail a write: their
	// errors are always nil, as the headers' are, and go unchecked like them.
	var alternatives bytes.Buffer
	inner := multipart.NewWriter(&alternatives)
	texts(inner, e)
	_ = inner.Close()
	w, _ := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {`multipart/alternative; boundary="` + inner.Boundary() + `"`}})
	_, _ = w.Write(alternatives.Bytes())
	for _, a := range e.Attachments {
		w, _ := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {mime.FormatMediaType(a.Type, map[string]string{"name": a.Name})},
			"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": a.Name})},
			"Content-Transfer-Encoding": {"base64"},
		})
		enc := base64.NewEncoder(base64.StdEncoding, &lines{w: w})
		_, _ = enc.Write(a.Data)
		_ = enc.Close()
	}
	_ = mw.Close()
	return buf.Bytes(), nil
}

// texts writes the email's plain-text and HTML parts to mw, quoted-printable.
// It writes to a buffer, which never fails a write, so its errors go
// unchecked, as Build's do.
func texts(mw *multipart.Writer, e Envelope) {
	for _, part := range []struct{ kind, body string }{{"text/plain", e.Text}, {"text/html", e.HTML}} {
		w, _ := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.kind + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		qp := quotedprintable.NewWriter(w)
		_, _ = qp.Write([]byte(part.body))
		_ = qp.Close()
	}
}

// lines writes what it is given in lines of 76 characters, as MIME has
// base64 written (RFC 2045). It writes to a part of a buffer, which never
// fails a write, so it says it wrote everything, as it did.
type lines struct {
	w io.Writer
	n int
}

func (l *lines) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		if l.n == 76 {
			_, _ = l.w.Write([]byte("\r\n"))
			l.n = 0
		}
		k := min(76-l.n, len(p))
		_, _ = l.w.Write(p[:k])
		l.n, p = l.n+k, p[k:]
	}
	return n, nil
}

// messageID is a Message-ID at the domain email is sent from.
func messageID(from string) string {
	domain := "localhost"
	if at := strings.LastIndexByte(from, '@'); at >= 0 && at < len(from)-1 {
		domain = from[at+1:]
	}
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "<" + hex.EncodeToString(b[:]) + "@" + domain + ">"
}
