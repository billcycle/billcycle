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
	"context"
	"errors"
	"strconv"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// subscribe gives customer cust a monthly subscription called name, which
// stands as status.
func subscribe(t *testing.T, gdb *gorm.DB, c *clock, cust *models.Customer, name, status string) *models.Subscription {
	t.Helper()
	s := &models.Subscription{
		CustomerID: cust.ID, Name: name, Status: status, Currency: "USD", EveryCount: 1, EveryUnit: "months",
		OnDay: 1, StartsOn: "2026-01-01", TermsDays: 15, SendItself: true, Amount: 9500, Monthly: 9500,
		CreatedBy: "Sam Ortiz", CreatedAt: c.now(), UpdatedAt: c.now(),
	}
	if err := gdb.Create(s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

// Staff send a contact a link to turn autopay on from a subscription's form:
// its own email, naming the subscription and who sent it, which works once
// within fifteen minutes; signed in with it, the contact is taken to the
// subscription's page. The customer is marked invited, and Activity says Sam
// sent it, for which subscription.
func TestSendingALinkToTurnOnAutopay(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	care := subscribe(t, gdb, c, hp, "Website care", models.SubscriptionActive)

	to, err := s.SendAutopayLink(t.Context(), sam, hp.Slug, care.ID)
	if err != nil {
		t.Fatal(err)
	}
	if to != "office@harborpine.example" {
		t.Fatalf("sent to %q", to)
	}
	m, token := box.last(t)
	if m.Template != billmail.TemplateAutopayLink || m.To.Address != "office@harborpine.example" ||
		m.Expires == nil || !m.Expires.Equal(c.now().Add(fifteenMinutes)) || m.Params["by"] != "Sam Ortiz" ||
		m.Params["minutes"] != 15 || m.Params["subscription"] != "Website care" ||
		m.Params["link"] != linkPage+"#"+token {
		t.Fatalf("queued %+v", m)
	}
	links := linksOf(t, gdb, hp.ID)
	opens := "/subscriptions/" + strconv.FormatUint(care.ID, 10)
	if len(links) != 1 || links[0].Purpose != models.SignInAutopay || links[0].Opens != opens {
		t.Fatalf("links %+v", links)
	}
	if got := placeOf(t, gdb, hp); got.InvitedAt == nil || !got.InvitedAt.Equal(c.now()) {
		t.Fatalf("invited at %v", got.InvitedAt)
	}
	if e := lastEntry(t, gdb); e.Action != ActionAutopayLinkSent || e.ActorName != "Sam Ortiz" ||
		e.Details != `{"contact":"Dana Whitlock","name":"Harbor & Pine Dental","subscription":"Website care",`+
			`"to":"office@harborpine.example"}` {
		t.Fatalf("the trail: %+v", e)
	}
	in, err := s.SignInWithLink(t.Context(), token, laptop)
	if err != nil {
		t.Fatal(err)
	}
	if in.Opens != opens {
		t.Fatalf("opens %q", in.Opens)
	}

	// Any other link opens the overview.
	if _, err := s.SendLink(t.Context(), sam, hp.Slug, 0); err != nil {
		t.Fatal(err)
	}
	_, token = box.last(t)
	if in, err := s.SignInWithLink(t.Context(), token, laptop); err != nil || in.Opens != "" {
		t.Fatalf("a sign-in link opens %q: %v", in.Opens, err)
	}
}

// charging are the customers autopay charges now, by ID, as the payments
// tell the portal (AutopayWith), or what asking them fails with.
type charging struct {
	methods map[uint64]models.PaymentMethod
	err     error
}

func (c charging) AutopayMethodsIn(context.Context, *gorm.DB, ...models.Customer,
) (map[uint64]models.PaymentMethod, error) {
	return c.methods, c.err
}

// A link to turn autopay on is not sent for a subscription nobody has, nor
// one of another customer's, nor one that has ended; nor to an archived
// customer's contact, nor one whose autopay is on already; nor past the
// bound on links to one address, which sign-in links count towards too. A
// paused autopay may be turned on again with one, though it is stored as on,
// as it is while Settings keeps autopay from the method they chose.
func TestALinkToTurnOnAutopayStaffCannotSend(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	care := subscribe(t, gdb, c, hp, "Website care", models.SubscriptionActive)
	old := subscribe(t, gdb, c, hp, "Old hosting", models.SubscriptionEnded)
	cl := addCustomer(t, gdb, c, "Copperline Logistics", "Marcus Bell", "ap@copperline.example")
	fleet := subscribe(t, gdb, c, cl, "Fleet dashboard hosting", models.SubscriptionActive)
	gone := addCustomer(t, gdb, c, "Gone Co", "Jo Doe", "jo@gone.example")
	gones := subscribe(t, gdb, c, gone, "Hosting", models.SubscriptionActive)
	archive(t, gdb, c, gone)
	alone := addCustomer(t, gdb, c, "Bluebird Bakery", "Ana Ruiz", "ana@bluebird.example")
	bread := subscribe(t, gdb, c, alone, "Bread club", models.SubscriptionActive)
	withNobody(t, gdb, alone)

	for _, tc := range []struct {
		name string
		slug string
		id   uint64
		want apierr.Code
	}{
		{"no customer", "nobody", care.ID, apierr.CodeNotFound},
		{"no subscription", hp.Slug, 9999, apierr.CodeNotFound},
		{"another customer's", hp.Slug, fleet.ID, apierr.CodeNotFound},
		{"ended", hp.Slug, old.ID, apierr.CodeConflict},
		{"archived", gone.Slug, gones.ID, apierr.CodeConflict},
		{"nobody to send to", alone.Slug, bread.ID, apierr.CodeConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.SendAutopayLink(t.Context(), sam, tc.slug, tc.id); codeOf(err) != tc.want {
				t.Fatalf("got %v", err)
			}
		})
	}

	if err := gdb.Model(&models.Customer{}).Where("id = ?", cl.ID).Update("autopay", models.AutopayOn).Error; err != nil {
		t.Fatal(err)
	}
	s.AutopayWith(charging{methods: map[uint64]models.PaymentMethod{cl.ID: {}}})
	if _, err := s.SendAutopayLink(t.Context(), sam, cl.Slug, fleet.ID); codeOf(err) != apierr.CodeAutopayOn {
		t.Fatalf("with autopay on: %v", err)
	}
	s.AutopayWith(charging{})
	if _, err := s.SendAutopayLink(t.Context(), sam, cl.Slug, fleet.ID); err != nil {
		t.Fatalf("with autopay paused: %v", err)
	}

	// While customers may not turn autopay on in the portal, the page the
	// link opens would refuse them, so none is sent.
	r := newRules()
	r.set(func(p *settings.Portal) { p.Autopay = false })
	off := newServiceWith(gdb, c, box, r)
	_, err := off.SendAutopayLink(t.Context(), sam, hp.Slug, care.ID)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || e.Message != "Harbor & Pine Dental can't "+
		"turn autopay on in the portal now: Settings › Customer portal does not let customers do it." {
		t.Fatalf("with autopay turned off: %v", err)
	}

	if err := s.AskLink(t.Context(), hp.Email, false, laptop); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.SendAutopayLink(t.Context(), sam, hp.Slug, care.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SendAutopayLink(t.Context(), sam, hp.Slug, care.ID); codeOf(err) != apierr.CodeRateLimited {
		t.Fatalf("a fourth: %v", err)
	}
	if n := len(linksOf(t, gdb, hp.ID)); n != 3 {
		t.Fatalf("%d links", n)
	}
}

// A link to turn autopay on is not sent when nothing can say whether autopay
// is on.
func TestALinkToTurnOnAutopayNobodyCanSayFor(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)
	care := subscribe(t, gdb, c, hp, "Website care", models.SubscriptionActive)
	s.AutopayWith(charging{err: testsupport.ErrInjected})
	if _, err := s.SendAutopayLink(t.Context(), sam, hp.Slug, care.ID); !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("got %v, want the failure", err)
	}
	if n := len(linksOf(t, gdb, hp.ID)); n != 0 {
		t.Fatalf("%d links", n)
	}
}

