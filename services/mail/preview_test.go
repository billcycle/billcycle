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
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// toAP is m to Harbor & Pine's accounts payable as well, as an invoice goes
// to everyone the customer's invoices go to.
func toAP(m Message) Message {
	m.To = mail.Address{Name: "Accounts payable", Address: "ap@harborpine.example"}
	return m
}

// Preview with offers the kind's last ten sendings, the newest first, each
// once however many addresses it went to, with the addresses, the customer
// and the number it was about; never an email that did not keep what it was
// written from, nor one of another kind.
func TestPreviewWithOffersTheLastSendings(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	if got, err := s.Samples(t.Context(), TemplateOverdue); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Samples = %v, %v; want none, as a list", got, err)
	}
	c, inv := h.harbor(models.InvoiceDue)
	// Eleven sendings, a minute apart, each to two addresses.
	var first uint64
	for i := range 11 {
		h.now = start.Add(time.Duration(i) * time.Minute)
		id := h.queue(overdueEmail(c, inv))
		h.queue(toAP(overdueEmail(c, inv)))
		if i == 10 {
			first = id
		}
	}
	h.queue(invoiceEmail(c, inv, 1))
	old := models.Email{Template: TemplateOverdue, Language: "en", ToAddress: "dana@harborpine.example", Subject: "Overdue",
		ParamsSealed: "x", Status: models.EmailSent, CreatedAt: h.now.Add(time.Hour), UpdatedAt: h.now}
	if err := h.db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}

	got, err := s.Samples(t.Context(), TemplateOverdue)
	if err != nil || len(got) != maxSamples {
		t.Fatalf("Samples = %d, %v; want %d", len(got), err, maxSamples)
	}
	want := Sample{ID: first, At: start.Add(10 * time.Minute), To: []string{"dana@harborpine.example", "ap@harborpine.example"},
		Customer: "Harbor & Pine Dental", Number: "INV-2026-0042"}
	if g := got[0]; g.ID != want.ID || !g.At.Equal(want.At) || !slices.Equal(g.To, want.To) || g.Customer != want.Customer ||
		g.Number != want.Number {
		t.Fatalf("the newest = %+v, want %+v", g, want)
	}
	if last := got[maxSamples-1]; !last.At.Equal(start.Add(time.Minute)) {
		t.Fatalf("the oldest offered went at %v, want the second sending's", last.At)
	}

	if _, err := s.Samples(t.Context(), "no_such_email"); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("Samples(no_such_email) = %v, want not found", err)
	}
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Row, Table: "emails"})
	if _, err := s.Samples(t.Context(), TemplateOverdue); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.HasPrefix(err.Error(), "read the last overdue emails: ") {
		t.Fatalf("Samples = %v, want the database's failure", err)
	}
}

// A sample is named by the number of its document as it is now, or else by
// the one its email was written with.
func TestASampleIsNamedByItsNumber(t *testing.T) {
	tests := []struct {
		name string
		l    Listed
		want string
	}{
		{"an invoice", Listed{About: About{InvoiceNumber: "INV-2026-0042"}, Email: models.Email{
			Kept: map[string]any{"number": "INV-2026-0041"}}}, "INV-2026-0042"},
		{"a credit note", Listed{About: About{CreditNoteNumber: "CN-2026-0003"}}, "CN-2026-0003"},
		{"a quote", Listed{About: About{QuoteNumber: "QUO-2026-0090"}}, "QUO-2026-0090"},
		{"an invoice it does not carry", Listed{Email: models.Email{Kept: map[string]any{"number": "INV-2026-0434"}}},
			"INV-2026-0434"},
		{"a receipt", Listed{Email: models.Email{Kept: map[string]any{"receipt": "RCT-2026-0415"}}}, "RCT-2026-0415"},
		{"a bank payment", Listed{Email: models.Email{Kept: map[string]any{"number": "", "payment": "PAY-2026-0416"}}},
			"PAY-2026-0416"},
		{"nothing", Listed{Email: models.Email{Kept: map[string]any{"number": 7}}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := numberOf(tt.l); got != tt.want {
				t.Errorf("numberOf = %q, want %q", got, tt.want)
			}
		})
	}
}

