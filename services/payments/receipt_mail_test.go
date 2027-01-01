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

package payments_test

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/people"
)

// copperline is Copperline Logistics with a contact, Ines Duarte, at their
// own address, and an accounts desk their invoices go to beside it.
func (w *world) copperline(t *testing.T) models.Customer {
	t.Helper()
	c := w.customer(t, "Copperline Logistics", "USD")
	c.Contact, c.SendTo = "Ines Duarte", []string{"copperline-logistics@example.com", "accounts@copperline.example"}
	if err := w.db.Save(&c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// emailed is in with its receipt emailed.
func emailed(in payments.Input) payments.Input {
	in.EmailReceipt = true
	return in
}

// A payment recorded with its receipt emailed sends it to every address the
// customer's invoices go to, each with a link of its own: the contact by
// name at their own address, and the accounts desk unnamed. The email says
// what the receipt does, carries its PDF when Settings says documents'
// emails do, and is queued once for its link; the payment's page lists it.
func TestRecordEmailsTheReceipt(t *testing.T) {
	w := newWorld(t)
	w.rules.v.General.DateFormat, w.rules.v.Invoicing.AttachPDF = "day_month_year", true
	c := w.copperline(t)
	inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")

	f := w.record(t, emailed(check(c, inv, 100000)))

	ls := w.linksOf(t, f.Payment.ID)
	if len(ls) != 2 || ls[0].Email != "copperline-logistics@example.com" || ls[0].Name != "Ines Duarte" ||
		ls[1].Email != "accounts@copperline.example" || ls[1].Name != "" || !w.links.Opens(ls[0]) ||
		!ls[0].ExpiresAt.Equal(now.AddDate(0, 0, 90)) {
		t.Fatalf("links %+v, want one for each address", ls)
	}
	mails := w.outbox(t)
	if len(mails) != 2 {
		t.Fatalf("%d emails, want one for each address", len(mails))
	}
	for i, m := range mails {
		if m.Template != mail.TemplateReceipt || m.Subject != "Receipt for your payment" || m.Status != models.EmailQueued ||
			m.ToAddress != ls[i].Email || m.ToName != ls[i].Name || m.CustomerID == nil || *m.CustomerID != c.ID ||
			m.DocumentKind != models.LinkReceipt || m.DocumentID == nil || *m.DocumentID != f.Payment.ID || !m.AttachPDF ||
			*m.DedupeKey != fmt.Sprintf("receipt:%d:link:%d", f.Payment.ID, ls[i].ID) {
			t.Errorf("email %d: %+v", i, m.Email)
		}
		want := map[string]any{
			"customer": "Copperline Logistics", "first": "Ines", "receipt": "RCT-2026-0001", "amount": "$1,000.00",
			"paid": "3 Dec 2026", "method": "Check 3134", "numbers": []any{"INV-2026-0358"}, "several": false,
			"invoice": "INV-2026-0358 · Work for INV-2026-0358", "left": "$475.00", "link": w.links.URL(ls[i]),
		}
		if !reflect.DeepEqual(m.Params, want) {
			t.Errorf("email %d says %v,\nwant %v", i, m.Params, want)
		}
	}
	if !strings.HasPrefix(w.links.URL(ls[0]), site+"/r/") {
		t.Errorf("the link is %s, want it on the site's receipt path", w.links.URL(ls[0]))
	}
	if len(f.Emails) != 2 || f.Emails[0].ID != mails[0].ID || f.Emails[1].ID != mails[1].ID {
		t.Errorf("the payment lists emails %+v, want both", f.Emails)
	}
	got, err := w.svc.Get(t.Context(), "PAY-2026-0001")
	if err != nil || len(got.Emails) != 2 {
		t.Errorf("the payment's page lists %d emails, %v; want both", len(got.Emails), err)
	}
}

// A payment to several invoices names them by their numbers, says what is
// left on them all, and leaves the PDF off when Settings says so.
func TestReceiptEmailOfSeveralInvoices(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	fleet := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	w.invoice(t, c, "INV-2026-0402", 290000, "2026-12-20")
	w.record(t, check(c, fleet, 1000))

	f := w.record(t, emailed(payments.Input{
		Customer: c.Slug, Amount: 246500, ReceivedOn: "2026-12-06", Method: models.MethodTransfer,
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 146500}, {Number: "INV-2026-0402", Amount: 100000}},
	}))

	mails := w.outbox(t)
	if len(mails) != 1 || mails[0].AttachPDF || mails[0].ToName != "" || mails[0].ToAddress != "copperline-logistics@example.com" {
		t.Fatalf("emails %+v, want one, carrying no PDF", mails)
	}
	ls := w.linksOf(t, f.Payment.ID)
	want := map[string]any{
		"customer": "Copperline Logistics", "first": "", "receipt": "RCT-2026-0002", "amount": "$2,465.00",
		"paid": "Dec 6, 2026", "method": "Bank transfer", "numbers": []any{"INV-2026-0358", "INV-2026-0402"},
		"several": true, "invoice": "INV-2026-0358, INV-2026-0402", "left": "$1,900.00", "link": w.links.URL(ls[0]),
	}
	if !reflect.DeepEqual(mails[0].Params, want) {
		t.Errorf("the email says %v,\nwant %v", mails[0].Params, want)
	}
}

