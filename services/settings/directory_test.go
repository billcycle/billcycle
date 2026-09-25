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

package settings

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// bindPassword is the bind account's, as an Admin types it.
const bindPassword = "bind account's secret"

// theDirectory is the edit that turns on the directory at dc1, with its
// bind account and two groups.
func theDirectory() map[string]any {
	return map[string]any{
		"directory":         true,
		"directory_servers": "ldaps://dc1.example.net",
		"bind_dn":           "cn=billcycle,ou=service,dc=example,dc=net",
		"bind_password":     bindPassword,
		"base_dn":           "dc=example,dc=net",
		"directory_groups": "admin: cn=billcycle-admins,ou=groups,dc=example,dc=net\n" +
			"billing: cn=billcycle-billing,ou=groups,dc=example,dc=net",
	}
}

// Turned on, the directory is checked whole, as services/directory takes
// it, and a refusal names the setting at fault, and the line of a list.
// Turned off it may be half typed, as an Admin fills it in before turning it
// on, and is held only to its lengths.
func TestTheDirectoryIsCheckedOnceItIsOn(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*SignIn)
		setting string // "" when it passes
		line    int
	}{
		{"off, half typed", func(s *SignIn) {
			s.Directory, s.BindPassword = false, ""
			s.DirectoryServers, s.DirectoryGroups = "dc1", "a group with no role"
		}, "", 0},
		{"off, with more than any list of groups", func(s *SignIn) {
			s.Directory, s.DirectoryGroups = false, strings.Repeat("x", maxGroups+1)
		}, "directory_groups", 0},
		{"on, whole", func(*SignIn) {}, "", 0},
		{"on, with a backup and a filter", func(s *SignIn) {
			s.DirectoryServers = "ldaps://dc1.example.net\nldap://dc2.example.net"
			s.UserFilter = "(&(objectClass=user)(sAMAccountName={username}))"
		}, "", 0},
		{"on, with no server", func(s *SignIn) { s.DirectoryServers = "" }, "directory_servers", 0},
		{"on, with three", func(s *SignIn) {
			s.DirectoryServers = "ldaps://dc1.example.net\nldaps://dc2.example.net\nldaps://dc3.example.net"
		}, "directory_servers", 0},
		{"on, with a backup that is not a server", func(s *SignIn) {
			s.DirectoryServers = "ldaps://dc1.example.net\nhttps://dc2.example.net"
		}, "directory_servers", 2},
		{"on, with a certificate that is none", func(s *SignIn) { s.DirectoryCA = "not a certificate" }, "directory_ca", 0},
		{"on, with no bind account", func(s *SignIn) { s.BindDN = "" }, "bind_dn", 0},
		{"on, with no bind password", func(s *SignIn) { s.BindPassword = "" }, "bind_password", 0},
		{"on, with nowhere to look", func(s *SignIn) { s.BaseDN = "" }, "base_dn", 0},
		{"on, with a filter for nobody typed", func(s *SignIn) { s.UserFilter = "(uid=admin)" }, "user_filter", 0},
		{"on, with a group of no role", func(s *SignIn) {
			s.DirectoryGroups += "\ncn=staff,ou=groups,dc=example,dc=net"
		}, "directory_groups", 2},
		{"on, with a group of a role there is not", func(s *SignIn) {
			s.DirectoryGroups = "owner: cn=owners,ou=groups,dc=example,dc=net"
		}, "directory_groups", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			s := &v.SignIn
			s.Directory = true
			s.DirectoryServers, s.BindDN, s.BindPassword = "ldaps://dc1.example.net", "cn=billcycle,dc=example,dc=net", bindPassword
			s.BaseDN, s.DirectoryGroups = "dc=example,dc=net", "admin: cn=billcycle-admins,ou=groups,dc=example,dc=net"
			tt.change(s)
			err := check(SectionSignIn, tidy(v))
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e := wantCode(t, err, apierr.CodeValidation)
			if e.Details["setting"] != tt.setting {
				t.Fatalf("refused %s, want %s: %v", e.Details["setting"], tt.setting, e)
			}
			if line, _ := e.Details["line"].(int); line != tt.line {
				t.Fatalf("refused line %v, want %d: %v", e.Details["line"], tt.line, e)
			}
		})
	}
}

