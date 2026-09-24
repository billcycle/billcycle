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
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-ldap/ldap/v3"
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
