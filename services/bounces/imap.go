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

package bounces

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/billcycle/billcycle/services/mail"
)

// The mailbox is read over IMAP (RFC 3501), by as much of it as reading
// takes: sign in, open one folder to read only, ask which messages came
// since, and fetch parts of them without marking them read. Nothing here can
// change a mailbox, as people may read the same one.

const (
	// maxHead is the most of a message's headers that is read to judge it
	// by, and maxNotice the most of a notice: its report is at its start,
	// and what follows is the email it is about, attachments and all.
	maxHead   = 8 << 10
	maxNotice = 256 << 10
	// maxAnswer is the longest line, and the longest text within one, a
	// server is let send: more than any answer to what is asked here.
	maxAnswer = 1 << 20
)

// Mailbox is where notices come, and how to reach it.
type Mailbox struct {
	Host string
	Port int
	// Security is "tls", "starttls" or "none".
	Security string
	Username string
	Password string
	// Folder is the folder notices are in: INBOX, unless a rule moves them.
	Folder string
	// Timeout is how long to wait for each of the server's answers.
	Timeout time.Duration

	// rootCAs are the authorities the server's certificate must come from,
	// in place of the system's, for tests.
	rootCAs *x509.CertPool
}

// Refusal is why the mailbox could not be read, in words, with the setting of
// Settings › Sending mail to look at for it, or "" for none in particular.
type Refusal struct {
	Setting string
	err     error
}

func (r Refusal) Error() string { return r.err.Error() }
func (r Refusal) Unwrap() error { return r.err }

func refuse(setting, format string, args ...any) error {
	return Refusal{Setting: setting, err: fmt.Errorf(format, args...)}
}

// client is a connection to a mailbox's server, signed in.
type client struct {
	host    string
	conn    net.Conn
	r       *bufio.Reader
	timeout time.Duration
	// sent is how many commands were sent, which each is tagged with.
	sent int
	// stop ends the watch that hangs up when the server shuts down.
	stop func() bool
}

// open connects to m's server, makes the connection private and signs in.
func open(ctx context.Context, m Mailbox) (*client, error) {
	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	dialer := &net.Dialer{Timeout: m.Timeout}
	private := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12, RootCAs: m.rootCAs}
	var conn net.Conn
	var err error
	if m.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: private}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		// A certificate not trusted, or a port that does not speak TLS, is
		// the security setting's to answer for.
		setting := "imap_host"
		var certErr *tls.CertificateVerificationError
		var recordErr tls.RecordHeaderError
		if errors.As(err, &certErr) || errors.As(err, &recordErr) {
			setting = "imap_security"
		}
		return nil, refuse(setting, "could not reach %s: %s", addr, why(err))
	}
	c := &client{host: m.Host, timeout: m.Timeout}
	c.over(ctx, conn)
	fail := func(err error) (*client, error) {
		c.close()
		return nil, err
	}
	if err := c.greeting(); err != nil {
		return fail(refuse("imap_host", "%s did not answer as a mailbox's server does: %s", addr, why(err)))
	}
	if m.Security == "starttls" {
		if err := c.startTLS(ctx, private); err != nil {
			return fail(refuse("imap_security", "could not make the connection to %s private: %s", addr, why(err)))
		}
	}
	if err := c.do(nil, "LOGIN", literal(m.Username), literal(m.Password)); err != nil {
		return fail(refuse("imap_password", "%s refused the sign-in: %s", m.Host, why(err)))
	}
	return c, nil
}

// over has the client speak over conn, which is hung up when ctx ends rather
// than waited out.
func (c *client) over(ctx context.Context, conn net.Conn) {
	if c.stop != nil {
		c.stop()
	}
	c.conn, c.r = conn, bufio.NewReader(conn)
	c.stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
}

// close says goodbye and hangs up. What the server says to that is nobody's
// to wait for.
func (c *client) close() {
	c.stop()
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	_, _ = io.WriteString(c.conn, "bye LOGOUT\r\n")
	_ = c.conn.Close()
}

// greeting waits for what the server says first.
func (c *client) greeting() error {
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	a, err := c.read()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(a.text, "* OK") {
		return fmt.Errorf("it said %q", clip(a.text))
	}
	return nil
}

