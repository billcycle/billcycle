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
	"context"
	"crypto/rand"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// The Roles page, line by line: which roles each permission is given to.
// Changing a line here is changing what somebody may do.
func TestTheRolesPage(t *testing.T) {
	const a, b, s, v = models.RoleAdmin, models.RoleBilling, models.RoleStaff, models.RoleViewer
	want := map[Permission][]string{
		SeeCustomers: {a, b, s, v}, EditCustomers: {a, b, s}, GiveSignIns: {a, b}, ViewAsCustomer: {a, b, s},
		WriteDocuments: {a, b, s}, SendQuotes: {a, b, s}, SendInvoices: {a, b}, VoidInvoices: {a, b},
		RecordPayments: {a, b}, ChargeSaved: {a, b}, TurnOnAutopay: {a, b}, Refund: {a, b},
		LogTime: {a, b, s}, EditOthersTime: {a, b}, ManageProjects: {a, b, s}, InvoiceTime: {a, b}, EditProducts: {a, b},
		SeeRecords: {a, b, v}, Resend: {a, b},
		SeeSettings: {a, b, v}, BillingSettings: {a, b}, PaymentSettings: {a, b},
		ProviderSettings: {a}, TeamSettings: {a}, ResetPasswords: {a}, MakeAdmins: {a}, ServerSettings: {a},
	}
	all := allPermissions()
	if len(all) != len(want) {
		t.Fatalf("%d permissions on the page, %d in this test", len(all), len(want))
	}
	names := regexp.MustCompile(`^[a-z]+\.[a-z_]+$`)
	for _, perm := range all {
		if !names.MatchString(string(perm)) {
			t.Errorf("%q is not a permission's name", perm)
		}
		var got []string
		for _, role := range Roles {
			if slices.Contains(RolePermissions(role), perm) {
				got = append(got, role)
			}
		}
		if !slices.Equal(got, want[perm]) {
			t.Errorf("%s is given to %v, want %v", perm, got, want[perm])
		}
	}
	if len(slices.Compact(slices.Sorted(slices.Values(all)))) != len(all) {
		t.Error("a permission is on the page twice")
	}
	for role, perms := range grants {
		if !IsRole(role) {
			t.Errorf("%q is given permissions but is not a role", role)
		}
		for _, perm := range perms {
			if !slices.Contains(all, perm) {
				t.Errorf("%s gives %s, which is on no line of the page", role, perm)
			}
		}
	}
}

func TestCan(t *testing.T) {
	billing := &Principal{Staff: models.Staff{Role: models.RoleBilling}}
	if !billing.Can(SendInvoices) || billing.Can(TeamSettings) || len(billing.Permissions()) != len(grants[models.RoleBilling]) {
		t.Fatalf("Billing: %v", billing.Permissions())
	}
	off := &Principal{Staff: models.Staff{Role: models.RoleAdmin, Disabled: true}}
	if off.Can(SeeCustomers) || off.Permissions() != nil {
		t.Fatal("an account turned off may do something")
	}
	if (&Principal{Staff: models.Staff{Role: "owner"}}).Can(SeeCustomers) {
		t.Fatal("a role nobody has may do something")
	}
}

// signedIn signs somebody in and returns them as a principal.
func signedIn(t *testing.T, s *Service, username, plain string) *Principal {
	t.Helper()
	return &signIn(t, s, username, plain, laptop).Principal
}

