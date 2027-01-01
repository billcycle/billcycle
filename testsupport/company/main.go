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

// Command company is a company's directory, on this computer alone, whose
// people sign in to BillCycle with the passwords it keeps for them. The
// tests in a browser turn Settings › Staff sign-in's directory on with it
// (frontend/e2e/directory.spec.ts), and so can whoever wants to see what
// that is like. It is no part of a release.
//
//	go run ./testsupport/company
//
// It writes the directory's settings as one line of JSON, by the names
// Staff sign-in gives them, with its people's password, and lasts until
// there is nothing more to read on its standard input.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

const (
	base    = "dc=example,dc=net"
	people  = "ou=people," + base
	groups  = "ou=groups," + base
	account = "cn=billcycle,ou=service," + base
	bindPW  = "looks people up"
	// password is everybody's in the directory.
	password = "correct horse battery staple"
)

// person is somebody who works there.
type person struct {
	uid, name string
	in        []string // the groups they are in, by name
}

// Farah looks after BillCycle, Kwame bills, and Gustav works there and is in
// no group that gives a role.
var staff = []person{
	{"farah", "Farah Nasser", []string{"billcycle-admins"}},
	{"kwame", "Kwame Mensah", []string{"billcycle-billing"}},
	{"gustav", "Gustav Lind", nil},
}

func main() { os.Exit(run(os.Stdin, os.Stdout, os.Stderr)) }

// run starts the directory, says how to ask it on out, and keeps it until in
// ends. It returns the program's exit code, having said on errs what went
// wrong.
func run(in io.Reader, out, errs io.Writer) int {
	if err := serve(in, out); err != nil {
		_, _ = fmt.Fprintln(errs, err)
		return 1
	}
	return 0
}

// serve is run's work, the directory started and kept until in ends.
func serve(in io.Reader, out io.Writer) error {
	server := ldapserver.Start(lasting{}, company())
	settings := map[string]string{
		"directory_servers": server.Address(),
		"directory_ca":      server.Authority(),
		"bind_dn":           account,
		"bind_password":     bindPW,
		"base_dn":           people,
		"directory_groups":  "admin: " + group("billcycle-admins") + "\nbilling: " + group("billcycle-billing"),
		"password":          password,
	}
	if err := json.NewEncoder(out).Encode(settings); err != nil {
		return fmt.Errorf("say how to ask the directory: %w", err)
	}
	if _, err := io.Copy(io.Discard, in); err != nil {
		return fmt.Errorf("read until the end: %w", err)
	}
	return nil
}

// group is a group's DN, by its name.
func group(name string) string { return "cn=" + name + "," + groups }

// company is the company's directory: the account that looks people up,
// its people, and the groups that give them a role, each listing its
// members, as groupOfNames does.
func company() ldapserver.Config {
	entries := []ldapserver.Entry{
		{DN: base, Attributes: map[string][]string{"objectClass": {"domain"}}},
		{DN: people, Attributes: map[string][]string{"objectClass": {"organizationalUnit"}}},
		{DN: groups, Attributes: map[string][]string{"objectClass": {"organizationalUnit"}}},
		{DN: account, Password: bindPW},
	}
	members := map[string][]string{}
	for _, p := range staff {
		dn := "uid=" + p.uid + "," + people
		entries = append(entries, ldapserver.Entry{
			DN: dn, Password: password,
			Attributes: map[string][]string{
				"objectClass": {"person", "inetOrgPerson"}, "uid": {p.uid}, "cn": {p.name}, "displayName": {p.name},
				"mail": {p.uid + "@example.net"},
			},
			Hidden: map[string][]string{"entryUUID": {"e2e-" + p.uid}},
		})
		for _, name := range p.in {
			members[name] = append(members[name], dn)
		}
	}
	for _, name := range []string{"billcycle-admins", "billcycle-billing"} {
		entries = append(entries, ldapserver.Entry{
			DN: group(name), Attributes: map[string][]string{"objectClass": {"groupOfNames"}, "member": members[name]},
		})
	}
	return ldapserver.Config{StartTLS: true, Entries: entries}
}

// lasting stands in for the test that the directory is otherwise there for,
// and is not over before the program is.
type lasting struct{ testing.TB }

func (lasting) Helper()                           {}
func (lasting) Cleanup(func())                    {}
func (lasting) Context() context.Context          { return context.Background() }
func (lasting) Fatalf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }
