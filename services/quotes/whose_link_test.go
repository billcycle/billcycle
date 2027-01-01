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

package quotes_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// joins makes who, at address, one of c's people, with role.
func (w *world) joins(t *testing.T, c models.Customer, who, address, role string) {
	t.Helper()
	p, err := people.Make(t.Context(), w.db, who, address, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := people.Join(t.Context(), w.db, c.ID, p, role, false, "Sam Ortiz", now); err != nil {
		t.Fatal(err)
	}
}

// lees sends the quote numbered number to the addresses given as Lee, on the
// staff, who may not bill a customer.
func (w *world) lees(t *testing.T, number string, to ...string) *quotes.One {
	t.Helper()
	in := letter(to...)
	in.Bills = false
	o, err := w.svc.Send(t.Context(), w.as("lee"), number, in)
	if err != nil {
		t.Fatalf("send %s: %v", number, err)
	}
	return o
}

// Approving a quote bills its customer, so a link to it answers it when
// whoever sent it may bill them, or when it went to one of the customer's
// people whose role answers quotes. Any other opens it to read: the email
// that carries it and its page say to sign in, and answering the quote by it
// is refused and changes nothing, while staff's own link still answers.
func TestWhoseLinkAnswersAQuote(t *testing.T) {
	terms := ownTerms(t)
	tests := []struct {
		name, to string
		bills    bool
		answers  bool
	}{
		{"the contact", "northwind-cycles@example.com", false, true},
		{"the contact, written otherwise", "Northwind-Cycles@Example.com", false, true},
		{"another account owner", "olive@northwind.example", false, true},
		{"somebody who approves quotes", "quentin@northwind.example", false, true},
		{"somebody who pays invoices", "petra@northwind.example", false, false},
		{"somebody who gets copies", "edith@northwind.example", false, false},
		{"nobody of theirs", "owner@northwind-cycles.example", false, false},
		{"somebody who pays, from who may bill", "petra@northwind.example", true, true},
		{"nobody of theirs, from who may bill", "owner@northwind-cycles.example", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Portal.ApproveFromLink = true
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			w.joins(t, c, "Olive Park", "olive@northwind.example", models.MemberOwner)
			w.joins(t, c, "Quentin Park", "quentin@northwind.example", models.MemberQuotes)
			w.joins(t, c, "Petra Park", "petra@northwind.example", models.MemberPays)
			w.joins(t, c, "Edith Park", "edith@northwind.example", models.MemberEmail)
			w.create(t, w.as("lee"), store(c))
			in := letter(tt.to)
			in.Bills = tt.bills
			o, err := w.svc.Send(t.Context(), w.as("lee"), "QUO-2026-0001", in)
			if err != nil {
				t.Fatal(err)
			}
			ls := w.linksOf(t, o.Quote.ID)
			if len(ls) != 2 || ls[0].Email != tt.to || ls[0].Answers != tt.answers || !ls[1].IsStaffs() ||
				!ls[1].Answers {
				t.Fatalf("links %+v, want theirs to answer: %v, and staff's to", ls, tt.answers)
			}
			if m := w.outbox(t)[0]; m.Params["answers"] != tt.answers {
				t.Errorf("the email says its link answers: %v", m.Params["answers"])
			}
			token := w.links.Token(ls[0])
			opened, err := w.svc.Open(t.Context(), token)
			if err != nil || opened.Answers != tt.answers {
				t.Fatalf("opened to answer: %+v, %v", opened, err)
			}

			before := w.sendRows(t)
			got, err := w.svc.ApproveByLink(t.Context(), token, signed(terms))
			if tt.answers {
				if err != nil || got.Quote.Status != models.QuoteApproved || !got.Answers {
					t.Fatalf("approved: %+v, %v", got, err)
				}
				return
			}
			_, declined := w.svc.DeclineByLink(t.Context(), token, quotes.Answer{Version: 1})
			for how, err := range map[string]error{"approved": err, "declined": declined} {
				if !isCode(err, apierr.CodeForbidden) || !strings.Contains(err.Error(), "This link opens QUO-2026-0001 to read.") {
					t.Errorf("%s: %v, want it refused", how, err)
				}
			}
			if after := w.sendRows(t); after != before || w.told(t) != nil {
				t.Errorf("a refused answer left %s, from %s", after, before)
			}
			// Nor does it answer once it has been read.
			if again, err := w.svc.Open(t.Context(), token); err != nil || again.Answers {
				t.Errorf("read again to answer: %+v, %v", again, err)
			}
			if got, err := w.svc.DeclineByLink(t.Context(), w.links.Token(ls[1]), quotes.Answer{Version: 1}); err != nil ||
				got.Quote.Status != models.QuoteDeclined {
				t.Errorf("declined by staff's own: %+v, %v", got, err)
			}
		})
	}
}

