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
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// postbox keeps the emails it is given to queue, or refuses them with fail.
type postbox struct {
	mu   sync.Mutex
	sent []billmail.Message
	fail error
}

func (p *postbox) Queue(_ context.Context, _ *gorm.DB, m billmail.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail != nil {
		return p.fail
	}
	p.sent = append(p.sent, m)
	return nil
}

func (p *postbox) all() []billmail.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]billmail.Message(nil), p.sent...)
}

// last is the email queued last, and its link's token.
func (p *postbox) last(t *testing.T) (billmail.Message, string) {
	t.Helper()
	all := p.all()
	if len(all) == 0 {
		t.Fatal("nothing queued")
	}
	m := all[len(all)-1]
	link, _ := m.Params["link"].(string)
	_, token, ok := strings.Cut(link, "#")
	if !ok || token == "" {
		t.Fatalf("no token in %q", link)
	}
	return m, token
}

const resetPage = "https://billing.fjord.example/admin/reset"

func newResetService(gdb *gorm.DB, c *clock, box *postbox) *Service {
	return New(gdb, Options{Now: c.now, Mailer: box, ResetURL: resetPage, Wait: noWait}, testsupport.Logger())
}

func TestAResetLinkIsSent(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	if err := s.RequestReset(t.Context(), "  LChen ", laptop); err != nil {
		t.Fatal(err)
	}
	m, token := box.last(t)
	if m.Template != billmail.TemplatePasswordReset || m.To.Name != "Lee Chen" || m.To.Address != "lchen@harborpine.example" ||
		m.StaffID == nil || *m.StaffID != lee.ID || m.Expires == nil || !m.Expires.Equal(c.now().Add(resetLasts)) ||
		m.Params["name"] != "Lee Chen" || m.Params["username"] != "lchen" || m.Params["minutes"] != 15 ||
		m.Params["by"] != "" || m.Params["link"] != resetPage+"#"+token {
		t.Fatalf("queued %+v", m)
	}

	// The link's token is kept only as its hash.
	var rows []models.PasswordReset
	if err := gdb.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].StaffID != lee.ID || rows[0].TokenHash != utils.HashToken(token) || rows[0].SentBy != "" ||
		!rows[0].ExpiresAt.Equal(c.now().Add(resetLasts)) || rows[0].UsedAt != nil {
		t.Fatalf("kept %+v", rows)
	}

	// The Activity page says BillCycle sent it, and to where.
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	if d := details(t, last); last.Action != ActionResetSent || last.ActorKind != models.ActorSystem ||
		d["name"] != "Lee Chen" || d["to"] != "lchen@harborpine.example" {
		t.Fatalf("recorded %+v %v", last, d)
	}
}

// Asked for an account that cannot use one, nothing is sent, and the answer
// is the one a link sent gets.
func TestAResetLinkIsNotSentToEveryone(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, gdb *gorm.DB, a *models.Staff)
		ask     string
	}{
		{"a username nobody has", nil, "nobody"},
		{"a username longer than any", nil, strings.Repeat("l", maxUsername+1)},
		{"an account turned off", func(t *testing.T, gdb *gorm.DB, a *models.Staff) {
			if err := gdb.Model(a).Update("disabled", true).Error; err != nil {
				t.Fatal(err)
			}
		}, "lchen"},
		{"an account with no email address", func(t *testing.T, gdb *gorm.DB, a *models.Staff) {
			if err := gdb.Model(a).Update("email", "").Error; err != nil {
				t.Fatal(err)
			}
		}, "lchen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newResetService(gdb, c, box)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if tt.prepare != nil {
				tt.prepare(t, gdb, lee)
			}
			if err := s.RequestReset(t.Context(), tt.ask, laptop); err != nil {
				t.Fatalf("answered %v", err)
			}
			var n int64
			if err := gdb.Model(&models.PasswordReset{}).Count(&n).Error; err != nil || n != 0 || len(box.all()) != 0 {
				t.Fatalf("%d links made, %d emails queued (%v)", n, len(box.all()), err)
			}
		})
	}

	s := newResetService(openDB(t), newClock(), &postbox{})
	if err := s.RequestReset(t.Context(), "  ", laptop); codeOf(err) != apierr.CodeValidation || detail(err, "field") != "username" {
		t.Fatalf("no username: %v", err)
	}
}

