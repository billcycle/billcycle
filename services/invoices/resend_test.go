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
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// bounced is Kestrel Law, whose invoices go to the firm's billing address,
// their redesign, sent there, and that email, which the mail server then
// refused for good, as the worker would leave it.
func (w *world) bounced(t *testing.T) (*models.Customer, *invoices.Sent, models.Email) {
	t.Helper()
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.customer(t, "Kestrel Law", "Burlington", "VT", func(c *models.Customer) {
		c.Contact, c.SendTo = "Dr. Nora Fields", []string{"billing@kestrel.example"}
	})
	sent := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	var e models.Email
	if err := w.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Email{}).Where("id = ?", e.ID).Updates(map[string]any{
		"status": models.EmailFailed, "params_sealed": "", "next_attempt_at": nil, "last_error": "552 5.2.2 Mailbox full",
	}).Error; err != nil {
		t.Fatal(err)
	}
	return c, sent, e
}

// email is the email with id as the outbox has it, with what its template is
// given opened.
func (w *world) email(t *testing.T, id uint64) mailed {
	t.Helper()
	var e models.Email
	if err := w.db.Take(&e, id).Error; err != nil {
		t.Fatal(err)
	}
	m := mailed{Email: e}
	if e.ParamsSealed == "" {
		return m
	}
	raw, err := w.keys.OpenParams(e.ParamsSealed)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &m.Params); err != nil {
		t.Fatal(err)
	}
	return m
}

// A failed invoice email is sent again to the address given, with a fresh
// link, saying what it said; it is marked sent again, and the trail says the
// invoice was. The address goes in place of the failed one among those the
// invoice goes to, which its reminders follow; where the customer's invoices
// go stays as it was.
func TestResendSendsAFailedEmailAgain(t *testing.T) {
	w := newWorld(t)
	c, sent, failed := w.bounced(t)
	w.clock = now.Add(time.Hour)

	id, err := w.svc.Resend(t.Context(), sam, failed.ID, " ap@kestrel.example ", false)
	if err != nil {
		t.Fatal(err)
	}
	ls := w.linksOf(t, sent.Invoice.ID)
	fresh := ls[len(ls)-1]
	again := w.email(t, id)
	if again.ToAddress != "ap@kestrel.example" || again.Subject != "Your invoice for the redesign" ||
		again.Params["message"] != letter().Message || again.Params["link"] != w.links.URL(fresh) ||
		fresh.Email != "ap@kestrel.example" || again.CustomerID == nil || *again.CustomerID != c.ID ||
		again.DocumentID == nil || *again.DocumentID != sent.Invoice.ID || again.Status != models.EmailQueued {
		t.Fatalf("sent again as %+v", again)
	}
	before := w.email(t, failed.ID)
	if before.HandledAt == nil || !before.HandledAt.Equal(w.clock) || before.HandledBy != "Sam Ortiz" ||
		before.ResentAs == nil || *before.ResentAs != id || before.Status != models.EmailFailed {
		t.Fatalf("the failed email: %+v", before)
	}
	e := w.last(t)
	if e.Action != invoices.ActionSentAgain || *e.Customer != c.ID ||
		said(t, e.Details) != `{"number":"INV-2026-0001","to":["ap@kestrel.example"]}` {
		t.Fatalf("entry %+v", e)
	}
	var kestrel models.Customer
	if err := w.db.Take(&kestrel, c.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(kestrel.SendTo, []string{"billing@kestrel.example"}) {
		t.Fatalf("Kestrel Law's invoices go to %q", kestrel.SendTo)
	}
	if got := w.sendTo(t, sent.Invoice.ID); !slices.Equal(got, []string{"ap@kestrel.example"}) {
		t.Fatalf("the invoice goes to %q", got)
	}
}

// sendTo is where the invoice with id goes, as it is kept.
func (w *world) sendTo(t *testing.T, id uint64) []string {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Take(&inv, id).Error; err != nil {
		t.Fatal(err)
	}
	return inv.SendTo
}

// Sent again elsewhere, a failed email's address is put in place of the one
// that failed among the invoice's, keeping its place, or taken away when the
// invoice goes to the new one already; sent where it failed, or for an
// address the invoice was only sent again to, the invoice's stay as they were.
func TestResendPutsTheAddressInPlaceOnTheInvoice(t *testing.T) {
	tests := []struct {
		name   string
		sendTo []string
		failed string
		to     string
		want   []string
	}{
		{"in its place", []string{"billing@kestrel.example", "nora@kestrel.example"}, "billing@kestrel.example",
			"ap@kestrel.example", []string{"ap@kestrel.example", "nora@kestrel.example"}},
		{"one it goes to already", []string{"billing@kestrel.example", "nora@kestrel.example"}, "billing@kestrel.example",
			"NORA@kestrel.example", []string{"nora@kestrel.example"}},
		{"where it failed", []string{"billing@kestrel.example"}, "billing@kestrel.example", "Billing@Kestrel.example",
			[]string{"billing@kestrel.example"}},
		{"one it was only sent again to", []string{"billing@kestrel.example"}, "old@kestrel.example",
			"ap@kestrel.example", []string{"billing@kestrel.example"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			_, sent, failed := w.bounced(t)
			if err := w.db.Model(&models.Invoice{}).Where("id = ?", sent.Invoice.ID).
				Update("send_to", said(t, tt.sendTo)).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&models.Email{}).Where("id = ?", failed.ID).Update("to_address", tt.failed).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := w.svc.Resend(t.Context(), sam, failed.ID, tt.to, false); err != nil {
				t.Fatal(err)
			}
			if got := w.sendTo(t, sent.Invoice.ID); !slices.Equal(got, tt.want) {
				t.Fatalf("the invoice goes to %q, want %q", got, tt.want)
			}
		})
	}
}