// While Settings › Customer portal has no link answer a quote, no email says
// that its link does.
func TestAnEmailSaysNoLinkAnswers(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	o := w.sent(t, "QUO-2026-0001", c.Email)
	if l := w.linksOf(t, o.Quote.ID)[0]; !l.Answers {
		t.Errorf("the link is kept as %+v, want it to answer once the setting is on again", l)
	}
	if m := w.outbox(t)[0]; m.Params["answers"] != false {
		t.Errorf("the email says its link answers: %v", m.Params["answers"])
	}
}

// A reminder's link, and a fresh one in place of one that ran out, answer
// the quote as the last one sent to the same address does, whoever asks for
// them, and as Coming up says before the reminder goes. One to an address
// that took the place of another answers when its person's role does.
func TestFreshLinksAnswerAsTheLastDid(t *testing.T) {
	const nobodys, theirs = "owner@northwind-cycles.example", "northwind-cycles@example.com"
	lee := func(t *testing.T, w *world) { w.lees(t, "QUO-2026-0001", nobodys, theirs) }
	sam := func(t *testing.T, w *world) { w.sent(t, "QUO-2026-0001", nobodys, theirs) }
	// letGo has the address take the place of one the quote was sent to by
	// who may bill, which no longer reaches the customer.
	letGo := func(t *testing.T, w *world) {
		w.sent(t, "QUO-2026-0001", "desk@northwind.example", theirs)
		var c models.Customer
		if err := w.db.Take(&c).Error; err != nil {
			t.Fatal(err)
		}
		if err := people.LetGo(t.Context(), w.db, &c, "desk@northwind.example", nobodys, now); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		send []func(t *testing.T, w *world)
		// answers is whether the fresh link to an address of nobody's
		// answers; the contact's always does.
		answers bool
	}{
		{"sent by who may not bill", []func(t *testing.T, w *world){lee}, false},
		{"sent by who may bill", []func(t *testing.T, w *world){sam}, true},
		{"sent again by who may bill", []func(t *testing.T, w *world){lee, sam}, true},
		{"sent again by who may not", []func(t *testing.T, w *world){sam, lee}, false},
		{"brought by an import, with no link", []func(t *testing.T, w *world){lee, func(t *testing.T, w *world) {
			if err := w.db.Where("1 = 1").Delete(&models.DocumentLink{}).Error; err != nil {
				t.Fatal(err)
			}
		}}, true},
		{"in the place of one let go", []func(t *testing.T, w *world){letGo}, false},
		{"in the place of one let go, who may answer", []func(t *testing.T, w *world){letGo, func(t *testing.T, w *world) {
			var c models.Customer
			if err := w.db.Take(&c).Error; err != nil {
				t.Fatal(err)
			}
			w.joins(t, c, "Olive Marsh", nobodys, models.MemberOwner)
		}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Portal.ApproveFromLink = true
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			w.create(t, w.as("sam"), store(c))
			for _, send := range tt.send {
				send(t, w)
			}
			id := w.fresh(t, "QUO-2026-0001").ID
			was := w.linksOf(t, id)
			_, coming, err := w.svc.ComingReminder(t.Context(), "QUO-2026-0001", 60*24*time.Hour)
			if err != nil || coming.Params["answers"] != tt.answers {
				t.Errorf("coming up, the reminder says its link answers: %v, %v", coming.Params["answers"], err)
			}
			if _, err := w.svc.Remind(t.Context(), w.as("lee"), "QUO-2026-0001"); err != nil {
				t.Fatal(err)
			}
			fresh := w.linksOf(t, id)[len(was):]
			if len(fresh) != 2 || fresh[0].Email != nobodys || fresh[0].Answers != tt.answers || !fresh[1].Answers {
				t.Errorf("reminded with %+v, want the first to answer: %v", fresh, tt.answers)
			}
			mails := w.outbox(t)
			if m := mails[len(mails)-2]; m.Template != "quote_reminder" || m.Params["answers"] != tt.answers {
				t.Errorf("the reminder is %s, saying its link answers: %v", m.Template, m.Params["answers"])
			}

			// The oldest link to the address asks, long after.
			w.clock = now.AddDate(0, 0, 91)
			all := w.linksOf(t, id)
			i := slices.IndexFunc(all, func(l models.DocumentLink) bool { return l.Email == nobodys })
			if _, err := w.svc.Renew(t.Context(), w.links.Token(all[i])); err != nil {
				t.Fatal(err)
			}
			if again := w.linksOf(t, id)[len(all):]; len(again) != 1 || again[0].Email != nobodys ||
				again[0].Answers != tt.answers {
				t.Errorf("renewed as %+v, want it to answer: %v", again, tt.answers)
			}
		})
	}
}

