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

package creditnotes_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// A credit note's page names the open invoice its customer's credit can be
// applied to now, and its history the emails that carried it as they went,
// newest first; Send again emails it once more, as it stands, to where the
// customer's invoices go now, and says so in the trail. A number nobody has
// is not found.
func TestOneAndSendAgain(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Summit Peak HOA")
	w.invoice(t, c, "INV-2026-0432", 30000, 0)
	w.issue(t, creditnotes.Input{Customer: c.Slug, Reason: "Down a day", Amount: 15000, Email: true})
	went := now.Add(time.Minute)
	if err := w.db.Model(&models.Email{}).Where("to_address = ?", c.SendTo[0]).
		Updates(map[string]any{"status": models.EmailSent, "sent_at": went}).Error; err != nil {
		t.Fatal(err)
	}
	o := w.one(t, "CN-2026-0001")
	if o.UseOn == nil || *o.UseOn.Number != "INV-2026-0432" {
		t.Errorf("it can be applied to %+v, want the open invoice", o.UseOn)
	}
	var said []string
	for _, h := range o.History {
		said = append(said, fmt.Sprintf("%s %s %s", h.ActorName, h.Action, h.Details))
	}
	if want := fmt.Sprintf("[BillCycle %s {\"to\":\"summit-peak-hoa@example.com\"} Sam Ortiz %s", creditnotes.Emailed,
		creditnotes.ActionIssued); !strings.HasPrefix(fmt.Sprint(said), want) {
		t.Errorf("history %q", said)
	}

	w.clock = now.Add(time.Hour)
	if err := w.db.Model(&c).Update("send_to", `["board@summit.example"]`).Error; err != nil {
		t.Fatal(err)
	}
	again, err := w.svc.SendAgain(t.Context(), audit.Staff(8, "Alex Rivera"), "CN-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if again.History[0].Action != creditnotes.ActionSent || again.History[0].ActorName != "Alex Rivera" {
		t.Errorf("history %+v, want the sending first", again.History)
	}
	sent := w.outbox(t)
	if len(sent) != 3 {
		t.Fatalf("%d emails queued, want the issue's two and one more", len(sent))
	}
	m := sent[2]
	if m.ToAddress != "board@summit.example" || m.DedupeKey == nil ||
		*m.DedupeKey != fmt.Sprintf("credit_note:%d:sent:%d:c0", o.Note.ID, w.clock.UnixMicro()) ||
		m.Params["kept"] != "$150.00" {
		t.Errorf("sent again %+v saying %v", m.Email, m.Params)
	}
	if got := w.trail(t, creditnotes.ActionSent); fmt.Sprint(got) !=
		"[map[customer:Summit Peak HOA number:CN-2026-0001 to:[board@summit.example]]]" {
		t.Errorf("the trail says %v", got)
	}

	// Nowhere to send it is refused; a number nobody has is not found.
	if err := w.db.Model(&c).Updates(map[string]any{"send_to": "[]", "email": ""}).Error; err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.SendAgain(t.Context(), sam, "CN-2026-0001")
	refused(t, err, 422, "email", "Summit Peak HOA has no address their invoices go to")
	if err := w.db.Model(&c).Update("email", "gerald@summit.example").Error; err != nil {
		t.Fatal(err)
	}
	w.clock = w.clock.Add(time.Second)
	if _, err := w.svc.SendAgain(t.Context(), sam, "CN-2026-0001"); err != nil {
		t.Fatal(err)
	}
	if sent := w.outbox(t); sent[len(sent)-1].ToAddress != "gerald@summit.example" {
		t.Errorf("with no addresses for invoices, it went to %s, want the contact", sent[len(sent)-1].ToAddress)
	}
	_, err = w.svc.SendAgain(t.Context(), sam, "CN-2026-0099")
	refused(t, err, 404, "", `There is no credit note "CN-2026-0099"`)
	_, err = w.svc.One(t.Context(), "CN-2026-0099")
	refused(t, err, 404, "", `There is no credit note "CN-2026-0099"`)
}