// Asking for a reset link is answered as long after it was asked for whoever
// has the username, and whatever was done: the time an answer takes says no
// more than its words. A request given up is waited for no longer.
func TestAskingForAResetTakesAsLongForEverybody(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	off := addStaff(t, gdb, c, "sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	if err := gdb.Model(off).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, username string
		sent           int
	}{
		{"somebody", "lchen", 1},
		{"somebody turned off", "sam", 0},
		{"nobody", "guess", 0},
		{"a name nobody can have", strings.Repeat("a", maxUsername+1), 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			held, before := &waits{}, len(box.all())
			s.wait = held.wait
			came := time.Now()
			if err := s.RequestReset(t.Context(), tt.username, phone); err != nil {
				t.Fatal(err)
			}
			took := time.Since(came)
			if len(held.asked) != 1 || held.asked[0] > utils.AnswerAfter || held.asked[0]+took < utils.AnswerAfter {
				t.Fatalf("answered after %s and a wait of %s, want %s in all", took, held.asked, utils.AnswerAfter)
			}
			if sent := len(box.all()) - before; sent != tt.sent {
				t.Fatalf("%d sent, want %d", sent, tt.sent)
			}
			held.gone = context.Canceled
			if err := s.RequestReset(t.Context(), tt.username, phone); !errors.Is(err, context.Canceled) {
				t.Fatalf("given up = %v", err)
			}
		})
	}
}

// A few links an account, and a few more a network, in a quarter of an hour.
func TestAskingForResetLinksIsBounded(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)

	// Past the account's bound, the answer is the same, and nothing goes.
	for i := range resetsPerUsername + 1 {
		if err := s.RequestReset(t.Context(), "lchen", Client{IP: "192.0.2.1"}); err != nil {
			t.Fatalf("ask %d: %v", i+1, err)
		}
	}
	if got := len(box.all()); got != resetsPerUsername {
		t.Fatalf("%d links sent, want %d", got, resetsPerUsername)
	}

	// Past the network's, it is refused, whoever is asked for.
	for i := range resetsPerNetwork {
		if err := s.RequestReset(t.Context(), "someone", laptop); err != nil {
			t.Fatalf("ask %d: %v", i+1, err)
		}
	}
	if err := s.RequestReset(t.Context(), "anyone", laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("one too many: %v", err)
	}

	// A quarter of an hour on, both have room again.
	c.advance(resetWindow)
	if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil || len(box.all()) != resetsPerUsername+1 {
		t.Fatalf("later: %v, %d sent", err, len(box.all()))
	}
}