// An answer by the link staff copied is the contact's, as they passed it on,
// and says how it came: on the trail, on the quote's page, on the signed
// copy and in the emails that tell of it. One by an emailed link says none
// of it.
func TestAnAnswerByTheLinkStaffCopied(t *testing.T) {
	terms := ownTerms(t)
	for _, tt := range []struct {
		name   string
		link   int
		by     string
		staffs bool
	}{
		{"emailed", 0, "owner@northwind-cycles.example", false},
		{"copied", 1, "Gerald Park", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			q := w.offered(t, c, func(in *quotes.Input) { in.SignedCopy = true })
			token := w.links.Token(w.linksOf(t, q.ID)[tt.link])
			if _, err := w.svc.ApproveByLink(t.Context(), token, signed(terms)); err != nil {
				t.Fatal(err)
			}
			a, ds := w.entry(t, quotes.ActionApproved)
			if _, said := ds["staff_link"]; a.ActorName != tt.by || said != tt.staffs ||
				ds["through"] != models.QuoteThroughLink {
				t.Errorf("the trail says %s %v", a.ActorName, ds)
			}
			p, err := w.svc.Page(t.Context(), q.Number)
			if err != nil || p.Decision == nil || p.Decision.Through != models.QuoteThroughLink ||
				p.Decision.ByName != tt.by || p.StaffsAnswer != tt.staffs {
				t.Errorf("the page has %+v, by staff's link: %v, %v", p.Decision, p.StaffsAnswer, err)
			}
			if _, err := w.svc.PDF(t.Context(), q.Number); err != nil {
				t.Fatal(err)
			}
			if d := w.lastDrawn(t); d.StaffLink != tt.staffs {
				t.Errorf("the signed copy is drawn by staff's link: %v", d.StaffLink)
			}
			for _, m := range append(w.signedCopies(t), w.told(t)...) {
				if m.Params["staff_link"] != tt.staffs {
					t.Errorf("%s says it came by staff's link: %v", m.Template, m.Params["staff_link"])
				}
			}

			// A decline says the same.
			other := w.offered(t, c, nil)
			token = w.links.Token(w.linksOf(t, other.ID)[tt.link])
			if _, err := w.svc.DeclineByLink(t.Context(), token, quotes.Answer{Version: 1}); err != nil {
				t.Fatal(err)
			}
			if _, ds := w.entry(t, quotes.ActionDeclined); (ds["staff_link"] == true) != tt.staffs {
				t.Errorf("the trail of the decline says %v", ds)
			}
			if p, err := w.svc.Page(t.Context(), other.Number); err != nil || p.StaffsAnswer != tt.staffs {
				t.Errorf("the page of the decline has it by staff's link: %+v, %v", p, err)
			}
		})
	}
}

// How an answer came that cannot be read fails the page and the signed copy
// alike: neither says it came by an emailed link for want of knowing.
func TestHowAnAnswerCameNotRead(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	token := w.links.Token(w.linksOf(t, q.ID)[1])
	if _, err := w.svc.ApproveByLink(t.Context(), token, signed(ownTerms(t))); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		// after is how many reads of the trail come first: the page reads
		// where the quote stands before its answer.
		after int
		read  func(t *testing.T) error
	}{
		{"the page", 1, func(t *testing.T) error { _, err := w.svc.Page(t.Context(), q.Number); return err }},
		{"the signed copy", 0, func(t *testing.T) error { _, err := w.svc.PDF(t.Context(), q.Number); return err }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, queryFault("activity", tt.after))
			if err := tt.read(t); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), "read how the quote's answer came") {
				t.Errorf("got %v, want the failure", err)
			}
		})
	}
}
