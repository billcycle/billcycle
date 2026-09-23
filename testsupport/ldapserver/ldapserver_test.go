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

package ldapserver

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

// The directory these tests ask, with the account that looks people up, a
// person, and groups in groups.
const (
	base    = "dc=example,dc=net"
	people  = "ou=people," + base
	account = "cn=billcycle,ou=service," + base
	bindPW  = "looks people up"
	adaDN   = "cn=Ada Lovelace," + people
	adaPW   = "analytical engine"
	inner   = "cn=engineers,ou=groups," + base
	outer   = "cn=everyone,ou=groups," + base
	loop    = "cn=loop,ou=groups," + base
)

func directory() Config {
	return Config{Entries: []Entry{
		{DN: base},
		{DN: people},
		{DN: account, Password: bindPW},
		{
			DN: adaDN, Password: adaPW,
			Attributes: map[string][]string{"objectClass": {"person"}, "uid": {"ada"}, "cn": {"Ada Lovelace"}},
			Hidden:     map[string][]string{"entryUUID": {"5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7"}},
		},
		{DN: inner, Attributes: map[string][]string{"member": {adaDN}}},
		{DN: outer, Attributes: map[string][]string{"member": {loop, inner}}},
		{DN: loop, Attributes: map[string][]string{"member": {outer}}},
	}}
}

// client speaks to a directory a message at a time, as a test writes them.
type client struct {
	t    *testing.T
	conn net.Conn
	id   byte
}

func connect(t *testing.T, s *Server) *client {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(strings.TrimPrefix(s.Address(), "ldaps://"), "ldap://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &client{t: t, conn: conn}
}

// send writes a request, and reads what comes back for it until its last
// answer: each message's request part, the last being how it ended.
func (c *client) send(tag byte, contents ...[]byte) []part {
	c.t.Helper()
	c.id++
	if _, err := c.conn.Write(put(sequence, put(integer, []byte{c.id}), put(tag, contents...))); err != nil {
		c.t.Fatal(err)
	}
	var got []part
	for {
		message, err := readMessage(c.conn)
		if err != nil {
			c.t.Fatalf("read the answer: %v", err)
		}
		if len(message) != 2 || message[0].number() != int(c.id) {
			c.t.Fatalf("an answer to another message: %v", message)
		}
		got = append(got, message[1])
		if done := message[1].tag; done != searchEntry && done != searchReference {
			return got
		}
	}
}

// result is how an answer ended: its code and its words.
func result(p part) Result {
	parts := p.parts()
	return Result{parts[0].number(), string(parts[2].content)}
}

func (c *client) bind(dn, password string) Result {
	c.t.Helper()
	return result(c.send(bindRequest, put(integer, []byte{3}), put(text, []byte(dn)), put(0x80, []byte(password)))[0])
}

// search asks under a base, with a scope, at most most entries, for some
// attributes, and returns the DNs it found and how it ended.
func (c *client) search(at string, scope, most byte, filter []byte, attributes ...string) ([]string, Result) {
	c.t.Helper()
	var wanted [][]byte
	for _, a := range attributes {
		wanted = append(wanted, put(text, []byte(a)))
	}
	answers := c.send(searchRequest, put(text, []byte(at)), put(enumerated, []byte{scope}), put(enumerated, []byte{0}),
		put(integer, []byte{most}), put(integer, []byte{0}), put(0x01, []byte{0}), filter, put(sequence, wanted...))
	var dns []string
	for _, a := range answers[:len(answers)-1] {
		if a.tag == searchEntry {
			dns = append(dns, string(a.parts()[0].content))
		}
	}
	return dns, result(answers[len(answers)-1])
}

// Filters, as a client writes them.
func equal(name, value string) []byte {
	return put(filterEqual, put(text, []byte(name)), put(text, []byte(value)))
}

func present(name string) []byte {
	return slices.Concat([]byte{filterPresent, byte(len(name))}, []byte(name))
}

func substrings(name string, pieces ...[]byte) []byte {
	return put(filterSubstrings, put(text, []byte(name)), put(sequence, pieces...))
}

func extensible(rule, name, value string) []byte {
	return put(filterExtensible, put(matchingRule, []byte(rule)), put(matchType, []byte(name)), put(matchValue, []byte(value)))
}

func TestADirectoryLetsInWhoeverHasThePassword(t *testing.T) {
	s := Start(t, directory())
	c := connect(t, s)
	tests := []struct {
		name, dn, password string
		want               Result
	}{
		{"the account that looks people up", account, bindPW, Result{success, ""}},
		{"a name in another case", strings.ToUpper(adaDN), adaPW, Result{success, ""}},
		{"a wrong password", adaDN, "difference engine", Result{invalidCredentials, ""}},
		{"nobody, with no password", "cn=nobody," + base, "", Result{success, ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.bind(tt.dn, tt.password); got != tt.want {
				t.Fatalf("bind = %+v, want %+v", got, tt.want)
			}
		})
	}
	if got := result(c.send(bindRequest, put(integer, []byte{3}))[0]); got != (Result{protocolError, "no bind"}) {
		t.Errorf("a bind without a name = %+v", got)
	}
	want := []string{"bind " + account, "bind " + strings.ToUpper(adaDN), "bind " + adaDN, "bind cn=nobody," + base}
	if got := s.Asked(); !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}

func TestADirectoryFindsWhatAFilterSays(t *testing.T) {
	s := Start(t, directory())
	c := connect(t, s)
	if c.bind(account, bindPW).Code != success {
		t.Fatal("the account is not let in")
	}
	tests := []struct {
		name   string
		at     string
		scope  byte
		filter []byte
		want   []string
	}{
		{"by an attribute", base, 2, equal("uid", "ADA"), []string{adaDN}},
		{"by one it does not have", base, 2, equal("uid", "babbage"), nil},
		{"by one that is there", people, 2, present("uid"), []string{adaDN}},
		{"by both of two", base, 2, put(filterAnd, equal("uid", "ada"), present("cn")), []string{adaDN}},
		{"by one of two", base, 2, put(filterOr, equal("uid", "babbage"), equal("cn", "ada lovelace")), []string{adaDN}},
		{"by not being one", people, 2, put(filterNot, equal("uid", "babbage")), []string{people, adaDN}},
		{"by how it begins", base, 2, substrings("cn", put(substringFirst, []byte("ada"))), []string{adaDN}},
		{"by what it has in it", base, 2, substrings("cn", put(0x81, []byte("love"))), []string{adaDN}},
		{"by how it ends", base, 2, substrings("cn", put(substringLast, []byte("lace"))), []string{adaDN}},
		{"not by how it begins", base, 2, substrings("cn", put(substringFirst, []byte("love"))), nil},
		{"not by how it ends", base, 2, substrings("cn", put(substringLast, []byte("ada"))), nil},
		{"by a piece it lacks", base, 2, substrings("cn", put(0x81, []byte("babbage"))), nil},
		{"by a kind of filter it does not know", base, 2, put(0xa5, put(text, []byte("cn")), put(text, []byte("a"))), nil},
		{"at the base alone", people, 0, present("objectClass"), nil},
		{"at the base alone, which is there", adaDN, 0, present("uid"), []string{adaDN}},
		{
			"the groups somebody is in, themself or through others", base, 2,
			extensible(inChain, "member", adaDN), []string{inner, outer, loop},
		},
		{"the groups of somebody in none", base, 2, extensible(inChain, "member", account), nil},
		{"by a rule it does not know", base, 2, extensible("1.2.3.4", "member", adaDN), nil},
		{"by a rule for another attribute", base, 2, extensible(inChain, "memberOf", inner), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, done := c.search(tt.at, tt.scope, 10, tt.filter, "uid")
			if done != (Result{success, ""}) || !slices.Equal(found, tt.want) {
				t.Fatalf("found %q, %+v, want %q", found, done, tt.want)
			}
		})
	}
}

