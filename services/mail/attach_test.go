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

package mail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// pdfs draws the PDFs emails carry as the invoices do, from a table of files
// by invoice, or fails with err; it keeps what it was asked for.
type pdfs struct {
	files map[uint64]*Attachment
	err   error
	asked []string
}

func (p *pdfs) Attachment(_ context.Context, kind string, id uint64) (*Attachment, error) {
	p.asked = append(p.asked, fmt.Sprintf("%s %d", kind, id))
	if p.err != nil {
		return nil, p.err
	}
	return p.files[id], nil
}

// carrying is the email that sends invoice id to Harbor & Pine, with its PDF
// when attach says.
func carrying(id uint64, attach bool) Message {
	customer := uint64(3)
	return Message{
		Template: TemplateInvoice, To: mail.Address{Name: "Ana Ruiz", Address: "ana@harborpine.example"},
		Params: invoiceSample(), CustomerID: &customer, Document: &Document{Kind: "invoice", ID: id, AttachPDF: attach},
	}
}

// An email that carries its invoice's PDF has it drawn when it goes, and
// keeps the file's name and pages; one that does not carries nothing.
func TestAnEmailCarriesItsInvoicesPDF(t *testing.T) {
	h := newHarness(t)
	long := strings.Repeat("Harbor & Pine Dental, Family and Cosmetic Dentistry ", 6) + ".pdf"
	drawn := &pdfs{files: map[uint64]*Attachment{
		7: {Name: "INV-2026-0007 Harbor & Pine Dental.pdf", Type: "application/pdf", Data: []byte("%PDF-1.7"), Pages: 2},
		8: {Name: long, Type: "application/pdf", Data: []byte("%PDF-1.7"), Pages: 1},
	}}
	h.worker.DrawWith(drawn)
	carrying, plain, longer := h.queue(carrying(7, true)), h.queue(carrying(7, false)), h.queue(carrying(8, true))
	h.run()

	if len(h.sender.sent) != 3 || len(h.sender.sent[0].Attachments) != 1 || len(h.sender.sent[1].Attachments) != 0 ||
		h.sender.sent[0].Attachments[0].Name != "INV-2026-0007 Harbor & Pine Dental.pdf" {
		t.Fatalf("sent %+v", h.sender.sent)
	}
	if e := h.email(carrying); e.Status != models.EmailSent || !e.AttachPDF || e.AttachedName != "INV-2026-0007 Harbor & Pine Dental.pdf" ||
		e.AttachedPages != 2 {
		t.Errorf("the email that carried the PDF = %+v", e)
	}
	if e := h.email(plain); e.Status != models.EmailSent || e.AttachPDF || e.AttachedName != "" || e.AttachedPages != 0 {
		t.Errorf("the email that carried nothing = %+v", e)
	}
	// A file name too long for its column is kept cut to fit.
	if e := h.email(longer); len(e.AttachedName) > models.MaxAttachedName || !strings.HasPrefix(long, e.AttachedName) {
		t.Errorf("the long name was kept as %q", e.AttachedName)
	}
	if strings.Join(drawn.asked, ", ") != "invoice 7, invoice 8" {
		t.Errorf("drew %q", drawn.asked)
	}
}

// An email whose PDF cannot be drawn is not handed to the server. With
// nothing to draw it at all, it fails for good; a drawing that fails is
// tried again, as drawing reads the database, until the email is given up
// on.
func TestAnEmailWhosePDFCannotBeDrawn(t *testing.T) {
	h := newHarness(t)
	id := h.queue(carrying(7, true))
	h.run()
	if e := h.email(id); e.Status != models.EmailFailed || !strings.Contains(e.LastError, "nothing here draws one") || h.sender.count() != 0 {
		t.Errorf("with nothing to draw it, the email = %+v", e)
	}

	h = newHarness(t)
	h.worker.DrawWith(&pdfs{err: errors.New("the invoice's lines could not be read")})
	id = h.queue(carrying(7, true))
	p, err := h.worker.RunOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	e := h.email(id)
	if p.Tried != 0 || e.Status != models.EmailQueued || e.LastError != "draw its PDF: the invoice's lines could not be read" ||
		h.sender.count() != 0 {
		t.Errorf("a drawing that failed: the pass = %+v, the email = %+v", p, e)
	}
	h.now = h.now.Add(25 * time.Hour)
	h.run()
	if e := h.email(id); e.Status != models.EmailFailed ||
		e.LastError != "gave up after trying for 24 hours: draw its PDF: the invoice's lines could not be read" {
		t.Errorf("given up on, the email = %+v", e)
	}
}

// Drawers hand each kind of document to what draws that kind, and say that
// nothing draws a kind none of them does.
func TestDrawers(t *testing.T) {
	invoices, receipts := &pdfs{}, &pdfs{}
	d := Drawers{models.LinkInvoice: invoices, models.LinkReceipt: receipts}
	if _, err := d.Attachment(t.Context(), models.LinkReceipt, 7); err != nil {
		t.Fatal(err)
	}
	if len(receipts.asked) != 1 || receipts.asked[0] != "receipt 7" || len(invoices.asked) != 0 {
		t.Errorf("the receipt was drawn by %v and %v", receipts.asked, invoices.asked)
	}
	if _, err := d.Attachment(t.Context(), "estimate", 7); err == nil || !strings.Contains(err.Error(), `draw a "estimate": nothing draws one`) {
		t.Errorf("Attachment = %v", err)
	}
}
