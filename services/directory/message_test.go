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

package directory_test

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// What a directory answers to the three things that it is asked once it
// encrypts, byte by byte: that the bind account can come in, that it found
// somebody, and that they can come in.
const (
	letLooker = "\x30\x0c\x02\x01\x01\x61\x07\x0a\x01\x00\x04\x00\x04\x00"
	foundOne  = "\x30\x0d\x02\x01\x02\x64\x08\x04\x04cn=a\x30\x00"
	thatIsAll = "\x30\x0c\x02\x01\x02\x65\x07\x0a\x01\x00\x04\x00\x04\x00"
	letIn     = "\x30\x0c\x02\x01\x03\x61\x07\x0a\x01\x00\x04\x00\x04\x00"
)

// toldBy is a sign-in at a directory that says no more than this. There
// are no groups to ask about.
func toldBy(t testing.TB, answers ...string) (directory.Person, error) {
	t.Helper()
	var said [][]byte
	for _, answer := range answers {
		said = append(said, []byte(answer))
	}
	s := settings(ldapserver.Start(t, ldapserver.Config{StartTLS: true, Answers: said}))
	s.Groups = nil
	return open(t, s).SignIn(t.Context(), "farah", farahPW, anybody)
}

func TestADirectoryIsUnderstoodToTheByte(t *testing.T) {
	got, err := toldBy(t, letLooker, foundOne+thatIsAll, letIn)
	if err != nil {
		t.Fatal(err)
	}
	if want := (directory.Person{Subject: "cn=a", DN: "cn=a", Username: "farah", StandIn: true}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestWhatNoDirectorySaysIsNotTaken(t *testing.T) {
	// long is something with its length in four bytes.
	long := func(tag byte, content string) string {
		return string(binary.BigEndian.AppendUint32([]byte{tag, 0x84}, uint32(len(content)))) + content
	}
	nested := long(0x04, "a")
	for range 900 {
		nested = long(0x30, nested)
	}
	reference := "\x02\x01\x02" + long(0x73, long(0x04, strings.Repeat("a", 60<<10)))
	nameless := "\x30\x0b\x02\x01\x02\x64\x06\x04\x02  \x30\x00"

	for _, tt := range []struct {
		name    string
		answers []string
		says    string
	}{
		{"nothing", []string{""}, "EOF"},
		{"half a message", []string{letLooker[:8]}, "unexpected EOF"},
		{"half a length", []string{"\x30\x84\x00"}, "unexpected EOF"},
		{"a length without an end", []string{"\x30\x80\x02\x01\x01\x00\x00"}, "is not LDAP"},
		{"a length of five bytes", []string{"\x30\x85\x00\x00\x00\x00\x01\x00"}, "is not LDAP"},
		{"four gigabytes to come", []string{"\x30\x84\xff\xff\xff\xff"}, "more than there is to say"},
		{"a megabyte", []string{long(0x30, strings.Repeat("a", 1<<20))}, "more than there is to say"},
		{"a lot in many messages", []string{letLooker, strings.Repeat(long(0x30, reference), 10)}, "more than there is to say"},
		{"boxes in boxes in boxes", []string{nested}, "is not LDAP"},
		{"a part longer than the whole", []string{"\x30\x03\x02\x7f\x01"}, "is not LDAP"},
		{"a part without a length", []string{"\x30\x01\x02"}, "is not LDAP"},
		{"a kind there is none of", []string{"\x30\x04\x1f\x01\x01\x00"}, "is not LDAP"},
		{"somebody without a name", []string{letLooker, nameless + thatIsAll, letIn}, "it does not say who it found"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := toldBy(t, tt.answers...)
			told(t, err, apierr.CodeUnavailable, notAnswering)
			contains(t, err, tt.says)
		})
	}
}

func FuzzWhateverADirectorySays(f *testing.F) {
	good := [][]byte{[]byte(letLooker), []byte(foundOne + thatIsAll), []byte(letIn)}
	for step, answer := range good {
		f.Add(uint8(step), answer)
		f.Add(uint8(step), bytes.ReplaceAll(answer, []byte("\x0a\x01\x00"), []byte("\x0a\x01\x31")))
	}
	f.Add(uint8(1), []byte("\x30\x12\x02\x01\x02\x64\x0d\x04\x01=\x30\x08\x30\x06\x04\x02cn\x31\x00"+thatIsAll))
	f.Add(uint8(1), []byte("\x30\x05\x02\x01\x02\x64\x00"))
	f.Add(uint8(1), []byte("\x30\x05\x02\x01\x02\x73\x00"+thatIsAll))
	f.Add(uint8(2), []byte("\x30\x03\x02\x01\x03"))
	f.Fuzz(func(t *testing.T, step uint8, answer []byte) {
		answers := append(slices.Clone(good[:step%3]), answer)
		if answer == nil {
			answers[step%3] = []byte{}
		}
		server := ldapserver.Start(t, ldapserver.Config{StartTLS: true, Answers: answers})
		s := settings(server)
		s.Servers, s.Groups = []string{"ldap://127.0.0.1:1"}, nil // the server is never dialled
		d := open(t, s)
		d.DialWith(server.Pipe())
		begun := time.Now()
		person, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
		if err == nil && (step%3 != 2 || person.Subject == "") {
			t.Errorf("%q at step %d let in %+v", answer, step%3, person)
		}
		if waited := time.Since(begun); waited > 5*time.Second {
			t.Errorf("a directory that had hung up after %q was waited for: %v", answer, waited)
		}
	})
}

func FuzzANameFindsNobodyButWhoHasIt(f *testing.F) {
	server, d := serve(f, company())
	d.DialWith(server.Pipe())
	for _, name := range []string{"farah", "FARAH", "f*", "*)(uid=*", `\66arah`, "{username}", "\x00", "ﬀ", "\xff"} {
		f.Add(name)
	}
	f.Fuzz(func(t *testing.T, name string) {
		person, err := d.SignIn(t.Context(), name, farahPW, anybody)
		if has := strings.EqualFold(name, "farah"); has != (err == nil) {
			t.Errorf("%q signs in %+v: %v", name, person, err)
		}
		if err != nil {
			told(t, err, apierr.CodeInvalidCredentials, wrongPassword)
		}
	})
}