// The preview writes the template as it is typed: from an email of its kind
// that was sent, its links leading nowhere and its custom fields as they are
// now; or, for a kind never sent, with each variable by its name, the
// business's own and its look's but for. The subject typed in an invoice's
// window is the email's, and the preview shows the template's.
func TestThePreviewIsWritten(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	c, inv := h.harbor(models.InvoiceDue)
	h.addFields(models.CustomField{RecordKind: models.FieldOnInvoice, Name: "PO number", VarName: "po_number",
		Kind: models.FieldText, InEmails: true})
	var po models.CustomField
	if err := h.db.Where("var_name = ?", "po_number").Take(&po).Error; err != nil {
		t.Fatal(err)
	}
	if err := h.db.Create(&models.CustomValue{FieldID: po.ID, RecordID: inv.ID, Value: "PO-4471", UpdatedAt: start}).Error; err != nil {
		t.Fatal(err)
	}
	overdue := h.queue(overdueEmail(c, inv))
	invoice := h.queue(invoiceEmail(c, inv, 1))
	withPO := drawn(t)
	withPO.HTML = strings.Replace(withPO.HTML, "<p>{{late_fee.notice}}</p>", "<p>PO {{invoice.po_number}}</p>", 1)

	tests := []struct {
		name    string
		kind    string
		draft   Draft
		sample  uint64
		subject string
		has     []string
	}{
		{"never sent", TemplateOverdue, withPO, 0, "Overdue: invoice was due {{invoice.due_date}}", []string{
			`<html lang="en">`, "<p>Hello {{contact.first_name}},</p>", "<p>Invoice {{invoice.number}}, for {{invoice.title}}, was due",
			"<p>PO {{invoice.po_number}}</p>", `<a href="#" style="background:#2f5bff;color:#ffffff;`, "<p>Fjord Works</p>",
			"Fjord Works · 200 Main Street, Suite 4, Springfield, VT 05156",
		}},
		{"from an email sent", TemplateOverdue, withPO, overdue, "Overdue: invoice was due Nov 24, 2026", []string{
			"<p>Hello Dana,</p>", "<p>Invoice INV-2026-0042, for Front desk refresh, was due", "<p>PO PO-4471</p>",
			`<a href="#" style="background:#2f5bff;`,
		}},
		{"an invoice, whose subject was typed", TemplateInvoice, Draft{"Invoice {{invoice.number}}",
			`<div>{{email.message}}</div><a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`}, invoice,
			"Invoice INV-2026-0042", []string{">Here is invoice INV-2026-0042, for Front desk refresh.<br>", `<a href="#">Pay</a>`}},
		{"a message and a list, by name", TemplateAutopayRemoved, Draft{"Removed",
			`<p>{{email.why}}</p>{{#autopay.invoices}}<p>{{number}} {{amount}}</p>{{/autopay.invoices}}` +
				`<a href="{{customer.methods_url}}">Methods</a>{{brand.powered_by}}`}, 0,
			"Removed", []string{"<p>{{email.why}}</p><p>{{number}} {{amount}}</p>", `<a href="#">Methods</a>`}},
		{"a message by name", TemplateInvoice, Draft{"Invoice", `{{email.message}}<a href="{{invoice.pay_url}}">Pay</a>` +
			`{{brand.powered_by}}`}, 0, "Invoice", []string{`{{email.message}}<a href="#">Pay</a>`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.Preview(t.Context(), tt.kind, "en", tt.draft, tt.sample)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != tt.subject {
				t.Errorf("subject = %q, want %q", got.Subject, tt.subject)
			}
			for _, want := range tt.has {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("the HTML has no %s:\n%s", want, got.HTML)
				}
			}
		})
	}

	// Nothing is saved, and nothing queued.
	if rows := h.kept(); len(rows) != 0 {
		t.Fatalf("saved %+v", rows)
	}
	var n int64
	if err := h.db.Model(&models.Email{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("%d emails, %v; want the two queued", n, err)
	}
}

// The preview refuses what Save would, naming the line, and an email it
// cannot be filled in from: one of another kind, one there is none of, and
// one that did not keep what it was written from.
func TestThePreviewIsRefused(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	c, inv := h.harbor(models.InvoiceDue)
	invoice := h.queue(invoiceEmail(c, inv, 1))
	old := models.Email{Template: TemplateOverdue, Language: "en", ToAddress: "dana@harborpine.example", Subject: "Overdue",
		ParamsSealed: "x", Status: models.EmailSent, CreatedAt: start, UpdatedAt: start}
	if err := h.db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	unknown := drawn(t)
	unknown.HTML = strings.Replace(unknown.HTML, "{{late_fee.notice}}", "{{invoice.po_number}}", 1)
	tests := []struct {
		name   string
		kind   string
		lang   string
		draft  Draft
		sample uint64
		code   apierr.Code
		says   string
	}{
		{"a variable the email does not know", TemplateOverdue, "en", unknown, 0, apierr.CodeValidation,
			"The HTML, line 10: {{invoice.po_number}} is not a variable this email knows."},
		{"an email of another kind", TemplateOverdue, "en", drawn(t), invoice, apierr.CodeNotFound,
			fmt.Sprintf("There is no overdue email %d to fill the template in from.", invoice)},
		{"an email there is none of", TemplateOverdue, "en", drawn(t), 9999, apierr.CodeNotFound,
			"There is no overdue email 9999 to fill the template in from."},
		{"an email that kept nothing", TemplateOverdue, "en", drawn(t), old.ID, apierr.CodeNotFound,
			fmt.Sprintf("What email %d said was not kept", old.ID)},
		{"an email there is no kind of", "no_such_email", "en", drawn(t), 0, apierr.CodeNotFound, `There is no email "no_such_email".`},
		{"a language BillCycle does not write", TemplateOverdue, "es", drawn(t), 0, apierr.CodeNotFound,
			`BillCycle writes no emails in "es".`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Preview(t.Context(), tt.kind, tt.lang, tt.draft, tt.sample)
			if ae, ok := apierr.As(err); !ok || ae.Code != tt.code || !strings.HasPrefix(ae.Message, tt.says) {
				t.Fatalf("Preview = %v, want %s saying %q", err, tt.code, tt.says)
			}
		})
	}
}