func TestChoosingAPasswordWithAResetLink(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	signIn(t, s, "lchen", leePassword, laptop)
	signIn(t, s, "lchen", leePassword, phone)
	ctx := t.Context()

	// Asked for twice, as somebody does who thinks the first did not come.
	if err := s.RequestReset(ctx, "lchen", laptop); err != nil {
		t.Fatal(err)
	}
	_, first := box.last(t)
	c.advance(time.Minute)
	if err := s.RequestReset(ctx, "lchen", laptop); err != nil {
		t.Fatal(err)
	}
	_, second := box.last(t)
	// Meanwhile, wrong passwords locked the account.
	until := c.now().Add(time.Hour)
	if err := gdb.Model(lee).Updates(map[string]any{"failed_sign_ins": 5, "locked_until": until}).Error; err != nil {
		t.Fatal(err)
	}

	// The page the link opens says whose password it is, and ticks off a
	// common password as it is typed.
	check, err := s.CheckReset(ctx, first, "", laptop)
	if err != nil {
		t.Fatal(err)
	}
	if check.Staff.Username != "lchen" || check.Staff.Name != "Lee Chen" || !check.ExpiresAt.Equal(c.now().Add(resetLasts-time.Minute)) ||
		check.Common {
		t.Fatalf("checked %+v", check)
	}
	if check, err := s.CheckReset(ctx, first, "qwertyuiop12", laptop); err != nil || !check.Common {
		t.Fatalf("a common password: %+v, %v", check, err)
	}

	// A password the rules refuse is said so; the link still works.
	if _, err := s.Reset(ctx, first, "harbor26", laptop); codeOf(err) != apierr.CodeValidation || detail(err, "field") != "password" {
		t.Fatalf("too short: %v", err)
	}

	got, err := s.Reset(ctx, first, "copper-meadow-81-kite", laptop)
	if err != nil {
		t.Fatal(err)
	}
	if got.Username != "lchen" || got.LockedUntil != nil || got.FailedSignIns != 0 {
		t.Fatalf("reset %+v", got)
	}
	// Signed out everywhere, unlocked, and the new password is the one that
	// works.
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	if _, err := s.SignIn(ctx, "lchen", leePassword, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("the old password: %v", err)
	}
	signIn(t, s, "lchen", "copper-meadow-81-kite", laptop)
	trail := actions(t, gdb)
	var done *models.Activity
	for i := range trail {
		if trail[i].Action == ActionPasswordReset {
			done = &trail[i]
		}
	}
	if done == nil || done.ActorName != "Lee Chen" || details(t, *done)["signed_out"] != float64(2) {
		t.Fatalf("recorded %+v", done)
	}

	// The link works once, and the other sent with it no more.
	for name, token := range map[string]string{"the link again": first, "the other link": second} {
		if _, err := s.CheckReset(ctx, token, "", laptop); codeOf(err) != apierr.CodeResetLinkExpired {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := s.Reset(ctx, token, "violet-canyon-35-reef", laptop); codeOf(err) != apierr.CodeResetLinkExpired {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// A reset link chooses a temporary password's replacement as well.
func TestAResetLinkReplacesATemporaryPassword(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	setTemporary(t, gdb, c, lee, "temporary-password-1")
	c.advance(time.Minute)
	if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	if _, err := s.Reset(t.Context(), token, "copper-meadow-81-kite", laptop); err != nil {
		t.Fatal(err)
	}
	if a := reload(t, gdb, lee.ID); a.MustChoosePassword() || a.TemporarySetAt != nil || a.PasswordHash == "" {
		t.Fatalf("after: %+v", a)
	}
	if in := signIn(t, s, "lchen", "copper-meadow-81-kite", laptop); in.Staff.MustChoosePassword() {
		t.Fatal("still asked for a first password")
	}
}

func TestAResetLinkStopsWorking(t *testing.T) {
	tests := []struct {
		name  string
		after func(t *testing.T, gdb *gorm.DB, c *clock, a *models.Staff)
		token string // "" for the link sent
	}{
		{"once its time is up", func(_ *testing.T, _ *gorm.DB, c *clock, _ *models.Staff) { c.advance(resetLasts) }, ""},
		{"once the account is turned off", func(t *testing.T, gdb *gorm.DB, _ *clock, a *models.Staff) {
			if err := gdb.Model(a).Update("disabled", true).Error; err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"once the password is changed another way", func(t *testing.T, gdb *gorm.DB, c *clock, a *models.Staff) {
			c.advance(time.Minute)
			if err := gdb.Model(a).Update("password_changed_at", c.now()).Error; err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"once an Admin sets a temporary password", func(t *testing.T, gdb *gorm.DB, c *clock, a *models.Staff) {
			c.advance(time.Minute)
			setTemporary(t, gdb, c, a, "temporary-password-1")
		}, ""},
		{"a link BillCycle never made", nil, utils.NewToken()},
		{"no link at all", nil, " "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newResetService(gdb, c, box)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
				t.Fatal(err)
			}
			_, token := box.last(t)
			if tt.token != "" {
				token = strings.TrimSpace(tt.token)
			}
			if tt.after != nil {
				tt.after(t, gdb, c, lee)
			}
			before := reload(t, gdb, lee.ID)
			if _, err := s.CheckReset(t.Context(), token, "", laptop); codeOf(err) != apierr.CodeResetLinkExpired {
				t.Fatalf("checked: %v", err)
			}
			if _, err := s.Reset(t.Context(), token, "copper-meadow-81-kite", laptop); codeOf(err) != apierr.CodeResetLinkExpired {
				t.Fatalf("used: %v", err)
			}
			if a := reload(t, gdb, lee.ID); a.PasswordHash != before.PasswordHash || a.TemporaryHash != before.TemporaryHash {
				t.Fatal("the password changed")
			}
		})
	}
}

// Made-up links count against the network they come from, as wrong
// passwords do, until even a real one waits.
func TestMadeUpResetLinksAreCounted(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	if err := s.RequestReset(t.Context(), "lchen", phone); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	for range failuresPerNetwork {
		if _, err := s.CheckReset(t.Context(), utils.NewToken(), "", laptop); codeOf(err) != apierr.CodeResetLinkExpired {
			t.Fatal(err)
		}
	}
	if _, err := s.CheckReset(t.Context(), token, "", laptop); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("from the network guessing: %v", err)
	}
	if _, err := s.CheckReset(t.Context(), token, "", phone); err != nil {
		t.Fatalf("from another: %v", err)
	}
}

func TestAnAdminSendsAResetLink(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := &signIn(t, s, "sortiz", samPassword, laptop).Principal
	signIn(t, s, "lchen", leePassword, phone)
	ctx := t.Context()

	got, err := s.SendReset(ctx, sam, lee.ID)
	if err != nil {
		t.Fatal(err)
	}
	m, token := box.last(t)
	if got.ID != lee.ID || m.Params["by"] != "Sam Ortiz" || m.To.Address != "lchen@harborpine.example" {
		t.Fatalf("sent %+v as %+v", got, m)
	}
	// Nobody is signed out until the link is used.
	if n := len(sessionsOf(t, gdb, lee.ID)); n != 1 {
		t.Fatalf("%d sessions", n)
	}
	trail := actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionResetSent || last.ActorName != "Sam Ortiz" {
		t.Fatalf("recorded %+v", last)
	}
	if _, err := s.Reset(ctx, token, "copper-meadow-81-kite", phone); err != nil {
		t.Fatal(err)
	}
	trail = actions(t, gdb)
	if last := trail[len(trail)-1]; last.Action != ActionPasswordReset || details(t, last)["sent_by"] != "Sam Ortiz" {
		t.Fatalf("recorded %+v", last)
	}

	kim := addStaff(t, gdb, c, "kim", "Kim Novak", models.RoleViewer, leePassword)
	if err := gdb.Model(kim).Update("email", "").Error; err != nil {
		t.Fatal(err)
	}
	pat := addStaff(t, gdb, c, "pat", "Pat Lee", models.RoleStaff, leePassword)
	if err := gdb.Model(pat).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		id   uint64
		code apierr.Code
	}{
		{"to themselves", sam.Staff.ID, apierr.CodeForbidden},
		{"to nobody", 999, apierr.CodeNotFound},
		{"with no email address", kim.ID, apierr.CodeConflict},
		{"to an account turned off", pat.ID, apierr.CodeConflict},
	} {
		if _, err := s.SendReset(ctx, sam, tt.id); codeOf(err) != tt.code {
			t.Fatalf("%s: %v", tt.name, err)
		}
	}
}

// Links that ran out go with the sessions that ended.
func TestResetLinksThatRanOutAreDeleted(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
		t.Fatal(err)
	}
	c.advance(resetLasts - time.Second)
	if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
		t.Fatal(err)
	}
	c.advance(time.Second)
	if err := s.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left []models.PasswordReset
	if err := gdb.Find(&left).Error; err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || !left[0].ExpiresAt.After(c.now()) {
		t.Fatalf("left %+v", left)
	}
}

