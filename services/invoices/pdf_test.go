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
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// drawer is the documents service as the invoices service sees it: it keeps
// what it is asked to draw, and draws it with the real one, or fails with
// err.
type drawer struct {
	real       invoices.Documents
	asked      []documents.Invoice
	statements []documents.Statement
	opts       []documents.Options
	err        error
}

func (d *drawer) Invoice(inv documents.Invoice, opt documents.Options) (*documents.File, error) {
	d.asked, d.opts = append(d.asked, inv), append(d.opts, opt)
	if d.err != nil {
		return nil, d.err
	}
	return d.real.Invoice(inv, opt)
}

func (d *drawer) LateFeeTerms(l utils.Locale, days int, r models.SentLateFee, currency string) string {
	return d.real.LateFeeTerms(l, days, r, currency)
}

func (d *drawer) DepositLine(lang, title string, percent int, number string) (string, string) {
	return d.real.DepositLine(lang, title, percent, number)
}

func (d *drawer) Method(lang string, p models.Payment) string {
	return d.real.Method(lang, p)
}

func (d *drawer) Statement(st documents.Statement, opt documents.Options) (*documents.File, error) {
	d.statements, d.opts = append(d.statements, st), append(d.opts, opt)
	if d.err != nil {
		return nil, d.err
	}
	return d.real.Statement(st, opt)
}

// drawing puts a drawer in place of w's documents.
func (w *world) drawing() *drawer {
	d := &drawer{real: w.sending.Documents}
	w.sending.Documents = d
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Paying: w.payments}, testsupport.Logger())
	return d
}

// sentToKestrel is an invoice for the redesign sent to Kestrel Law, and its
// number.
func (w *world) sentToKestrel(t *testing.T) (*invoices.Draft, string) {
	t.Helper()
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(w.fields(t)))
	return d, *w.send(t, d, "billing@kestrel.example").Invoice.Number
}

func TestPDF(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	w.rules.v.Invoicing.PaperSize, w.rules.v.Invoicing.Stamps, w.rules.v.Invoicing.PDFName = "a4", true, "{number} {customer}.pdf"
	drawn := w.drawing()

	f, err := w.svc.PDF(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != number+" Kestrel Law.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) {
		t.Errorf("the PDF is %q, %d pages", f.Name, f.Pages)
	}
	// It is drawn from what the invoice said when it was sent, with its
	// lines and its taxes, standing where it stands today, as Settings
	// says documents are drawn now.
	got := drawn.asked[0]
	if got.Invoice.Number == nil || *got.Invoice.Number != number || got.Invoice.SentAs == nil || len(got.Lines) != len(d.Lines) ||
		len(got.Taxes) != 2 || got.Standing != models.InvoiceDue {
		t.Errorf("drew %+v", got)
	}
	want := documents.Options{Paper: "a4", Stamps: true, Name: "{number} {customer}.pdf"}
	if opt := drawn.opts[0]; !reflect.DeepEqual(opt, want) {
		t.Errorf("drew it with %+v", opt)
	}
	// After its due day it is overdue, and once voided, void.
	w.clock = now.AddDate(0, 2, 0)
	if _, err := w.svc.PDF(t.Context(), number); err != nil || drawn.asked[1].Standing != models.InvoiceOverdue {
		t.Errorf("after its due day, PDF = %v, standing %q", err, drawn.asked[1].Standing)
	}
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.PDF(t.Context(), number); err != nil || drawn.asked[2].Standing != models.InvoiceVoid {
		t.Errorf("voided, PDF = %v, standing %q", err, drawn.asked[2].Standing)
	}

	// A number that is no invoice's is not found; a draft has none.
	if _, err := w.svc.PDF(t.Context(), "INV-2026-9999"); !coded(err, apierr.CodeNotFound) {
		t.Errorf("PDF of no invoice = %v", err)
	}
	// What the documents cannot draw is the server's failure, as it says.
	drawn.err = errors.New("no ink")
	if _, err := w.svc.PDF(t.Context(), number); !errors.Is(err, drawn.err) {
		t.Errorf("PDF = %v, want the drawing's failure", err)
	}
}

func TestLinkPDF(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	link := w.linksOf(t, d.Invoice.ID)[0]
	drawn := w.drawing()

	// The link's invoice is drawn, and nothing is recorded: opening the
	// page that offers the PDF was the view.
	before := w.snapshot(t)
	f, err := w.svc.LinkPDF(t.Context(), w.links.Token(link))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != number+".pdf" || *drawn.asked[0].Invoice.Number != number || drawn.asked[0].Standing != models.InvoiceDue {
		t.Errorf("the link's PDF is %q, of %v", f.Name, drawn.asked[0].Invoice.Number)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("drawing the link's PDF changed what was there:\nbefore %s\nafter  %s", before, after)
	}
	// A void invoice's link still draws it, as the page still shows it.
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.LinkPDF(t.Context(), w.links.Token(link)); err != nil || drawn.asked[1].Standing != models.InvoiceVoid {
		t.Errorf("a void invoice's link: LinkPDF = %v, standing %q", err, drawn.asked[1].Standing)
	}
	// A token that opens nothing is not found; a link that has run out is
	// refused, as its page is.
	if _, err := w.svc.LinkPDF(t.Context(), "nothing"); !coded(err, apierr.CodeNotFound) {
		t.Errorf("LinkPDF of nothing = %v", err)
	}
	w.clock = link.ExpiresAt.UTC()
	if _, err := w.svc.LinkPDF(t.Context(), w.links.Token(link)); !coded(err, apierr.CodeLinkExpired) {
		t.Errorf("LinkPDF of a link that has run out = %v", err)
	}
	if len(drawn.asked) != 2 {
		t.Errorf("drew %d PDFs, want 2", len(drawn.asked))
	}
}