// startTLS makes the connection private.
func (c *client) startTLS(ctx context.Context, private *tls.Config) error {
	if err := c.do(nil, "STARTTLS"); err != nil {
		return err
	}
	if c.r.Buffered() > 0 {
		// Anything said before the connection is private could have been put
		// there by somebody on the way, to be taken for the server's.
		return errors.New("it went on in the clear")
	}
	conn := tls.Client(c.conn, private)
	if err := conn.HandshakeContext(ctx); err != nil {
		return err
	}
	c.over(ctx, conn)
	return nil
}

// literal is a part of a command sent as the bytes it is, after their count,
// so that a name or a password may hold anything.
type literal string

// do sends a command, its words apart by spaces, hands each answer that is
// not its end to each, and waits for its end: nil when the server did as it
// was asked, and what it said when it did not.
func (c *client) do(each func(answer), words ...any) error {
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	c.sent++
	tag := "a" + strconv.Itoa(c.sent)
	line := tag
	for _, word := range words {
		text, plain := word.(string)
		if plain {
			line += " " + text
			continue
		}
		exact := string(word.(literal))
		if _, err := fmt.Fprintf(c.conn, "%s {%d}\r\n", line, len(exact)); err != nil {
			return err
		}
		// The server says to go ahead, or ends the command there.
		if goAhead, err := c.until(tag, nil); err != nil {
			return err
		} else if !goAhead {
			return errors.New("it would not take the command")
		}
		line = exact
	}
	if _, err := io.WriteString(c.conn, line+"\r\n"); err != nil {
		return err
	}
	_, err := c.until(tag, each)
	return err
}

// until reads answers until the command tagged tag ends, handing each before
// that to each, or until the server says to go ahead with the rest of it.
func (c *client) until(tag string, each func(answer)) (goAhead bool, err error) {
	for {
		a, err := c.read()
		if err != nil {
			return false, err
		}
		if strings.HasPrefix(a.text, "+") {
			return true, nil
		}
		if end, ok := strings.CutPrefix(a.text, tag+" "); ok {
			word, said, _ := strings.Cut(end, " ")
			if strings.EqualFold(word, "OK") {
				return false, nil
			}
			return false, errors.New(clip(said))
		}
		if bye, ok := strings.CutPrefix(a.text, "* BYE"); ok {
			return false, fmt.Errorf("it hung up:%s", clip(bye))
		}
		if each != nil {
			each(a)
		}
	}
}

// answer is one answer of the server's: its text, and the bytes given in it
// after their count, which stand nowhere in the text.
type answer struct {
	text    string
	literal []byte
}

// counted is the count of the bytes that follow, at the end of a line.
var counted = regexp.MustCompile(`\{(\d+)\}$`)

// read reads one answer.
func (c *client) read() (answer, error) {
	var a answer
	for {
		line, err := c.line()
		if err != nil {
			return answer{}, err
		}
		m := counted.FindStringSubmatchIndex(line)
		if m == nil {
			a.text += line
			return a, nil
		}
		n, err := strconv.Atoi(line[m[2]:m[3]])
		if err != nil || n > maxAnswer || len(a.text) > maxAnswer {
			return answer{}, errTooLong
		}
		a.text += line[:m[0]]
		a.literal = make([]byte, n)
		if _, err := io.ReadFull(c.r, a.literal); err != nil {
			return answer{}, err
		}
	}
}

var errTooLong = errors.New("its answer is too long to be a mailbox server's")

