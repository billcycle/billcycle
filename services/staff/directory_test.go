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

package staff

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// The company's directory, as these tests have it: OpenLDAP's way, people
// under ou=people found by their uid, and groups of names under ou=groups.
const (
	dirBase    = "dc=example,dc=net"
	dirPeople  = "ou=people," + dirBase
	dirGroups  = "ou=groups," + dirBase
	dirAccount = "cn=billcycle,ou=service," + dirBase
	dirBindPW  = "looks people up"
	adminsDN   = "cn=billcycle-admins," + dirGroups
	billingDN  = "cn=billcycle-billing," + dirGroups

	farahPW = "farah's directory password"
	benPW   = "ben's directory password"
)

type values = map[string][]string

// dirPerson is somebody in the directory, known for good by uuid, with
// their password.
type dirPerson struct {
	uid, name, email, uuid, password string
}

var (
	farah = dirPerson{"farah", "Farah Nasser", "farah@example.net", "5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7", farahPW}
	ben   = dirPerson{"ben", "Ben Weiss", "ben@example.net", "0e9d4c1b-7a5c-103f-8e2d-b4a1c3d0f9e6", benPW}
	sasha = dirPerson{"sasha", "Sasha Lind", "sasha@example.net", "7a0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7", "sasha's directory password"}
)

// sashas are names that the directory finds Sasha by: hers, and spellings
// of them that it takes for the same.
var sashas = []string{"sasha", "sasha@example.net", "\u017fasha", "Sa\u017fha@example.net", "\u017fa\u017fha"}

func (p dirPerson) dn() string { return "uid=" + p.uid + "," + dirPeople }

func (p dirPerson) entry() ldapserver.Entry {
	return ldapserver.Entry{
		DN: p.dn(), Password: p.password,
		Attributes: values{
			"objectClass": {"top", "person", "inetOrgPerson"}, "uid": {p.uid}, "cn": {p.name}, "mail": {p.email},
			"userPrincipalName": {p.email},
		},
		Hidden: values{"entryUUID": {p.uuid}},
	}
}

// company is the directory with people in it, and the two groups that give
// a role with their members.
func company(t *testing.T, people []dirPerson, admins, billing []dirPerson) *ldapserver.Server {
	t.Helper()
	return ldapserver.Start(t, companyConfig(people, admins, billing))
}

func companyConfig(people []dirPerson, admins, billing []dirPerson) ldapserver.Config {
	dns := func(of []dirPerson) []string {
		var out []string
		for _, p := range of {
			out = append(out, p.dn())
		}
		return out
	}
	entries := []ldapserver.Entry{
		{DN: dirBase, Attributes: values{"objectClass": {"domain"}}},
		{DN: dirPeople, Attributes: values{"objectClass": {"organizationalUnit"}}},
		{DN: dirGroups, Attributes: values{"objectClass": {"organizationalUnit"}}},
		{DN: dirAccount, Password: dirBindPW},
		{DN: adminsDN, Attributes: values{"objectClass": {"groupOfNames"}, "member": dns(admins)}},
		{DN: billingDN, Attributes: values{"objectClass": {"groupOfNames"}, "member": dns(billing)}},
	}
	for _, p := range people {
		entries = append(entries, p.entry())
	}
	return ldapserver.Config{StartTLS: true, Entries: entries}
}

// at is Staff sign-in with the directory on at server.
func at(server *ldapserver.Server) func(*settings.SignIn) {
	return func(s *settings.SignIn) {
		s.Directory = true
		s.DirectoryServers, s.DirectoryCA = server.Address(), server.Authority()
		s.BindDN, s.BindPassword, s.BaseDN = dirAccount, dirBindPW, dirPeople
		s.DirectoryGroups = "admin: " + adminsDN + "\nbilling: " + billingDN
	}
}

// withDirectory is the service with the directory on at server.
func withDirectory(t *testing.T, server *ldapserver.Server) (*Service, *gorm.DB, *clock, *policy) {
	t.Helper()
	gdb, c := openDB(t), newClock()
	p := newPolicy(at(server))
	return newServiceUnder(gdb, c, p, &postbox{}), gdb, c, p
}