// A reset link that cannot be sent, at whichever step, is not made: there is
// never a link without its email, nor an email whose link does not work.
func TestAResetLinkThatCannotBeSent(t *testing.T) {
	full := errors.New("the outbox is full")
	steps := []struct {
		name, said string
		// fault is the statement that fails, if one does.
		fault *testsupport.Fault
		// noMailer leaves the service nothing to send email with, and full
		// makes the outbox refuse it.
		noMailer, full bool
		// queued is whether the email is queued before the step that fails.
		// The postbox, unlike the outbox, keeps what it is given whatever
		// becomes of the transaction, so it is expected empty only after a
		// step that comes first.
		queued bool
	}{
		{name: "with nothing to send it with", said: "the service has no mailer", noMailer: true},
		{name: "reading the account", said: "read the account", fault: &testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{name: "making the link", said: "make a reset link", fault: &testsupport.Fault{Op: testsupport.Create, Table: "password_resets"}},
		{name: "queueing the email", said: full.Error(), full: true},
		{name: "recording it", said: "record " + ActionResetSent, fault: &testsupport.Fault{Op: testsupport.Create, Table: "activity"}, queued: true},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newResetService(gdb, c, box)
			if tt.noMailer {
				s = newService(gdb, c)
			}
			if tt.full {
				box.fail = full
			}
			addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			sam := &signIn(t, s, "sortiz", samPassword, laptop).Principal
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			send := func() error { _, err := s.SendReset(t.Context(), sam, lee.ID); return err }
			var err error
			if tt.fault != nil {
				err = whileFailing(t, gdb, *tt.fault, send)
			} else {
				err = send()
			}
			if err == nil || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SendReset = %v, want a fault: %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
			if n := len(box.all()); !tt.queued && n != 0 {
				t.Fatalf("%d emails queued", n)
			}
		})
	}
}