// line reads one line, without its end.
func (c *client) line() (string, error) {
	var line []byte
	for {
		part, err := c.r.ReadSlice('\n')
		if line = append(line, part...); len(line) > maxAnswer {
			return "", errTooLong
		}
		if err == nil {
			return strings.TrimRight(string(line), "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
	}
}

// folder is a folder as it was opened.
type folder struct {
	// messages is how many it holds, and validity the number that changes
	// when its messages are numbered anew.
	messages int
	validity uint64
}

var (
	exists   = regexp.MustCompile(`^\* (\d+) EXISTS`)
	validity = regexp.MustCompile(`\[UIDVALIDITY (\d+)\]`)
	numbered = regexp.MustCompile(`\bUID (\d+)`)
	arrived  = regexp.MustCompile(`\bINTERNALDATE "([^"]*)"`)
)

// found is the number re finds in text, or 0.
func found(re *regexp.Regexp, text string) uint64 {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseUint(m[1], 10, 64)
	return n
}

// examine opens the folder name, to read only.
func (c *client) examine(name string) (folder, error) {
	var f folder
	err := c.do(func(a answer) {
		if m := exists.FindStringSubmatch(a.text); m != nil {
			// Of a number too long for an int, Atoi gives the longest it has.
			f.messages, _ = strconv.Atoi(m[1])
		}
		if n := found(validity, a.text); n > 0 {
			f.validity = n
		}
	}, "EXAMINE", literal(folderName(name)))
	if err != nil {
		return folder{}, refuse("imap_folder", "%s would not open the folder %s: %s", c.host, name, why(err))
	}
	return f, nil
}

// folderName is name as IMAP spells it (RFC 3501 §5.1.3): ASCII as it is, but
// for &, which begins the rest, written in base64 with a comma for a slash.
func folderName(name string) string {
	var out strings.Builder
	var beyond []rune
	spell := func() {
		if len(beyond) == 0 {
			return
		}
		var b []byte
		for _, u := range utf16.Encode(beyond) {
			b = append(b, byte(u>>8), byte(u)) //nolint:gosec // the two halves of 16 bits
		}
		out.WriteString("&" + strings.ReplaceAll(base64.RawStdEncoding.EncodeToString(b), "/", ",") + "-")
		beyond = nil
	}
	for _, r := range name {
		switch {
		case r < ' ' || r > '~':
			beyond = append(beyond, r)
			continue
		case r == '&':
			spell()
			out.WriteString("&-")
		default:
			spell()
			out.WriteRune(r)
		}
	}
	spell()
	return out.String()
}

// search is the numbers of the messages that what asks for, the lowest
// first.
func (c *client) search(what string) ([]uint64, error) {
	var uids []uint64
	err := c.do(func(a answer) {
		list, ok := strings.CutPrefix(a.text, "* SEARCH")
		if !ok {
			return
		}
		for _, word := range strings.Fields(list) {
			if n, err := strconv.ParseUint(word, 10, 64); err == nil {
				uids = append(uids, n)
			}
		}
	}, "UID SEARCH", what)
	if err != nil {
		return nil, refuse("", "%s would not list what came: %s", c.host, why(err))
	}
	slices.Sort(uids)
	return uids, nil
}

// message is what is read of every message, to judge it by: its number, when
// it came and those of its headers that say whether it is a notice.
type message struct {
	uid    uint64
	at     time.Time
	header textproto.MIMEHeader
}

// messages are those numbered uids that are still there, the lowest first.
func (c *client) messages(uids []uint64) ([]message, error) {
	set := make([]string, len(uids))
	for i, uid := range uids {
		set[i] = strconv.FormatUint(uid, 10)
	}
	var out []message
	err := c.do(func(a answer) {
		m := message{uid: found(numbered, a.text)}
		if m.uid == 0 {
			return
		}
		if date := arrived.FindStringSubmatch(a.text); date != nil {
			m.at, _ = time.Parse("_2-Jan-2006 15:04:05 -0700", date[1])
		}
		// Headers cut short are read as far as they go.
		m.header, _ = textproto.NewReader(bufio.NewReader(bytes.NewReader(a.literal))).ReadMIMEHeader()
		out = append(out, m)
	}, "UID FETCH", strings.Join(set, ","), fmt.Sprintf("(UID INTERNALDATE BODY.PEEK[HEADER.FIELDS (%s)]<0.%d>)",
		strings.ToUpper(strings.Join(judgedBy, " ")), maxHead))
	if err != nil {
		return nil, refuse("", "%s would not say what came: %s", c.host, why(err))
	}
	slices.SortFunc(out, func(a, b message) int { return int(int64(a.uid) - int64(b.uid)) }) //nolint:gosec // IMAP numbers are 32 bits
	return out, nil
}

// notice is the message numbered uid, as much of it as a notice's report
// takes.
func (c *client) notice(uid uint64) ([]byte, error) {
	var raw []byte
	err := c.do(func(a answer) {
		if found(numbered, a.text) == uid {
			raw = a.literal
		}
	}, "UID FETCH", strconv.FormatUint(uid, 10), fmt.Sprintf("(UID BODY.PEEK[]<0.%d>)", maxNotice))
	if err != nil {
		return nil, refuse("", "%s would not hand over a notice: %s", c.host, why(err))
	}
	return raw, nil
}

// why is what went wrong, in words.
func why(err error) string {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "it hung up"
	}
	return mail.Why(err)
}

// clip is what a server said, short enough to show.
func clip(said string) string {
	const most = 300
	if len(said) > most {
		said = strings.ToValidUTF8(said[:most], "") + "…"
	}
	return said
}