func wantCode(t *testing.T, err error, code apierr.Code) {
	t.Helper()
	if codeOf(err) != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

// actionsNamed are the trail's actions, in order.
func actionsNamed(t *testing.T, gdb *gorm.DB) []string {
	t.Helper()
	var names []string
	for _, e := range actions(t, gdb) {
		names = append(names, e.Action)
	}
	return names
}

// Somebody in a group that gives a role joins the team at their first
// sign-in, with the directory's name for them, their name, their email and
// the role, kept under the directory's own name for them for good; the
// session says it was opened with the directory, and so does the trail.
func TestADirectoryPersonJoinsAtTheirFirstSignIn(t *testing.T) {
	server := company(t, []dirPerson{farah, ben}, []dirPerson{farah}, []dirPerson{ben})
	s, gdb, _, _ := withDirectory(t, server)

	in := signIn(t, s, " Farah ", farahPW, laptop)
	a := in.Staff
	if a.Source != models.SourceDirectory || a.Username != "farah" || a.Name != "Farah Nasser" ||
		a.Email != "farah@example.net" || a.Role != models.RoleAdmin || a.PasswordHash != "" ||
		a.DirectoryGroup == nil || *a.DirectoryGroup != adminsDN || a.Subject == nil || len(*a.Subject) != 64 {
		t.Fatalf("joined as %+v", a)
	}
	if in.Session.Via != models.SourceDirectory || sessionsOf(t, gdb, a.ID)[0].Via != models.SourceDirectory {
		t.Fatalf("the session was opened via %q", in.Session.Via)
	}
	trail := actions(t, gdb)
	if got := actionsNamed(t, gdb); !slices.Equal(got, []string{ActionJoined, ActionSignedIn}) {
		t.Fatalf("the trail is %q", got)
	}
	if d := details(t, trail[0]); d["role"] != models.RoleAdmin || d["group"] != adminsDN || d["name"] != "Farah Nasser" {
		t.Fatalf("joined with %v", d)
	}
	if d := details(t, trail[1]); d["via"] != models.SourceDirectory {
		t.Fatalf("signed in with %v", d)
	}
	if p, err := s.Authenticate(t.Context(), in.Token); err != nil || p.Staff.ID != a.ID {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}

	// A second sign-in finds the same account, and adds nobody.
	again := signIn(t, s, "farah", farahPW, phone)
	if again.Staff.ID != a.ID {
		t.Fatalf("signed in again as %d, want %d", again.Staff.ID, a.ID)
	}
	var count int64
	gdb.Model(&models.Staff{}).Count(&count)
	if count != 1 {
		t.Fatalf("%d accounts", count)
	}
}

// The directory's word on somebody is taken afresh at each sign-in: a new
// name, email or username, and the role their groups give now, which the
// trail records when it changes. The account stays theirs, found by the
// directory's own name for them.
func TestADirectoryAccountFollowsTheDirectory(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, _, p := withDirectory(t, server)
	first := signIn(t, s, "farah", farahPW, laptop).Staff

	renamed := farah
	renamed.uid, renamed.name, renamed.email = "fnasser", "Farah Nasser-Lee", "fnl@example.net"
	moved := company(t, []dirPerson{renamed}, nil, []dirPerson{renamed})
	p.set(at(moved))
	a := signIn(t, s, "fnasser", farahPW, laptop).Staff
	if a.ID != first.ID || a.Username != "fnasser" || a.Name != "Farah Nasser-Lee" || a.Email != "fnl@example.net" ||
		a.Role != models.RoleBilling || *a.DirectoryGroup != billingDN {
		t.Fatalf("refreshed as %+v", a)
	}
	if got := reload(t, gdb, a.ID); got.Username != "fnasser" || got.Role != models.RoleBilling {
		t.Fatalf("kept as %+v", got)
	}
	trail := actions(t, gdb)
	e := trail[len(trail)-2]
	if d := details(t, e); e.Action != ActionRoleFromGroups || d["before"] != models.RoleAdmin ||
		d["after"] != models.RoleBilling || d["group"] != billingDN {
		t.Fatalf("recorded %s %v", e.Action, d)
	}

	// Nothing changed is nothing recorded but the sign-in, and nor is a new
	// name alone.
	signIn(t, s, "fnasser", farahPW, laptop)
	if got := actionsNamed(t, gdb); got[len(got)-2] != ActionSignedIn {
		t.Fatalf("the trail is %q", got)
	}
	renamed.name = "Farah Lee"
	p.set(at(company(t, []dirPerson{renamed}, nil, []dirPerson{renamed})))
	if a := signIn(t, s, "fnasser", farahPW, laptop).Staff; a.Name != "Farah Lee" || a.Role != models.RoleBilling {
		t.Fatalf("refreshed as %+v", a)
	}
	if got := actionsNamed(t, gdb); got[len(got)-2] != ActionSignedIn {
		t.Fatalf("the trail is %q", got)
	}
}

// A wrong directory password counts towards BillCycle's own lock: on the
// account of whoever it was typed for, or in memory while they have none. A
// name that the directory finds nobody by locks as well, so that the answers
// never say whom it knows. Whoever is locked is refused even the right
// password.
func TestAWrongDirectoryPasswordCountsTowardsTheLock(t *testing.T) {
	server := company(t, []dirPerson{farah, ben}, []dirPerson{farah, ben}, nil)
	s, gdb, c, _ := withDirectory(t, server)
	a := signIn(t, s, "farah", farahPW, laptop).Staff

	for i := range failuresToLock {
		_, err := s.SignIn(t.Context(), "farah", "wrong", laptop)
		want := apierr.CodeInvalidCredentials
		if i == failuresToLock-1 {
			want = apierr.CodeAccountLocked
		}
		wantCode(t, err, want)
	}
	if got := reload(t, gdb, a.ID); got.LockedUntil == nil || !got.LockedUntil.Equal(c.now().Add(lockFor)) {
		t.Fatalf("locked until %v", got.LockedUntil)
	}
	_, err := s.SignIn(t.Context(), "farah", farahPW, laptop)
	wantCode(t, err, apierr.CodeAccountLocked)
	if _, err := s.Unlock(t.Context(), &Principal{Staff: models.Staff{ID: 99, Name: "Sam Ortiz"}}, a.ID); err != nil {
		t.Fatal(err)
	}
	signIn(t, s, "farah", farahPW, laptop)

	// Ben has no account yet, and nobody is called nobody.
	for _, name := range []string{"ben", "nobody"} {
		for range failuresToLock - 1 {
			_, err = s.SignIn(t.Context(), name, "wrong", phone)
			wantCode(t, err, apierr.CodeInvalidCredentials)
		}
		_, err = s.SignIn(t.Context(), name, "wrong", phone)
		wantCode(t, err, apierr.CodeAccountLocked)
		_, err = s.SignIn(t.Context(), name, benPW, phone)
		wantCode(t, err, apierr.CodeAccountLocked)
	}
}

// One person of the directory has one lock, whichever of the names that it
// finds them by was typed: on their account, or in memory while they have
// none, or while the database will not count. While it holds, the right
// password is refused under each of them, and the directory is asked about
// none, so that its own count of wrong ones goes no further.
func TestOnePersonOfTheDirectoryHasOneLock(t *testing.T) {
	for _, tt := range []struct {
		name          string
		joined, fails bool
	}{
		{"on their account", true, false},
		{"with no account yet", false, false},
		{"while the database will not count", true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := company(t, []dirPerson{sasha, farah}, []dirPerson{sasha, farah}, nil)
			s, gdb, c, _ := withDirectory(t, server)
			var account uint64
			if tt.joined {
				account = signIn(t, s, "sasha", sasha.password, laptop).Staff.ID
			}
			before := askedAbout(server, sasha)
			typeWrong := func() error {
				for i, name := range sashas {
					_, err := s.SignIn(t.Context(), name, "wrong", Client{IP: fmt.Sprintf("2001:db8:%d::1", i)})
					if i == failuresToLock-1 {
						return err
					}
					wantCode(t, err, apierr.CodeInvalidCredentials)
				}
				return nil
			}
			var err error
			if tt.fails {
				err = whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Update, Table: "staff"}, typeWrong)
			} else {
				err = typeWrong()
			}
			wantCode(t, err, apierr.CodeAccountLocked)
			if tt.joined {
				if a := reload(t, gdb, account); (a.LockedUntil != nil) == tt.fails {
					t.Fatalf("the account is locked until %v", a.LockedUntil)
				}
			}

			for _, name := range sashas {
				_, err := s.SignIn(t.Context(), name, sasha.password, phone)
				wantCode(t, err, apierr.CodeAccountLocked)
			}
			if n := askedAbout(server, sasha) - before; n != failuresToLock {
				t.Fatalf("the directory was asked about %d passwords, want %d", n, failuresToLock)
			}
			signIn(t, s, "farah", farahPW, phone) // who is held to a lock of her own

			c.advance(lockFor)
			if a := signIn(t, s, sashas[2], sasha.password, phone).Staff; a.Username != "sasha" {
				t.Fatalf("signed in as %+v", a)
			}
		})
	}
}

