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
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// harbor adds Harbor & Pine Dental and their invoice INV-2026-0042, as it
// stands (status), for emails to be about.
func (h *harness) harbor(status string) (models.Customer, models.Invoice) {
	h.t.Helper()
	c := models.Customer{
		Slug: "harbor-pine-dental", Name: "Harbor & Pine Dental", NameKey: "harbor & pine dental", Contact: "Dana Fields",
		Email: "dana@harborpine.example", EmailKey: "dana@harborpine.example", SendTo: []string{"dana@harborpine.example"},
		Since: "2026-01-05", CreatedAt: start, UpdatedAt: start,
	}
	if err := h.db.Create(&c).Error; err != nil {
		h.t.Fatal(err)
	}
	number := "INV-2026-0042"
	inv := models.Invoice{
		CustomerID: c.ID, Status: status, Number: &number, IssuedOn: "2026-12-08", DueOn: "2026-12-23", Currency: "USD",
		SendTo: c.SendTo, CreatedAt: start, UpdatedAt: start,
	}
	if err := h.db.Create(&inv).Error; err != nil {
		h.t.Fatal(err)
	}
	return c, inv
}

// invoiceEmail is inv's email to Dana, with the link numbered link.
func invoiceEmail(c models.Customer, inv models.Invoice, link int) Message {
	return Message{
		Template: TemplateInvoice, To: mail.Address{Name: "Dana Fields", Address: "dana@harborpine.example"},
		CustomerID: &c.ID, Document: &Document{Kind: models.LinkInvoice, ID: inv.ID}, Params: invoiceSample(),
		DedupeKey: fmt.Sprintf("invoice:%d:link:%d", inv.ID, link),
	}
}

// fail makes the email with id one the server refused for good.
func (h *harness) fail(id uint64) {
	h.t.Helper()
	h.sender.fail = []error{permanent(errors.New("mail.harborpine.example refused the address: 552 5.2.2 Mailbox full"))}
	h.run()
	if e := h.email(id); e.Status != models.EmailFailed {
		h.t.Fatalf("not failed: %+v", e)
	}
}

// An email keeps who and what it is about, and what it said, but for what
// opens anything.
func TestWhatAnEmailIsAboutIsKept(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)

	e := h.email(h.queue(invoiceEmail(c, inv, 1)))
	if e.CustomerID == nil || *e.CustomerID != c.ID || e.DocumentKind != models.LinkInvoice || e.DocumentID == nil ||
		*e.DocumentID != inv.ID {
		t.Fatalf("about %+v", e)
	}
	want := invoiceSample()
	delete(want, "link")
	if !reflect.DeepEqual(e.Kept, want) {
		t.Fatalf("kept %v, want %v", e.Kept, want)
	}

	reset := h.email(h.queue(Message{Template: TemplatePasswordReset, To: mail.Address{Address: "lee@fjord.example"},
		Params: samples[TemplatePasswordReset]}))
	if _, ok := reset.Kept["link"]; ok || reset.Kept["username"] != "lchen" || reset.CustomerID != nil ||
		reset.DocumentKind != "" || reset.DocumentID != nil {
		t.Fatalf("a reset link's email: %+v", reset)
	}

	// One that needs nothing keeps that it needs nothing, so that nothing
	// kept is an email from before what emails say was kept.
	if bare := kept(TemplateTest, nil); bare == nil || len(bare) != 0 {
		t.Fatalf("kept %#v, want nothing, kept", bare)
	}

	// The params queued are not changed by keeping them.
	if _, ok := samples[TemplatePasswordReset]["link"]; !ok {
		t.Fatal("the reset's own link was taken from its params")
	}
}