// Made the billing email, the address goes in place of the one that failed
// among those the customer's invoices go to; sent where it failed, nothing
// about the customer changes.
func TestResendMakesItTheBillingEmail(t *testing.T) {
	tests := []struct {
		name    string
		to      string
		sendTo  []string
		actions []string
	}{
		{"another address", "accounts@kestrel.example", []string{"accounts@kestrel.example"},
			[]string{"customers.changed", invoices.ActionSentAgain}},
		{"the one it failed at", "BILLING@kestrel.example", []string{"billing@kestrel.example"},
			[]string{invoices.ActionSent, invoices.ActionSentAgain}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c, _, failed := w.bounced(t)
			if _, err := w.svc.Resend(t.Context(), sam, failed.ID, tt.to, true); err != nil {
				t.Fatal(err)
			}
			var kestrel models.Customer
			if err := w.db.Take(&kestrel, c.ID).Error; err != nil {
				t.Fatal(err)
			}
			all := w.entries(t)
			var last []string
			for _, e := range all[len(all)-2:] {
				last = append(last, e.Action)
			}
			if !slices.Equal(kestrel.SendTo, tt.sendTo) || !slices.Equal(last, tt.actions) {
				t.Fatalf("invoices go to %q, and the trail ends %q", kestrel.SendTo, last)
			}
		})
	}
}