// A username with a local account is that account's: the directory is
// never asked about it. Whoever the directory knows by it cannot sign in
// with the directory, which they are told once it took their password.
func TestALocalUsernameNeverReachesTheDirectory(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, _ := withDirectory(t, server)
	local := addStaff(t, gdb, c, "farah", "Farah (local)", models.RoleAdmin, leePassword)

	_, err := s.SignIn(t.Context(), "farah", farahPW, laptop)
	wantCode(t, err, apierr.CodeInvalidCredentials)
	if asked := server.Asked(); len(asked) != 0 {
		t.Fatalf("the directory was asked %q", asked)
	}
	if in := signIn(t, s, "farah", leePassword, laptop); in.Staff.ID != local.ID || in.Session.Via != models.SourceLocal {
		t.Fatalf("signed in as %+v", in)
	}

	// Typed as her email, the directory finds her, and her username is the
	// local account's.
	_, err = s.SignIn(t.Context(), "farah@example.net", farahPW, laptop)
	wantCode(t, err, apierr.CodeForbidden)
	if !strings.Contains(err.Error(), "A local account here has the username farah") {
		t.Fatalf("err = %v", err)
	}
}

// A username the directory has given to somebody new is theirs: the
// account that had it keeps another, unlike any that can be typed.
func TestAUsernameGivenToSomebodyElseIsMovedAside(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, _, p := withDirectory(t, server)
	old := signIn(t, s, "farah", farahPW, laptop).Staff

	newcomer := dirPerson{"farah", "Farah Okafor", "okafor@example.net", "9a8b7c6d-1e2f-103f-8a9b-0c1d2e3f4a5b", benPW}
	p.set(at(company(t, []dirPerson{newcomer}, []dirPerson{newcomer}, nil)))
	a := signIn(t, s, "farah", benPW, phone).Staff
	if a.ID == old.ID || a.Username != "farah" || a.Name != "Farah Okafor" {
		t.Fatalf("signed in as %+v", a)
	}
	// The account's own number keeps the name apart, whichever numbers the
	// database gives out.
	if got := reload(t, gdb, old.ID); got.Username != "farah~"+strconv.FormatUint(old.ID, 10) {
		t.Fatalf("the account that had it is %q", got.Username)
	}
	if got := movedAside(strings.Repeat("x", maxUsername), 12345); len(got) != maxUsername || !strings.HasSuffix(got, "~12345") {
		t.Fatalf("moved aside as %q", got)
	}
}

// Somebody in no group that gives a role is told so once the directory
// took their password, and nobody else is: their account, if they have
// one, keeps no role and no session, and the trail says why.
func TestSomebodyInNoGroupIsTurnedAway(t *testing.T) {
	server := company(t, []dirPerson{farah, ben}, []dirPerson{farah}, nil)
	s, gdb, _, p := withDirectory(t, server)

	_, err := s.SignIn(t.Context(), "ben", benPW, laptop)
	wantCode(t, err, apierr.CodeForbidden)
	if err.Error() != directory.InNoGroup().Error() {
		t.Fatalf("err = %v", err)
	}
	var count int64
	gdb.Model(&models.Staff{}).Count(&count)
	if count != 0 {
		t.Fatal("somebody in no group joined")
	}
	if e := actions(t, gdb)[0]; e.Action != ActionNoGroup || details(t, e)["username"] != "ben" || details(t, e)["staff_id"] != nil {
		t.Fatalf("recorded %s %v", e.Action, details(t, e))
	}

	in := signIn(t, s, "farah", farahPW, laptop)
	p.set(at(company(t, []dirPerson{farah, ben}, nil, nil)))
	_, err = s.SignIn(t.Context(), "farah", farahPW, phone)
	wantCode(t, err, apierr.CodeForbidden)
	if got := reload(t, gdb, in.Staff.ID); got.Role != "" || got.DirectoryGroup != nil {
		t.Fatalf("kept %+v", got)
	}
	if got := sessionsOf(t, gdb, in.Staff.ID); len(got) != 0 {
		t.Fatalf("%d sessions kept", len(got))
	}
	trail := actions(t, gdb)
	if e := trail[len(trail)-1]; e.Action != ActionNoGroup || details(t, e)["staff_id"] != float64(in.Staff.ID) {
		t.Fatalf("recorded %s %v", e.Action, details(t, e))
	}
	// A session left over is no way in.
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("Authenticate = %v", err)
	}
}

