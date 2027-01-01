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

package imports

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/testsupport"
)

// The sample's five people who had a login: four contacts, and Harbor &
// Pine's bookkeeper, who pays.
var sampleLogins = []string{
	"cus-harbor-pine office@harborpine.example", "cus-harbor-pine jamie.cole@bookkeeping.example",
	"cus-copperline ap@copperline.example", "cus-kestrel-law billing@kestrellaw.example",
	"cus-bluebird rosa@bluebirdbakery.example",
}

// invitedIn are whom toInvite invites of f, each as their customer's id
// and their address.
func invitedIn(f *importfile.File) []string {
	var out []string
	for _, at := range toInvite(f) {
		c := f.Customers[at.customer]
		email := c.Contact.Email
		if at.person > 0 {
			email = c.People[at.person-1].Email
		}
		out = append(out, c.ID+" "+email)
	}
	return out
}

// Who had a login is invited, contact and people alike, once each, for the
// first customer not archived that has them so; one who only gets copies,
// or whose customer is archived, is not.
func TestToInvite(t *testing.T) {
	login := func(name, email, role string) importfile.Person {
		return importfile.Person{Contact: importfile.Contact{Name: name, Email: email, HadLogin: true}, Role: role}
	}
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f *importfile.File)
		want   []string
	}{
		{"the sample's", func(*testing.T, *importfile.File) {}, sampleLogins},
		{"one who only gets copies", func(t *testing.T, f *importfile.File) {
			c := customerOf(t, f, "cus-harbor-pine")
			c.People[1].HadLogin = true
		}, sampleLogins},
		{"an archived customer's", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-highline").Contact.HadLogin = true
		}, sampleLogins},
		{"one of two customers' people", func(t *testing.T, f *importfile.File) {
			c := customerOf(t, f, "cus-summit-peak")
			c.People = append(c.People, login("Jamie Cole", "Jamie.Cole@Bookkeeping.example", models.MemberOwner))
		}, sampleLogins},
		{"one whose first customer is archived", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-highline").People = []importfile.Person{
				login("Pat Lee", "pat@lee.example", models.MemberOwner),
			}
			c := customerOf(t, f, "cus-mapleton")
			c.People = append(c.People, login("Pat Lee", "pat@lee.example", models.MemberQuotes))
		}, slices.Concat(sampleLogins, []string{"cus-mapleton pat@lee.example"})},
		{"one who had none", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-copperline").Contact.HadLogin = false
		}, slices.Delete(slices.Clone(sampleLogins), 2, 3)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := sample(t)
			tc.change(t, f)
			if got := invitedIn(f); !slices.Equal(got, tc.want) {
				t.Errorf("invited %q, want %q", got, tc.want)
			}
		})
	}
}

// importedWith is data uploaded, dry run as choices say, and imported: the
// import as it is kept once its run has ended, however it ended.
func (l *lab) importedWith(t *testing.T, data []byte, choices Choices) models.Import {
	t.Helper()
	imp := l.counted(t, data)
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, choices); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	ready := l.want(t, imp.ID, models.ImportReady)
	if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	return l.row(t, imp.ID)
}

