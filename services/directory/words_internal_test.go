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

package directory

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/go-ldap/ldap/v3"

	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

func TestASecretIsTakenOutHoweverItIsWritten(t *testing.T) {
	for _, tt := range []struct {
		name, text, secret, want string
	}{
		{"as it is", "no such pair: hunter2", "hunter2", "no such pair: …"},
		{"in quotes", `no such pair: "a\"b"`, `a"b`, `no such pair: "…"`},
		{"in a filter", `no such entry: (uid=a\2ab)`, "a*b", "no such entry: (uid=…)"},
		{"nothing", "no such pair", "", "no such pair"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := clean(tt.text, tt.secret); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWhatAServerSaysIsCutToALine(t *testing.T) {
	for _, tt := range []struct{ name, said, want string }{
		{"a line", "busy", "busy"},
		{"lines", "busy\r\n  come back\tlater\x00", "busy come back later"},
		{"too much", strings.Repeat("é", 600), strings.Repeat("é", 500) + "…"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := cut(tt.said); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAnAnswerIsSaidInWordsAndNumbers(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"a result", &ldap.Error{ResultCode: 32, Err: errors.New("")}, "no such object (LDAP 32)"},
		{"a result and more", &ldap.Error{ResultCode: 53, Err: errors.New("not now")}, "unwilling to perform (LDAP 53): not now"},
		{"a result there is no word for", &ldap.Error{ResultCode: 99, Err: errors.New("")}, "an answer (LDAP 99)"},
		{"what the library says", &ldap.Error{ResultCode: ldap.ErrorNetwork, Err: errors.New("ldap: connection closed")}, "ldap: connection closed"},
		{"no answer", errors.New("dial tcp: refused"), "dial tcp: refused"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := answer(tt.err); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAMessageThatBreaksOffIsNoMessage(t *testing.T) {
	reset := errors.New("connection reset")
	_, err := readMessage(io.MultiReader(bytes.NewReader([]byte{sequence, 0x05, 0x02}), iotest.ErrReader(reset)), largest)
	if !errors.Is(err, reset) {
		t.Fatalf("got %v", err)
	}
}

func TestStartTLSThatCannotBeAskedFor(t *testing.T) {
	client, server := net.Pipe()
	_ = server.Close()
	if err := startTLS(client); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("got %v", err)
	}
}

// toldOverAPipe is what a directory says that says no more than this, read
// over a pipe, where whatever is sent waits until the other end reads it.
// Once it has said all, it says goodbye in TLS, and reads nothing more
// until that is read.
func toldOverAPipe(t *testing.T, answers ...[]byte) *messages {
	t.Helper()
	server := ldapserver.Start(t, ldapserver.Config{StartTLS: true, Answers: answers})
	raw, err := server.Pipe()(t.Context(), "tcp", "nowhere")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	if err := startTLS(raw); err != nil {
		t.Fatal(err)
	}
	trusted, err := trust(server.Authority())
	if err != nil {
		t.Fatal(err)
	}
	trusted.ServerName = "127.0.0.1"
	encrypted := tls.Client(raw, trusted)
	if err := encrypted.HandshakeContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	return &messages{Conn: encrypted, raw: raw, left: largest}
}

func TestHangingUpWaitsForNoDirectory(t *testing.T) {
	ask := []byte("\x30\x03\x02\x01\x01") // a message that asks nothing
	for _, tt := range []struct {
		name, answer string
		read         error
	}{
		{"once all is said", "\x30\x03\x02\x01\x01", nil},
		{"at what is not LDAP", "\x30\x80", errNotLDAP},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := toldOverAPipe(t, []byte(tt.answer))
			if _, err := m.Write(ask); err != nil {
				t.Fatal(err)
			}
			begun := time.Now()
			if _, err := m.Read(make([]byte, len(tt.answer))); !errors.Is(err, tt.read) {
				t.Fatalf("read %v, want %v", err, tt.read)
			}
			_ = m.Close()
			if waited := time.Since(begun); waited > time.Second {
				t.Fatalf("hanging up waited %v for a directory saying goodbye", waited)
			}
		})
	}
}