// Turned off, the directory signs nobody in, and its people are told what
// a stranger is; their sessions end. Turned on again, they are let in as the
// accounts they had.
func TestTheDirectoryTurnedOff(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, _, p := withDirectory(t, server)
	in := signIn(t, s, "farah", farahPW, laptop)

	p.set(func(si *settings.SignIn) { si.Directory = false })
	_, err := s.SignIn(t.Context(), "farah", farahPW, laptop)
	wantCode(t, err, apierr.CodeInvalidCredentials)
	if _, err := s.Authenticate(t.Context(), in.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("Authenticate = %v", err)
	}
	other := signIn(t, newServiceUnder(gdb, newClock(), newPolicy(at(server)), &postbox{}), "farah", farahPW, phone)
	s.SignInChanged(p.Current())
	if got := sessionsOf(t, gdb, other.Staff.ID); len(got) != 0 {
		t.Fatalf("%d sessions kept", len(got))
	}
	// A change to anything else, with the directory on, ends nothing.
	p.set(at(server))
	again := signIn(t, s, "farah", farahPW, laptop)
	s.SignInChanged(p.Current())
	if again.Staff.ID != in.Staff.ID || len(sessionsOf(t, gdb, again.Staff.ID)) != 1 {
		t.Fatalf("signed in again as %d", again.Staff.ID)
	}
}

// A directory that does not answer is said for every name without a local
// account, whether anybody has it or not.
func TestADirectoryThatDoesNotAnswer(t *testing.T) {
	server := company(t, nil, nil, nil)
	s, _, _, p := withDirectory(t, server)
	p.set(func(si *settings.SignIn) { si.DirectoryServers = "ldap://127.0.0.1:1" })
	for _, name := range []string{"farah", "nobody"} {
		_, err := s.SignIn(t.Context(), name, farahPW, laptop)
		wantCode(t, err, apierr.CodeUnavailable)
	}
}

// Signing in again, for a sensitive change, asks the directory, which
// checks the role afresh: a wrong password counts, and somebody no group
// gives a role is signed out.
func TestSigningInAgainAsksTheDirectory(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, p := withDirectory(t, server)
	in := signIn(t, s, "farah", farahPW, laptop)

	c.advance(time.Hour / 2)
	again, err := s.ConfirmPassword(t.Context(), &in.Principal, farahPW, laptop)
	if err != nil || !again.Session.RecentAuthAt.Equal(c.now()) {
		t.Fatalf("ConfirmPassword = %+v, %v", again, err)
	}
	_, err = s.ConfirmPassword(t.Context(), &in.Principal, "wrong", laptop)
	if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "password" {
		t.Fatalf("a wrong password: %v", err)
	}
	if got := reload(t, gdb, in.Staff.ID); got.FailedSignIns != 1 {
		t.Fatalf("%d wrong passwords counted", got.FailedSignIns)
	}

	p.set(at(company(t, []dirPerson{farah}, nil, nil)))
	_, err = s.ConfirmPassword(t.Context(), &in.Principal, farahPW, laptop)
	wantCode(t, err, apierr.CodeForbidden)
	if len(sessionsOf(t, gdb, in.Staff.ID)) != 0 {
		t.Fatal("still signed in")
	}

	p.set(func(si *settings.SignIn) { si.Directory = false })
	_, err = s.ConfirmPassword(t.Context(), &in.Principal, farahPW, laptop)
	wantCode(t, err, apierr.CodeUnauthorized)
}