// invitations are the invitations l holds, each as its customer's name and
// the address it went to, with the email queued for it and the entries on
// Activity: none at all, or one of each for each invitation.
func (l *lab) invitations(t *testing.T) []string {
	t.Helper()
	var links []models.SignInLink
	if err := l.db.Order("id").Find(&links).Error; err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, link := range links {
		var c models.Customer
		if err := l.db.Take(&c, link.CustomerID).Error; err != nil {
			t.Fatal(err)
		}
		if link.Purpose != models.SignInInvited {
			t.Errorf("a sign-in link to %s is %s", link.Email, link.Purpose)
		}
		out = append(out, c.Name+" "+link.Email)
	}
	var emails []models.Email
	if err := l.db.Order("id").Find(&emails).Error; err != nil {
		t.Fatal(err)
	}
	var entries []models.Activity
	if err := l.db.Where("action = ?", portal.ActionInvited).Order("id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	var places int64
	if err := l.db.Model(&models.Membership{}).Where("invited_at IS NOT NULL").Count(&places).Error; err != nil {
		t.Fatal(err)
	}
	if len(emails) != len(out) || len(entries) != len(out) || int(places) != len(out) {
		t.Errorf("%d invitations with %d emails, %d entries on Activity and %d places invited", len(out), len(emails),
			len(entries), places)
	}
	for i, e := range emails {
		if e.Template != "portal_invite" || i < len(links) && e.ToAddress != links[i].Email {
			t.Errorf("email %d is %s to %s", i, e.Template, e.ToAddress)
		}
	}
	for _, a := range entries {
		if a.ActorName != "Alex Rivera" || !a.OccurredAt.Equal(testNow) {
			t.Errorf("the invitation is on Activity as %s's, at %s", a.ActorName, a.OccurredAt)
		}
	}
	return out
}

// The sample's people with a login, as the import invites them.
var sampleInvited = []string{
	"Harbor & Pine Dental office@harborpine.example", "Harbor & Pine Dental jamie.cole@bookkeeping.example",
	"Copperline Logistics ap@copperline.example", "Kestrel Law billing@kestrellaw.example",
	"Bluebird Bakery rosa@bluebirdbakery.example",
}

// The dry run counts the people it would invite, and sends nothing; the
// import invites them as it ends, each as staff invite one, and then can
// no longer be undone.
func TestInvitingThePeopleWhoHadALogin(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{Invite: true}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	ready := l.want(t, imp.ID, models.ImportReady)
	if x := warningIn(resultOf(t, ready), WarnInvitations); x == nil || x.Count != 5 {
		t.Errorf("the dry run counted %+v", x)
	}
	if got := l.invitations(t); len(got) != 0 {
		t.Errorf("the dry run invited %q", got)
	}

	if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	done := l.want(t, imp.ID, models.ImportImported)
	if r := resultOf(t, done); r.Invited != 5 || r.NotInvited != 0 {
		t.Errorf("came to %d invited and %d not", r.Invited, r.NotInvited)
	}
	if got := l.invitations(t); !slices.Equal(got, sampleInvited) {
		t.Errorf("invited %q, want %q", got, sampleInvited)
	}
	reason, err := l.svc.Refusal(context.Background(), &done)
	if err != nil || reason != invitedReason {
		t.Fatalf("refusal %q, %v", reason, err)
	}
	_, err = l.svc.Undo(context.Background(), l.alex, done.ID)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict ||
		e.Message != "Undo is no longer possible: the people who had a login have been invited to the portal." {
		t.Errorf("undo: %v", err)
	}
}

// warningIn is the warning r gave with code, or nil.
func warningIn(r Result, code string) *Warning {
	for _, x := range r.Warnings {
		if x.Code == code {
			return x
		}
	}
	return nil
}

// Without being asked to, the import invites nobody, and says nothing of
// them; and a file whose people had no login has nobody to invite.
func TestInvitingNobody(t *testing.T) {
	f := sample(t)
	for i := range f.Customers {
		f.Customers[i].Contact.HadLogin = false
		for j := range f.Customers[i].People {
			f.Customers[i].People[j].HadLogin = false
		}
	}
	for _, tc := range []struct {
		name    string
		data    []byte
		choices Choices
	}{
		{"not asked to", Sample(), Choices{}},
		{"nobody had a login", fileOf(t, f), Choices{Invite: true}},
		{"the customers left out", Sample(), Choices{Leave: []string{"customers"}, Invite: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			w := l.workOut(t, tc.data, tc.choices, nil)
			if x := warning(w, WarnInvitations); x != nil {
				t.Errorf("the dry run counted %+v", x)
			}
			if tc.choices.Leave != nil {
				return
			}
			imp := l.importedWith(t, tc.data, tc.choices)
			if r := resultOf(t, imp); imp.Status != models.ImportImported || r.Invited != 0 || r.NotInvited != 0 {
				t.Errorf("came to %s, %d invited and %d not", imp.Status, r.Invited, r.NotInvited)
			}
			if got := l.invitations(t); len(got) != 0 {
				t.Errorf("invited %q", got)
			}
			if reason, err := l.svc.Refusal(context.Background(), &imp); err != nil || reason != "" {
				t.Errorf("refusal %q, %v", reason, err)
			}
		})
	}
}

// failingInviter invites as the portal does until it has invited ok
// people, and then fails, as a database might.
type failingInviter struct {
	portal Inviter
	ok     int
	cancel func()
}

func (f *failingInviter) InvitePerson(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer,
	m *models.Member, now time.Time) error {
	if f.ok == 0 {
		if f.cancel != nil {
			f.cancel()
			return ctx.Err()
		}
		return errors.New("the invitation could not be written")
	}
	f.ok--
	return f.portal.InvitePerson(ctx, tx, by, c, m, now)
}

// Invitations that fail take back those that went before them and nothing
// else: the import stands without them, saying so, and can still be
// undone, as nobody was sent anything.
func TestInvitationsThatFail(t *testing.T) {
	for _, tc := range []struct {
		name  string
		uses  func(l *lab) Inviter
		fault *testsupport.Fault
	}{
		{"the third, as the portal says", func(l *lab) Inviter { return &failingInviter{portal: l.inviter, ok: 2} }, nil},
		{"with nothing to invite them with", func(*lab) Inviter { return nil }, nil},
		{"its sign-in link", func(l *lab) Inviter { return l.inviter },
			&testsupport.Fault{Op: testsupport.Create, Table: "sign_in_links", After: 3}},
		{"its email", func(l *lab) Inviter { return l.inviter },
			&testsupport.Fault{Op: testsupport.Create, Table: "emails", After: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			l.svc.uses.Inviter = tc.uses(l)
			var imp models.Import
			if tc.fault != nil {
				failingWhile(t, l.db, func() { imp = l.importedWith(t, Sample(), Choices{Invite: true}) }, *tc.fault)
			} else {
				imp = l.importedWith(t, Sample(), Choices{Invite: true})
			}
			if r := resultOf(t, imp); imp.Status != models.ImportImported || r.Invited != 0 || r.NotInvited != 5 {
				t.Fatalf("came to %s (%s), %d invited and %d not", imp.Status, imp.Problem, r.Invited, r.NotInvited)
			}
			if n := l.rows(t, "customers"); n != 8 {
				t.Errorf("%d customers stand", n)
			}
			if got := l.invitations(t); len(got) != 0 {
				t.Errorf("invited %q", got)
			}
			if reason, err := l.svc.Refusal(context.Background(), &imp); err != nil || reason != "" {
				t.Fatalf("refusal %q, %v", reason, err)
			}
			if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
				t.Fatal(err)
			}
			l.drain(context.Background())
			l.want(t, imp.ID, models.ImportUndone)
		})
	}
}

