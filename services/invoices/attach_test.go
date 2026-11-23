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

package invoices_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// carries says, for each invoice email in the outbox, the first first,
// whether it carries the invoice's PDF.
func (w *world) carries(t *testing.T) []bool {
	t.Helper()
	var rows []models.Email
	if err := w.db.Where("template = ?", "invoice").Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]bool, len(rows))
	for i, r := range rows {
		out[i] = r.AttachPDF
	}
	return out
}

// choose is a send window that says whether the email carries the PDF.
func choose(in invoices.SendInput, attach bool) invoices.SendInput {
	in.AttachPDF = &attach
	return in
}

// The email carries the invoice's PDF as the send window says, or, where it
// says nothing, as Settings › Invoices & quotes does, which is what the
// window offers.
func TestAnEmailCarriesThePDFAsTheWindowSays(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	w.rules.v.Invoicing.AttachPDF = true

	d := w.make(t, redesign(c))
	if o, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || !o.AttachPDF {
		t.Errorf("offered %+v, %v; want the PDF attached, as Settings says", o, err)
	}
	sent, err := w.svc.Send(t.Context(), sam, d.Invoice.ID, letter("billing@kestrel.example"))
	if err != nil {
		t.Fatal(err)
	}
	number := *sent.Invoice.Number
	if _, err := w.svc.Send(t.Context(), sam, w.make(t, redesign(c)).Invoice.ID, choose(letter("billing@kestrel.example"), false)); err != nil {
		t.Fatal(err)
	}
	w.rules.v.Invoicing.AttachPDF = false
	if o, err := w.svc.OutgoingSent(t.Context(), number); err != nil || o.AttachPDF {
		t.Errorf("offered again %+v, %v; want nothing attached, as Settings now says", o, err)
	}
	if _, err := w.svc.SendAgain(t.Context(), sam, number, letter("ap@kestrel.example")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.SendAgain(t.Context(), sam, number, choose(letter("ap@kestrel.example"), true)); err != nil {
		t.Fatal(err)
	}
	if got := w.carries(t); len(got) != 4 || !got[0] || got[1] || got[2] || !got[3] {
		t.Errorf("the emails carry the PDF: %v, want [true false false true]", got)
	}
}

// A send scheduled for later carries the PDF as its window said, which the
// window offers again while it waits, whatever Settings comes to say.
func TestASendLaterCarriesThePDFAsItsWindowSaid(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(w.fields(t)))
	in := later("2026-12-09T08:00", "billing@kestrel.example")
	in.SendInput = choose(in.SendInput, true)
	if _, err := w.svc.Schedule(t.Context(), sam, d.Invoice.ID, in); err != nil {
		t.Fatal(err)
	}
	if s := w.scheduled(t); len(s) != 1 || !s[0].AttachPDF {
		t.Fatalf("scheduled %+v", s)
	}
	if o, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || !o.AttachPDF {
		t.Errorf("offered while it waits %+v, %v", o, err)
	}
	w.clock = tomorrow
	if made := w.sendDue(t); made != 1 {
		t.Fatalf("made %d sends", made)
	}
	if got := w.carries(t); len(got) != 1 || !got[0] {
		t.Errorf("the email sent later carries the PDF: %v", got)
	}
}

// A fresh link for one that ran out carries the PDF as Settings says; an
// invoice sent again from Emails carries it as the email that failed did.
func TestAFreshOrResentEmailCarriesThePDF(t *testing.T) {
	w := newWorld(t)
	_, sent, failed := w.bounced(t)
	if failed.AttachPDF {
		t.Fatal("the bounced email carried the PDF")
	}
	if err := w.db.Model(&models.Email{}).Where("id = ?", failed.ID).Update("attach_pdf", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Resend(t.Context(), sam, failed.ID, "ap@kestrel.example", false); err != nil {
		t.Fatal(err)
	}
	w.rules.v.Invoicing.AttachPDF = true
	link := w.linksOf(t, sent.Invoice.ID)[0]
	w.clock = link.ExpiresAt.UTC()
	if _, err := w.svc.Renew(t.Context(), w.links.Token(link)); err != nil {
		t.Fatal(err)
	}
	if got := w.carries(t); len(got) != 3 || got[0] != true || !got[1] || !got[2] {
		t.Errorf("the emails carry the PDF: %v, want [true true true]", got)
	}
}

// The worker has a sent invoice drawn as the PDF its email carries, under
// the name Settings gives; nothing else is drawn.
func TestAttachment(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	w.rules.v.Invoicing.PDFName = "{number} {customer}.pdf"
	a, err := w.svc.Attachment(t.Context(), models.LinkInvoice, d.Invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != number+" Kestrel Law.pdf" || a.Type != "application/pdf" || a.Pages != 1 || !bytes.HasPrefix(a.Data, []byte("%PDF-")) {
		t.Errorf("drew %q, %s, %d pages", a.Name, a.Type, a.Pages)
	}
	draft := w.make(t, redesign(&d.Customer))
	for name, c := range map[string]struct {
		kind string
		id   uint64
		says string
	}{
		"an estimate":    {"estimate", d.Invoice.ID, `draw a "estimate": only an invoice and a statement are drawn`},
		"no invoice":     {models.LinkInvoice, 9999, "find invoice 9999 to draw"},
		"a draft unsent": {models.LinkInvoice, draft.Invoice.ID, "to draw"},
	} {
		if _, err := w.svc.Attachment(t.Context(), c.kind, c.id); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: Attachment = %v, want it to say %q", name, err, c.says)
		}
	}
}