// Each try records who the email was from, as Sending mail said then; one
// given up on without a try keeps the From of its last.
func TestAnEmailKeepsWhoItWasFrom(t *testing.T) {
	h := newHarness(t)
	busy := errors.New("452 4.2.2 Mailbox full")

	sent := h.queue(test())
	h.run()
	if e := h.email(sent); e.FromName != "Fjord Works" || e.FromAddress != "billing@fjord.example" {
		t.Fatalf("sent from %q <%s>", e.FromName, e.FromAddress)
	}

	// Tried, then sent from an address changed in between.
	h.sender.fail = []error{busy}
	again := h.queue(test())
	h.run()
	if e := h.email(again); e.Status != models.EmailQueued || e.FromAddress != "billing@fjord.example" {
		t.Fatalf("tried from %q <%s>", e.FromName, e.FromAddress)
	}
	d := h.delivery()
	d.From = mail.Address{Name: strings.Repeat("é", 150), Address: "accounts@fjord.example"}
	h.worker.Configure(d)
	h.now = h.now.Add(firstRetry)
	h.run()
	if e := h.email(again); e.Status != models.EmailSent || e.FromAddress != "accounts@fjord.example" ||
		e.FromName != strings.Repeat("é", models.MaxToName/2) {
		t.Fatalf("sent from %q <%s>", e.FromName, e.FromAddress)
	}

	// Refused for good, from whoever it was from.
	refused := h.queue(test())
	h.fail(refused)
	if e := h.email(refused); e.FromAddress != "accounts@fjord.example" {
		t.Fatalf("refused from <%s>", e.FromAddress)
	}

	// A reset whose link ran out: untried, from nobody; tried once, from
	// whoever it was then.
	soon := h.now.Add(time.Minute)
	untried := test()
	untried.Expires = &soon
	h.sender.fail = []error{busy}
	once := h.queue(untried)
	h.run()
	h.worker.Configure(Delivery{})
	never := h.queue(untried)
	h.now = h.now.Add(2 * time.Minute)
	h.run()
	if e := h.email(never); e.Status != models.EmailFailed || e.FromName != "" || e.FromAddress != "" {
		t.Fatalf("never tried: %+v", e)
	}
	if e := h.email(once); e.Status != models.EmailFailed || e.FromAddress != "accounts@fjord.example" {
		t.Fatalf("tried once: %+v", e)
	}
}

// Emails says who and what each email is about, as they are now, and which
// can be sent again.
func TestTheListSaysWhatEachEmailIsAbout(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	toStaff := h.queue(test())
	toThem := h.queue(invoiceEmail(c, inv, 1))
	// About an invoice there is no longer.
	gone := invoiceEmail(c, inv, 2)
	gone.Document.ID = inv.ID + 100
	gone.Params = maps.Clone(gone.Params)
	toNowhere := h.queue(gone)
	s := h.service(config.MailSMTP)

	list, total, err := s.List(t.Context(), ListOptions{Limit: 50})
	if err != nil || total != 3 || len(list) != 3 {
		t.Fatalf("listed %d of %d: %v", len(list), total, err)
	}
	about := map[uint64]About{}
	for _, l := range list {
		about[l.ID] = l.About
	}
	want := map[uint64]About{
		toStaff: {},
		toThem: {CustomerSlug: "harbor-pine-dental", CustomerName: "Harbor & Pine Dental", InvoiceNumber: "INV-2026-0042",
			InvoiceStatus: models.InvoiceDue},
		toNowhere: {CustomerSlug: "harbor-pine-dental", CustomerName: "Harbor & Pine Dental"},
	}
	if !reflect.DeepEqual(about, want) {
		t.Fatalf("about %+v, want %+v", about, want)
	}

	// Found by the customer's name, whatever its case.
	found, total, err := s.List(t.Context(), ListOptions{Query: "HARBOR & pine", Limit: 50})
	if err != nil || total != 2 || len(found) != 2 {
		t.Fatalf("found %d of %d by the customer: %v", len(found), total, err)
	}
}

