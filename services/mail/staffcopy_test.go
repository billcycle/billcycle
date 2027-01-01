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
	"bytes"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

const books = "books@fjord.example"

// copying is a harness whose business has email to customers copied to its
// books, with admin at an address of its own.
func copying(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.worker.admin = "https://admin.fjord.example"
	d := h.delivery()
	d.CopyTo = books
	h.worker.Configure(d)
	return h
}

// The copy of an invoice's email is the email but for its links, which open
// the invoice in admin: the customer's own would count as them reading it.
func TestStaffAreSentACopy(t *testing.T) {
	h := copying(t)
	c, inv := h.harbor(models.InvoiceDue)
	m := invoiceEmail(c, inv, 1)
	m.Document.AttachPDF = true
	h.worker.DrawWith(&pdfs{files: map[uint64]*Attachment{
		inv.ID: {Name: "INV-2026-0042.pdf", Type: "application/pdf", Data: []byte("%PDF-1.7"), Pages: 1},
	}})
	id := h.queue(m)
	h.run()

	if len(h.sender.sent) != 2 {
		t.Fatalf("sent %d messages, want the email and its copy", len(h.sender.sent))
	}
	link := invoiceSample()["link"].(string)
	email, staffs := h.sender.sent[0], h.sender.sent[1]
	if email.CopyFor != "" || email.recipient() != "dana@harborpine.example" || !strings.Contains(email.HTML, link) {
		t.Errorf("the email went for %q, saying %q", email.recipient(), email.HTML)
	}
	if staffs.recipient() != books || staffs.To != email.To || staffs.From != email.From || staffs.Subject != email.Subject ||
		staffs.ReplyTo != email.ReplyTo || len(staffs.Attachments) != 1 {
		t.Errorf("the copy = %+v", staffs)
	}
	const page = "https://admin.fjord.example/invoices/INV-2026-0042"
	for what, said := range map[string]string{"HTML": staffs.HTML, "text": staffs.Text} {
		if strings.Contains(said, link) || !strings.Contains(said, page) {
			t.Errorf("the copy's %s opens the customer's link, or not admin's page: %q", what, said)
		}
	}
	if got := strings.Join(h.tries(id), "; "); got != "sent: 250 2.0.0 Ok: queued as FAKE42; copied: "+books {
		t.Errorf("the email's history = %q", got)
	}
}

// What is not copied: anything while no address is named, a way in, an email
// to staff, and one the address had itself.
func TestWhatIsNotCopied(t *testing.T) {
	to := func(template, address string) *models.Email {
		return &models.Email{Template: template, ToAddress: address}
	}
	for _, tt := range []struct {
		name string
		to   string
		m    *models.Email
		want bool
	}{
		{"an invoice", books, to(TemplateInvoice, "dana@harborpine.example"), true},
		{"a statement", books, to(TemplateStatement, "dana@harborpine.example"), true},
		{"with no address", "", to(TemplateInvoice, "dana@harborpine.example"), false},
		{"a sign-in link", books, to(TemplateSignInLink, "dana@harborpine.example"), false},
		{"a support code", books, to(TemplateSupportCode, "dana@harborpine.example"), false},
		{"a notice to staff", books, to(TemplateQuoteDecided, "lee@fjord.example"), false},
		{"the test", books, to(TemplateTest, "lee@fjord.example"), false},
		{"a kind that is no more", books, to("telegram", "dana@harborpine.example"), false},
		{"to that address already", books, to(TemplateInvoice, "Books@Fjord.example"), false},
	} {
		if got := goesToStaffToo(tt.to, tt.m); got != tt.want {
			t.Errorf("%s: copied %v, want %v", tt.name, got, tt.want)
		}
	}

	h := copying(t)
	id := h.queue(test())
	h.run()
	if got := h.tries(id); h.sender.count() != 1 || len(got) != 1 {
		t.Errorf("the test sent %d messages, and its history is %q", h.sender.count(), got)
	}
}