// The directory's settings are kept as typed but for the spaces around them,
// a list a line for each item; services/directory takes them with each
// group's role in lower case, and a line with no colon as a group with no
// role, for it to refuse by its line.
func TestTheDirectorysSettingsAsTheDirectoryTakesThem(t *testing.T) {
	v := defaults()
	s := &v.SignIn
	s.DirectoryServers = "  ldaps://dc1.example.net \r\n\n ldap://dc2.example.net\n"
	s.DirectoryCA, s.BindDN, s.BindPassword = "  \n", " CN=svc,DC=example,DC=net ", " spaced "
	s.BaseDN, s.UserFilter = " DC=example,DC=net", " (uid={username}) "
	s.DirectoryGroups = " Admin : CN=Admins,DC=example,DC=net \n\nCN=no role,DC=example,DC=net"
	got := tidy(v).SignIn
	if got.DirectoryServers != "ldaps://dc1.example.net\nldap://dc2.example.net" || got.DirectoryCA != "" ||
		got.BindDN != "CN=svc,DC=example,DC=net" || got.BindPassword != " spaced " || got.BaseDN != "DC=example,DC=net" ||
		got.UserFilter != "(uid={username})" {
		t.Fatalf("tidied: %+v", got)
	}
	want := directory.Settings{
		Servers: []string{"ldaps://dc1.example.net", "ldap://dc2.example.net"},
		BindDN:  "CN=svc,DC=example,DC=net", BindPassword: " spaced ", Base: "DC=example,DC=net", Filter: "(uid={username})",
		Groups: []directory.Group{{Role: "admin", DN: "CN=Admins,DC=example,DC=net"}, {DN: "CN=no role,DC=example,DC=net"}},
	}
	if ds := got.DirectorySettings(); !reflect.DeepEqual(ds, want) {
		t.Fatalf("DirectorySettings = %+v, want %+v", ds, want)
	}
	if ds := defaults().SignIn.DirectorySettings(); ds.Servers != nil || ds.Groups != nil {
		t.Fatalf("none typed = %+v", ds)
	}
}

// The bind password goes only to the servers, the certificate and the bind
// account it was typed for: with the directory on, changing any of them
// without typing it again is refused, saying why; with it off, the password
// goes with the change, and both the answer and the Activity page say so.
// What is looked for, and how, may change without it.
func TestTheBindPasswordGoesOnlyWhereItWasTyped(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	if _, err := s.Save(ctx, recent(edit(SectionSignIn, theDirectory()))); err != nil {
		t.Fatal(err)
	}

	for _, moved := range []map[string]any{
		{"directory_servers": "ldaps://elsewhere.example.com"},
		{"directory_ca": ldapserver.Start(t, ldapserver.Config{}).Authority()},
		{"bind_dn": "cn=somebody,dc=example,dc=net"},
	} {
		_, err := s.Save(ctx, recent(edit(SectionSignIn, moved)))
		e := wantCode(t, err, apierr.CodeValidation)
		if e.Details["setting"] != "bind_password" || !strings.Contains(e.Message, "typed for the server before it changed") {
			t.Fatalf("%v refused with %+v", moved, e)
		}
	}
	if s.Current().SignIn.BindPassword != bindPassword {
		t.Fatal("a refused edit was made")
	}

	saved, err := s.Save(ctx, recent(edit(SectionSignIn, map[string]any{
		"base_dn": "ou=people,dc=example,dc=net", "user_filter": "(uid={username})",
	})))
	if err != nil || len(saved.Cleared) != 0 || s.Current().SignIn.BindPassword != bindPassword {
		t.Fatalf("Save = %+v, %v", saved, err)
	}

	saved, err = s.Save(ctx, recent(edit(SectionSignIn, map[string]any{
		"directory_servers": "ldaps://dc2.example.net", "bind_password": "a new one",
	})))
	if err != nil || len(saved.Cleared) != 0 || s.Current().SignIn.BindPassword != "a new one" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}

	saved, err = s.Save(ctx, recent(edit(SectionSignIn, map[string]any{
		"directory": false, "directory_servers": "ldaps://dc3.example.net",
	})))
	if err != nil || strings.Join(saved.Cleared, ",") != "bind_password" || s.Current().SignIn.BindPassword != "" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	if log := entries(t, gdb); !strings.Contains(log[len(log)-1].Details, `"cleared":["bind_password"]`) {
		t.Fatalf("activity = %+v", log[len(log)-1])
	}
}

// A check decides whether a change is saved, asked with the settings before
// and after it: never about a change that changes nothing, nor before a
// change refused for want of the password typed lately is made with it.
func TestACheckDecidesWhetherAChangeIsSaved(t *testing.T) {
	ctx := t.Context()
	s := newService(t, openDB(t), Options{})
	refused := apierr.Unavailable("The directory is not answering.")
	var asked []string
	check := func(answer error) func(context.Context, Values, Values) error {
		return func(_ context.Context, before, after Values) error {
			asked = append(asked, before.SignIn.BaseDN+" > "+after.SignIn.BaseDN)
			return answer
		}
	}

	e := edit(SectionSignIn, map[string]any{"base_dn": "dc=example,dc=net"})
	e.Check = check(refused)
	_, err := s.Save(ctx, e)
	if wantCode(t, err, apierr.CodeRecentSignInRequired); len(asked) != 0 {
		t.Fatalf("asked %q before the password was typed", asked)
	}
	e = recent(e)
	if _, err := s.Save(ctx, e); !errors.Is(err, refused) || !slices.Equal(asked, []string{" > dc=example,dc=net"}) {
		t.Fatalf("Save = %v, with %q asked", err, asked)
	}
	if s.Current().SignIn.BaseDN != "" {
		t.Fatal("a refused change was saved")
	}
	e.Check = check(nil)
	if saved, err := s.Save(ctx, e); err != nil || !slices.Equal(saved.Changed, []string{"base_dn"}) {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	asked = nil
	if _, err := s.Save(ctx, e); err != nil || len(asked) != 0 {
		t.Fatalf("Save of no change = %v, with %q asked", err, asked)
	}
}