// Asked for while the accounts cannot be read, a reset link is a fault,
// whoever is asked for, so the answer says nothing of who has an account.
func TestAskingForAResetLinkWhenTheAccountsCannotBeRead(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	before := footprint(t, gdb, lee.ID)
	for _, username := range []string{"lchen", "nobody"} {
		err := whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "staff"}, func() error {
			return s.RequestReset(t.Context(), username, laptop)
		})
		if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" {
			t.Fatalf("RequestReset(%q) = %v, want the failure", username, err)
		}
	}
	unchanged(t, gdb, lee.ID, before)
	if n := len(box.all()); n != 0 {
		t.Fatalf("%d emails queued", n)
	}
}

// A link that cannot be read is a fault, not a link that no longer works:
// the page must not tell its owner to ask for another, and the network it
// came from is not counted as guessing.
func TestCheckingAResetLinkThatCannotBeRead(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		{"reading the link", "read the reset link", testsupport.Fault{Op: testsupport.Query, Table: "password_resets"}},
		{"reading its account", "read the account of a reset link", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newResetService(gdb, c, box)
			addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if err := s.RequestReset(t.Context(), "lchen", phone); err != nil {
				t.Fatal(err)
			}
			_, token := box.last(t)
			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.CheckReset(t.Context(), token, "", laptop)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("CheckReset = %v, want the failure to %s", err, tt.said)
			}
			if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
				t.Fatal("the network was counted as guessing")
			}
			if _, err := s.CheckReset(t.Context(), token, "", laptop); err != nil {
				t.Fatalf("the link afterwards: %v", err)
			}
		})
	}
}

// A reset that fails part way, at whichever step, leaves the account as it
// was and the link unused: it still works, for another try.
func TestAResetThatFailsPartWay(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		// The link and its account are read once to be checked, and again,
		// locked, to be used.
		{"reading the link to use it", "read the reset link", testsupport.Fault{Op: testsupport.Query, Table: "password_resets", After: 1}},
		{"reading the account to change it", "read the account of a reset link", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
		{"saving the password", "save the password", testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{"spending the links", "spend the reset links", testsupport.Fault{Op: testsupport.Update, Table: "password_resets"}},
		{"finding the sessions", "read the sessions", testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
		{"ending them", "end the sessions", testsupport.Fault{Op: testsupport.Delete, Table: "staff_sessions"}},
		{"recording it", "record " + ActionPasswordReset, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newResetService(gdb, c, box)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			signIn(t, s, "lchen", leePassword, phone)
			if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
				t.Fatal(err)
			}
			_, token := box.last(t)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.Reset(t.Context(), token, "copper-meadow-81-kite", laptop)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("Reset = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
			if _, err := s.CheckReset(t.Context(), token, "", laptop); err != nil {
				t.Fatalf("the link afterwards: %v", err)
			}
		})
	}
}

// A reset given up once the link has been checked, while the new password
// waits its turn to be hashed, changes nothing, and the link still works.
func TestAResetGivenUpPartWay(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newResetService(gdb, c, box)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	if err := s.RequestReset(t.Context(), "lchen", laptop); err != nil {
		t.Fatal(err)
	}
	_, token := box.last(t)
	c.advance(time.Minute)
	before := footprint(t, gdb, lee.ID)

	ctx := givenUpAfterReading(t, gdb, "staff", 1)
	allTurnsTaken(s)
	if _, err := s.Reset(ctx, token, "copper-meadow-81-kite", laptop); !errors.Is(err, context.Canceled) || codeOf(err) != "" {
		t.Fatalf("Reset = %v, want it given up", err)
	}
	unchanged(t, gdb, lee.ID, before)
	if _, err := s.CheckReset(t.Context(), token, "", laptop); err != nil {
		t.Fatalf("the link afterwards: %v", err)
	}
}
