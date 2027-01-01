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
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// fields is Kestrel Law with a contact, Dr. Nora Fields, whom the emails sent
// to the firm's own address greet by their first name.
func (w *world) fields(t *testing.T) *models.Customer {
	t.Helper()
	return w.customer(t, "Kestrel Law", "Burlington", "VT", func(c *models.Customer) { c.Contact = "Dr. Nora Fields" })
}

// letter is what the send window says when a test sends an invoice: the
// addresses given, with a subject and a message.
func letter(to ...string) invoices.SendInput {
	return invoices.SendInput{
		To: to, Subject: "Your invoice for the redesign", Message: "Hi Nora,\n\nHere is the invoice for the redesign.",
	}
}

// send sends d to the addresses given, failing the test if it cannot.
func (w *world) send(t *testing.T, d *invoices.Draft, to ...string) *invoices.Sent {
	t.Helper()
	sent, err := w.svc.Send(t.Context(), sam, d.Invoice.ID, letter(to...))
	if err != nil {
		t.Fatalf("send the invoice: %v", err)
	}
	return sent
}

// linksOf are the links to the invoice with id, the oldest first.
func (w *world) linksOf(t *testing.T, id uint64) []models.DocumentLink {
	t.Helper()
	var out []models.DocumentLink
	if err := w.db.Where("kind = ? AND document_id = ?", models.LinkInvoice, id).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// mailed is an email in the outbox as a test reads it, with what its template
// is given opened.
type mailed struct {
	models.Email
	Params map[string]any
}

// outbox is every email queued, the first first.
func (w *world) outbox(t *testing.T) []mailed {
	t.Helper()
	var rows []models.Email
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]mailed, 0, len(rows))
	for _, r := range rows {
		raw, err := w.keys.OpenParams(r.ParamsSealed)
		if err != nil {
			t.Fatalf("open email %d's parameters: %v", r.ID, err)
		}
		m := mailed{Email: r}
		if err := json.Unmarshal(raw, &m.Params); err != nil {
			t.Fatalf("email %d's parameters: %v", r.ID, err)
		}
		out = append(out, m)
	}
	return out
}

// actions are what each entry in history records, in its order.
func actions(history []models.Activity) []string {
	out := make([]string, 0, len(history))
	for _, h := range history {
		out = append(out, h.Action)
	}
	return out
}