// What is the directory's to change is changed there: a directory account's
// role, password, name and email, and whether it may sign in. An Admin can
// lift BillCycle's own lock on it all the same.
func TestADirectoryAccountIsChangedInTheDirectory(t *testing.T) {
	server := company(t, []dirPerson{farah, ben}, []dirPerson{farah}, []dirPerson{ben})
	s, gdb, c, _ := withDirectory(t, server)
	box := &postbox{}
	s.mailer = box
	admin := addStaff(t, gdb, c, "sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := &Principal{Staff: *admin}
	b := signIn(t, s, "ben", benPW, laptop)

	for name, change := range map[string]func() error{
		"role":      func() error { _, err := s.SetRole(t.Context(), sam, b.Staff.ID, models.RoleStaff); return err },
		"temporary": func() error { _, err := s.SetTemporaryPassword(t.Context(), sam, b.Staff.ID); return err },
		"off":       func() error { _, err := s.TurnOff(t.Context(), sam, b.Staff.ID); return err },
		"reset":     func() error { _, err := s.SendReset(t.Context(), sam, b.Staff.ID); return err },
		"password": func() error {
			_, err := s.ChangePassword(t.Context(), &b.Principal, benPW, "a-new-password-of-his", laptop)
			return err
		},
		"profile": func() error {
			_, err := s.UpdateProfile(t.Context(), &b.Principal, Profile{Name: "Benjamin", Email: "ben@example.net"})
			return err
		},
	} {
		if err := change(); codeOf(err) != apierr.CodeConflict {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := s.UpdateProfile(t.Context(), &b.Principal, Profile{Name: "Ben Weiss", Email: "ben@example.net"}); err != nil {
		t.Fatalf("the profile as it is: %v", err)
	}
	if err := s.RequestReset(t.Context(), "ben", laptop); err != nil || len(box.all()) != 0 {
		t.Fatalf("RequestReset = %v, %d sent", err, len(box.all()))
	}
	if got := reload(t, gdb, b.Staff.ID); got.Role != models.RoleBilling || got.Disabled {
		t.Fatalf("changed to %+v", got)
	}
}

// A directory account chooses the zone it sees times in like anybody, which
// is BillCycle's to keep and not the directory's: signing in again, which
// takes its name, email and role from there afresh, leaves it. That the
// directory has no email for somebody is no reason to refuse them.
func TestADirectoryAccountChoosesItsTimeZone(t *testing.T) {
	jo := dirPerson{"jo", "Jo Ferris", "", "9d1b7c2e-8a4f-103f-8b6c-a3f2e4d5c6b7", "jo's directory password"}
	server := company(t, []dirPerson{farah, jo}, []dirPerson{farah}, []dirPerson{jo})
	s, gdb, _, _ := withDirectory(t, server)

	for _, who := range []dirPerson{farah, jo} {
		t.Run(who.uid, func(t *testing.T) {
			in := signIn(t, s, who.uid, who.password, laptop)
			got, err := s.UpdateProfile(t.Context(), &in.Principal,
				Profile{Name: who.name, Email: who.email, TimeZone: ptr("America/Denver")})
			if err != nil || got.TimeZone != "America/Denver" || got.Name != who.name || got.Email != who.email {
				t.Fatalf("UpdateProfile = %+v, %v", got, err)
			}
			trail := actions(t, gdb)
			last := trail[len(trail)-1]
			want := []any{map[string]any{"field": "time_zone", "before": "", "after": "America/Denver"}}
			if last.Action != ActionProfileChanged || last.ActorName != who.name ||
				!reflect.DeepEqual(details(t, last)["changes"], want) {
				t.Fatalf("the trail ends %+v", last)
			}

			// Its name and email are still not changed here, and the zone sent
			// with them is not kept either.
			before := footprint(t, gdb, in.Staff.ID)
			_, err = s.UpdateProfile(t.Context(), &in.Principal,
				Profile{Name: who.name, Email: "new@example.net", TimeZone: ptr("UTC")})
			wantCode(t, err, apierr.CodeConflict)
			_, err = s.UpdateProfile(t.Context(), &in.Principal, Profile{Name: "", Email: who.email, TimeZone: ptr("UTC")})
			wantCode(t, err, apierr.CodeConflict)
			_, err = s.UpdateProfile(t.Context(), &in.Principal,
				Profile{Name: who.name, Email: who.email, TimeZone: ptr("Mountain")})
			if codeOf(err) != apierr.CodeValidation || detail(err, "field") != "time_zone" {
				t.Fatalf("UpdateProfile = %v, want a problem with time_zone", err)
			}
			unchanged(t, gdb, in.Staff.ID, before)

			if again := signIn(t, s, who.uid, who.password, laptop); again.Staff.TimeZone != "America/Denver" {
				t.Fatalf("signed in again, sees times in %q", again.Staff.TimeZone)
			}
		})
	}
}

// The last Admin with a local account stays one, and on, whatever Admins
// the directory gives: it is the way in when the directory is down.
func TestTheLastLocalAdminStaysOne(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, _ := withDirectory(t, server)
	lee := addStaff(t, gdb, c, "lee", "Lee Chen", models.RoleAdmin, leePassword)
	f := signIn(t, s, "farah", farahPW, laptop)

	_, err := s.SetRole(t.Context(), &f.Principal, lee.ID, models.RoleBilling)
	wantCode(t, err, apierr.CodeConflict)
	_, err = s.TurnOff(t.Context(), &f.Principal, lee.ID)
	wantCode(t, err, apierr.CodeConflict)
	if !strings.Contains(err.Error(), "local account") {
		t.Fatalf("err = %v", err)
	}
}

// Saving Staff sign-in tries a changed directory first, and refuses what
// would lock staff out, naming the setting to look at.
func TestSavingTheDirectoryTriesItFirst(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, p := withDirectory(t, server)
	off := p.Current().SignIn
	off.Directory = false
	on := p.Current().SignIn
	local := &Principal{Staff: models.Staff{ID: 1, Name: "Lee Chen", Source: models.SourceLocal, Role: models.RoleAdmin}}

	// Turned on with no local Admin, it would leave no way in when the
	// directory is down.
	_, err := s.CheckSignIn(t.Context(), local, off, on)
	if codeOf(err) != apierr.CodeConflict || detail(err, "setting") != "directory" {
		t.Fatalf("no local Admin: %v", err)
	}
	addStaff(t, gdb, c, "lee", "Lee Chen", models.RoleAdmin, leePassword)
	answered, err := s.CheckSignIn(t.Context(), local, off, on)
	if err != nil || !slices.Equal(answered, []string{server.Address()}) {
		t.Fatalf("CheckSignIn = %q, %v", answered, err)
	}

	// Turned off, or with nothing of the directory changed, it asks nothing.
	before := len(server.Asked())
	for _, change := range [][2]settings.SignIn{{on, off}, {on, on}} {
		if answered, err := s.CheckSignIn(t.Context(), local, change[0], change[1]); err != nil || answered != nil {
			t.Fatalf("CheckSignIn = %q, %v", answered, err)
		}
	}
	if len(server.Asked()) != before {
		t.Fatal("the directory was asked")
	}

	tests := []struct {
		name    string
		change  func(*settings.SignIn)
		code    apierr.Code
		setting string
	}{
		{"a server that does not answer", func(si *settings.SignIn) {
			si.DirectoryServers = "ldap://127.0.0.1:1\n" + server.Address()
		}, "", ""},
		{"no server that answers", func(si *settings.SignIn) {
			si.DirectoryServers = "ldap://127.0.0.1:1"
		}, apierr.CodeUnavailable, "directory_servers"},
		{"a certificate that is not the server's", func(si *settings.SignIn) {
			si.DirectoryCA = ""
		}, apierr.CodeValidation, "directory_ca"},
		{"a wrong bind password", func(si *settings.SignIn) { si.BindPassword = "wrong" }, apierr.CodeValidation, "bind_password"},
		{"nothing at the base DN", func(si *settings.SignIn) { si.BaseDN = "ou=nowhere," + dirBase }, apierr.CodeValidation, "base_dn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after := on
			tt.change(&after)
			_, err := s.CheckSignIn(t.Context(), local, on, after)
			if tt.code == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if codeOf(err) != tt.code || detail(err, "setting") != tt.setting || !strings.HasSuffix(err.Error(), "Nothing was saved.") {
				t.Fatalf("CheckSignIn = %v, want %s naming %s", err, tt.code, tt.setting)
			}
		})
	}

	// A directory Admin who saves keeps Admin under the new settings.
	f := signIn(t, s, "farah", farahPW, laptop)
	billingOnly := on
	billingOnly.DirectoryGroups = "billing: " + adminsDN
	_, err = s.CheckSignIn(t.Context(), &f.Principal, on, billingOnly)
	if codeOf(err) != apierr.CodeConflict || detail(err, "setting") != "directory_groups" {
		t.Fatalf("an Admin no longer: %v", err)
	}
	reordered := on
	reordered.DirectoryGroups = "billing: " + billingDN + "\nadmin: " + adminsDN
	if _, err := s.CheckSignIn(t.Context(), &f.Principal, on, reordered); err != nil {
		t.Fatalf("still an Admin: %v", err)
	}
}

// Each step of the way has its own answer when it fails: a fault of the
// database is no answer of the directory's, and is never taken for a wrong
// password; what the directory said is said as it was.
func TestTheDirectoryWaySaysWhatStoppedIt(t *testing.T) {
	type scene struct {
		s      *Service
		gdb    *gorm.DB
		p      *policy
		farah  *SignedIn // signed in before the fault, where the case asks
		server *ldapserver.Server
	}
	signedIn := func(t *testing.T, sc *scene) {
		sc.farah = signIn(t, sc.s, "farah", farahPW, laptop)
	}
	renamed := func(t *testing.T, sc *scene) {
		signedIn(t, sc)
		r := farah
		r.name = "Farah Nasser-Lee"
		sc.p.set(at(company(t, []dirPerson{r}, []dirPerson{r}, nil)))
	}
	newcomer := func(t *testing.T, sc *scene) {
		signedIn(t, sc)
		n := dirPerson{"farah", "Farah Okafor", "okafor@example.net", "9a8b7c6d-1e2f-103f-8a9b-0c1d2e3f4a5b", benPW}
		sc.p.set(at(company(t, []dirPerson{n}, []dirPerson{n}, nil)))
	}
	noGroup := func(t *testing.T, sc *scene) {
		signedIn(t, sc)
		sc.p.set(at(company(t, []dirPerson{farah}, nil, nil)))
	}
	broken := func(t *testing.T, sc *scene) {
		sc.p.set(func(si *settings.SignIn) { si.DirectoryServers = "" })
	}
	signIn := func(sc *scene, password string) func() error {
		return func() error {
			_, err := sc.s.SignIn(t.Context(), "farah", password, laptop)
			return err
		}
	}
	confirm := func(sc *scene, password string) func() error {
		return func() error {
			_, err := sc.s.ConfirmPassword(t.Context(), &sc.farah.Principal, password, laptop)
			return err
		}
	}
	tests := []struct {
		name    string
		prepare func(*testing.T, *scene)
		fault   *testsupport.Fault
		call    func(*scene) func() error
		want    apierr.Code // "" for a fault of the database
	}{
		{"a directory that cannot be opened", broken, nil,
			func(sc *scene) func() error { return signIn(sc, farahPW) }, apierr.CodeInternal},
		{"reading whether they are locked", nil, &testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"reading the account", nil, &testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 2},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"reading who has the username", nil, &testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 3},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"making the account", nil, &testsupport.Fault{Op: testsupport.Create, Table: "staff"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"noting the sign-in", nil, &testsupport.Fault{Op: testsupport.Update, Table: "staff"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"starting the session", nil, &testsupport.Fault{Op: testsupport.Create, Table: "staff_sessions"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"recording the sign-in", nil, &testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"refreshing the account", renamed, &testsupport.Fault{Op: testsupport.Update, Table: "staff"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"moving a username aside", newcomer, &testsupport.Fault{Op: testsupport.Update, Table: "staff"},
			func(sc *scene) func() error { return signIn(sc, benPW) }, ""},
		{"reading the account in no group", noGroup, &testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 2},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"taking the role away", noGroup, &testsupport.Fault{Op: testsupport.Update, Table: "staff"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"ending the sessions", noGroup, &testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},
		{"recording the turning away", noGroup, &testsupport.Fault{Op: testsupport.Create, Table: "activity"},
			func(sc *scene) func() error { return signIn(sc, farahPW) }, ""},

		{"no password again", signedIn, nil, func(sc *scene) func() error { return confirm(sc, "") }, apierr.CodeValidation},
		{"reading the account again", signedIn, &testsupport.Fault{Op: testsupport.Query, Table: "staff"},
			func(sc *scene) func() error { return confirm(sc, farahPW) }, ""},
		{"a directory that cannot be opened again", func(t *testing.T, sc *scene) {
			signedIn(t, sc)
			broken(t, sc)
		}, nil, func(sc *scene) func() error { return confirm(sc, farahPW) }, apierr.CodeInternal},
		{"a directory that does not answer again", func(t *testing.T, sc *scene) {
			signedIn(t, sc)
			sc.p.set(func(si *settings.SignIn) { si.DirectoryServers = "ldap://127.0.0.1:1" })
		}, nil, func(sc *scene) func() error { return confirm(sc, farahPW) }, apierr.CodeUnavailable},
		{"a username given to somebody else", newcomer, nil,
			func(sc *scene) func() error { return confirm(sc, benPW) }, apierr.CodeValidation},
		{"refreshing the account again", renamed, &testsupport.Fault{Op: testsupport.Update, Table: "staff"},
			func(sc *scene) func() error { return confirm(sc, farahPW) }, ""},
		{"noting the password", signedIn, &testsupport.Fault{Op: testsupport.Update, Table: "staff_sessions"},
			func(sc *scene) func() error { return confirm(sc, farahPW) }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
			s, gdb, _, p := withDirectory(t, server)
			sc := &scene{s: s, gdb: gdb, p: p, server: server}
			if tt.prepare != nil {
				tt.prepare(t, sc)
			}
			if tt.fault != nil {
				testsupport.Fail(t, gdb, *tt.fault)
			}
			err := tt.call(sc)()
			if err == nil || codeOf(err) != tt.want {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

// Signing in again is refused as signing in is: from a network that sent
// too many wrong passwords, and while the account is locked, and a wrong
// password that locks it says so.
func TestSigningInAgainIsHeldToTheLock(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, _ := withDirectory(t, server)
	in := signIn(t, s, "farah", farahPW, laptop)

	for range failuresToLock - 1 {
		_, _ = s.ConfirmPassword(t.Context(), &in.Principal, "wrong", phone)
	}
	_, err := s.ConfirmPassword(t.Context(), &in.Principal, "wrong", phone)
	wantCode(t, err, apierr.CodeAccountLocked)
	_, err = s.ConfirmPassword(t.Context(), &in.Principal, farahPW, phone)
	wantCode(t, err, apierr.CodeAccountLocked)

	// Typed by another name of hers, the account the directory finds is
	// the locked one.
	_, err = s.SignIn(t.Context(), "farah@example.net", farahPW, laptop)
	wantCode(t, err, apierr.CodeAccountLocked)
	if n := askedAbout(server, farah); n != 1+failuresToLock {
		t.Fatalf("the directory was asked about %d passwords, want none while she is locked", n)
	}

	c.advance(lockFor)
	for range failuresPerNetwork {
		s.countFrom(laptop)
	}
	_, err = s.ConfirmPassword(t.Context(), &in.Principal, farahPW, laptop)
	wantCode(t, err, apierr.CodeRateLimited)
	if got := reload(t, gdb, in.Staff.ID); got.Role != models.RoleAdmin {
		t.Fatalf("kept %+v", got)
	}
}

// A session's username that the directory has since given to somebody else,
// or to nobody, takes no password again. Somebody else's is not asked about,
// and neither they nor the session's own account is locked for what was
// typed.
func TestSigningInAgainUnderAUsernameNoLongerTheirs(t *testing.T) {
	newcomer := dirPerson{"farah", "Farah Okafor", "okafor@example.net", "9a8b7c6d-1e2f-103f-8a9b-0c1d2e3f4a5b", benPW}
	for _, tt := range []struct {
		name string
		now  []dirPerson
		last apierr.Code // the answer to as many as lock
	}{
		{"somebody else's", []dirPerson{newcomer}, apierr.CodeValidation},
		{"nobody's", nil, apierr.CodeAccountLocked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, gdb, _, p := withDirectory(t, company(t, []dirPerson{farah}, []dirPerson{farah}, nil))
			in := signIn(t, s, "farah", farahPW, laptop)
			server := company(t, tt.now, tt.now, nil)
			p.set(at(server))
			for i, plain := range []string{farahPW, benPW, "wrong", farahPW, benPW} {
				want := apierr.CodeValidation
				if i == failuresToLock-1 {
					want = tt.last
				}
				_, err := s.ConfirmPassword(t.Context(), &in.Principal, plain, laptop)
				wantCode(t, err, want)
				if want == apierr.CodeValidation && detail(err, "field") != "password" {
					t.Fatalf("answered %v", err)
				}
			}
			if n := askedAbout(server, newcomer); n != 0 {
				t.Fatalf("the directory was asked about %d passwords of somebody else's", n)
			}
			if a := reload(t, gdb, in.Staff.ID); a.FailedSignIns != 0 || a.LockedUntil != nil {
				t.Fatalf("%d counted against the account, locked until %v", a.FailedSignIns, a.LockedUntil)
			}
			if tt.now != nil {
				signIn(t, s, "farah", benPW, phone)
			}
		})
	}
}

// A directory username longer than an account's can be is refused, once the
// directory took the password; the directory's sessions end however the
// database answers.
func TestWhatAnAccountCannotHold(t *testing.T) {
	long := dirPerson{strings.Repeat("l", maxUsername+1), "Lou Long", "lou@example.net", "1d2e3f4a-5b6c-103f-9d8e-7f6a5b4c3d2e", benPW}
	server := company(t, []dirPerson{long}, []dirPerson{long}, nil)
	s, gdb, _, p := withDirectory(t, server)
	_, err := s.SignIn(t.Context(), "lou@example.net", benPW, laptop)
	wantCode(t, err, apierr.CodeForbidden)

	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"})
	p.set(func(si *settings.SignIn) { si.Directory = false })
	s.SignInChanged(p.Current())
}

// What a server said when a save tried it is told as it was: one that would
// not encrypt, and a bind account the directory would not take for another
// reason than its password; and the settings are checked before anything
// is asked, and the local Admins counted.
func TestSavingTheDirectorySaysWhatTheServerSaid(t *testing.T) {
	plain := companyConfig([]dirPerson{farah}, []dirPerson{farah}, nil)
	plain.StartTLS = false
	busy := companyConfig([]dirPerson{farah}, []dirPerson{farah}, nil)
	busy.Instead = func(request string) (ldapserver.Result, bool) {
		return ldapserver.Result{Code: 1, Message: "operations error"}, strings.HasPrefix(request, "bind cn=billcycle")
	}
	local := &Principal{Staff: models.Staff{Source: models.SourceLocal, Role: models.RoleAdmin}}
	for _, tt := range []struct {
		name    string
		config  ldapserver.Config
		setting string
	}{
		{"would not encrypt", plain, "directory_servers"},
		{"did not take the bind account", busy, "bind_dn"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := ldapserver.Start(t, tt.config)
			s, _, _, p := withDirectory(t, server)
			on := p.Current().SignIn
			changed := on
			changed.UserFilter = "(uid={username})"
			_, err := s.CheckSignIn(t.Context(), local, on, changed)
			if detail(err, "setting") != tt.setting {
				t.Fatalf("CheckSignIn = %v, want one naming %s", err, tt.setting)
			}
		})
	}

	server := company(t, nil, nil, nil)
	s, gdb, _, p := withDirectory(t, server)
	on := p.Current().SignIn
	off := on
	off.Directory = false
	broken := on
	broken.DirectoryServers = ""
	if _, err := s.CheckSignIn(t.Context(), local, on, broken); detail(err, "setting") != "directory_servers" {
		t.Fatalf("CheckSignIn = %v", err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "staff"})
	if _, err := s.CheckSignIn(t.Context(), local, off, on); err == nil || codeOf(err) != "" {
		t.Fatalf("CheckSignIn = %v", err)
	}
}

// Test with my account goes the way of a sign-in with the settings as
// typed, and keeps nothing: it says who was found, and whether a local
// account has their username; a wrong password counts towards the
// address's limit, and what cannot be tried is refused before anything is
// asked.
func TestTestingTheDirectory(t *testing.T) {
	server := company(t, []dirPerson{farah, ben}, []dirPerson{farah}, nil)
	s, gdb, c, p := withDirectory(t, server)
	v := p.Current().SignIn

	got, err := s.TestDirectory(t.Context(), v, " Farah ", farahPW, laptop)
	if err != nil || got.Person.Username != "farah" || got.Person.Role != models.RoleAdmin || got.LocalHasUsername {
		t.Fatalf("TestDirectory = %+v, %v", got, err)
	}
	if _, stopped := got.Trial.Stopped(); stopped {
		t.Fatalf("stopped: %+v", got.Trial)
	}
	var accounts int64
	gdb.Model(&models.Staff{}).Count(&accounts)
	if accounts != 0 || len(actions(t, gdb)) != 0 {
		t.Fatal("a test kept something")
	}

	addStaff(t, gdb, c, "farah", "Farah (local)", models.RoleAdmin, leePassword)
	if got, err := s.TestDirectory(t.Context(), v, "farah", farahPW, laptop); err != nil || !got.LocalHasUsername {
		t.Fatalf("TestDirectory = %+v, %v", got, err)
	}
	got, err = s.TestDirectory(t.Context(), v, "ben", "wrong", laptop)
	if step, stopped := got.Trial.Stopped(); err != nil || !stopped || step.Name != "password" {
		t.Fatalf("TestDirectory = %+v, %v", got, err)
	}
	if !s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
		t.Fatal("the wrong password was not counted")
	}

	broken := v
	broken.BaseDN = ""
	for name, call := range map[string]func() error{
		"no username": func() error { _, err := s.TestDirectory(t.Context(), v, " ", farahPW, laptop); return err },
		"no password": func() error { _, err := s.TestDirectory(t.Context(), v, "farah", "", laptop); return err },
		"settings that cannot work": func() error {
			_, err := s.TestDirectory(t.Context(), broken, "farah", farahPW, laptop)
			return err
		},
	} {
		if err := call(); codeOf(err) != apierr.CodeValidation {
			t.Errorf("%s: %v", name, err)
		}
	}
	for range failuresPerNetwork {
		s.countFrom(phone)
	}
	_, err = s.TestDirectory(t.Context(), v, "farah", farahPW, phone)
	wantCode(t, err, apierr.CodeRateLimited)

	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "staff"})
	if _, err := s.TestDirectory(t.Context(), v, "farah", farahPW, laptop); err == nil || codeOf(err) != "" {
		t.Fatalf("TestDirectory = %v", err)
	}
	if _, err := s.DirectoryMembers(t.Context()); err == nil {
		t.Fatal("DirectoryMembers read through a fault")
	}
}

// The directory's members are named by the group that gave each their
// role, but for those no group gives one now.
func TestTheDirectorysMembersByGroup(t *testing.T) {
	server := company(t, []dirPerson{farah, ben}, []dirPerson{farah}, []dirPerson{ben})
	s, _, _, p := withDirectory(t, server)
	signIn(t, s, "farah", farahPW, laptop)
	signIn(t, s, "ben", benPW, laptop)
	p.set(at(company(t, []dirPerson{farah, ben}, []dirPerson{farah}, nil)))
	_, err := s.SignIn(t.Context(), "ben", benPW, laptop)
	wantCode(t, err, apierr.CodeForbidden)

	members, err := s.DirectoryMembers(t.Context())
	if err != nil || len(members) != 1 || !slices.Equal(members[adminsDN], []string{"Farah Nasser"}) {
		t.Fatalf("DirectoryMembers = %v, %v", members, err)
	}
}

// Team and Roles say whether people join from the directory, and the
// groups that give each role, as Staff sign-in has them.
func TestJoiningFromTheDirectory(t *testing.T) {
	s, _, _, p := withDirectory(t, company(t, nil, nil, nil))
	want := []directory.Group{{Role: models.RoleAdmin, DN: adminsDN}, {Role: models.RoleBilling, DN: billingDN}}
	if got := s.Joining(); !got.On || !slices.Equal(got.Groups, want) {
		t.Fatalf("Joining = %+v", got)
	}
	p.set(func(in *settings.SignIn) { in.Directory = false })
	if got := s.Joining(); got.On || !slices.Equal(got.Groups, want) {
		t.Fatalf("Joining with the directory off = %+v", got)
	}
}