// What cannot be sent again is refused, and changes nothing.
func TestResendRefuses(t *testing.T) {
	sentNow := func(w *world, e models.Email) error {
		return w.db.Model(&models.Email{}).Where("id = ?", e.ID).Update("status", models.EmailSent).Error
	}
	tests := []struct {
		name    string
		prepare func(t *testing.T, w *world, e models.Email, number string) error
		id      func(e models.Email) uint64
		to      string
		billing bool
		code    apierr.Code
		field   string
		says    string
	}{
		{"nobody to send to", nil, nil, "  ", false, apierr.CodeValidation, "to", "Type the address to send it to."},
		{"not an address", nil, nil, "ap", false, apierr.CodeValidation, "to", `"ap" is not an email address.`},
		{"an email there is none of", nil, func(e models.Email) uint64 { return e.ID + 100 }, "ap@kestrel.example", false,
			apierr.CodeNotFound, "", ""},
		{"one that did not fail", func(_ *testing.T, w *world, e models.Email, _ string) error { return sentNow(w, e) }, nil,
			"ap@kestrel.example", false, apierr.CodeConflict, "", "This email did not fail, so there is nothing to deal with."},
		{"one that carried no invoice", func(_ *testing.T, w *world, e models.Email, _ string) error {
			return w.db.Model(&models.Email{}).Where("id = ?", e.ID).Update("template", "password_reset").Error
		}, nil, "ap@kestrel.example", false, apierr.CodeConflict, "",
			"This email did not carry an invoice, so it is not sent again from here."},
		{"one whose words were not kept", func(_ *testing.T, w *world, e models.Email, _ string) error {
			return w.db.Model(&models.Email{}).Where("id = ?", e.ID).Update("kept", nil).Error
		}, nil, "ap@kestrel.example", false, apierr.CodeConflict, "",
			"What this email said was not kept: send the invoice again from its page."},
		{"one whose invoice is gone", func(_ *testing.T, w *world, e models.Email, _ string) error {
			return w.db.Model(&models.Email{}).Where("id = ?", e.ID).Update("document_id", *e.DocumentID+100).Error
		}, nil, "ap@kestrel.example", false, apierr.CodeConflict, "",
			"The invoice this email carried is gone, so it is not sent again."},
		{"one whose invoice is void", func(t *testing.T, w *world, _ models.Email, number string) error {
			_, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number)
			return err
		}, nil, "ap@kestrel.example", false, apierr.CodeConflict, "", "INV-2026-0001 is void, so it is not sent again."},
		{"one whose invoice is paid", func(t *testing.T, w *world, _ models.Email, number string) error {
			var inv models.Invoice
			if err := w.db.Where("number = ?", number).Take(&inv).Error; err != nil {
				return err
			}
			var c models.Customer
			if err := w.db.Take(&c, inv.CustomerID).Error; err != nil {
				return err
			}
			w.pay(t, &c, today, share(number, inv.Total))
			return nil
		}, nil, "ap@kestrel.example", false, apierr.CodeConflict, "", "INV-2026-0001 is paid, so it is not sent again."},
		{"made the billing email in place of one the invoices do not go to", func(_ *testing.T, w *world, _ models.Email, _ string) error {
			return w.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").
				Update("send_to", `["ap@kestrel.example"]`).Error
		}, nil, "accounts@kestrel.example", true, apierr.CodeConflict, "",
			"Kestrel Law's invoices do not go to billing@kestrel.example, so there is nothing to put in its place."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			_, sent, failed := w.bounced(t)
			if tt.prepare != nil {
				if err := tt.prepare(t, w, failed, *sent.Invoice.Number); err != nil {
					t.Fatal(err)
				}
			}
			id := failed.ID
			if tt.id != nil {
				id = tt.id(failed)
			}
			before := w.snapshot(t)
			_, err := w.svc.Resend(t.Context(), sam, id, tt.to, tt.billing)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || (tt.says != "" && e.Message != tt.says) {
				t.Errorf("got %s on %q: %q; want %s on %q: %q", e.Code, field, e.Message, tt.code, tt.field, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Each statement sending a failed email again makes, failed in turn, is an
// error that says what was being done, and leaves everything as it was: the
// email is not marked sent again without the email that sends it, nor the
// invoice or the customer's invoices sent elsewhere without it.
func TestEveryResendStatementThatFailsChangesNothing(t *testing.T) {
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string // %d is the failed email
	}{
		{"locking the email", op(testsupport.Query, "emails", 0), "read email %d: "},
		{"finding its invoice", op(testsupport.Query, "invoices", 0), "find the invoice the email carried: "},
		{"finding the customer", op(testsupport.Query, "customers", 0), "find the invoice's customer: "},
		{"changing where the invoice goes", op(testsupport.Update, "invoices", 0), "change where the invoice goes: "},
		{"reading where their invoices go", op(testsupport.Query, "customers", 1), "read the customer: "},
		{"changing it", op(testsupport.Update, "customers", 0), "change where the customer's invoices go: "},
		{"its entry", op(testsupport.Create, "activity", 0), "record customers.changed: "},
		{"making the link", op(testsupport.Create, "document_links", 0), "make a link to invoice "},
		{"queueing the email", op(testsupport.Create, "emails", 0), "queue the invoice email: "},
		{"finding the email that sent it again", op(testsupport.Query, "emails", 1), "find the email that sent email %d again: "},
		{"marking it sent again", op(testsupport.Update, "emails", 0), "mark email %d handled: "},
		{"the invoice's entry", op(testsupport.Create, "activity", 1), "record invoices.sent_again: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			_, _, failed := w.bounced(t)
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.Resend(t.Context(), sam, failed.ID, "accounts@kestrel.example", true)
				want := tt.says
				if strings.Contains(want, "%d") {
					want = fmt.Sprintf(want, failed.ID)
				}
				if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), want) {
					t.Fatalf("err = %v, want the database's failure, saying %q", err, want)
				}
				if _, ok := apierr.As(err); ok {
					t.Fatalf("err = %v, want the server's, not the client's", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
