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
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

const (
	viewers = "cn=billcycle-viewers," + groups
	gone    = "cn=gone," + groups
)

// group is a group in the directory, with its people.
func group(dn string, people values) ldapserver.Entry {
	attributes := values{"objectClass": {"group"}}
	maps.Copy(attributes, people)
	return ldapserver.Entry{DN: dn, Attributes: attributes}
}

// signedIn is who signs in with these groups giving a role, at a directory
// with these entries besides the company's.
func signedIn(t *testing.T, name, password string, mapped []directory.Group, entries ...ldapserver.Entry) (directory.Person, string) {
	t.Helper()
	config := company()
	config.Entries = append(config.Entries, entries...)
	s := settings(ldapserver.Start(t, config))
	s.Groups = mapped
	d, log := openLogged(t, s)
	person, err := d.SignIn(t.Context(), name, password, anybody)
	if err != nil {
		t.Fatal(err)
	}
	return person, log.String()
}

func TestTheRolesAreInTheOrderOfWhatTheyCanDo(t *testing.T) {
	if !slices.Equal(directory.Able, staff.Roles) {
		t.Fatalf("got %q, want %q", directory.Able, staff.Roles)
	}
}

func TestGroupsGiveTheRoleThatCanDoTheMost(t *testing.T) {
	inViewers := group(viewers, values{"member": {accounts, farahDN}})
	for _, tt := range []struct {
		name   string
		mapped []directory.Group
		role   string
		group  string
		in     []string
	}{
		{
			name:   "the role that can do more",
			mapped: []directory.Group{{Role: models.RoleViewer, DN: viewers}, {Role: models.RoleBilling, DN: billing}},
			role:   models.RoleBilling, group: billing, in: []string{viewers, billing},
		},
		{
			name:   "two groups that give one role",
			mapped: []directory.Group{{Role: models.RoleStaff, DN: viewers}, {Role: models.RoleStaff, DN: billing}},
			role:   models.RoleStaff, group: viewers, in: []string{viewers, billing},
		},
		{
			name:   "in none of them",
			mapped: []directory.Group{{Role: models.RoleAdmin, DN: admins}},
		},
		{
			name: "no groups at all",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ben, log := signedIn(t, "bweiss", benPW, tt.mapped, inViewers)
			if ben.Role != tt.role || ben.Group != tt.group || !slices.Equal(ben.Groups, tt.in) {
				t.Fatalf("got %+v", ben)
			}
			if inNone := strings.Contains(log, "in no group that gives a role"); inNone != (tt.role == "") {
				t.Errorf("logged %s", log)
			}
		})
	}
}

func TestSomebodyInNoGroupIsToldSoOnceTheirPasswordIsRight(t *testing.T) {
	said, ok := apierr.As(directory.InNoGroup())
	if !ok || said.Code != apierr.CodeForbidden ||
		said.Message != "Your directory account is in no group that can use BillCycle. Ask an Admin." {
		t.Fatalf("got %v", said)
	}
}

func TestActiveDirectoryCountsGroupsInGroups(t *testing.T) {
	const (
		outer = "cn=outer," + groups
		inner = "cn=inner," + groups
	)
	for _, tt := range []struct {
		name    string
		entries []ldapserver.Entry
		in      bool
	}{
		{"a group in a group", []ldapserver.Entry{group(outer, values{"member": {inner}}), group(inner, values{"member": {billing}})}, true},
		{"groups in each other", []ldapserver.Entry{group(outer, values{"member": {inner}}), group(inner, values{"member": {outer, accounts}})}, true},
		{"groups in each other without him", []ldapserver.Entry{group(outer, values{"member": {inner}}), group(inner, values{"member": {outer}})}, false},
		{"a group of uids", []ldapserver.Entry{group(outer, values{"memberUid": {"4711", "bweiss"}})}, false},
		{"a group of unique members", []ldapserver.Entry{group(outer, values{"uniqueMember": {benDN}})}, false},
		{"a group that is not there", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ben, _ := signedIn(t, "bweiss", benPW, []directory.Group{{Role: models.RoleAdmin, DN: outer}}, tt.entries...)
			if (ben.Role == models.RoleAdmin) != tt.in {
				t.Fatalf("got %+v", ben)
			}
		})
	}
}