// A preview that cannot be written for want of the database, or of how the
// business looks, is the server's failure.
func TestThePreviewCannotBeWritten(t *testing.T) {
	tests := []struct {
		name   string
		fault  testsupport.Fault
		sample bool
		says   string
	}{
		{"the custom fields", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, false,
			"read the custom fields in emails: "},
		{"the email", testsupport.Fault{Op: testsupport.Query, Table: "emails"}, true, "read email "},
		{"what its records hold", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 1}, true,
			"read the custom fields in emails: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			c, inv := h.harbor(models.InvoiceDue)
			var sample uint64
			if tt.sample {
				sample = h.queue(overdueEmail(c, inv))
			}
			testsupport.Fail(t, h.db, tt.fault)
			_, err := h.templates().Preview(t.Context(), TemplateOverdue, "en", drawn(t), sample)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), tt.says) {
				t.Fatalf("Preview = %v, want the database's failure, saying %q", err, tt.says)
			}
		})
	}

	h := newHarness(t)
	failed := errors.New("the database is away")
	r, err := NewRenderer("https://billing.fjord.example", fjordWorks, looks{err: failed})
	if err != nil {
		t.Fatal(err)
	}
	s := NewTemplates(h.db, r, h.worker, TemplatesOptions{}, testsupport.Logger())
	if _, err := s.Preview(t.Context(), TemplateOverdue, "en", drawn(t), 0); !errors.Is(err, failed) {
		t.Fatalf("Preview = %v, want the failure", err)
	}
}

// A test sends the template as it is typed, written as the preview writes
// it, at once, to the address of whoever tries it, from the business as
// Sending mail says email leaves: nothing is saved, queued or recorded. A
// server that will not take it is a result, saying why.
func TestATemplateIsTested(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	c, inv := h.harbor(models.InvoiceDue)
	sample := h.queue(overdueEmail(c, inv))

	got, err := s.Test(t.Context(), sam, " sam@fjord.example ", TemplateOverdue, "en", drawn(t), sample)
	if err != nil || got != (Tried{To: "sam@fjord.example", Sent: true}) {
		t.Fatalf("Test = %+v, %v; want it sent", got, err)
	}
	if n := h.sender.count(); n != 1 {
		t.Fatalf("%d sent, want the test", n)
	}
	e := h.sender.sent[0]
	if e.To != (mail.Address{Name: "Sam Ortiz", Address: "sam@fjord.example"}) || e.From.Address != "billing@fjord.example" ||
		e.ReplyTo != "replies@fjord.example" || e.Subject != "Overdue: invoice was due Nov 24, 2026" ||
		!strings.Contains(e.HTML, "<p>Hello Dana,</p>") || !strings.Contains(e.Text, "Hello Dana,") {
		t.Fatalf("sent %+v", e)
	}
	var n int64
	if err := h.db.Model(&models.Email{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("%d emails, %v; want only the sample", n, err)
	}
	if rows, entries := h.kept(), h.entries(ActionTemplateChanged); len(rows) != 0 || len(entries) != 0 {
		t.Fatalf("saved %+v and recorded %v", rows, entries)
	}

	// The server refuses it.
	h.sender.fail = []error{errors.New("550 5.1.1 sam@fjord.example: mailbox unavailable")}
	got, err = s.Test(t.Context(), sam, "sam@fjord.example", TemplateOverdue, "en", drawn(t), 0)
	if err != nil || got != (Tried{To: "sam@fjord.example", Problem: "550 5.1.1 sam@fjord.example: mailbox unavailable"}) {
		t.Fatalf("Test = %+v, %v; want why it was not sent", got, err)
	}

	unknown := drawn(t)
	unknown.Subject = "{{invoice.gone}}"
	for _, tt := range []struct {
		name  string
		to    string
		kind  string
		draft Draft
		code  apierr.Code
	}{
		{"no address", "", TemplateOverdue, drawn(t), apierr.CodeValidation},
		{"an address with a name", "Sam Ortiz <sam@fjord.example>", TemplateOverdue, drawn(t), apierr.CodeValidation},
		{"a template refused", "sam@fjord.example", TemplateOverdue, unknown, apierr.CodeValidation},
		{"an email there is none of", "sam@fjord.example", "no_such_email", drawn(t), apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Test(t.Context(), sam, tt.to, tt.kind, "en", tt.draft, 0); !isCode(err, tt.code) {
				t.Fatalf("Test = %v, want %s", err, tt.code)
			}
		})
	}

	// With nowhere for email to go, nothing is tried.
	h.worker.Configure(Delivery{})
	if _, err := s.Test(t.Context(), sam, "sam@fjord.example", TemplateOverdue, "en", drawn(t), 0); !isCode(err, apierr.CodeConflict) {
		t.Fatalf("Test = %v, want a conflict", err)
	}
	if n := h.sender.count(); n != 1 {
		t.Fatalf("%d sent, want only the first test", n)
	}
}