// A receipt not asked for is not emailed, and neither is one for a customer
// whose invoices go nowhere and whose contact turned receipts off; the
// payment is recorded all the same.
func TestReceiptNotEmailed(t *testing.T) {
	tests := []struct {
		name  string
		off   bool
		email bool
	}{
		{"not asked for", false, false},
		{"nowhere to send it", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			if tt.off {
				c.SendTo = []string{}
				if err := w.db.Save(&c).Error; err != nil {
					t.Fatal(err)
				}
				if err := w.db.Model(&models.Membership{}).Where("customer_id = ?", c.ID).
					Update("receipts_off", true).Error; err != nil {
					t.Fatal(err)
				}
			}
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			in := check(c, inv, 1000)
			in.EmailReceipt = tt.email
			f := w.record(t, in)
			if mails, ls := w.outbox(t), w.linksOf(t, f.Payment.ID); len(mails) != 0 || len(ls) != 0 || len(f.Emails) != 0 {
				t.Errorf("%d emails, %d links, listed %d; want none", len(mails), len(ls), len(f.Emails))
			}
		})
	}
}

// A receipt goes to the address of each of the customer's people whose
// Receipts switch is on, beside where their invoices go, each by their name,
// and only where their invoices go for one whose switch is off, so the
// portal's switch is each person's own.
func TestReceiptsSwitch(t *testing.T) {
	tests := []struct {
		name string
		off  bool
		want []string
	}{
		{"on", false, []string{"<copperline-logistics@example.com>", "Ana Ruiz <ana@copperline.example>",
			"<accounts@copperline.example>"}},
		{"off", true, []string{"Ana Ruiz <ana@copperline.example>", "<accounts@copperline.example>"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			c.SendTo = []string{"accounts@copperline.example"}
			if err := w.db.Save(&c).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&models.Membership{}).Where("customer_id = ?", c.ID).
				Update("receipts_off", tt.off).Error; err != nil {
				t.Fatal(err)
			}
			ana, err := people.Make(t.Context(), w.db, "Ana Ruiz", "ana@copperline.example", now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := people.Join(t.Context(), w.db, c.ID, ana, models.MemberOwner, false, "Sam Ortiz", now); err != nil {
				t.Fatal(err)
			}
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			w.record(t, emailed(check(c, inv, 1000)))
			var to []string
			for _, m := range w.outbox(t) {
				to = append(to, strings.TrimSpace(m.ToName+" <"+m.ToAddress+">"))
			}
			if !reflect.DeepEqual(to, tt.want) {
				t.Errorf("emailed %q, want %q", to, tt.want)
			}
		})
	}
}

// The email's receipt is drawn as the payment's page draws it, when the
// email goes; only a receipt is drawn here.
func TestAttachment(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	f := w.record(t, check(c, inv, 1000))

	a, err := w.svc.Attachment(t.Context(), models.LinkReceipt, f.Payment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "RCT-2026-0001.pdf" || a.Type != "application/pdf" || string(a.Data) != "%PDF-" || a.Pages != 1 {
		t.Errorf("attachment %q %s %q, %d pages", a.Name, a.Type, a.Data, a.Pages)
	}
	if len(w.paper.drawn) != 1 || w.paper.drawn[0].Payment.ID != f.Payment.ID {
		t.Errorf("drew %+v", w.paper.drawn)
	}

	if _, err := w.svc.Attachment(t.Context(), models.LinkInvoice, inv.ID); err == nil ||
		!strings.Contains(err.Error(), `draw a "invoice": only a receipt is drawn`) {
		t.Errorf("an invoice: %v", err)
	}
	if _, err := w.svc.Attachment(t.Context(), models.LinkReceipt, f.Payment.ID+1); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("a payment there is not: %v", err)
	}
}