// A record says whether its email went to an address the customer's invoices
// go to, as they stand now, so that Resend knows whether to offer to put
// another in its place.
func TestARecordSaysWhetherItWentToTheBillingEmail(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	toThem := invoiceEmail(c, inv, 1)
	toThem.To.Address = "DANA@HarborPine.example"
	elsewhere := invoiceEmail(c, inv, 2)
	elsewhere.To.Address = "front-desk@harborpine.example"
	// About a customer there is none of: written by hand, say.
	nobody := invoiceEmail(c, inv, 3)
	ghost := c.ID + 100
	nobody.CustomerID = &ghost
	tests := []struct {
		name string
		id   uint64
		want bool
	}{
		{"one to the billing email, whatever its case", h.queue(toThem), true},
		{"one to another of theirs", h.queue(elsewhere), false},
		{"one to a customer there is none of", h.queue(nobody), false},
		{"one to staff", h.queue(test()), false},
	}
	s := h.service(config.MailSMTP)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := s.Get(t.Context(), tt.id)
			if err != nil || r.Billing != tt.want {
				t.Fatalf("billing = %v, want %v: %v", r.Billing, tt.want, err)
			}
		})
	}

	t.Run("when the customer cannot be read", func(t *testing.T) {
		id := tests[0].id
		testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Query, Table: "customers"})
		_, err := s.Get(t.Context(), id)
		want := fmt.Sprintf("read email %d's customer: ", id)
		if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), want) {
			t.Fatalf("err = %v, want the database's failure, saying %q", err, want)
		}
	})
}