// An import whose invitations could not be taken back, or that the server
// stopped as they went, is not kept at all, as any other that fails.
func TestInvitationsThatStopTheImport(t *testing.T) {
	for _, tc := range []struct {
		name    string
		faults  []testsupport.Fault
		stopped bool
		problem string
	}{
		{"the savepoint", []testsupport.Fault{{Op: testsupport.Raw, SQL: "SAVEPOINT invitations"}}, false, string(failed)},
		{"the roll back", []testsupport.Fault{
			{Op: testsupport.Create, Table: "sign_in_links", After: 1},
			{Op: testsupport.Raw, SQL: "ROLLBACK TO SAVEPOINT invitations"},
		}, false, string(failed)},
		{"the server stopping", nil, true, string(stopped)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.counted(t, Sample())
			if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{Invite: true}); err != nil {
				t.Fatal(err)
			}
			l.drain(context.Background())
			ready := l.want(t, imp.ID, models.ImportReady)
			if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.stopped {
				l.svc.uses.Inviter = &failingInviter{portal: l.inviter, ok: 1, cancel: cancel}
			}
			failingWhile(t, l.db, func() { l.drain(ctx) }, tc.faults...)
			got := l.want(t, imp.ID, models.ImportFailed)
			if got.Problem != tc.problem {
				t.Errorf("problem %q, want %q", got.Problem, tc.problem)
			}
			if n := l.rows(t, "customers"); n != 0 {
				t.Errorf("%d customers written", n)
			}
			if inv := l.invitations(t); len(inv) != 0 {
				t.Errorf("invited %q", inv)
			}
		})
	}
}

// An import file imported at once, as the command does, invites as the
// page's does, its run saying how many it invited; its dry run counts them.
func TestADirectImportInvites(t *testing.T) {
	l := newLab(t)
	dry, err := l.svc.RunDirect(context.Background(), Direct{
		Name: "billcycle-import.zip", Data: Sample(), By: l.alex, DryRun: true, Choices: Choices{Invite: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if x := warningIn(dry.Result, WarnInvitations); x == nil || x.Count != 5 || dry.Result.Invited != 0 {
		t.Errorf("the dry run counted %+v and invited %d", x, dry.Result.Invited)
	}
	run, err := l.svc.RunDirect(context.Background(), Direct{
		Name: "billcycle-import.zip", Data: Sample(), By: l.alex, Choices: Choices{Invite: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.Result.Invited != 5 {
		t.Errorf("invited %d", run.Result.Invited)
	}
	if got := l.invitations(t); !slices.Equal(got, sampleInvited) {
		t.Errorf("invited %q", got)
	}
	imp := l.want(t, run.Import, models.ImportImported)
	if r := resultOf(t, imp); r.Invited != 5 || !strings.Contains(imp.Choices, `"invite":true`) {
		t.Errorf("kept %d invited, of choices %s", r.Invited, imp.Choices)
	}
}