func TestADirectorySaysWhatItCannotDo(t *testing.T) {
	config := directory()
	config.Instead = func(request string) (Result, bool) {
		return Result{51, "busy"}, request == "search ou=busy,"+base
	}
	s := Start(t, config)
	c := connect(t, s)
	if _, done := c.search(base, 2, 0, present("uid")); done.Code != operationsError || !strings.Contains(done.Message, "000004DC") {
		t.Errorf("a search before a bind ended %+v, want it refused as Active Directory does", done)
	}
	c.bind(account, bindPW)
	anybody := put(filterNot, equal("uid", "nobody"))
	tests := []struct {
		name   string
		search func() Result
		want   Result
	}{
		{"none under the base", func() Result {
			_, done := c.search("dc=example,dc=com", 2, 0, present("uid"))
			return done
		}, Result{noSuchObject, ""}},
		{"more than it may say", func() Result {
			_, done := c.search(base, 2, 1, anybody)
			return done
		}, Result{sizeLimitExceeded, ""}},
		{"an attribute asked for twice", func() Result {
			_, done := c.search(base, 2, 0, present("cn"), "cn", "CN")
			return done
		}, Result{protocolError, "an attribute is asked for twice"}},
		{"a search that is not one", func() Result {
			return result(c.send(searchRequest, put(text, []byte(base)))[0])
		}, Result{protocolError, "no search"}},
		{"a test that has it end otherwise", func() Result {
			_, done := c.search("ou=busy,"+base, 2, 0, present("cn"))
			return done
		}, Result{51, "busy"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.search(); got != tt.want {
				t.Fatalf("ended %+v, want %+v", got, tt.want)
			}
		})
	}

	// None at all is as many as there are.
	if found, done := c.search(base, 2, 0, anybody); len(found) != len(config.Entries) || done.Code != success {
		t.Errorf("without a limit found %q, %+v", found, done)
	}
}