// A credit note is drawn as its PDF as it stands, for staff, for the
// customer it was issued to, and for the email carrying it; another
// customer's is not found, and only a credit note is drawn.
func TestTheCreditNotePDF(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Summit Peak HOA")
	inv := w.invoice(t, c, "INV-2026-0432", 30000, 0)
	w.subscription(t, c, 12000, "2027-01-01")
	o := w.issue(t, creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0432", Reason: "Down a day", Amount: 10000,
		Taxable: true})
	if _, err := w.pays.CreditSent(t.Context(), w.db, sam, inv, c); err != nil {
		t.Fatal(err)
	}
	f, err := w.svc.PDF(t.Context(), "CN-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(f.Data, []byte("%PDF-")) || f.Name != "CN-2026-0001 Summit Peak HOA.pdf" || f.Pages != 1 {
		t.Errorf("drew %s, %d pages, starting %q", f.Name, f.Pages, f.Data[:8])
	}
	if f, err := w.svc.PortalPDF(t.Context(), c, "CN-2026-0001"); err != nil || !bytes.HasPrefix(f.Data, []byte("%PDF-")) {
		t.Errorf("the customer's PDF: %v", err)
	}
	_, err = w.svc.PortalPDF(t.Context(), w.customer(t, "Willow Creek"), "CN-2026-0001")
	refused(t, err, 404, "", `There is no credit note "CN-2026-0001"`)
	_, err = w.svc.PortalPDF(t.Context(), c, "CN-2026-0002")
	refused(t, err, 404, "", "There is no credit note")
	_, err = w.svc.PDF(t.Context(), "CN-2026-0002")
	refused(t, err, 404, "", "There is no credit note")
	// One kept as credit says when it comes off.
	w.issue(t, creditnotes.Input{Customer: c.Slug, Reason: "Kept", Amount: 2000})
	if f, err := w.svc.PDF(t.Context(), "CN-2026-0002"); err != nil || f.Pages != 1 {
		t.Errorf("the kept credit note's PDF: %v", err)
	}

	a, err := w.svc.Attachment(t.Context(), models.DocumentCreditNote, o.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "CN-2026-0001 Summit Peak HOA.pdf" || a.Type != "application/pdf" || !bytes.HasPrefix(a.Data, []byte("%PDF-")) ||
		a.Pages != 1 {
		t.Errorf("attached %s (%s), %d pages", a.Name, a.Type, a.Pages)
	}
	if _, err := w.svc.Attachment(t.Context(), models.LinkInvoice, o.Note.ID); err == nil ||
		!strings.Contains(err.Error(), "only a credit note is drawn") {
		t.Errorf("Attachment of an invoice = %v", err)
	}
	if _, err := w.svc.Attachment(t.Context(), models.DocumentCreditNote, 999); err == nil ||
		!strings.Contains(err.Error(), "find credit note 999 to draw") {
		t.Errorf("Attachment of a credit note there is not = %v", err)
	}
}

