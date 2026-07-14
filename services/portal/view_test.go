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

package portal

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// staffBrowser is the browser staff view the portal from.
var staffBrowser = Client{IP: "192.0.2.10", UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Firefox/134.0"}

// addViewer adds Alex Rivera to the team, who views customers' portals, and
// returns who the trail says Alex is.
func addViewer(t *testing.T, gdb *gorm.DB, c *clock) (models.Staff, audit.Actor) {
	t.Helper()
	alex := models.Staff{
		Username: "alex", Name: "Alex Rivera", Email: "alex@fjord.example", Role: models.RoleAdmin,
		CreatedAt: c.now(), UpdatedAt: c.now(),
	}
	if err := gdb.Create(&alex).Error; err != nil {
		t.Fatal(err)
	}
	return alex, audit.Staff(alex.ID, alex.Name)
}

// Staff see the portal as the contact does through a session of its own:
// marked with who is looking, ending an hour after it starts however it is
// used, never a visit of the contact's, and on the customer's Activity as
// Alex's.
func TestViewingAsTheContact(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	alex, by := addViewer(t, gdb, c)
	own := askAndSignIn(t, s, box, "office@harborpine.example", laptop)
	visited := reload(t, gdb, hp.ID).PortalVisitedAt

	c.advance(time.Hour)
	started := c.now()
	v, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Viewing() || v.Session.ViewerID == nil || *v.Session.ViewerID != alex.ID || v.Customer.ID != hp.ID ||
		!v.Session.ExpiresAt.Equal(started.Add(ViewFor)) || v.Session.IPAddress != staffBrowser.IP || v.Token == "" {
		t.Fatalf("View = %+v", v)
	}
	if own.Viewing() {
		t.Fatal("the contact's own session says it is a view")
	}
	e := lastEntry(t, gdb)
	if e.Action != ActionViewed || e.ActorKind != models.ActorStaff || e.ActorName != "Alex Rivera" ||
		e.SubjectID == nil || *e.SubjectID != hp.ID || !strings.Contains(e.Details, `"Harbor & Pine Dental"`) {
		t.Fatalf("the entry %+v", e)
	}

	// Used, it neither moves its end nor notes a visit.
	c.advance(ViewFor - time.Second)
	p, err := s.Authenticate(t.Context(), v.Token)
	if err != nil {
		t.Fatalf("used within its hour: %v", err)
	}
	if !p.Viewing() || p.Renewed || !p.Session.ExpiresAt.Equal(started.Add(ViewFor)) ||
		!p.Session.LastSeenAt.Equal(started) {
		t.Fatalf("found %+v", p)
	}
	if got := reload(t, gdb, hp.ID).PortalVisitedAt; !got.Equal(*visited) {
		t.Fatalf("visited %v, want %v still", got, visited)
	}

	// The contact sees only their own sessions, and can end none of staff's.
	ownP, err := s.Authenticate(t.Context(), own.Token)
	if err != nil {
		t.Fatal(err)
	}
	in, err := s.SigningIn(t.Context(), ownP)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Sessions) != 1 || in.Sessions[0].ID != own.Session.ID {
		t.Fatalf("signed in at %+v", in.Sessions)
	}
	if err := s.EndSession(t.Context(), ownP, v.Session.ID); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("EndSession of the view = %v, want not found", err)
	}
	if n, err := s.EndOthers(t.Context(), ownP); err != nil || n != 0 {
		t.Fatalf("EndOthers = %d, %v; want none ended", n, err)
	}
	if _, err := s.Authenticate(t.Context(), v.Token); err != nil {
		t.Fatalf("the view after the contact signed out elsewhere: %v", err)
	}

	// Its hour up, it ends, and goes.
	c.advance(time.Second)
	if _, err := s.Authenticate(t.Context(), v.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("after its hour = %v, want sign in", err)
	}
	if rows := sessionsOf(t, gdb, hp.ID); len(rows) != 1 || rows[0].ID != own.Session.ID {
		t.Fatalf("sessions %+v", rows)
	}
}

// A view is refused for nobody, or an archived customer, whose portal is
// closed to everyone; and it needs a member of staff to mark it with, as
// without one it would be the contact's own session.
func TestAViewStaffCannotStart(t *testing.T) {
	tests := []struct {
		name string
		// by is who asks; the zero Actor means Alex.
		by   audit.Actor
		slug string
		// archived archives the customer first.
		archived bool
		code     apierr.Code
	}{
		{"nobody", audit.Actor{}, "nobody-at-all", false, apierr.CodeNotFound},
		{"an archived customer", audit.Actor{}, "harbor-pine-dental", true, apierr.CodeConflict},
		{"a contact", audit.Contact(models.Customer{ID: 9, Contact: "Dana Whitlock"}), "harbor-pine-dental", false, ""},
		{"staff nobody knows", audit.Actor{Kind: models.ActorStaff, Name: "Who"}, "harbor-pine-dental", false, ""},
		{"BillCycle", audit.System, "harbor-pine-dental", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			_, alex := addViewer(t, gdb, c)
			if tt.archived {
				archive(t, gdb, c, hp)
			}
			by := tt.by
			if by.Kind == "" {
				by = alex
			}
			v, err := s.View(t.Context(), by, tt.slug, staffBrowser)
			if v != nil || err == nil || codeOf(err) != tt.code {
				t.Fatalf("View = %+v, %v; want %q", v, err, tt.code)
			}
			if rows := sessionsOf(t, gdb, hp.ID); len(rows) != 0 {
				t.Fatalf("started %+v", rows)
			}
		})
	}
}