func TestElsewhereAGroupCountsWhereItListsThem(t *testing.T) {
	const other = "cn=Farah Other,ou=contractors," + people
	otherFarah := func(mail string) ldapserver.Entry {
		entry := ldapserver.Entry{DN: other, Attributes: values{"objectClass": {"person"}, "uid": {"farah"}}}
		if mail != "" {
			entry.Attributes["mail"] = []string{mail}
		}
		return entry
	}
	for _, tt := range []struct {
		name    string
		hidden  values
		entries []ldapserver.Entry
		in      bool
		says    string
	}{
		{
			name:    "her memberOf, written otherwise",
			hidden:  values{"memberOf": {"written oddly", "CN=BillCycle-Viewers, OU=Groups,DC=example,DC=net"}},
			entries: []ldapserver.Entry{group(viewers, nil)}, in: true,
		},
		{name: "its member", entries: []ldapserver.Entry{group(viewers, values{"member": {farahDN}})}, in: true},
		{name: "its unique member", entries: []ldapserver.Entry{group(viewers, values{"uniqueMember": {farahDN}})}, in: true},
		{name: "her uid", entries: []ldapserver.Entry{group(viewers, values{"memberUid": {"farah"}})}, in: true},
		{
			name:    "her uid, which somebody who cannot sign in has too",
			entries: []ldapserver.Entry{group(viewers, values{"memberUid": {"farah"}}), otherFarah("")}, in: true,
		},
		{
			name:    "her uid, which somebody else has too",
			entries: []ldapserver.Entry{group(viewers, values{"memberUid": {"farah"}}), otherFarah("other@example.net")},
			says:    "more than one person has this one",
		},
		{
			name: "her uid, which two others have too",
			entries: []ldapserver.Entry{
				group(viewers, values{"memberUid": {"farah"}}), otherFarah("other@example.net"),
				{DN: "cn=third," + people, Attributes: values{"objectClass": {"person"}, "uid": {"farah"}, "mail": {"third@example.net"}}},
			},
			says: "more than one person has this one",
		},
		{name: "another uid", entries: []ldapserver.Entry{group(viewers, values{"memberUid": {"farah2"}})}},
		{name: "nobody", entries: []ldapserver.Entry{group(viewers, nil)}},
		{name: "a group that is not there", says: "a group that gives a role is not in the directory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := company()
			config.Entries[3].Hidden = tt.hidden
			config.Entries = append(config.Entries, tt.entries...)
			s := settings(ldapserver.Start(t, config))
			s.Filter, s.Groups = "(mail={username})", []directory.Group{{Role: models.RoleViewer, DN: viewers}}
			d, log := openLogged(t, s)
			farah, err := d.SignIn(t.Context(), "farah@example.net", farahPW, anybody)
			if err != nil {
				t.Fatal(err)
			}
			if (farah.Role == models.RoleViewer) != tt.in || !strings.Contains(log.String(), tt.says) {
				t.Fatalf("got %+v, logged %s", farah, log)
			}
		})
	}
}

func TestADirectoryThatWillNotSayWhoIsInAGroupSignsNobodyIn(t *testing.T) {
	// again has the second of some requests end in another way.
	again := func(request string, code int) func(string) (ldapserver.Result, bool) {
		asked := 0
		return func(said string) (ldapserver.Result, bool) {
			if said == request {
				asked++
			}
			return ldapserver.Result{Code: code, Message: "not now"}, said == request && asked == 2
		}
	}
	for _, tt := range []struct {
		name    string
		instead func(string) (ldapserver.Result, bool)
		says    string
	}{
		{"the bind account again", again("bind "+account, 51), "sign in again at 127.0.0.1 with the bind account"},
		{"a group", instead("search "+billing, 50, "not now"), "which groups they are in"},
		// The second search under the base, after the one that found her,
		// is whether anybody else has the uid that the viewers list.
		{"whether anybody else has her uid", again("search "+people, 50), "which groups they are in"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := company()
			config.Instead = tt.instead
			config.Entries = append(config.Entries, group(viewers, values{"memberUid": {"farah"}}))
			s := settings(ldapserver.Start(t, config))
			s.Groups = append(s.Groups, directory.Group{Role: models.RoleViewer, DN: viewers})
			d, log := openLogged(t, s)
			_, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeUnavailable, notAnswering)
			contains(t, err, tt.says, "not now")
			if tt.name != "the bind account again" && !strings.Contains(log.String(), "would not say who is in a group") {
				t.Errorf("logged %s", log)
			}
		})
	}
}

func TestTheBindAccountAsksAboutGroupsWherePeopleMayNot(t *testing.T) {
	server := ldapserver.Start(t, company())
	for _, tt := range []struct {
		name   string
		mapped []directory.Group
		after  []string
	}{
		{"with groups to ask about", mapped, []string{"bind " + account, "search " + billing, "search " + billing}},
		{"without", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := settings(server)
			s.Groups = tt.mapped
			before := len(server.Asked())
			if _, err := open(t, s).SignIn(t.Context(), "farah", farahPW, anybody); err != nil {
				t.Fatal(err)
			}
			asked := server.Asked()[before:]
			if want := append([]string{"starttls", "bind " + account, "search " + people, "bind " + farahDN}, tt.after...); !reflect.DeepEqual(asked, want) {
				t.Fatalf("asked %q, want %q", asked, want)
			}
		})
	}
}