// Each statement a credit note's reading or issuing needs that fails fails
// it, saying what was being read or written, as no fault of the client's;
// and leaves nothing written.
func TestWhenTheDatabaseFails(t *testing.T) {
	type do func(w *world, c models.Customer) error
	issue := func(apply bool) do {
		return func(w *world, c models.Customer) error {
			_, err := w.svc.Issue(t.Context(), sam, creditnotes.Input{
				Customer: c.Slug, Invoice: "INV-2026-0432", Reason: "Down", Amount: 1000, Taxable: true, Apply: apply,
				Email: true,
			})
			return err
		}
	}
	one := func(w *world, _ models.Customer) error {
		_, err := w.svc.One(t.Context(), "CN-2026-0001")
		return err
	}
	// The second holds credit still: its page names the next invoice and
	// the one to apply it to now.
	open := func(w *world, _ models.Customer) error {
		_, err := w.svc.One(t.Context(), "CN-2026-0002")
		return err
	}
	pdf := func(w *world, _ models.Customer) error {
		_, err := w.svc.PDF(t.Context(), "CN-2026-0001")
		return err
	}
	list := func(w *world, c models.Customer) error {
		_, _, err := w.svc.List(t.Context(), creditnotes.ListOptions{Customer: c.Slug, Limit: 10})
		return err
	}
	figures := func(w *world, _ models.Customer) error {
		_, err := w.svc.Figures(t.Context())
		return err
	}
	holdings := func(w *world, _ models.Customer) error {
		_, err := w.svc.Holdings(t.Context())
		return err
	}
	workOut := func(w *world, c models.Customer) error {
		_, err := w.svc.WorkOut(t.Context(), creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0432"})
		return err
	}
	attach := func(w *world, _ models.Customer) error {
		var n models.CreditNote
		if err := w.db.Where("number = ?", "CN-2026-0001").Take(&n).Error; err != nil {
			return err
		}
		_, err := w.svc.Attachment(t.Context(), models.DocumentCreditNote, n.ID)
		return err
	}
	send := func(w *world, _ models.Customer) error {
		_, err := w.svc.SendAgain(t.Context(), sam, "CN-2026-0001")
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    do
		says  string
	}{
		{"the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, issue(false), "find the customer"},
		{"numbering it", testsupport.Fault{Op: testsupport.Query, Table: "counters"}, issue(false),
			"read the credit note count"},
		{"reading it for its email", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_taxes"}, issue(false),
			"find the tax on credit note CN-2026-0003"},
		{"the next number", testsupport.Fault{Op: testsupport.Query, Table: "counters"}, workOut, "read the counts"},
		{"the invoice", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, issue(false), "find INV-2026-0432"},
		{"keeping it", testsupport.Fault{Op: testsupport.Create, Table: "credit_notes"}, issue(false),
			"keep credit note CN-2026-0003"},
		{"its tax", testsupport.Fault{Op: testsupport.Create, Table: "credit_note_taxes"}, issue(false),
			"keep the tax on credit note CN-2026-0003"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, issue(false),
			"record credit_notes.issued"},
		{"applying it", testsupport.Fault{Op: testsupport.Create, Table: "credit_note_allocations"}, issue(true),
			"record the credit CN-2026-0003 applied"},
		{"reading it once applied", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes", After: 1},
			issue(true), "read credit note CN-2026-0003 once applied"},
		{"reading the invoice once credited", testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1},
			issue(true), "read INV-2026-0432 once credited"},
		{"whom it is emailed to", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, issue(false),
			"read the customers' people"},
		{"its email", testsupport.Fault{Op: testsupport.Create, Table: "emails"}, issue(false), "email"},
		{"the open invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, workOut,
			"find Summit Peak HOA's open invoices"},
		{"the credit note", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"}, one,
			"find credit note CN-2026-0001"},
		{"its customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, one,
			"find credit note CN-2026-0001's customer"},
		{"the invoice it was for", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, open,
			"find the invoices the credit went to"},
		{"the invoices it went to", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, one,
			"find the invoices the credit went to"},
		{"its taxes", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_taxes"}, one,
			"find the tax on credit note CN-2026-0001"},
		{"its shares", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_allocations"}, one,
			"find the credit applied from the credit notes"},
		{"the next invoice", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, open,
			"find the customers' next invoices"},
		{"its history", testsupport.Fault{Op: testsupport.Query, Table: "activity"}, open,
			"read credit note CN-2026-0002's history"},
		{"its emails", testsupport.Fault{Op: testsupport.Query, Table: "emails"}, one,
			"find the emails that carried credit note CN-2026-0001"},
		{"the invoice to apply it to", testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1}, open,
			"find an invoice to use the credit on"},
		{"drawing it", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_taxes"}, pdf,
			"find the tax on credit note CN-2026-0001"},
		{"drawing it to attach", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_taxes"}, attach,
			"find the tax on credit note CN-2026-0001"},
		{"the credit notes the credit came from", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes",
			After: 2}, list, "find the credit notes the credit came from"},
		{"counting them", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"}, list,
			"count the credit notes"},
		{"listing them", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes", After: 1}, list,
			"list the credit notes"},
		{"their customers", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, list,
			"find the credit notes' customers"},
		{"their shares", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_allocations"}, list,
			"find the credit applied from the credit notes"},
		{"the year's credit notes", testsupport.Fault{Op: testsupport.Row, Table: "credit_notes"}, figures,
			"add up this year's credit notes"},
		{"what they paid", testsupport.Fault{Op: testsupport.Row, Table: "credit_note_allocations"}, figures,
			"add up the credit this year's credit notes paid"},
		{"the payments' credit", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, figures,
			"find the account credit payments hold"},
		{"the credit notes' credit", testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"}, holdings,
			"find the credit notes holding credit"},
		{"the holders", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, holdings,
			"find the credit notes' customers"},
		{"the holders' next invoices", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, holdings,
			"find the customers' next invoices"},
		{"the holders' open invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, holdings,
			"find an invoice to use the credit on"},
		{"sending it again", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, send,
			"find credit note CN-2026-0001's customer"},
		{"the trail of sending it again", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, send,
			"record credit_notes.sent"},
		{"how it was applied", testsupport.Fault{Op: testsupport.Query, Table: "activity"}, list,
			"read how the credit was applied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Summit Peak HOA")
			inv := w.invoice(t, c, "INV-2026-0432", 30000, 0)
			w.subscription(t, c, 12000, "2027-01-01")
			w.issue(t, creditnotes.Input{Customer: c.Slug, Reason: "Down a day", Amount: 2000})
			w.overpaid(t, c, "PAY-2026-0001", "2026-11-01", 500)
			if _, err := w.pays.CreditSent(t.Context(), w.db, sam, inv, c); err != nil {
				t.Fatal(err)
			}
			w.issue(t, creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0432", Reason: "Down again", Amount: 9000})
			var notes, emails int64
			w.db.Model(&models.CreditNote{}).Count(&notes)
			w.db.Model(&models.Email{}).Count(&emails)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, c)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			var notesAfter, emailsAfter int64
			w.db.Model(&models.CreditNote{}).Count(&notesAfter)
			w.db.Model(&models.Email{}).Count(&emailsAfter)
			if notesAfter != notes || emailsAfter != emails {
				t.Errorf("a failed statement left %d credit notes and %d emails, from %d and %d", notesAfter,
					emailsAfter, notes, emails)
			}
		})
	}
}