// A customer with nobody among their people has no portal of theirs to see:
// staff are told so, and no view starts.
func TestAViewOfACustomerWithNobody(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	withNobody(t, gdb, hp)
	_, by := addViewer(t, gdb, c)
	if v, err := s.View(t.Context(), by, hp.Slug, staffBrowser); v != nil || codeOf(err) != apierr.CodeConflict {
		t.Fatalf("View = %+v, %v; want a conflict", v, err)
	}
	if rows := sessionsOf(t, gdb, hp.ID); len(rows) != 0 {
		t.Fatalf("started %+v", rows)
	}
}

// A view ends with its viewer's account turned off, or gone, rather than
// lasting out its hour.
func TestAViewEndsWithItsViewer(t *testing.T) {
	for _, gone := range []bool{false, true} {
		t.Run(map[bool]string{false: "turned off", true: "gone"}[gone], func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			alex, by := addViewer(t, gdb, c)
			v, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
			if err != nil {
				t.Fatal(err)
			}
			q := gdb.Model(&models.Staff{}).Where("id = ?", alex.ID)
			if gone {
				err = gdb.Delete(&models.Staff{}, alex.ID).Error
			} else {
				err = q.Update("disabled", true).Error
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Authenticate(t.Context(), v.Token); codeOf(err) != apierr.CodeUnauthorized {
				t.Fatalf("Authenticate = %v, want sign in", err)
			}
			if rows := sessionsOf(t, gdb, hp.ID); len(rows) != 0 {
				t.Fatalf("left %+v", rows)
			}
		})
	}
}

// A view that cannot be started or recorded leaves nothing: no session
// without its entry, nor an entry for a view that never was.
func TestAViewThatFails(t *testing.T) {
	for _, f := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "customers"},
		{Op: testsupport.Query, Table: "customer_people"},
		{Op: testsupport.Create, Table: "portal_sessions"},
		{Op: testsupport.Create, Table: "activity"},
	} {
		t.Run(string(f.Op)+" "+f.Table, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			_, by := addViewer(t, gdb, c)
			err := whileFailing(t, gdb, f, func() error {
				_, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" {
				t.Fatalf("View = %v, want a failure of its own", err)
			}
			var n int64
			if err := gdb.Model(&models.Activity{}).Where("action = ?", ActionViewed).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			if rows := sessionsOf(t, gdb, hp.ID); len(rows) != 0 || n != 0 {
				t.Fatalf("left %+v and %d entries", rows, n)
			}
		})
	}
}

// Reading who is viewing when the database fails is a fault, never "sign
// in"; failing to delete the view of a viewer turned off is only logged, and
// the view is refused all the same.
func TestViewingWhenTheDatabaseFails(t *testing.T) {
	t.Run("reading the viewer", func(t *testing.T) {
		gdb, c := openDB(t), newClock()
		s := newService(gdb, c, nil)
		hp := harbor(t, gdb, c)
		_, by := addViewer(t, gdb, c)
		v, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
		if err != nil {
			t.Fatal(err)
		}
		err = whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "staff"}, func() error {
			_, err := s.Authenticate(t.Context(), v.Token)
			return err
		})
		if !errors.Is(err, testsupport.ErrInjected) || codeOf(err) != "" || !strings.Contains(err.Error(), "read who is viewing") {
			t.Fatalf("Authenticate = %v, want the failure to read who is viewing", err)
		}
	})
	t.Run("ending a turned-off viewer's view", func(t *testing.T) {
		gdb, c := openDB(t), newClock()
		s := newService(gdb, c, nil)
		hp := harbor(t, gdb, c)
		alex, by := addViewer(t, gdb, c)
		v, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
		if err != nil {
			t.Fatal(err)
		}
		if err := gdb.Model(&models.Staff{}).Where("id = ?", alex.ID).Update("disabled", true).Error; err != nil {
			t.Fatal(err)
		}
		err = whileFailing(t, gdb, testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"}, func() error {
			_, err := s.Authenticate(t.Context(), v.Token)
			return err
		})
		if codeOf(err) != apierr.CodeUnauthorized {
			t.Fatalf("Authenticate = %v, want sign in", err)
		}
	})
}

// Signing out of a view says it was one while it ran, so that the browser
// stops the view and keeps a session of its own; once the view has ended it
// is no view to stop, and says so.
func TestSigningOutOfAView(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	_, by := addViewer(t, gdb, c)
	own := askAndSignIn(t, s, box, "office@harborpine.example", laptop)

	live, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
	if err != nil {
		t.Fatal(err)
	}
	if viewing, err := s.SignOut(t.Context(), live.Token); err != nil || !viewing {
		t.Fatalf("stopping a view = %v, %v", viewing, err)
	}
	ended, err := s.View(t.Context(), by, hp.Slug, staffBrowser)
	if err != nil {
		t.Fatal(err)
	}
	c.advance(ViewFor)
	if viewing, err := s.SignOut(t.Context(), ended.Token); err != nil || viewing {
		t.Fatalf("an ended view = %v, %v", viewing, err)
	}
	for _, token := range []string{live.Token, ended.Token} {
		if _, err := s.Authenticate(t.Context(), token); codeOf(err) != apierr.CodeUnauthorized {
			t.Fatalf("a view signed out of = %v", err)
		}
	}
	if _, err := s.Authenticate(t.Context(), own.Token); err != nil {
		t.Fatalf("the contact's own session: %v", err)
	}
}