func TestGroupsThatCannotWorkAreSaid(t *testing.T) {
	for _, tt := range []struct {
		name   string
		groups []directory.Group
		line   int
		says   string
	}{
		{"a role there is none of", []directory.Group{{Role: "owner", DN: admins}}, 1, "Admin, Billing, Staff or Viewer"},
		{"a role as the page writes it", []directory.Group{{Role: "Admin", DN: admins}}, 1, "Admin, Billing, Staff or Viewer"},
		{"no DN", []directory.Group{{Role: models.RoleAdmin, DN: admins}, {Role: models.RoleViewer, DN: " "}}, 2, "is not a group's DN"},
		{"no DN at all", []directory.Group{{Role: models.RoleAdmin, DN: "billcycle admins"}}, 1, "is not a group's DN"},
		{
			"a group twice", []directory.Group{{Role: models.RoleAdmin, DN: admins}, {Role: models.RoleViewer, DN: " CN=BillCycle-Admins, OU=Groups, DC=Example, DC=Net "}},
			2, "is given twice",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := settings()
			s.Servers, s.Groups = []string{"ldaps://dc1.example.net"}, tt.groups
			_, err := directory.New(s, slog.New(slog.DiscardHandler))
			said, ok := apierr.As(err)
			if !ok || said.Code != apierr.CodeValidation || said.Details["setting"] != "directory_groups" ||
				said.Details["line"] != tt.line || !strings.Contains(said.Message, tt.says) {
				t.Fatalf("got %v (%v)", err, said)
			}
		})
	}
	t.Run("a server on its line", func(t *testing.T) {
		s := settings()
		s.Servers = []string{"ldaps://dc1.example.net", "dc2.example.net"}
		_, err := directory.New(s, slog.New(slog.DiscardHandler))
		if said, ok := apierr.As(err); !ok || said.Details["setting"] != "directory_servers" || said.Details["line"] != 2 {
			t.Fatalf("got %v", err)
		}
	})
}

func TestATrialSaysWhichGroupsGiveARole(t *testing.T) {
	again := func(request string, code int) func(string) (ldapserver.Result, bool) {
		asked := 0
		return func(said string) (ldapserver.Result, bool) {
			if said == request {
				asked++
			}
			return ldapserver.Result{Code: code}, said == request && asked == 2
		}
	}
	for _, tt := range []struct {
		name     string
		mapped   []directory.Group
		instead  func(string) (ldapserver.Result, bool)
		password string
		groups   directory.Step
	}{
		{
			name:   "in some, where another is not there",
			mapped: []directory.Group{{Role: models.RoleAdmin, DN: admins}, {Role: models.RoleViewer, DN: gone}},
			groups: directory.Step{State: directory.Passed, Detail: "billcycle-admins; the directory has no " + gone},
		},
		{
			name:   "in none, where they are not there",
			mapped: []directory.Group{{Role: models.RoleAdmin, DN: gone}, {Role: models.RoleViewer, DN: "cn=gone too," + groups}},
			groups: failed(directory.NoGroup, "the directory has no "+gone+"; the directory has no cn=gone too,"+groups),
		},
		{
			name:   "in none",
			mapped: []directory.Group{{Role: models.RoleBilling, DN: billing}},
			groups: failed(directory.NoGroup, ""),
		},
		{
			name:    "a group that cannot be asked about",
			mapped:  mapped,
			instead: instead("search "+billing, 50, ""),
			groups:  failed(directory.Otherwise, "insufficient access rights (LDAP 50)"),
		},
		{
			name:     "the bind account, again",
			mapped:   mapped,
			instead:  again("bind "+account, 51),
			password: farahPW,
			groups:   failed(directory.NotAnswering, "busy (LDAP 51)"),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := company()
			config.Instead = tt.instead
			server := ldapserver.Start(t, config)
			s := settings(server)
			s.Groups = tt.mapped
			trial, _ := open(t, s).Try(t.Context(), "farah", tt.password)
			got := untimed(t, trial)[len(trial)-1]
			tt.groups.Name, tt.groups.Server = "groups", server.Address()
			if !reflect.DeepEqual(got, tt.groups) {
				t.Fatalf("got %+v, want %+v", got, tt.groups)
			}
			if stopped, ok := trial.Stopped(); ok != (tt.groups.State == directory.Failed) || ok && stopped.Name != "groups" {
				t.Errorf("stopped at %+v", stopped)
			}
		})
	}
}