func TestAnEntryGivesWhatIsAskedFor(t *testing.T) {
	c := connect(t, Start(t, directory()))
	c.bind(account, bindPW)
	for _, tt := range []struct {
		name   string
		wanted []string
		want   string
	}{
		{"what everybody sees", []string{"cn", "UID"}, "cn=Ada Lovelace uid=ada"},
		{"what is handed out by name", []string{"entryUUID"}, "entryUUID=5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7"},
		{"nothing", nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var wanted [][]byte
			for _, w := range tt.wanted {
				wanted = append(wanted, put(text, []byte(w)))
			}
			answers := c.send(searchRequest, put(text, []byte(adaDN)), put(enumerated, []byte{0}), put(enumerated, []byte{0}),
				put(integer, []byte{0}), put(integer, []byte{0}), put(0x01, []byte{0}), present("objectClass"), put(sequence, wanted...))
			if len(answers) != 3 || answers[1].tag != searchReference {
				t.Fatalf("answered %d messages, want the entry, a reference and the end", len(answers))
			}
			var said []string
			for _, attribute := range answers[0].parts()[1].parts() {
				nameAndValues := attribute.parts()
				for _, value := range nameAndValues[1].parts() {
					said = append(said, string(nameAndValues[0].content)+"="+string(value.content))
				}
			}
			if got := strings.Join(said, " "); got != tt.want {
				t.Fatalf("said %q, want %q", got, tt.want)
			}
		})
	}
}

// trusting is a TLS client that trusts the directory's certificate.
func trusting(t *testing.T, conn net.Conn, s *Server) *tls.Conn {
	t.Helper()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(s.Authority())) {
		t.Fatal("the authority is not a certificate")
	}
	encrypted := tls.Client(conn, &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12})
	if err := encrypted.HandshakeContext(t.Context()); err != nil {
		t.Fatalf("the handshake: %v", err)
	}
	return encrypted
}

func TestADirectoryEncryptsAsItIsSetUpTo(t *testing.T) {
	startTLS := put(0x80, []byte("1.3.6.1.4.1.1466.20037"))
	t.Run("from the beginning", func(t *testing.T) {
		config := directory()
		config.Encrypted = true
		s := Start(t, config)
		if !strings.HasPrefix(s.Address(), "ldaps://127.0.0.1:") {
			t.Fatalf("the address is %s", s.Address())
		}
		c := connect(t, s)
		c.conn = trusting(t, c.conn, s)
		if got := c.bind(account, bindPW); got.Code != success {
			t.Fatalf("bind = %+v", got)
		}
	})
	t.Run("when it is asked to", func(t *testing.T) {
		config := directory()
		config.StartTLS = true
		s := Start(t, config)
		c := connect(t, s)
		if got := result(c.send(extendedRequest, startTLS)[0]); got != (Result{success, ""}) {
			t.Fatalf("StartTLS = %+v", got)
		}
		c.conn = trusting(t, c.conn, s)
		if got := c.bind(account, bindPW); got.Code != success {
			t.Fatalf("bind = %+v", got)
		}
		if asked := s.Asked(); !slices.Equal(asked, []string{"starttls", "bind " + account}) {
			t.Errorf("asked %q", asked)
		}
	})
	t.Run("not at all", func(t *testing.T) {
		c := connect(t, Start(t, directory()))
		if got := result(c.send(extendedRequest, startTLS)[0]); got != (Result{protocolError, "unsupported extended operation"}) {
			t.Fatalf("StartTLS = %+v", got)
		}
		if got := c.bind(account, bindPW); got.Code != success {
			t.Fatalf("bind after a refusal = %+v", got)
		}
	})
}

// read is what a directory says to somebody who says something to it, until
// it hangs up.
func read(t *testing.T, conn net.Conn, say string) string {
	t.Helper()
	if _, err := io.WriteString(conn, say); err != nil {
		t.Fatal(err)
	}
	// Nothing more is coming, which a directory waiting for the rest of a
	// message has to hear.
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	said, err := io.ReadAll(conn)
	var late net.Error
	if errors.As(err, &late) && late.Timeout() {
		t.Fatalf("still connected after %q", said)
	}
	return string(said)
}