// A receipt's link opens its receipt, without signing in, while it lasts:
// its number for the page, then its PDF. A token that opens nothing is not
// found, alike whatever it was; a link that has run out says which receipt
// it opened, when it stopped and where it was sent, masked.
func TestReceiptLinks(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	f := w.record(t, emailed(check(c, inv, 1000)))
	ls := w.linksOf(t, f.Payment.ID)
	revokedAt := now.Add(time.Hour)
	if err := w.db.Model(&models.DocumentLink{}).Where("id = ?", ls[1].ID).Update("revoked_at", revokedAt).Error; err != nil {
		t.Fatal(err)
	}

	number, err := w.svc.Linked(t.Context(), w.links.Token(ls[0]))
	if err != nil || number != "RCT-2026-0001" {
		t.Fatalf("the link opens %q, %v; want RCT-2026-0001", number, err)
	}
	pdf, err := w.svc.LinkPDF(t.Context(), w.links.Token(ls[0]))
	if err != nil || pdf.Name != "RCT-2026-0001.pdf" {
		t.Fatalf("the link's PDF is %+v, %v", pdf, err)
	}

	t.Run("not found", func(t *testing.T) {
		toInvoice, err := w.links.Make(t.Context(), w.db, models.LinkInvoice, inv.ID, "billing@copperline.example", "")
		if err != nil {
			t.Fatal(err)
		}
		toNothing, err := w.links.Make(t.Context(), w.db, models.LinkReceipt, f.Payment.ID+1, "billing@copperline.example", "")
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{"", "nothing", "1-AAAAAAAAAAAAAAAAAAAAAA", w.links.Token(toInvoice), w.links.Token(toNothing)} {
			_, err := w.svc.Linked(t.Context(), token)
			e, _ := refusal(t, err)
			if e.Code != apierr.CodeNotFound || e.Message != "This link opens nothing. Check that it was copied whole from the email." {
				t.Errorf("%q: %s %q", token, e.Code, e.Message)
			}
			if _, err := w.svc.LinkPDF(t.Context(), token); err == nil {
				t.Errorf("%q opens a PDF", token)
			}
		}
	})

	// One closed, as the address it was sent to reaches the customer no
	// longer, names no address.
	closed, err := w.links.Make(t.Context(), w.db, models.LinkReceipt, f.Payment.ID, "owen@marsh-books.example", "Owen Marsh")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&closed).Update("closed_at", revokedAt).Error; err != nil {
		t.Fatal(err)
	}

	t.Run("expired", func(t *testing.T) {
		w.clock = ls[0].ExpiresAt.UTC()
		tests := []struct {
			name    string
			link    models.DocumentLink
			stopped time.Time
			sentTo  string
		}{
			{"run out", ls[0], ls[0].ExpiresAt, "c•••s@example.com"},
			{"revoked", ls[1], revokedAt, "a•••s@copperline.example"},
			{"closed", closed, revokedAt, ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				for _, open := range []func() error{
					func() error { _, err := w.svc.Linked(t.Context(), w.links.Token(tt.link)); return err },
					func() error { _, err := w.svc.LinkPDF(t.Context(), w.links.Token(tt.link)); return err },
				} {
					e, _ := refusal(t, open())
					if e.Code != apierr.CodeLinkExpired || e.Status != http.StatusGone ||
						e.Message != "This link to receipt RCT-2026-0001 has run out." {
						t.Errorf("got %s %d %q", e.Code, e.Status, e.Message)
					}
					stopped, _ := e.Details["stopped_at"].(time.Time)
					if e.Details["number"] != "RCT-2026-0001" || !stopped.Equal(tt.stopped) || e.Details["sent_to"] != tt.sentTo {
						t.Errorf("details %v, want it stopped at %v, sent to %q", e.Details, tt.stopped, tt.sentTo)
					}
				}
			})
		}
	})
}