func TestWhichEmailsCanBeSentAgain(t *testing.T) {
	failed := models.Email{Template: TemplateInvoice, Status: models.EmailFailed}
	now := start
	tests := []struct {
		name   string
		email  func(models.Email) models.Email
		status string
		want   bool
	}{
		{"an invoice's email that failed", nil, models.InvoiceDue, true},
		{"one whose invoice is overdue", nil, models.InvoiceOverdue, true},
		{"one whose invoice is void", nil, models.InvoiceVoid, false},
		{"one whose invoice is gone", nil, "", false},
		{"one dealt with already", func(e models.Email) models.Email { e.HandledAt = &now; return e }, models.InvoiceDue, false},
		{"one that was sent", func(e models.Email) models.Email { e.Status = models.EmailSent; return e }, models.InvoiceDue, false},
		{"a reset link's", func(e models.Email) models.Email { e.Template = TemplatePasswordReset; return e }, models.InvoiceDue,
			false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := failed
			if tt.email != nil {
				e = tt.email(e)
			}
			if got := (Listed{Email: e, About: About{InvoiceStatus: tt.status}}).Resendable(); got != tt.want {
				t.Fatalf("Resendable() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A failure somebody has dealt with leaves Failed, and its count, but stays
// among every email.
func TestFailedIsWhatNobodyHasDealtWith(t *testing.T) {
	h := newHarness(t)
	first := h.queue(test())
	h.fail(first)
	second := h.queue(test())
	h.fail(second)
	s := h.service(config.MailSMTP)
	if err := s.Handle(t.Context(), sam, first); err != nil {
		t.Fatal(err)
	}

	failed, total, err := s.List(t.Context(), ListOptions{Status: models.EmailFailed, Limit: 50})
	if err != nil || total != 1 || len(failed) != 1 || failed[0].ID != second {
		t.Fatalf("failed %+v of %d: %v", failed, total, err)
	}
	if _, total, err := s.List(t.Context(), ListOptions{Limit: 50}); err != nil || total != 2 {
		t.Fatalf("every email: %d, %v", total, err)
	}
	if c, err := s.Counts(t.Context(), time.Time{}); err != nil || c != (Counts{All: 2, Failed: 1}) {
		t.Fatalf("counts %+v, %v", c, err)
	}
}

// Marking a failure handled says who and when, once.
func TestAFailureIsMarkedHandled(t *testing.T) {
	h := newHarness(t)
	id := h.queue(test())
	h.fail(id)
	s := h.service(config.MailSMTP)
	h.now = start.Add(time.Hour)

	if err := s.Handle(t.Context(), sam, id); err != nil {
		t.Fatal(err)
	}
	e := h.email(id)
	if e.HandledAt == nil || !e.HandledAt.Equal(h.now) || e.HandledBy != "Sam Ortiz" || e.ResentAs != nil ||
		!e.UpdatedAt.Equal(h.now) {
		t.Fatalf("handled %+v", e)
	}

	sent := h.queue(test())
	h.run()
	tests := []struct {
		name string
		id   uint64
		code apierr.Code
		says string
	}{
		{"again", id, apierr.CodeConflict, "Sam Ortiz dealt with this email already."},
		{"one that was sent", sent, apierr.CodeConflict, "This email did not fail, so there is nothing to deal with."},
		{"one there is none of", sent + 1, apierr.CodeNotFound, fmt.Sprintf("There is no email %d.", sent+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.Handle(t.Context(), sam, tt.id)
			if ae, ok := apierr.As(err); !ok || ae.Code != tt.code || ae.Message != tt.says {
				t.Fatalf("err = %v, want %s saying %q", err, tt.code, tt.says)
			}
		})
	}
	if e := h.email(id); !e.HandledAt.Equal(start.Add(time.Hour)) {
		t.Fatalf("handled again: %+v", e)
	}
}

// A failure that cannot be marked handled is the server's failure, and stays
// as it was.
func TestAFailureThatCannotBeMarkedHandled(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string // %d is the email
	}{
		{"reading it", testsupport.Fault{Op: testsupport.Query, Table: "emails"}, "read email %d: "},
		{"marking it", testsupport.Fault{Op: testsupport.Update, Table: "emails"}, "mark email %d handled: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			id := h.queue(test())
			h.fail(id)
			testsupport.Fail(t, h.db, tt.fault)
			err := h.service(config.MailSMTP).Handle(t.Context(), sam, id)
			if want := fmt.Sprintf(tt.says, id); !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("err = %v, want the database's failure, saying %q", err, want)
			}
		})
	}
}

// The outbox locks a failure for sending it again, and marks it sent again as
// the email that did.
func TestTheOutboxSendsAFailureAgain(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	id := h.queue(invoiceEmail(c, inv, 1))
	h.fail(id)
	h.now = start.Add(time.Hour)
	ctx := t.Context()

	var again uint64
	err := db.WithTx(ctx, h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		e, err := h.outbox.Unhandled(ctx, tx, id)
		if err != nil {
			return err
		}
		if e.ID != id || e.ToAddress != "dana@harborpine.example" {
			t.Errorf("locked %+v", e)
		}
		if err := h.outbox.Queue(ctx, tx, invoiceEmail(c, inv, 2)); err != nil {
			return err
		}
		again, err = h.outbox.Resent(ctx, tx, id, sam, fmt.Sprintf("invoice:%d:link:2", inv.ID))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	e := h.email(id)
	if again == 0 || again == id || e.ResentAs == nil || *e.ResentAs != again || e.HandledBy != "Sam Ortiz" ||
		!e.HandledAt.Equal(h.now) {
		t.Fatalf("sent again as %d: %+v", again, e)
	}

	// Once sent again, it is not to be again.
	err = db.WithTx(ctx, h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		_, err := h.outbox.Unhandled(ctx, tx, id)
		return err
	})
	if !isCode(err, apierr.CodeConflict) {
		t.Fatalf("err = %v, want it refused", err)
	}
}

// An email sent again that cannot be found under its key is the server's
// failure, and nothing is marked.
func TestAFailureSentAgainAsNothing(t *testing.T) {
	h := newHarness(t)
	id := h.queue(test())
	h.fail(id)
	ctx := t.Context()
	err := db.WithTx(ctx, h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		_, err := h.outbox.Resent(ctx, tx, id, sam, "invoice:1:link:9")
		return err
	})
	want := fmt.Sprintf("find the email that sent email %d again: ", id)
	if !errors.Is(err, gorm.ErrRecordNotFound) || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if e := h.email(id); e.HandledAt != nil {
		t.Fatalf("marked %+v", e)
	}
}

// An email is shown as it was sent, from what was kept of it: its links lead
// nowhere, and what it said is as it said it.
func TestAMessageIsShownAsItWasSent(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	id := h.queue(invoiceEmail(c, inv, 1))
	h.run()
	reset := h.queue(Message{Template: TemplatePasswordReset, To: mail.Address{Address: "lee@fjord.example"},
		Params: samples[TemplatePasswordReset]})
	s := h.service(config.MailSMTP)

	got, err := s.Message(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	link := invoiceSample()["link"].(string)
	if got.ID != id || got.Subject != h.email(id).Subject || got.FromAddress != "billing@fjord.example" ||
		got.CustomerName != "Harbor & Pine Dental" || got.InvoiceNumber != "INV-2026-0042" || !got.Hidden ||
		strings.Contains(got.HTML, link) || !strings.Contains(got.HTML, `href="#"`) ||
		!strings.Contains(got.HTML, "The second workstation follows in January.") ||
		!strings.Contains(got.HTML, "$1,038.69") {
		t.Fatalf("shown %+v", got)
	}

	// Not tried yet, it is from whoever email leaves from now.
	d := h.delivery()
	d.From = mail.Address{Name: "Fjord Works billing", Address: "accounts@fjord.example"}
	h.worker.Configure(d)
	shown, err := s.Message(t.Context(), reset)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(shown.HTML, "bG9uZy1yYW5kb20tdG9rZW4") || !strings.Contains(shown.HTML, `href="#"`) ||
		!strings.Contains(shown.HTML, "lchen") || !strings.Contains(shown.HTML, "15 minutes") || !shown.Hidden ||
		shown.FromName != "Fjord Works billing" || shown.FromAddress != "accounts@fjord.example" {
		t.Fatalf("the reset shown: %+v", shown)
	}
	if again, err := s.Message(t.Context(), id); err != nil || again.FromAddress != "billing@fjord.example" {
		t.Fatalf("one sent, from %q: %v", again.FromAddress, err)
	}

	// One with no link hides nothing.
	plain := h.queue(test())
	if shown, err := s.Message(t.Context(), plain); err != nil || shown.Hidden {
		t.Fatalf("a test shown hiding %v: %v", shown.Hidden, err)
	}
}

// An email that carried its invoice's PDF is shown with the file under the
// message, by its name and pages, as a mail app shows it, its link standing
// in like the rest; one that carried nothing shows no file. So is one sent
// before emails were written, written again from what was kept of it.
func TestAMessageShowsTheFileItCarried(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	drawn := &pdfs{files: map[uint64]*Attachment{
		inv.ID: {Name: "INV-2026-0042 Harbor & Pine Dental.pdf", Type: "application/pdf", Data: []byte("%PDF-1.7"), Pages: 2},
	}}
	h.worker.DrawWith(drawn)
	m := invoiceEmail(c, inv, 1)
	m.Document.AttachPDF = true
	two := h.queue(m)
	plain := h.queue(invoiceEmail(c, inv, 2))
	h.run()
	drawn.files[inv.ID].Pages = 1
	m = invoiceEmail(c, inv, 3)
	m.Document.AttachPDF = true
	one := h.queue(m)
	h.run()
	s := h.service(config.MailSMTP)

	for _, before := range []bool{false, true} {
		if before {
			err := h.db.Model(&models.Email{}).Where("id IN ?", []uint64{two, one, plain}).Update("shown", nil).Error
			if err != nil {
				t.Fatal(err)
			}
		}
		for id, want := range map[uint64]string{
			two: `<a href="#" data-attachment style="color:#2f5bff;text-decoration:none;">INV-2026-0042 Harbor &amp; Pine Dental.pdf</a> · PDF, 2 pages`,
			one: `INV-2026-0042 Harbor &amp; Pine Dental.pdf</a> · PDF, 1 page</p>`,
		} {
			shown, err := s.Message(t.Context(), id)
			if err != nil || !strings.Contains(shown.HTML, want) || !strings.Contains(shown.HTML, "$1,038.69") {
				t.Errorf("email %d (from before: %v) shown without its file: %v\n%s", id, before, err, shown.HTML)
			}
		}
		if shown, err := s.Message(t.Context(), plain); err != nil || strings.Contains(shown.HTML, "data-attachment") ||
			!strings.Contains(shown.HTML, "$1,038.69") {
			t.Errorf("an email that carried nothing (from before: %v) shown with a file: %v", before, err)
		}
	}
}

// An email whose copy as shown cannot be read is not shown; nor is one from
// before emails were written whose words were not kept, or cannot be
// written again; nor one there is none of.
func TestAMessageThatCannotBeShown(t *testing.T) {
	h := newHarness(t)
	id := h.queue(test())
	h.run()
	s := h.service(config.MailSMTP)

	for _, shown := range []string{"not base64", base64.StdEncoding.EncodeToString([]byte("not deflated"))} {
		if err := h.db.Model(&models.Email{}).Where("id = ?", id).Update("shown", shown).Error; err != nil {
			t.Fatal(err)
		}
		_, err := s.Message(t.Context(), id)
		if want := fmt.Sprintf("read email %d as it was written: read it as shown: ", id); err == nil ||
			!strings.HasPrefix(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
		if _, ok := apierr.As(err); ok {
			t.Fatalf("err = %v, want the server's, not the client's", err)
		}
	}

	err := h.db.Model(&models.Email{}).Where("id = ?", id).Updates(map[string]any{"shown": nil, "kept": nil}).Error
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Message(t.Context(), id)
	if ae, ok := apierr.As(err); !ok || ae.Code != apierr.CodeNotFound || !strings.Contains(ae.Message, "was not kept") {
		t.Fatalf("one from before: %v", err)
	}

	if _, err := s.Message(t.Context(), id+1); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("one there is none of: %v", err)
	}

	// Kept, but how the business looks cannot be read to write it again.
	if err := h.db.Model(&models.Email{}).Where("id = ?", id).Update("kept", `{"by":"Sam Ortiz"}`).Error; err != nil {
		t.Fatal(err)
	}
	away := errors.New("the database is away")
	s.renderer.looks = looks{err: away}
	if _, err = s.Message(t.Context(), id); !errors.Is(err, away) {
		t.Fatalf("err = %v, want %v", err, away)
	}
	s.renderer.looks = nil

	// Kept, but its template cannot write it.
	unwritable(t, s.renderer, TemplateTest)
	_, err = s.Message(t.Context(), id)
	if want := fmt.Sprintf("write email %d again: ", id); err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if _, ok := apierr.As(err); ok {
		t.Fatalf("err = %v, want the server's, not the client's", err)
	}
}

// An email not queued yet is written as it will be sent: from whoever email
// leaves from now, its link standing in, as that is made when it goes, and
// the file it will carry under it, leaving the message it was given as it
// was. One that cannot be written, or whose look cannot be read, is an error
// that says so.
func TestAnEmailComingIsWrittenAsItWillBeSent(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	s := h.service(config.MailSMTP)
	m := invoiceEmail(c, inv, 1)
	link := invoiceSample()["link"].(string)

	got, err := s.Preview(t.Context(), m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "New invoice: Front desk refresh" || got.FromAddress != "billing@fjord.example" ||
		strings.Contains(got.HTML, link) || !strings.Contains(got.HTML, `href="#"`) ||
		!strings.Contains(got.HTML, "$1,038.69") || strings.Contains(got.HTML, "data-attachment") {
		t.Fatalf("written %+v", got)
	}
	if m.Params["link"] != link {
		t.Fatalf("the message given now links to %v", m.Params["link"])
	}

	// As Coming up gives it, its link not made yet, it says the same.
	unmade := m
	unmade.Params = with(TemplateInvoice, map[string]any{"link": ""})
	if again, err := s.Preview(t.Context(), unmade, nil); err != nil || again != got {
		t.Fatalf("with its link not made yet: %v\n%+v\nwant\n%+v", err, again, got)
	}

	d := h.delivery()
	d.From = mail.Address{Name: "Fjord Works billing", Address: "accounts@fjord.example"}
	h.worker.Configure(d)
	got, err = s.Preview(t.Context(), m, &Attachment{Name: "INV-2026-0042 Harbor & Pine Dental.pdf", Pages: 2})
	if err != nil || got.FromName != "Fjord Works billing" || got.FromAddress != "accounts@fjord.example" ||
		!strings.Contains(got.HTML, "INV-2026-0042 Harbor &amp; Pine Dental.pdf</a> · PDF, 2 pages") {
		t.Fatalf("from another, with its file: %v\n%+v", err, got)
	}

	away := errors.New("the database is away")
	s.renderer.looks = looks{err: away}
	if _, err := s.Preview(t.Context(), m, nil); !errors.Is(err, away) {
		t.Fatalf("while how the business looks cannot be read: %v", err)
	}
	s.renderer.looks = nil

	m.Template = "no-such-template"
	if _, err := s.Preview(t.Context(), m, nil); err == nil || !strings.Contains(err.Error(), "write the email as it will be sent") {
		t.Fatalf("one that cannot be written: %v", err)
	}
}