// Each kind of document's page in admin, by its number: none for an email
// about none, or whose document has no page or is gone.
func TestTheCopysPageInAdmin(t *testing.T) {
	h := copying(t)
	_, inv := h.harbor(models.InvoiceDue)
	missing := inv.ID + 100
	for _, tt := range []struct {
		kind string
		id   *uint64
		want string
	}{
		{models.LinkInvoice, &inv.ID, "https://admin.fjord.example/invoices/INV-2026-0042"},
		{models.LinkQuote, &missing, ""},
		{models.LinkReceipt, &missing, ""},
		{models.DocumentStatement, &inv.ID, ""},
		{models.LinkInvoice, nil, ""},
		{"", nil, ""},
	} {
		got, err := h.worker.pageInAdmin(t.Context(), &models.Email{DocumentKind: tt.kind, DocumentID: tt.id})
		if err != nil || got != tt.want {
			t.Errorf("%q: %q, %v; want %q", tt.kind, got, err, tt.want)
		}
	}
}

// A copy that does not go changes nothing of the email, whose history says
// why.
func TestACopyThatDoesNotGo(t *testing.T) {
	h := copying(t)
	c, inv := h.harbor(models.InvoiceDue)
	after := func(name string, id uint64, want string) {
		t.Helper()
		got := h.tries(id)
		if e := h.email(id); e.Status != models.EmailSent || e.LastError != "" || len(got) != 2 ||
			!strings.HasPrefix(got[1], "not_copied: "+want) {
			t.Errorf("%s: the email is %s (%q), and its history %q", name, e.Status, e.LastError, got)
		}
	}

	refused := h.queue(invoiceEmail(c, inv, 1))
	h.sender.fail = []error{nil, permanent(errors.New("mail.fjord.example refused the address books@fjord.example: 550 5.1.1 No such user"))}
	h.run()
	after("the server refused it", refused, "mail.fjord.example refused the address")

	damaged := h.queue(invoiceEmail(c, inv, 2))
	h.set(damaged, "shown", "not what was packed")
	h.run()
	after("what it said is damaged", damaged, "read it as it was written")

	before := h.queue(invoiceEmail(c, inv, 3))
	h.set(before, "shown", nil)
	h.run()
	after("queued before what it said was kept", before, "it was queued before")

	lost := h.queue(invoiceEmail(c, inv, 4))
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	h.run()
	after("the invoice cannot be read", lost, "find the document it is about")
}

// set puts value in the column of the email with id.
func (h *harness) set(id uint64, column string, value any) {
	h.t.Helper()
	if err := h.db.Model(&models.Email{}).Where("id = ?", id).Update(column, value).Error; err != nil {
		h.t.Fatal(err)
	}
}

// A copy that cannot be written in the email's history ends the look, as any
// other try that cannot.
func TestACopyThatCannotBeRecorded(t *testing.T) {
	h := copying(t)
	c, inv := h.harbor(models.InvoiceDue)
	id := h.queue(invoiceEmail(c, inv, 1))
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Create, Table: "email_attempts", After: 1})
	if _, err := h.worker.RunOnce(t.Context()); !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("err = %v", err)
	}
	if e := h.email(id); e.Status != models.EmailSent {
		t.Errorf("the email is %s", e.Status)
	}
}

// Under MAIL_SENDER=log a copy is logged with who it is for, and refused
// when that is nowhere.
func TestLogSenderOfACopy(t *testing.T) {
	var buf bytes.Buffer
	to := LogSender{Log: slog.New(slog.NewTextHandler(&buf, nil))}
	e := envelope()
	e.CopyFor = books
	if _, err := to.Send(t.Context(), e); err != nil || !strings.Contains(buf.String(), "copy_for="+books) {
		t.Errorf("logged %q, %v", buf.String(), err)
	}
	e.To, e.CopyFor = mail.Address{Address: "dana@harborpine.example"}, "books@fjord.invalid"
	if _, err := to.Send(t.Context(), e); !isPermanent(err) {
		t.Errorf("err = %v, want it refused for good", err)
	}
}
