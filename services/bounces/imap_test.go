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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeIMAP is a mailbox's server for the tests, on loopback, which answers as
// it is told and keeps what it is asked.
type fakeIMAP struct {
	port       int
	user, pass string
	// tlsCfg is offered with STARTTLS, or from the first byte when implicit.
	tlsCfg   *tls.Config
	implicit bool
	// greeting is what it says first, in place of its own; silent, nothing.
	greeting string
	silent   bool
	// replies end a command, by its first words, in place of its own OK,
	// and untagged are what it says before that.
	replies, untagged map[string]string
	// hangUpAt is the command it hangs up at without a word.
	hangUpAt string
	// early is said in the clear with its OK to STARTTLS.
	early string

	mu       sync.Mutex
	validity uint64
	inbox    []stored
	// said are the commands it was sent, without their tags.
	said []string
}

// stored is a message in the fake's inbox.
type stored struct {
	uid uint64
	at  time.Time
	raw string
}

func startIMAP(t *testing.T, f *fakeIMAP) *fakeIMAP {
	t.Helper()
	if f.user == "" {
		f.user, f.pass = "bounces@fjord.example", `correct "horse" bät{4}`
	}
	if f.validity == 0 {
		f.validity = 7
	}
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

// box is how BillCycle reaches f.
func (f *fakeIMAP) box(security string) Mailbox {
	return Mailbox{Host: "127.0.0.1", Port: f.port, Security: security, Username: f.user, Password: f.pass, Folder: "INBOX",
		Timeout: 5 * time.Second}
}

// put puts messages in the inbox.
func (f *fakeIMAP) put(m ...stored) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inbox = append(f.inbox, m...)
}

// asked are the commands f was sent that begin with prefix.
func (f *fakeIMAP) asked(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, s := range f.said {
		if strings.HasPrefix(s, prefix) {
			out = append(out, s)
		}
	}
	return out
}

func (f *fakeIMAP) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	if f.silent {
		_, _ = io.Copy(io.Discard, conn)
		return
	}
	if f.implicit {
		conn = tls.Server(conn, f.tlsCfg)
	}
	r := bufio.NewReader(conn)
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(conn, format+"\r\n", args...) }
	if f.greeting != "" {
		say("%s", f.greeting)
	} else {
		say("* OK [CAPABILITY IMAP4rev1 STARTTLS] ready")
	}
	for {
		// A command, with what it sends by its count read as it is asked for.
		var command string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			m := counted.FindStringSubmatch(line)
			if m == nil {
				command += line
				break
			}
			n, _ := strconv.Atoi(m[1])
			if word := strings.Fields(command + line)[1]; f.replies[word+" {"] != "" {
				say("%s %s", strings.Fields(command + line)[0], f.replies[word+" {"])
				command = ""
				continue
			}
			say("+ go ahead")
			b := make([]byte, n)
			if _, err := io.ReadFull(r, b); err != nil {
				return
			}
			command += strings.TrimSuffix(line, m[0]) + string(b)
		}
		if command == "" {
			continue
		}
		tag, rest, _ := strings.Cut(command, " ")
		f.mu.Lock()
		f.said = append(f.said, rest)
		f.mu.Unlock()
		words := strings.Fields(rest)
		if len(words) == 0 {
			return // no command at all, such as the start of TLS
		}
		name := words[0]
		if name == "UID" {
			name += " " + words[1]
		}
		if name == f.hangUpAt {
			return
		}
		if said := f.untagged[name]; said != "" {
			say("%s", said)
		}
		if reply := f.replies[name]; reply != "" {
			say("%s %s", tag, reply)
			continue
		}
		switch name {
		case "STARTTLS":
			say("%s OK go ahead%s", tag, f.early)
			if f.early != "" {
				return
			}
			conn = tls.Server(conn, f.tlsCfg)
			r = bufio.NewReader(conn)
			say = func(format string, args ...any) { _, _ = fmt.Fprintf(conn, format+"\r\n", args...) }
			continue
		case "LOGIN":
			if rest != "LOGIN "+f.user+" "+f.pass {
				say("%s NO [AUTHENTICATIONFAILED] Invalid credentials", tag)
				continue
			}
		case "EXAMINE":
			f.mu.Lock()
			say("* %d EXISTS", len(f.inbox))
			say("* OK [UIDVALIDITY %d] UIDs valid", f.validity)
			f.mu.Unlock()
		case "UID SEARCH":
			say("* SEARCH%s", f.search(words[2], words[3]))
		case "UID FETCH":
			f.fetch(conn, words[2], rest)
		case "LOGOUT":
			return
		}
		say("%s OK done", tag)
	}
}