// A link to turn autopay on that cannot be sent leaves no link, and the
// customer as it was.
func TestALinkToTurnOnAutopayThatFails(t *testing.T) {
	for _, f := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "customers"},
		{Op: testsupport.Query, Table: "subscriptions"},
		{Op: testsupport.Query, Table: "customer_people"},
		{Op: testsupport.Create, Table: "sign_in_links"},
		{Op: testsupport.Update, Table: "customer_people"},
		{Op: testsupport.Create, Table: "activity"},
	} {
		t.Run(string(f.Op)+" "+f.Table, func(t *testing.T) {
			gdb, c, box := openDB(t), newClock(), &postbox{}
			s := newService(gdb, c, box)
			hp := harbor(t, gdb, c)
			care := subscribe(t, gdb, c, hp, "Website care", models.SubscriptionActive)
			err := whileFailing(t, gdb, f, func() error {
				_, err := s.SendAutopayLink(t.Context(), sam, hp.Slug, care.ID)
				return err
			})
			if err == nil {
				t.Fatal("sent")
			}
			if got := placeOf(t, gdb, hp); got.InvitedAt != nil || len(linksOf(t, gdb, hp.ID)) != 0 {
				t.Fatalf("left %v and %d links", got.InvitedAt, len(linksOf(t, gdb, hp.ID)))
			}
		})
	}
}
