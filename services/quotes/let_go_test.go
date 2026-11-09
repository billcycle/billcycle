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

package quotes_test

import (
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// What BillCycle sends by itself goes to nobody let go since the document was
// sent, or scheduled to be: an invoice's reminder, the email of its late fee,
// a quote's reminder and a scheduled send go to the address that took the
// place of one the customer's form changed, once, and without one taken off;
// and a document that went nowhere else goes where the customer's do now.
func TestWhatGoesByItselfOnceAnAddressIsLetGo(t *testing.T) {
	const contact, front, owen = "northwind-cycles@example.com", "front@northwind.example", "owen@marsh-books.example"
	takenOff := func(t *testing.T, w *world, staff *customers.Service, c models.Customer) error {
		p, err := people.Find(t.Context(), w.db, owen)
		if err != nil {
			return err
		}
		return staff.RemovePerson(t.Context(), w.as("sam"), c.Slug, p.ID)
	}
	changed := func(t *testing.T, w *world, staff *customers.Service, c models.Customer) error {
		_, err := staff.Change(t.Context(), customers.Who{Actor: w.as("sam"), SignIns: true}, c.Slug, customers.Input{
			Name: c.Name, Contact: c.Contact, Email: front, SendTo: []string{front}, TermsDays: &c.TermsDays,
			Currency: c.Currency, Language: c.Language,
			Address: customers.Address{City: c.City, Region: c.Region, Country: c.Country},
		})
		return err
	}
	tests := []struct {
		name string
		// to is where each document went, and goes is where what is sent of
		// it once change is made does.
		to     []string
		change func(t *testing.T, w *world, staff *customers.Service, c models.Customer) error
		goes   []string
	}{
		{"taken off", []string{contact, "Owen@Marsh-Books.example"}, takenOff, []string{contact}},
		{"taken off, going nowhere else", []string{owen}, takenOff, []string{contact}},
		{"changed", []string{"Northwind-Cycles@Example.com", owen}, changed, []string{front, owen}},
		{"changed to one it goes to", []string{contact, owen, front}, changed, []string{owen, front}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.LateFees = settings.LateFees{
				AddFees: true, FeePercent: 1.5, FeeAfter: 2, FeeEvery: 30, FeeMost: 3, TellCustomer: true, RemindAfter: "2",
			}
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			w.joins(t, c, "Owen Marsh", owen, models.MemberOwner)
			w.bills.MorningWith(w.svc)
			draft := func(due string) uint64 {
				t.Helper()
				d, err := w.bills.Create(t.Context(), w.as("sam"), invoices.Input{
					Customer: c.Slug, SendTo: tt.to, Title: "Store repairs", IssuedOn: today, DueOn: due,
					Lines: []invoices.LineInput{{Kind: models.LineItem, Description: "Repairs", Quantity: 1000, UnitPrice: 9000}},
				})
				if err != nil {
					t.Fatal(err)
				}
				return d.Invoice.ID
			}
			email := invoices.SendInput{To: tt.to, Subject: "Your invoice", Message: "Hi Gerald,\n\nHere it is."}
			if _, err := w.bills.Send(t.Context(), w.as("sam"), draft("2026-12-11"), email); err != nil {
				t.Fatal(err)
			}
			if _, err := w.bills.Schedule(t.Context(), w.as("sam"), draft("2027-01-10"),
				invoices.ScheduleInput{SendInput: email, At: "2026-12-13T06:00"}); err != nil {
				t.Fatal(err)
			}
			quote := store(c)
			quote.ValidUntil = "2026-12-20"
			w.create(t, w.as("sam"), quote)
			w.sent(t, "QUO-2026-0001", tt.to...)

			staff := customers.New(w.db, w.rules, customers.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
			if err := tt.change(t, w, staff, c); err != nil {
				t.Fatal(err)
			}
			before := len(w.outbox(t))
			w.clock = morningOf("2026-12-13")
			if n, err := w.bills.SendDue(t.Context()); err != nil || n != 1 {
				t.Fatalf("SendDue = %d, %v", n, err)
			}
			if m, err := w.bills.MorningPass(t.Context()); err != nil || m != (invoices.Morning{Fees: 1, Reminded: 1, Quotes: 1}) {
				t.Fatalf("MorningPass = %+v, %v", m, err)
			}
			went := map[string][]string{}
			for _, m := range w.outbox(t)[before:] {
				went[m.Template] = append(went[m.Template], m.ToAddress)
			}
			for _, template := range []string{
				mail.TemplateInvoice, mail.TemplateOverdue, mail.TemplateLateFee, mail.TemplateQuoteReminder,
			} {
				if !slices.Equal(went[template], tt.goes) {
					t.Errorf("the %s email went to %q, want %q", template, went[template], tt.goes)
				}
			}
		})
	}
}