func TestAddAPerson(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := signedIn(t, s, "sortiz", samPassword)

	got, err := s.Add(t.Context(), sam, NewMember{Name: " Lee Chen ", Username: "LChen", Email: "lee@harborpine.example", Role: models.RoleBilling})
	if err != nil {
		t.Fatal(err)
	}
	if got.Staff.Username != "lchen" || got.Staff.Name != "Lee Chen" || got.Staff.Role != models.RoleBilling ||
		!regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9]{2}-[a-z]+$`).MatchString(got.Temporary) {
		t.Fatalf("Add = %+v", got)
	}
	a := reload(t, gdb, got.Staff.ID)
	if a.PasswordHash != "" || a.TemporaryHash == "" || strings.Contains(a.TemporaryHash, got.Temporary) ||
		a.TemporarySetBy != "Sam Ortiz" || a.TemporaryExpiresAt == nil || !a.TemporaryExpiresAt.Equal(c.now().Add(TemporaryLifetime)) {
		t.Fatalf("row %+v", a)
	}
	trail := actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionAdded || last.ActorName != "Sam Ortiz" || details(t, last)["username"] != "lchen" {
		t.Fatalf("trail ends %+v", last)
	}
	// The temporary password signs them in, to choose their own.
	if in := signIn(t, s, "lchen", got.Temporary, phone); !in.Staff.MustChoosePassword() {
		t.Fatal("the new person need not choose a password")
	}
}

func TestPeopleThatCannotBeAdded(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	billing := &Principal{Staff: models.Staff{ID: 99, Name: "Pat Moss", Role: models.RoleBilling}}

	good := NewMember{Name: "Lee Chen", Username: "lchen", Email: "lee@harborpine.example", Role: models.RoleStaff}
	tests := []struct {
		name  string
		by    *Principal
		edit  func(m *NewMember)
		code  apierr.Code
		field string
	}{
		{"no name", sam, func(m *NewMember) { m.Name = "" }, apierr.CodeValidation, "name"},
		{"a username with a space", sam, func(m *NewMember) { m.Username = "lee chen" }, apierr.CodeValidation, "username"},
		{"a username starting with a dot", sam, func(m *NewMember) { m.Username = ".lchen" }, apierr.CodeValidation, "username"},
		{"a username too long", sam, func(m *NewMember) { m.Username = strings.Repeat("l", 65) }, apierr.CodeValidation, "username"},
		{"no email", sam, func(m *NewMember) { m.Email = "" }, apierr.CodeValidation, "email"},
		{"no such role", sam, func(m *NewMember) { m.Role = "owner" }, apierr.CodeValidation, "role"},
		{"a username somebody has", sam, func(m *NewMember) { m.Username = "SOrtiz" }, apierr.CodeConflict, "username"},
		{"an Admin, by somebody who is not one", billing, func(m *NewMember) { m.Role = models.RoleAdmin }, apierr.CodeForbidden, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := good
			tt.edit(&m)
			_, err := s.Add(t.Context(), tt.by, m)
			if codeOf(err) != tt.code || (tt.field != "" && detail(err, "field") != tt.field) {
				t.Fatalf("Add = %v, want %s on %q", err, tt.code, tt.field)
			}
		})
	}
	if team, _ := s.Team(t.Context()); len(team) != 1 {
		t.Fatalf("the team is %d people", len(team))
	}
}

func TestSetRole(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleStaff, leePassword)
	sam := signedIn(t, s, "sortiz", samPassword)

	got, err := s.SetRole(t.Context(), sam, lee.ID, models.RoleBilling)
	if err != nil || got.Role != models.RoleBilling || reload(t, gdb, lee.ID).Role != models.RoleBilling {
		t.Fatalf("SetRole = %+v, %v", got, err)
	}
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	if d := details(t, last); last.Action != ActionRoleChanged || d["before"] != models.RoleStaff || d["after"] != models.RoleBilling || d["name"] != "Lee Chen" {
		t.Fatalf("trail ends %+v", last)
	}
	// The same role again changes nothing, and records nothing.
	if _, err := s.SetRole(t.Context(), sam, lee.ID, models.RoleBilling); err != nil {
		t.Fatal(err)
	}
	if again := actions(t, gdb); len(again) != len(trail) {
		t.Fatalf("%d entries, want %d", len(again), len(trail))
	}

	if _, err := s.SetRole(t.Context(), sam, sam.Staff.ID, models.RoleViewer); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("one's own role = %v", err)
	}
	if _, err := s.SetRole(t.Context(), sam, lee.ID, "owner"); codeOf(err) != apierr.CodeValidation {
		t.Fatalf("no such role = %v", err)
	}
	if _, err := s.SetRole(t.Context(), sam, 9999, models.RoleViewer); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("nobody = %v", err)
	}
	billing := &Principal{Staff: models.Staff{ID: lee.ID + 100, Name: "Pat Moss", Role: models.RoleBilling}}
	if _, err := s.SetRole(t.Context(), billing, lee.ID, models.RoleAdmin); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("an Admin made by somebody who is not one = %v", err)
	}
}

// The last Admin stays an Admin, and stays on; another Admin can be changed
// while there are two.
func TestTheLastAdminStays(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	alex := addStaff(t, gdb, c, "arivera", "Alex Rivera", models.RoleAdmin, leePassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	// Sam is the last Admin once Alex is not; Sam cannot change themselves,
	// so Alex, still an Admin in this test's hands, tries.
	alexIn := signedIn(t, s, "arivera", leePassword)

	if _, err := s.SetRole(t.Context(), sam, alex.ID, models.RoleBilling); err != nil {
		t.Fatalf("one of two Admins = %v", err)
	}
	if _, err := s.SetRole(t.Context(), alexIn, sam.Staff.ID, models.RoleBilling); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("the last Admin's role = %v", err)
	}
	if _, err := s.TurnOff(t.Context(), alexIn, sam.Staff.ID); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("turning the last Admin off = %v", err)
	}
	// An Admin who is turned off does not count as one who can sign in.
	if _, err := s.SetRole(t.Context(), sam, alex.ID, models.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TurnOff(t.Context(), sam, alex.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRole(t.Context(), alexIn, sam.Staff.ID, models.RoleViewer); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("the last Admin on, beside one turned off = %v", err)
	}
	if _, err := s.SetRole(t.Context(), sam, alex.ID, models.RoleViewer); err != nil {
		t.Fatalf("an Admin turned off = %v", err)
	}
}

// Two Admins taking each other's role at once: one of them must stay.
func TestTwoAdminsAtOnce(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	addStaff(t, gdb, c, "arivera", "Alex Rivera", models.RoleAdmin, leePassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	alex := signedIn(t, s, "arivera", leePassword)

	errs := make([]error, 2)
	var both sync.WaitGroup
	both.Go(func() { _, errs[0] = s.SetRole(t.Context(), sam, alex.Staff.ID, models.RoleViewer) })
	both.Go(func() { _, errs[1] = s.SetRole(t.Context(), alex, sam.Staff.ID, models.RoleViewer) })
	both.Wait()
	var admins int64
	if err := gdb.Model(&models.Staff{}).Where("role = ?", models.RoleAdmin).Count(&admins).Error; err != nil {
		t.Fatal(err)
	}
	if admins != 1 || (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("%d Admins left, errors %v", admins, errs)
	}
}

func TestSetATemporaryPassword(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	signIn(t, s, "lchen", leePassword, laptop)
	signIn(t, s, "lchen", leePassword, phone)
	// Locked, too: the temporary password lets them in all the same.
	for range failuresToLock {
		_, _ = s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", phone)
	}

	got, err := s.SetTemporaryPassword(t.Context(), sam, lee.ID)
	if err != nil || got.SignedOut != 2 || got.Temporary == "" {
		t.Fatalf("SetTemporaryPassword = %+v, %v", got, err)
	}
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("the password it replaced = %v", err)
	}
	if in := signIn(t, s, "lchen", got.Temporary, laptop); !in.Staff.MustChoosePassword() || in.Staff.TemporarySetBy != "Sam Ortiz" {
		t.Fatalf("signed in as %+v", in.Staff)
	}
	trail := actions(t, gdb)
	found := false
	for _, e := range trail {
		if e.Action == ActionTemporarySet && details(t, e)["signed_out"] == float64(2) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no entry for the temporary password in %+v", trail)
	}
	if _, err := s.SetTemporaryPassword(t.Context(), sam, sam.Staff.ID); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("one's own = %v", err)
	}
}

func TestUnlock(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	for range failuresToLock {
		_, _ = s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", phone)
	}
	before := len(actions(t, gdb))
	if _, err := s.Unlock(t.Context(), sam, lee.ID); err != nil {
		t.Fatal(err)
	}
	signIn(t, s, "lchen", leePassword, laptop)
	trail := actions(t, gdb)
	if len(trail) != before+2 || trail[before].Action != ActionUnlocked {
		t.Fatalf("trail %+v", trail[before:])
	}
	// Not locked, nothing to lift, and nothing recorded.
	if _, err := s.Unlock(t.Context(), sam, lee.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(actions(t, gdb)); n != len(trail) {
		t.Fatalf("%d entries, want %d", n, len(trail))
	}
}

func TestTurnOffAndOn(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	leeIn := signIn(t, s, "lchen", leePassword, laptop)

	got, err := s.TurnOff(t.Context(), sam, lee.ID)
	if err != nil || !got.Disabled || !reload(t, gdb, lee.ID).Disabled {
		t.Fatalf("TurnOff = %+v, %v", got, err)
	}
	if _, err := s.Authenticate(t.Context(), leeIn.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("their session = %v", err)
	}
	if _, err := s.SignIn(t.Context(), "lchen", leePassword, laptop); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("signing in = %v", err)
	}
	if _, err := s.TurnOff(t.Context(), sam, sam.Staff.ID); codeOf(err) != apierr.CodeForbidden {
		t.Fatalf("turning oneself off = %v", err)
	}
	c.advance(time.Minute)
	got, err = s.TurnOn(t.Context(), sam, lee.ID)
	if err != nil || got.Disabled || !got.UpdatedAt.Equal(c.now()) {
		t.Fatalf("TurnOn = %+v, %v", got, err)
	}
	signIn(t, s, "lchen", leePassword, laptop)
	var kinds []string
	for _, e := range actions(t, gdb) {
		if e.Action == ActionTurnedOff || e.Action == ActionTurnedOn {
			kinds = append(kinds, e.Action)
		}
	}
	if !slices.Equal(kinds, []string{ActionTurnedOff, ActionTurnedOn}) {
		t.Fatalf("trail %v", kinds)
	}
}

// The team is listed by role, Admins first, and by name within each role.
func TestTheTeam(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "vkaur", "Vik Kaur", models.RoleViewer, leePassword)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	addStaff(t, gdb, c, "arivera", "Alex Rivera", models.RoleBilling, leePassword)
	addStaff(t, gdb, c, "blin", "Bea Lin", models.RoleAdmin, leePassword)
	team, err := s.Team(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range team {
		names = append(names, m.Name)
	}
	if want := []string{"Bea Lin", "Sam Ortiz", "Alex Rivera", "Vik Kaur"}; !slices.Equal(names, want) {
		t.Fatalf("Team = %v, want %v", names, want)
	}
}

// newcomer is somebody an Admin adds in these tests.
var newcomer = NewMember{Name: "Lee Chen", Username: "lchen", Email: "lee@harborpine.example", Role: models.RoleBilling}

// teamUnchanged fails the test unless the team is still only Sam Ortiz, and
// the trail is as long as it was.
func teamUnchanged(t *testing.T, s *Service, gdb *gorm.DB, trail int) {
	t.Helper()
	team, err := s.Team(t.Context())
	if err != nil || len(team) != 1 || team[0].Username != "sortiz" {
		t.Fatalf("the team is %+v (%v), want Sam Ortiz alone", team, err)
	}
	if n := len(actions(t, gdb)); n != trail {
		t.Fatalf("%d entries on the trail, want %d", n, trail)
	}
}

// Adding somebody that fails, at whichever step, adds nobody and records
// nothing.
func TestAddingSomebodyThatFails(t *testing.T) {
	steps := []struct {
		name, said string
		// fault is the statement that fails; with none, the request is given
		// up while the temporary password waits its turn to be hashed.
		fault *testsupport.Fault
	}{
		{name: "waiting to hash the temporary password", said: context.Canceled.Error()},
		{name: "looking for the username", said: "look for the username", fault: &testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{name: "adding the account", said: "add the account", fault: &testsupport.Fault{Op: testsupport.Create, Table: "staff"}},
		{name: "recording it", said: "record " + ActionAdded, fault: &testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			sam := signedIn(t, s, "sortiz", samPassword)
			trail := len(actions(t, gdb))

			var err error
			if tt.fault == nil {
				err = givenUpAfterHashing(t, s, 0, func(ctx context.Context) error {
					_, err := s.Add(ctx, sam, newcomer)
					return err
				})
			} else {
				err = whileFailing(t, gdb, *tt.fault, func() error {
					_, err := s.Add(t.Context(), sam, newcomer)
					return err
				})
			}
			if err == nil || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("Add = %v, want a fault: %s", err, tt.said)
			}
			teamUnchanged(t, s, gdb, trail)
		})
	}
}

// Two adds of one username at once both find it free, and the index refuses
// whichever writes second, with the answer a username found taken gets.
func TestAUsernameTakenAtTheSameMoment(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	// The other add writes the username once this one has looked for it and
	// found it free. On SQLite one transaction writes at a time, so nothing
	// can come between this one's look and its write from outside it: the
	// other's row is written in this one's transaction, and the refusal rolls
	// it back with the rest.
	onRead(t, gdb, "staff", 1, true, func(tx *gorm.DB) {
		now := c.now()
		other := models.Staff{Username: "lchen", Name: "Lee Chen", Email: "lee@harborpine.example", Role: models.RoleStaff,
			CreatedAt: now, UpdatedAt: now}
		if err := tx.Session(&gorm.Session{NewDB: true}).Create(&other).Error; err != nil {
			t.Errorf("the other add: %v", err)
		}
	})
	if _, err := s.Add(t.Context(), sam, newcomer); codeOf(err) != apierr.CodeConflict || detail(err, "field") != "username" {
		t.Fatalf("Add = %v, want the username taken", err)
	}
}

// errNoRandomness is the machine's randomness failing.
var errNoRandomness = errors.New("no randomness")

// brokenRandomness stands in for crypto/rand's Reader. It fails the first
// read and passes the rest to the reader it stands in for, so that only the
// read meant to fail does.
type brokenRandomness struct {
	rest   io.Reader
	failed atomic.Bool
}

func (b *brokenRandomness) Read(p []byte) (int, error) {
	if b.failed.CompareAndSwap(false, true) {
		return 0, errNoRandomness
	}
	return b.rest.Read(p)
}

// Without randomness there is no temporary password, and nobody is added
// with less of one.
func TestAddingSomebodyWithoutRandomness(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := signedIn(t, s, "sortiz", samPassword)
	trail := len(actions(t, gdb))
	// Swapped as testing/cryptotest swaps it, for the one call.
	saved := rand.Reader
	rand.Reader = &brokenRandomness{rest: saved}
	_, err := s.Add(t.Context(), sam, newcomer)
	rand.Reader = saved
	if !errors.Is(err, errNoRandomness) || codeOf(err) != "" {
		t.Fatalf("Add = %v, want the randomness failing", err)
	}
	teamUnchanged(t, s, gdb, trail)
}

// A temporary password that cannot be set, at whichever step, leaves the
// account as it was: its own password still works, and it is signed in
// where it was.
func TestATemporaryPasswordThatCannotBeSet(t *testing.T) {
	steps := []struct {
		name, said string
		// fault is the statement that fails; with none, the request is given
		// up while the temporary password waits its turn to be hashed.
		fault *testsupport.Fault
	}{
		{name: "waiting to hash it", said: context.Canceled.Error()},
		{name: "ending the sessions", said: "read the sessions", fault: &testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
		{name: "saving the account", said: "save the account", fault: &testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{name: "recording it", said: "record " + ActionTemporarySet, fault: &testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			sam := signedIn(t, s, "sortiz", samPassword)
			signIn(t, s, "lchen", leePassword, phone)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			var err error
			if tt.fault == nil {
				err = givenUpAfterHashing(t, s, 0, func(ctx context.Context) error {
					_, err := s.SetTemporaryPassword(ctx, sam, lee.ID)
					return err
				})
			} else {
				err = whileFailing(t, gdb, *tt.fault, func() error {
					_, err := s.SetTemporaryPassword(t.Context(), sam, lee.ID)
					return err
				})
			}
			if err == nil || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SetTemporaryPassword = %v, want a fault: %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
			signIn(t, s, "lchen", leePassword, laptop)
		})
	}
}

// Turning somebody off that fails, at whichever step, leaves them on and
// signed in where they were.
func TestTurningOffThatFails(t *testing.T) {
	steps := []struct {
		name, said, role string
		fault            testsupport.Fault
	}{
		// An Admin is turned off only while another stays on, which the
		// Admins are read for once the account itself has been.
		{"reading the Admins", "read the Admins", models.RoleAdmin, testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
		{"ending the sessions", "read the sessions", models.RoleBilling, testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", tt.role, leePassword)
			sam := signedIn(t, s, "sortiz", samPassword)
			signIn(t, s, "lchen", leePassword, phone)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.TurnOff(t.Context(), sam, lee.ID)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("TurnOff = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// Turning somebody on who is on, or off who is off, changes nothing and
// records nothing.
func TestTurningOnOrOffAgain(t *testing.T) {
	tests := []struct {
		name string
		off  bool
		turn func(s *Service, ctx context.Context, p *Principal, id uint64) (*models.Staff, error)
	}{
		{"on, when on", false, (*Service).TurnOn},
		{"off, when off", true, (*Service).TurnOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if err := gdb.Model(lee).Update("disabled", tt.off).Error; err != nil {
				t.Fatal(err)
			}
			sam := signedIn(t, s, "sortiz", samPassword)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)
			if got, err := tt.turn(s, t.Context(), sam, lee.ID); err != nil || got.ID != lee.ID || got.Disabled != tt.off {
				t.Fatalf("turned %s: %+v, %v", tt.name, got, err)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}