// Sending a draft gives it the next number and keeps it as sent, with what it
// said of the business and the customer; each address is emailed a link of
// its own, staff get one to copy, and the trail says who sent it where.
func TestSendNumbersTheInvoiceAndEmailsEachAddress(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	d := w.make(t, redesign(c))
	w.clock = now.Add(time.Hour)

	// The customer's own address typed in capitals is still theirs, so its
	// email greets the contact; an address typed twice is sent to once.
	sent, err := w.svc.Send(t.Context(), sam, d.Invoice.ID, invoices.SendInput{
		To:      []string{" billing@kestrel.example ", "KESTREL-LAW@example.com", "Billing@Kestrel.example"},
		Subject: "  Your invoice  for the redesign ", Message: "Hi Nora,  \r\n\r\nHere is the invoice for the redesign.\n\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	inv := sent.Invoice
	if inv.Number == nil || *inv.Number != "INV-2026-0001" || inv.Status != models.InvoiceDue || inv.IsDraft() {
		t.Errorf("number %v, status %q; want INV-2026-0001, due", inv.Number, inv.Status)
	}
	if inv.SentAt == nil || !inv.SentAt.Equal(w.clock) || inv.SentBy != "Sam Ortiz" || !inv.UpdatedAt.Equal(w.clock) {
		t.Errorf("sent at %v by %q, changed at %v; want %v by Sam Ortiz", inv.SentAt, inv.SentBy, inv.UpdatedAt, w.clock)
	}
	to := []string{"billing@kestrel.example", "KESTREL-LAW@example.com"}
	if !slices.Equal(inv.SendTo, to) {
		t.Errorf("sent to %q, want %q", inv.SendTo, to)
	}
	if inv.Subtotal != 219600 || inv.TaxTotal != 7812 || inv.Total != 227412 {
		t.Errorf("totals %d + %d = %d, want what the draft came to", inv.Subtotal, inv.TaxTotal, inv.Total)
	}

	// What the invoice says beside its lines is kept with it, read back as
	// it was written.
	var kept models.Invoice
	if err := w.db.Take(&kept, inv.ID).Error; err != nil {
		t.Fatal(err)
	}
	const sentAs = `{"business":{"name":"Fjord Works","legal_name":"Fjord Works LLC",` +
		`"address":"200 Main Street\nSpringfield, VT 05156","tax_number":"83-1234567",` +
		`"email":"billing@fjordworks.example","phone":"(802) 555-0100","website":"","date_format":"month_day_year"},` +
		`"customer":{"name":"Kestrel Law","contact":"Dr. Nora Fields","email":"kestrel-law@example.com","tax_id":"",` +
		`"address_line1":"","address_line2":"","city":"Burlington","region":"VT","postcode":"","country":"US"},` +
		`"show_rates":true,"foot_note":"Thank you for your business.","language":"en"}`
	if got := said(t, kept.SentAs); got != sentAs {
		t.Errorf("kept as\n%s\nwant\n%s", got, sentAs)
	}
	if got := said(t, sent.Invoice.SentAs); got != sentAs {
		t.Errorf("returned as\n%s\nwant\n%s", got, sentAs)
	}

	// A link for each address, then staff's own, each opening the invoice for
	// 90 days from sending.
	ls := w.linksOf(t, inv.ID)
	var got []string
	for _, l := range ls {
		got = append(got, fmt.Sprintf("%s %q %s %d", l.Email, l.Name, l.ExpiresAt.UTC().Format(time.RFC3339), l.Views))
	}
	want := []string{
		`billing@kestrel.example "" 2027-03-08T16:00:00Z 0`,
		`KESTREL-LAW@example.com "Dr. Nora Fields" 2027-03-08T16:00:00Z 0`,
		` "" 2027-03-08T16:00:00Z 0`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("links\n%q\nwant\n%q", got, want)
	}
	if sent.StaffLink != w.links.URL(ls[2]) || !strings.HasPrefix(sent.StaffLink, site+"/i/") {
		t.Errorf("staff's link %q, want %q", sent.StaffLink, w.links.URL(ls[2]))
	}

	// Each address's email carries its own link, and says what the window
	// said, tidied as the invoice keeps its notes.
	mail := w.outbox(t)
	if len(mail) != 2 {
		t.Fatalf("%d emails queued, want 2", len(mail))
	}
	for i, m := range mail {
		l := ls[i]
		key := fmt.Sprintf("invoice:%d:link:%d", inv.ID, l.ID)
		if m.Template != "invoice" || m.Language != "en" || m.ToAddress != l.Email || m.ToName != l.Name ||
			m.Subject != "Your invoice for the redesign" || m.Status != models.EmailQueued ||
			m.DedupeKey == nil || *m.DedupeKey != key {
			t.Errorf("email %d: %s %s to %q <%s>, %q, %s, key %v; want it to %s, key %s",
				i, m.Template, m.Language, m.ToName, m.ToAddress, m.Subject, m.Status, m.DedupeKey, l.Email, key)
		}
		params := said(t, map[string]any{
			"customer": "Kestrel Law", "first": "Nora", "number": "INV-2026-0001", "title": "Website redesign",
			"issued": "Dec 8, 2026", "due": "Dec 23, 2026", "due_long": "Wednesday, December 23", "amount": "$2,274.12",
			"link": w.links.URL(l), "subject": "Your invoice for the redesign",
			"message": "Hi Nora,\n\nHere is the invoice for the redesign.",
		})
		if got := said(t, m.Params); got != params {
			t.Errorf("email %d says\n%s\nwant\n%s", i, got, params)
		}
	}

	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != invoices.ActionSent || e.Customer == nil || *e.Customer != c.ID ||
		said(t, e.Details) != `{"currency":"USD","number":"INV-2026-0001","title":"Website redesign",`+
			`"to":["billing@kestrel.example","KESTREL-LAW@example.com"],"total":227412}` {
		t.Errorf("entry %+v", e)
	}
	if got := actions(sent.History); !slices.Equal(got, []string{invoices.ActionSent, invoices.ActionDraftMade}) {
		t.Errorf("history %q", got)
	}

	// A sent invoice is no draft: the editor finds it no longer.
	if _, err := w.svc.Get(t.Context(), inv.ID); !coded(err, apierr.CodeNotFound) {
		t.Errorf("getting the sent invoice as a draft: %v, want not found", err)
	}
	// The next one sent takes the next number.
	next := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	if *next.Invoice.Number != "INV-2026-0002" {
		t.Errorf("the next is %s, want INV-2026-0002", *next.Invoice.Number)
	}
}

// A draft is sent as the rules stand when it is sent. When its tax has
// changed since it was saved, it is worked out again and its lines and taxes
// written over; when nothing has, they are left as they were.
func TestSendWorksTheInvoiceOutAgain(t *testing.T) {
	tests := []struct {
		name    string
		change  func(t *testing.T, w *world, c *models.Customer)
		rewrite bool
		total   int64
		amount  string
		taxes   []string
	}{
		{
			name:   "nothing changed",
			change: func(*testing.T, *world, *models.Customer) {},
			total:  227412, amount: "$2,274.12",
			taxes: []string{"1 state VT/ 6000 on 111600 = 6696", "2 local VT/Burlington 1000 on 111600 = 1116"},
		},
		{
			name: "the customer moved out of town",
			change: func(t *testing.T, w *world, c *models.Customer) {
				if err := w.db.Model(c).Update("city", "Montpelier").Error; err != nil {
					t.Fatal(err)
				}
			},
			rewrite: true, total: 226296, amount: "$2,262.96",
			taxes: []string{"1 state VT/ 6000 on 111600 = 6696"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.kestrel(t)
			d := w.make(t, redesign(c))
			tt.change(t, w, c)

			sent := w.send(t, d, "billing@kestrel.example")
			if sent.Invoice.Total != tt.total || !slices.Equal(taxWords(sent.Taxes), tt.taxes) {
				t.Errorf("total %d, taxes %q; want %d, %q", sent.Invoice.Total, taxWords(sent.Taxes), tt.total, tt.taxes)
			}
			if got, want := lineWords(sent.Lines), lineWords(d.Lines); !slices.Equal(got, want) {
				t.Errorf("lines %q, want %q", got, want)
			}
			rewritten := sent.Lines[0].ID != d.Lines[0].ID
			if rewritten != tt.rewrite {
				t.Errorf("lines rewritten: %v, want %v", rewritten, tt.rewrite)
			}
			if m := w.outbox(t); len(m) != 1 || m[0].Params["amount"] != tt.amount {
				t.Errorf("the email says %v, want %s", m, tt.amount)
			}
			if e := w.last(t); e.Details["total"] != float64(tt.total) {
				t.Errorf("the entry says %v, want a total of %d", e.Details, tt.total)
			}
		})
	}
}

// What cannot be sent is refused, saying why, and sends nothing: the draft
// stays a draft, no number is taken, and no link or email is made.
func TestSendRefuses(t *testing.T) {
	addresses := make([]string, 21)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("ap%d@kestrel.example", i)
	}
	with := func(edit func(in *invoices.SendInput)) invoices.SendInput {
		in := letter("billing@kestrel.example")
		edit(&in)
		return in
	}
	type prepare func(t *testing.T, w *world, d *invoices.Draft) uint64
	draft := func(_ *testing.T, _ *world, d *invoices.Draft) uint64 { return d.Invoice.ID }
	tests := []struct {
		name    string
		prepare prepare
		in      invoices.SendInput
		code    apierr.Code
		field   string
		says    string
	}{
		{"nobody to send to", draft, with(func(in *invoices.SendInput) { in.To = []string{" ", ""} }),
			apierr.CodeValidation, "to", "Add who the invoice goes to."},
		{"not an address", draft, with(func(in *invoices.SendInput) { in.To = []string{"kestrel"} }),
			apierr.CodeValidation, "to", `"kestrel" is not an email address.`},
		{"too many addresses", draft, with(func(in *invoices.SendInput) { in.To = addresses }),
			apierr.CodeValidation, "to", "An invoice can go to 20 addresses at most."},
		{"no subject", draft, with(func(in *invoices.SendInput) { in.Subject = " \t " }),
			apierr.CodeValidation, "subject", "Give the email a subject."},
		{"a subject too long", draft, with(func(in *invoices.SendInput) { in.Subject = strings.Repeat("a", 256) }),
			apierr.CodeValidation, "subject", "That is too long: 255 characters at most."},
		{"no message", draft, with(func(in *invoices.SendInput) { in.Message = "\n  \n" }),
			apierr.CodeValidation, "message", "Write what the email says."},
		{"a message too long", draft, with(func(in *invoices.SendInput) { in.Message = strings.Repeat("a", 5001) }),
			apierr.CodeValidation, "message", "That is too long: 5000 characters at most."},
		{"no such draft", func(*testing.T, *world, *invoices.Draft) uint64 { return 99 }, letter("billing@kestrel.example"),
			apierr.CodeNotFound, "", "There is no draft invoice 99."},
		{"sent already", func(t *testing.T, w *world, d *invoices.Draft) uint64 {
			w.send(t, d, "billing@kestrel.example")
			return d.Invoice.ID
		}, letter("billing@kestrel.example"), apierr.CodeConflict, "", "This invoice was sent, and is kept as it was sent."},
		{"the customer archived", func(t *testing.T, w *world, d *invoices.Draft) uint64 {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", d.Customer.ID).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
			return d.Invoice.ID
		}, letter("billing@kestrel.example"), apierr.CodeConflict, "", "Kestrel Law is archived: bring them back to send them an invoice."},
		{"no lines", func(t *testing.T, w *world, d *invoices.Draft) uint64 {
			for _, table := range []any{&models.InvoiceTax{}, &models.InvoiceLine{}} {
				if err := w.db.Where("invoice_id = ?", d.Invoice.ID).Delete(table).Error; err != nil {
					t.Fatal(err)
				}
			}
			return d.Invoice.ID
		}, letter("billing@kestrel.example"), apierr.CodeValidation, "lines", "Add a line to the invoice before sending it."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			d := w.make(t, redesign(w.kestrel(t)))
			id := tt.prepare(t, w, d)
			before := w.snapshot(t)

			_, err := w.svc.Send(t.Context(), sam, id, tt.in)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("got %s on %q: %q; want %s on %q: %q", e.Code, field, e.Message, tt.code, tt.field, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// An email written for the number the window showed goes only while that is
// the number sending gives: once another invoice has taken it, the draft is
// not sent, the number goes back to the count, and the refusal names the one
// sending gives now, with which the email then goes. Written for no number, it
// goes as it is.
func TestSendRefusesAnEmailWrittenForANumberSinceGiven(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.kestrel(t)
	first, second := w.make(t, redesign(c)), w.make(t, redesign(c))
	written := func(number string) invoices.SendInput {
		in := letter("billing@kestrel.example")
		in.Message, in.Number = "Hi Nora,\n\nHere is invoice "+number+".", number
		return in
	}
	if got := w.send(t, first, "billing@kestrel.example").Invoice.Number; got == nil || *got != "INV-2026-0001" {
		t.Fatalf("the first invoice took %v, want INV-2026-0001", got)
	}
	before := w.snapshot(t)

	_, err := w.svc.Send(t.Context(), sam, second.Invoice.ID, written("INV-2026-0001"))
	e, field := refusal(t, err)
	if e.Code != apierr.CodeNumberChanged || e.Status != http.StatusConflict || field != "" ||
		e.Message != "The next invoice number is INV-2026-0002 now, not INV-2026-0001: check what the email says, then send it again." {
		t.Errorf("got %d %s on %q: %q; want the number changed", e.Status, e.Code, field, e.Message)
	}
	if e.Details["number"] != "INV-2026-0002" || e.Details["was"] != "INV-2026-0001" {
		t.Errorf("details %v, want the number now and the one the email was written for", e.Details)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	sent, err := w.svc.Send(t.Context(), sam, second.Invoice.ID, written("INV-2026-0002"))
	if err != nil {
		t.Fatal(err)
	}
	if sent.Invoice.Number == nil || *sent.Invoice.Number != "INV-2026-0002" {
		t.Errorf("sent as %v, want INV-2026-0002", sent.Invoice.Number)
	}
	mail := w.outbox(t)
	if got := mail[len(mail)-1].Params["message"]; got != "Hi Nora,\n\nHere is invoice INV-2026-0002." {
		t.Errorf("the email says %q, want the number it has", got)
	}

	third := w.make(t, redesign(c))
	if sent, err := w.svc.Send(t.Context(), sam, third.Invoice.ID, letter("billing@kestrel.example")); err != nil ||
		*sent.Invoice.Number != "INV-2026-0003" {
		t.Errorf("written for no number: %v, %v; want sent as INV-2026-0003", sent, err)
	}
}

// Sending again emails the addresses given, each with a link of its own, and
// leaves the invoice as it was sent; a void invoice is not sent again.
func TestSendAgain(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.kestrel(t)
	d := w.make(t, redesign(c))
	first := w.send(t, d, "billing@kestrel.example")
	number := *first.Invoice.Number
	w.clock = now.Add(24 * time.Hour)

	again, err := w.svc.SendAgain(t.Context(), sam, number, invoices.SendInput{
		To: []string{"ap@kestrel.example"}, Subject: "Invoice INV-2026-0001, again", Message: "Here it is again.",
	})
	if err != nil {
		t.Fatal(err)
	}
	inv := again.Invoice
	if !inv.SentAt.Equal(now) || !slices.Equal(inv.SendTo, []string{"billing@kestrel.example"}) || !inv.UpdatedAt.Equal(now) {
		t.Errorf("sent at %v to %q, changed at %v: want it as it was first sent", inv.SentAt, inv.SendTo, inv.UpdatedAt)
	}
	ls := w.linksOf(t, inv.ID)
	if len(ls) != 3 || ls[2].Email != "ap@kestrel.example" || ls[2].Name != "" {
		t.Fatalf("links %+v, want a third, to ap@kestrel.example", ls)
	}
	mail := w.outbox(t)
	if len(mail) != 2 {
		t.Fatalf("%d emails, want 2", len(mail))
	}
	m := mail[1]
	if m.ToAddress != "ap@kestrel.example" || m.Subject != "Invoice INV-2026-0001, again" ||
		m.Params["link"] != w.links.URL(ls[2]) || m.Params["message"] != "Here it is again." ||
		*m.DedupeKey != fmt.Sprintf("invoice:%d:link:%d", inv.ID, ls[2].ID) {
		t.Errorf("email to %s, %q, %v, key %s", m.ToAddress, m.Subject, m.Params, *m.DedupeKey)
	}
	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != invoices.ActionSentAgain || *e.Customer != c.ID ||
		said(t, e.Details) != `{"number":"INV-2026-0001","to":["ap@kestrel.example"]}` {
		t.Errorf("entry %+v", e)
	}
	if got := actions(again.History); !slices.Equal(got,
		[]string{invoices.ActionSentAgain, invoices.ActionSent, invoices.ActionDraftMade}) {
		t.Errorf("history %q", got)
	}

	t.Run("refused", func(t *testing.T) {
		tests := []struct {
			name    string
			prepare func(t *testing.T)
			number  string
			in      invoices.SendInput
			code    apierr.Code
			field   string
			says    string
		}{
			{"nobody to send to", func(*testing.T) {}, number, letter(),
				apierr.CodeValidation, "to", "Add who the invoice goes to."},
			{"no such invoice", func(*testing.T) {}, "INV-2026-0099", letter("ap@kestrel.example"),
				apierr.CodeNotFound, "", "There is no invoice INV-2026-0099."},
			{"void", func(t *testing.T) {
				if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
					t.Fatal(err)
				}
			}, number, letter("ap@kestrel.example"), apierr.CodeConflict, "", "INV-2026-0001 is void, so it is not sent again."},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				tt.prepare(t)
				before := w.snapshot(t)
				_, err := w.svc.SendAgain(t.Context(), sam, tt.number, tt.in)
				e, field := refusal(t, err)
				if e.Code != tt.code || field != tt.field || e.Message != tt.says {
					t.Errorf("got %s on %q: %q; want %s on %q: %q", e.Code, field, e.Message, tt.code, tt.field, tt.says)
				}
				if after := w.snapshot(t); after != before {
					t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
				}
			})
		}
	})
}

// The email the send window offers goes to the invoice's addresses, with the
// subject and message its template writes: greeting the contact by their
// first name, or nobody in particular, and naming the invoice by what it is
// for when it says, and by the number it has or would have.
func TestOutgoing(t *testing.T) {
	tests := []struct {
		name    string
		contact string
		title   string
		want    invoices.Outgoing
	}{
		{"a contact and a title", "Dr. Nora Fields", "Website redesign", invoices.Outgoing{
			To: []string{"billing@kestrel.example"}, Subject: "New invoice: Website redesign",
			Message: "Hi Nora,\n\nHere is invoice INV-2026-0001, for Website redesign.", Number: "INV-2026-0001",
		}},
		{"a contact of one name", "Nora", "Website redesign", invoices.Outgoing{
			To: []string{"billing@kestrel.example"}, Subject: "New invoice: Website redesign",
			Message: "Hi Nora,\n\nHere is invoice INV-2026-0001, for Website redesign.", Number: "INV-2026-0001",
		}},
		{"neither", "", "", invoices.Outgoing{
			To: []string{"billing@kestrel.example"}, Subject: "New invoice INV-2026-0001 from Fjord Works",
			Message: "Hello,\n\nHere is invoice INV-2026-0001.", Number: "INV-2026-0001",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.customer(t, "Kestrel Law", "Burlington", "VT", func(c *models.Customer) { c.Contact = tt.contact })
			in := redesign(c)
			in.Title = tt.title
			d := w.make(t, in)

			got, err := w.svc.Outgoing(t.Context(), d.Invoice.ID)
			if err != nil {
				t.Fatal(err)
			}
			if said(t, got) != said(t, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}

	t.Run("sent", func(t *testing.T) {
		w := newWorld(t)
		w.vermont(t)
		w.product(t, "design-day", "Design, one day", 120000, false)
		c := w.kestrel(t)
		sent := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example", "ap@kestrel.example")
		next := w.make(t, redesign(c))

		// The next draft would take the next number; the one sent is offered
		// again under its own, to the addresses it went to.
		o, err := w.svc.Outgoing(t.Context(), next.Invoice.ID)
		if err != nil || o.Number != "INV-2026-0002" {
			t.Errorf("the next draft's: %+v, %v; want INV-2026-0002", o, err)
		}
		o, err = w.svc.OutgoingSent(t.Context(), *sent.Invoice.Number)
		want := invoices.Outgoing{
			To: []string{"billing@kestrel.example", "ap@kestrel.example"}, Subject: "New invoice: Website redesign",
			Message: "Hello,\n\nHere is invoice INV-2026-0001, for Website redesign.", Number: "INV-2026-0001",
		}
		if err != nil || said(t, o) != said(t, want) {
			t.Errorf("the sent one's: %+v, %v; want %+v", o, err, want)
		}
		if _, err := w.svc.Outgoing(t.Context(), sent.Invoice.ID); !coded(err, apierr.CodeNotFound) {
			t.Errorf("a sent invoice's, as a draft: %v, want not found", err)
		}
		if _, err := w.svc.OutgoingSent(t.Context(), "INV-2026-0099"); !coded(err, apierr.CodeNotFound) {
			t.Errorf("no invoice's: %v, want not found", err)
		}
	})
}

// paysOnline answers how the tests' invoices can be paid online, as the
// payment service does: now, or nil while nothing can be, with no fee for a
// customer whose fees are waived; it keeps the currency it was last asked
// about, and the customer, and leaves out the ways the invoice has turned off.
// What autopay charges now is the world's payments' to say.
type paysOnline struct {
	*payments.Service
	now      *models.SentPaying
	asked    string
	customer *models.Customer
}

func (p *paysOnline) Paying(currency string) *models.SentPaying {
	p.asked, p.customer = currency, nil
	return p.now
}

func (p *paysOnline) PayingOn(inv models.Invoice, c models.Customer) *models.SentPaying {
	p.asked, p.customer = inv.Currency, &c
	if p.now == nil {
		return nil
	}
	now := *p.now
	if c.FeesOff {
		now.FeeRate, now.FeeFixed, now.PayPalFeeRate, now.PayPalFeeFixed = 0, 0, 0, 0
	}
	now.Methods = slices.DeleteFunc(slices.Clone(now.Methods), func(m string) bool { return !inv.Takes(m) })
	now.OnlineOnly = !inv.Takes(models.WayByHand)
	if len(now.Methods) == 0 {
		return nil
	}
	return &now
}

// An invoice sent while it can be paid online keeps how with what it said,
// which no change afterwards changes, and one sent while it cannot be keeps
// nothing of it. A statement, drawn as things stand, says how the customer
// can pay today.
func TestAnInvoiceKeepsHowItCouldBePaidOnline(t *testing.T) {
	w := newWorld(t)
	drawn := w.drawing()
	card := &models.SentPaying{Site: "billing.example", Methods: []string{models.MethodCard}, FeeRate: 3000}
	online := &paysOnline{Service: w.payments, now: card}
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Paying: online}, testsupport.Logger())
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	kept := func(id uint64) *models.SentPaying {
		t.Helper()
		var inv models.Invoice
		if err := w.db.Take(&inv, id).Error; err != nil {
			t.Fatal(err)
		}
		return inv.SentAs.Paying
	}

	first := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	if got := kept(first.Invoice.ID); !reflect.DeepEqual(got, card) {
		t.Errorf("kept %+v, want %+v", got, card)
	}
	// It was asked how an invoice in its own currency can be paid, as a bank
	// account pays one currency alone.
	if online.asked != first.Invoice.Currency || online.asked == "" {
		t.Errorf("asked how an invoice in %q can be paid, want %q", online.asked, first.Invoice.Currency)
	}
	online.now = nil
	second := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	if got := kept(second.Invoice.ID); got != nil {
		t.Errorf("sent while nothing can be paid online, kept %+v", got)
	}
	if got := kept(first.Invoice.ID); !reflect.DeepEqual(got, card) {
		t.Errorf("the first now says %+v, want what it was sent with", got)
	}

	online.now = card
	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	if got := drawn.statements[0].Paying; !reflect.DeepEqual(got, card) {
		t.Errorf("the statement says %+v, want %+v", got, card)
	}
}

// While an invoice can be paid online, each email about it says so as things
// stand when it is written, as the page its link opens offers it then: the
// send window and the email it sends, sending it again and a reminder name
// the ways and what a card and PayPal cost, in the invoice's currency. Once
// nothing can be paid online, or nothing of it is owed, they only show it.
func TestAnInvoicesEmailsSayHowItCanBePaidOnline(t *testing.T) {
	w := newWorld(t)
	both := []string{models.MethodCard, models.MethodBankAccount}
	online := &paysOnline{Service: w.payments,
		now: &models.SentPaying{Site: "billing.example", Methods: both, FeeRate: 3000}}
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Paying: online}, testsupport.Logger())
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	lastSays := func() string {
		t.Helper()
		mails := w.outbox(t)
		return said(t, mails[len(mails)-1].Params["paying"])
	}

	d := w.make(t, redesign(c))
	if o, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || !reflect.DeepEqual(o.Paying, both) {
		t.Fatalf("the draft's email pays by %v, %v; want %v", o.Paying, err, both)
	}
	sent := w.send(t, d, "billing@kestrel.example")
	number := *sent.Invoice.Number
	if got, want := lastSays(), `{"bank":true,"card":true,"fee":"3%","paypal":false,"paypal_fee":""}`; got != want {
		t.Errorf("the email it sent says %s, want %s", got, want)
	}
	if o, err := w.svc.OutgoingSent(t.Context(), number); err != nil || !reflect.DeepEqual(o.Paying, both) {
		t.Errorf("sent again, its email pays by %v, %v; want %v", o.Paying, err, both)
	}

	fees := []struct {
		name   string
		paying models.SentPaying
		want   string
	}{
		{"a percent and an amount", models.SentPaying{Methods: both, FeeRate: 2900, FeeFixed: 30},
			`{"bank":true,"card":true,"fee":"2.9% + $0.30","paypal":false,"paypal_fee":""}`},
		{"an amount alone, by card alone", models.SentPaying{Methods: []string{models.MethodCard}, FeeFixed: 50},
			`{"bank":false,"card":true,"fee":"$0.50","paypal":false,"paypal_fee":""}`},
		{"no fee, from a bank account alone", models.SentPaying{Methods: []string{models.MethodBankAccount}},
			`{"bank":true,"card":false,"fee":"","paypal":false,"paypal_fee":""}`},
		{"with PayPal too, each fee its own", models.SentPaying{
			Methods: []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}, FeeRate: 3000,
			PayPalFeeRate: 3490, PayPalFeeFixed: 49,
		}, `{"bank":true,"card":true,"fee":"3%","paypal":true,"paypal_fee":"3.49% + $0.49"}`},
		{"with PayPal alone, adding no fee", models.SentPaying{Methods: []string{models.MethodPayPal}},
			`{"bank":false,"card":false,"fee":"","paypal":true,"paypal_fee":""}`},
	}
	for _, tt := range fees {
		t.Run(tt.name, func(t *testing.T) {
			online.now = &tt.paying
			if _, err := w.svc.SendAgain(t.Context(), sam, number, letter("ap@kestrel.example")); err != nil {
				t.Fatal(err)
			}
			if got := lastSays(); got != tt.want {
				t.Errorf("sent again, it says %s, want %s", got, tt.want)
			}
		})
	}

	online.now = &models.SentPaying{Methods: both, FeeRate: 3000}
	w.remind(t, number)
	if got, want := lastSays(), `{"bank":true,"card":true,"fee":"3%","paypal":false,"paypal_fee":""}`; got != want {
		t.Errorf("the reminder says %s, want %s", got, want)
	}
	online.now = nil
	w.remind(t, number)
	if got := lastSays(); got != "null" {
		t.Errorf("a reminder while nothing can be paid online says %s", got)
	}
	if o, err := w.svc.OutgoingSent(t.Context(), number); err != nil || o.Paying != nil {
		t.Errorf("while nothing can be paid online, its email pays by %v, %v", o.Paying, err)
	}

	online.now = &models.SentPaying{Methods: both, FeeRate: 3000}
	w.pay(t, c, today, payments.Apply{Number: number, Amount: sent.Invoice.Total})
	if o, err := w.svc.OutgoingSent(t.Context(), number); err != nil || o.Paying != nil {
		t.Errorf("paid, its email pays by %v, %v", o.Paying, err)
	}
}