// search is what a search for what (UID or SINCE) from from finds, the last
// first.
func (f *fakeIMAP) search(what, from string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out string
	last := uint64(0)
	for _, m := range f.inbox {
		last = max(last, m.uid)
	}
	for _, m := range slices.Backward(f.inbox) {
		if what == "SINCE" {
			if day, _ := time.Parse("2-Jan-2006", from); !m.at.Before(day) {
				out += fmt.Sprintf(" %d", m.uid)
			}
			continue
		}
		// "7:*" is from 7 to the last, which is in it when it is below 7.
		n, _ := strconv.ParseUint(strings.TrimSuffix(from, ":*"), 10, 64)
		if m.uid >= n || m.uid == last {
			out += fmt.Sprintf(" %d", m.uid)
		}
	}
	return out
}

// fetch answers for the messages of set, the last first: their headers that
// are asked for, or as much of them whole.
func (f *fakeIMAP) fetch(w io.Writer, set, command string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	most, _ := strconv.Atoi(strings.TrimSuffix(command[strings.LastIndex(command, ".")+1:], ">)"))
	for i, m := range slices.Backward(f.inbox) {
		if !slices.Contains(strings.Split(set, ","), strconv.FormatUint(m.uid, 10)) {
			continue
		}
		part, body := "BODY[]", m.raw
		if strings.Contains(command, "HEADER.FIELDS") {
			part, body = "BODY[HEADER.FIELDS (CONTENT-TYPE FROM X-FAILED-RECIPIENTS)]", ""
			h, _ := textproto.NewReader(bufio.NewReader(strings.NewReader(m.raw))).ReadMIMEHeader()
			for _, name := range judgedBy {
				if v := h.Get(name); v != "" {
					body += name + ": " + v + "\r\n"
				}
			}
			body += "\r\n"
		}
		body = body[:min(len(body), most)]
		_, _ = fmt.Fprintf(w, "* %d FETCH (UID %d INTERNALDATE \"%s\" %s<0> {%d}\r\n%s)\r\n", i+1, m.uid,
			m.at.Format("_2-Jan-2006 15:04:05 -0700"), part, len(body), body)
	}
}

// testCert is a certificate for 127.0.0.1, and the authorities that trust
// it.
func testCert(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	made := x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &made, &made, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}, pool
}

// A mailbox is tried by each kind of security, with a username and a password
// that hold anything, and nothing but its folder is opened, to read only.
func TestTryingAMailbox(t *testing.T) {
	cfg, pool := testCert(t)
	for _, tt := range []struct {
		security string
		f        *fakeIMAP
	}{
		{"none", &fakeIMAP{}},
		{"starttls", &fakeIMAP{tlsCfg: cfg}},
		{"tls", &fakeIMAP{tlsCfg: cfg, implicit: true}},
	} {
		t.Run(tt.security, func(t *testing.T) {
			f := startIMAP(t, tt.f)
			f.put(stored{uid: 1}, stored{uid: 2}, stored{uid: 9})
			box := f.box(tt.security)
			box.rootCAs, box.Folder = pool, "Zurück & more"
			n, err := Try(t.Context(), box)
			if err != nil || n != 3 {
				t.Fatalf("found %d, %v", n, err)
			}
			if got := f.asked("EXAMINE"); len(got) != 1 || got[0] != "EXAMINE Zur&APw-ck &- more" {
				t.Errorf("opened %q", got)
			}
		})
	}
}