// A credit note's history tells only of what it gave: an entry about one of
// its invoices that names only a payment's credit, or that cannot be read,
// is left out, and its shares say how each came.
func TestHistoryTellsOnlyWhatItGave(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Summit Peak HOA")
	w.overpaid(t, c, "PAY-2026-0001", "2026-11-01", 2500)
	w.issue(t, creditnotes.Input{Customer: c.Slug, Reason: "Down a day", Amount: 15000})
	inv := w.invoice(t, c, "INV-2026-0500", 20000, 0)
	if _, err := w.pays.ApplyCredit(t.Context(), sam, "INV-2026-0500", 1000); err != nil {
		t.Fatal(err)
	}
	w.clock = now.Add(time.Hour)
	if _, err := w.pays.ApplyCredit(t.Context(), sam, "INV-2026-0500", 5000); err != nil {
		t.Fatal(err)
	}
	unread := models.Activity{
		OccurredAt: now.Add(2 * time.Hour), ActorKind: models.ActorSystem, ActorName: "BillCycle",
		Action: payments.ActionCreditApplied, Details: "{", CustomerID: &c.ID, SubjectKind: models.SubjectInvoice,
		SubjectID: &inv.ID,
	}
	if err := w.db.Create(&unread).Error; err != nil {
		t.Fatal(err)
	}
	o := w.one(t, "CN-2026-0001")
	var said []string
	for _, h := range o.History {
		said = append(said, h.Action+" "+h.Details)
	}
	want := []string{
		payments.ActionCreditApplied + ` {"amount":3500,"how":"staff","invoice":"INV-2026-0500"}`,
		creditnotes.ActionIssued + ` {"amount":15000,"currency":"USD","customer":"Summit Peak HOA","number":"CN-2026-0001","reason":"Down a day"}`,
	}
	if !slices.Equal(said, want) {
		t.Errorf("history\n%q, want\n%q", said, want)
	}
	if len(o.Applied) != 1 || o.Applied[0].Amount != 3500 || o.Applied[0].How != payments.CreditByStaff {
		t.Errorf("applied %+v", o.Applied)
	}
}