func TestADirectoryHangsUpOnWhatIsNoRequest(t *testing.T) {
	s := Start(t, directory())
	for _, tt := range []struct{ name, say string }{
		{"an unbind", string(put(sequence, put(integer, []byte{1}), put(0x42)))},
		{"a message that is not one", "\x04\x01a"},
		{"a message longer than any", "\x30\x84\x7f\xff\xff\xff"},
		{"a message cut short", "\x30\x84\x00\x00\x00\x09\x02\x01"},
		{"a length cut short", "\x30\x84\x00"},
		{"a message with nothing in it", "\x30\x00"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := connect(t, s)
			if said := read(t, c.conn, tt.say); said != "" {
				t.Fatalf("answered %q", said)
			}
		})
	}
	if asked := s.Asked(); len(asked) != 0 {
		t.Errorf("asked %q", asked)
	}
}

func TestADirectoryCanSayWhatATestHasItSay(t *testing.T) {
	bindOne := string(put(sequence, put(integer, []byte{1}), put(bindRequest)))
	yes := []byte("yes")
	overTheNetwork := func(address string) func(*testing.T) net.Conn {
		return func(t *testing.T) net.Conn {
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(address, "ldap://"))
			if err != nil {
				t.Fatal(err)
			}
			return conn
		}
	}
	overAPipe := func(dial Dial) func(*testing.T) net.Conn {
		return func(t *testing.T) net.Conn {
			conn, err := dial(t.Context(), "tcp", "nowhere")
			if err != nil {
				t.Fatal(err)
			}
			return conn
		}
	}
	for _, tt := range []struct {
		name string
		dial func(*testing.T) net.Conn
		say  string
		want string
	}{
		{"an answer, over the network", overTheNetwork(Say(t, yes)), bindOne, "yes"},
		{"an answer, over a pipe", overAPipe(PipeSaying(yes)), bindOne, "yes"},
		{"nothing to what is not a message", overTheNetwork(Say(t, yes)), "\x04\x00", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			conn := tt.dial(t)
			defer func() { _ = conn.Close() }()
			if said := read(t, conn, tt.say); said != tt.want {
				t.Fatalf("said %q, want %q", said, tt.want)
			}
		})
	}

	t.Run("silence", func(t *testing.T) {
		conn := overAPipe(PipeSaying(nil))(t)
		defer func() { _ = conn.Close() }()
		if _, err := io.WriteString(conn, bindOne); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		var late net.Error
		if n, err := conn.Read(make([]byte, 1)); n != 0 || !errors.As(err, &late) || !late.Timeout() {
			t.Fatalf("read %d, %v, want nothing until the wait is over", n, err)
		}
	})

	t.Run("this directory, over a pipe", func(t *testing.T) {
		s := Start(t, directory())
		c := &client{t: t, conn: overAPipe(s.Pipe())(t)}
		defer func() { _ = c.conn.Close() }()
		if got := c.bind(account, bindPW); got.Code != success {
			t.Fatalf("bind = %+v", got)
		}
	})
}

func TestTheAuthorityVouchesForTheDirectory(t *testing.T) {
	s := Start(t, directory())
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(s.Authority())) {
		t.Fatalf("the authority is not a certificate: %q", s.Authority())
	}
	if !bytes.HasPrefix([]byte(s.Authority()), []byte("-----BEGIN CERTIFICATE-----\n")) {
		t.Errorf("the authority is not in PEM: %q", s.Authority())
	}
	if !strings.HasPrefix(s.Address(), "ldap://127.0.0.1:") {
		t.Errorf("the address is %s", s.Address())
	}
}

func TestADirectoryCanSayWhatATestHasItSayOnceItEncrypts(t *testing.T) {
	startTLS := put(0x80, []byte("1.3.6.1.4.1.1466.20037"))
	bindOne := string(put(sequence, put(integer, []byte{1}), put(bindRequest)))
	answers := [][]byte{[]byte("yes")}
	for _, tt := range []struct {
		name   string
		config Config
		pipe   bool
		asked  []string
	}{
		{"from the beginning", Config{Encrypted: true, Answers: answers}, false, nil},
		{"when it is asked to", Config{StartTLS: true, Answers: answers}, false, []string{"starttls"}},
		{"over a pipe", Config{StartTLS: true, Answers: answers}, true, []string{"starttls"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Start(t, tt.config)
			c := connect(t, s)
			if tt.pipe {
				conn, err := s.Pipe()(t.Context(), "tcp", "nowhere")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = conn.Close() }()
				c = &client{t: t, conn: conn}
			}
			if !tt.config.Encrypted {
				if got := result(c.send(extendedRequest, startTLS)[0]); got.Code != success {
					t.Fatalf("StartTLS = %+v", got)
				}
			}
			if said := read(t, trusting(t, c.conn, s), bindOne); said != "yes" {
				t.Fatalf("said %q, want what the test has it say", said)
			}
			if asked := s.Asked(); !slices.Equal(asked, tt.asked) {
				t.Errorf("asked %q, want %q", asked, tt.asked)
			}
		})
	}
}