// Each way a mailbox cannot be read says why, in words, and which setting to
// look at.
func TestAMailboxThatCannotBeRead(t *testing.T) {
	cfg, pool := testCert(t)
	for _, tt := range []struct {
		name          string
		security      string
		f             *fakeIMAP
		trusted       bool
		setting, want string
	}{
		{"a certificate nobody vouches for", "tls", &fakeIMAP{tlsCfg: cfg, implicit: true}, false, "imap_security", "its certificate cannot be trusted"},
		{"a port that does not speak TLS", "tls", &fakeIMAP{}, true, "imap_security", "could not reach 127.0.0.1"},
		{"a server that says nothing", "none", &fakeIMAP{silent: true}, true, "imap_host", "did not answer as a mailbox's server does: it did not answer in time"},
		{"another kind of server", "none", &fakeIMAP{greeting: "220 mail.fjord.example ESMTP"}, true, "imap_host", `it said "220 mail.fjord.example ESMTP"`},
		{"a server that has too many", "none", &fakeIMAP{greeting: "* BYE Too many connections " + strings.Repeat("x", 400)}, true, "imap_host", "Too many connections"},
		{"no STARTTLS", "starttls", &fakeIMAP{replies: map[string]string{"STARTTLS": "BAD Unknown command"}}, true, "imap_security", "private: Unknown command"},
		{"an authority not trusted, by STARTTLS", "starttls", &fakeIMAP{tlsCfg: cfg}, false, "imap_security", "its certificate cannot be trusted"},
		{"words put in before it is private", "starttls", &fakeIMAP{early: "\r\n* 1 EXISTS"}, true, "imap_security", "it went on in the clear"},
		{"a wrong password", "none", &fakeIMAP{replies: map[string]string{"LOGIN": "NO [AUTHENTICATIONFAILED] Invalid credentials"}}, true, "imap_password", "127.0.0.1 refused the sign-in: [AUTHENTICATIONFAILED] Invalid credentials"},
		{"no signing in at all", "none", &fakeIMAP{replies: map[string]string{"LOGIN {": "NO LOGIN is off"}}, true, "imap_password", "LOGIN is off"},
		{"a command ended before it was whole", "none", &fakeIMAP{replies: map[string]string{"LOGIN {": "OK done already"}}, true, "imap_password", "it would not take the command"},
		{"hung up at the sign-in", "none", &fakeIMAP{hangUpAt: "LOGIN"}, true, "imap_password", "it hung up"},
		{"told goodbye", "none", &fakeIMAP{untagged: map[string]string{"LOGIN": "* BYE Shutting down"}}, true, "imap_password", "it hung up: Shutting down"},
		{"no such folder", "none", &fakeIMAP{replies: map[string]string{"EXAMINE": "NO Mailbox doesn't exist"}}, true, "imap_folder", "127.0.0.1 would not open the folder INBOX: Mailbox doesn't exist"},
		{"an answer without an end", "none", &fakeIMAP{untagged: map[string]string{"EXAMINE": "* " + strings.Repeat("x", maxAnswer)}}, true, "imap_folder", "too long"},
		{"an answer said to be too long", "none", &fakeIMAP{untagged: map[string]string{"EXAMINE": "* OK {99999999999}"}}, true, "imap_folder", "too long"},
		{"hung up in the middle of an answer", "none", &fakeIMAP{untagged: map[string]string{"EXAMINE": "* OK {5000}"}, hangUpAt: ""}, true, "imap_folder", "it did not answer in time"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			box := startIMAP(t, tt.f).box(tt.security)
			box.Timeout = 500 * time.Millisecond
			if tt.trusted {
				box.rootCAs = pool
			}
			_, err := Try(t.Context(), box)
			var r Refusal
			if !errors.As(err, &r) || r.Setting != tt.setting || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("setting %q: %v\nwant %q: … %s", r.Setting, err, tt.setting, tt.want)
			}
		})
	}
	t.Run("nobody there", func(t *testing.T) {
		ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		_, err = Try(t.Context(), Mailbox{Host: "127.0.0.1", Port: port, Security: "none", Timeout: time.Second})
		var r Refusal
		if !errors.As(err, &r) || r.Setting != "imap_host" || r.Unwrap() == nil ||
			err.Error() != fmt.Sprintf("could not reach 127.0.0.1:%d: the connection was refused", port) {
			t.Errorf("%q: %v", r.Setting, err)
		}
	})
}

// A command that cannot be sent says so, whether it breaks before what it
// sends by its count or after.
func TestAConnectionThatBreaksMidCommand(t *testing.T) {
	for _, words := range [][]any{{"LOGIN", literal("a"), literal("b")}, {"UID SEARCH", "UID 1:*"}} {
		ours, theirs := net.Pipe()
		_ = theirs.Close()
		c := &client{conn: ours, r: bufio.NewReader(ours), timeout: time.Second}
		if err := c.do(nil, words...); err == nil {
			t.Errorf("%v: sent to nobody", words)
		}
		_ = ours.Close()
	}
}

// What was sent by its count and never came is not taken for an answer.
func TestAnAnswerCutShort(t *testing.T) {
	c := &client{r: bufio.NewReader(bytes.NewBufferString("* 1 FETCH (UID 1 BODY[] {50}\r\nshort"))}
	if a, err := c.read(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("read %+v, %v", a, err)
	}
}

func TestFolderNames(t *testing.T) {
	for name, want := range map[string]string{
		"INBOX": "INBOX", "Mail & more": "Mail &- more", "Zurückgesendet": "Zur&APw-ckgesendet", "未配達": "&ZyqRTZBU-",
		"~/été": "~/&AOk-t&AOk-", "é&é": "&AOk-&-&AOk-",
	} {
		if got := folderName(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
