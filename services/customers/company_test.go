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

package customers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/testsupport"
)

// dana adds Harbor & Pine Dental with its contact, Dana Whitlock, at its
// address in Maine.
func (w *world) dana(t *testing.T) *models.Customer {
	t.Helper()
	in := harbor()
	in.Contact = "Dana Whitlock"
	in.Address = customers.Address{Line1: "88 Commercial Street", City: "Portland", Region: "ME", Postcode: "04101", Country: "US"}
	return w.add(t, in)
}

// card is Harbor & Pine Dental's Company card as the portal sends it.
func card() customers.Company {
	return customers.Company{
		Name: "Harbor & Pine Dental", TaxID: "47-2918360", Phone: "(207) 555-0186",
		Address: customers.Address{Line1: "88 Commercial Street", Line2: "Suite 2", City: "Portland", Region: "ME", Postcode: "04101"},
	}
}

// lastSaid is the newest entry's actor, action and details, as JSON.
func (w *world) lastSaid(t *testing.T) string {
	t.Helper()
	all := w.entries(t)
	e := all[len(all)-1]
	var details map[string]any
	if err := json.Unmarshal([]byte(e.Details), &details); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(details); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s %s %s %s", e.ActorKind, e.ActorName, e.Action, strings.TrimSpace(b.String()))
}

// The contact saves the Company card: what changed is kept, the country
// stays as staff set it, and the trail says the contact changed which
// fields; saved again unchanged, nothing is written.
func TestChangeCompany(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	w.clock = now.Add(time.Hour)

	in := card()
	in.Name = "  Harbor &   Pine Dental "
	in.Address.Country = "CA"
	got, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, in)
	if err != nil {
		t.Fatal(err)
	}
	kept := w.stored(t, c.ID)
	if kept.Name != "Harbor & Pine Dental" || kept.AddressLine2 != "Suite 2" || kept.Country != "US" || kept.Region != "ME" ||
		kept.TaxID != "47-2918360" || kept.Phone != "(207) 555-0186" || !kept.UpdatedAt.Equal(w.clock) ||
		got.TaxID != kept.TaxID {
		t.Errorf("kept %+v", kept)
	}
	if said := w.lastSaid(t); said !=
		`customer Dana Whitlock customers.changed {"fields":["phone","tax_id","address"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}

	entries := len(w.entries(t))
	w.clock = now.Add(2 * time.Hour)
	if _, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, card()); err != nil {
		t.Fatal(err)
	}
	if n := len(w.entries(t)); n != entries || !w.stored(t, c.ID).UpdatedAt.Equal(now.Add(time.Hour)) {
		t.Errorf("saved unchanged: %d entries, want %d", n, entries)
	}

	// A new name is kept, and named by the trail.
	in = card()
	in.Name = "Harbor & Pine Family Dental"
	if _, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, in); err != nil {
		t.Fatal(err)
	}
	if said := w.lastSaid(t); said !=
		`customer Dana Whitlock customers.changed {"fields":["name"],"name":"Harbor & Pine Family Dental"}` {
		t.Errorf("renamed, the trail says %s", said)
	}
}

// What the Company card cannot keep is refused under its field, and a name
// another customer has is refused without saying whose it is.
func TestChangeCompanyRefuses(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	w.add(t, customers.Input{Name: "Birchwood Books", Email: "hello@birchwood.example"})
	long := strings.Repeat("x", 300)
	tests := []struct {
		name  string
		edit  func(*customers.Company)
		field string
	}{
		{"no name", func(in *customers.Company) { in.Name = "  " }, "name"},
		{"a name too long", func(in *customers.Company) { in.Name = long }, "name"},
		{"another customer's name", func(in *customers.Company) { in.Name = "birchwood books" }, "name"},
		{"a tax ID too long", func(in *customers.Company) { in.TaxID = long }, "tax_id"},
		{"a phone too long", func(in *customers.Company) { in.Phone = long }, "phone"},
		{"a city too long", func(in *customers.Company) { in.Address.City = long }, "city"},
	}
	before := w.snapshot(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := card()
			tc.edit(&in)
			_, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tc.field {
				t.Errorf("refused as %s under %q, want %q", e.Code, field, tc.field)
			}
			if strings.Contains(e.Message, "Sam Ortiz") || strings.Contains(e.Message, "Birchwood") {
				t.Errorf("the refusal says whose the name is: %q", e.Message)
			}
		})
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("a refusal changed what was there:\nbefore %s\nafter  %s", before, after)
	}
	_, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, func() customers.Company {
		in := card()
		in.Name = "Birchwood Books"
		return in
	}())
	if e, _ := refusal(t, err); e.Message != "That name cannot be used here. Ask Fjord Works to change it for you." {
		t.Errorf("another customer's name: %q", e.Message)
	}
}

// The contact adds an address for invoices to go to and takes one off, each
// change on the trail as theirs; an address there already, one past the
// most, one they do not go to and the last are refused.
func TestRecipients(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	who := audit.Contact(*c)

	got, err := w.svc.AddRecipient(t.Context(), who, c.Slug, "  jamie.cole@bookkeeping.example ")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"office@harborpine.example", "jamie.cole@bookkeeping.example"}; !reflect.DeepEqual(got.SendTo, want) ||
		!reflect.DeepEqual(w.stored(t, c.ID).SendTo, want) {
		t.Errorf("sent to %v", got.SendTo)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.changed {"fields":["send_to"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}
	for _, typed := range []string{"JAMIE.COLE@bookkeeping.example", "", "not an address"} {
		if _, err := w.svc.AddRecipient(t.Context(), who, c.Slug, typed); err == nil {
			t.Errorf("added %q", typed)
		} else if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "email" {
			t.Errorf("adding %q: %s under %q", typed, e.Code, field)
		}
	}

	got, err = w.svc.RemoveRecipient(t.Context(), who, c.Slug, "OFFICE@harborpine.example")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.SendTo, []string{"jamie.cole@bookkeeping.example"}) {
		t.Errorf("after taking one off, sent to %v", got.SendTo)
	}
	if _, err := w.svc.RemoveRecipient(t.Context(), who, c.Slug, "nobody@example.com"); err == nil {
		t.Error("took off an address invoices do not go to")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
		t.Errorf("an address they do not go to: %s", e.Code)
	}
	if _, err := w.svc.RemoveRecipient(t.Context(), who, c.Slug, "jamie.cole@bookkeeping.example"); err == nil {
		t.Error("took off the last address")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeConflict {
		t.Errorf("the last address: %s", e.Code)
	}

	// Twenty addresses are the most.
	for i := len(got.SendTo); i < 20; i++ {
		if _, err := w.svc.AddRecipient(t.Context(), who, c.Slug, fmt.Sprintf("person%d@harborpine.example", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.svc.AddRecipient(t.Context(), who, c.Slug, "one-more@harborpine.example"); err == nil {
		t.Error("added a twenty-first address")
	}
}

// The Invoices switch of the person signed in puts their own address among
// those invoices go to, or takes it off, as theirs on the trail; it stays
// while it is the only one, it is not put past the most, and asking for what
// is so already changes nothing.
func TestChooseInvoices(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	dana := w.contact(t, c.ID)
	who := audit.Person(dana.Person, c.ID)
	choose := func(on bool) (*models.Customer, error) {
		t.Helper()
		got, m, err := w.svc.ChooseInvoices(t.Context(), who, c.Slug, dana.Person.ID, on)
		if err == nil && m.Person.Email != c.Email {
			t.Errorf("answered for %s", m.Person.Email)
		}
		return got, err
	}

	if _, err := choose(false); err == nil {
		t.Fatal("took off the only address")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || !strings.Contains(e.Message, "yours stays") {
		t.Fatalf("the only address: %v", err)
	}
	if _, err := w.svc.AddRecipient(t.Context(), who, c.Slug, "jamie.cole@bookkeeping.example"); err != nil {
		t.Fatal(err)
	}
	before := len(w.entries(t))
	got, err := choose(false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.SendTo, []string{"jamie.cole@bookkeeping.example"}) ||
		!reflect.DeepEqual(w.stored(t, c.ID).SendTo, got.SendTo) {
		t.Fatalf("off: sent to %v", got.SendTo)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.changed {"fields":["send_to"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}
	if got, err := choose(false); err != nil || len(got.SendTo) != 1 {
		t.Fatalf("off again: %v, %v", got, err)
	}
	if got, err := choose(true); err != nil ||
		!reflect.DeepEqual(got.SendTo, []string{"jamie.cole@bookkeeping.example", "office@harborpine.example"}) {
		t.Fatalf("on: %v, %v", got, err)
	}
	if got, err := choose(true); err != nil || len(got.SendTo) != 2 {
		t.Fatalf("on again: %v, %v", got, err)
	}
	if n := len(w.entries(t)); n != before+2 {
		t.Errorf("%d entries for two changes", n-before)
	}

	// Off, with the most there already, it is not put back.
	if _, err := choose(false); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < models.MaxSendTo; i++ {
		if _, err := w.svc.AddRecipient(t.Context(), who, c.Slug, fmt.Sprintf("person%d@harborpine.example", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := choose(true); err == nil {
		t.Error("put the contact's address past the most")
	} else if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "invoices" {
		t.Errorf("past the most: %s under %q", e.Code, field)
	}
}

// The Quotes switch of the person signed in leaves their own address out of
// where new quotes go, or puts it back, on their place at the customer,
// recorded as theirs; their Receipts switch does so for receipts, and their
// Reminders switch for the reminders of the customer's invoices, each
// leaving the others as they were. None is the switch on the customer's
// form, which leaves the whole customer out of reminders and stays staff's.
func TestChooseQuotesReceiptsAndReminders(t *testing.T) {
	type choice func(*customers.Service, context.Context, audit.Actor, string, uint64, bool) (*models.Customer,
		*models.Member, error)
	// reminded is where the reminders of an invoice to every address the
	// customer's invoices go to would go.
	reminded := func(c *models.Customer, ms []models.Member) []string {
		inv := models.Invoice{SendTo: c.SendTo}
		return inv.RemindersTo(ms)
	}
	tests := []struct {
		field  string
		choose choice
		off    func(models.Membership) bool
		to     func(*models.Customer, []models.Member) []string
		others func(models.Membership) bool
	}{
		{"quotes", (*customers.Service).ChooseQuotes, func(m models.Membership) bool { return m.QuotesOff },
			(*models.Customer).QuotesTo, func(m models.Membership) bool { return m.ReceiptsOff || m.RemindersOff }},
		{"receipts", (*customers.Service).ChooseReceipts, func(m models.Membership) bool { return m.ReceiptsOff },
			(*models.Customer).ReceiptsTo, func(m models.Membership) bool { return m.QuotesOff || m.RemindersOff }},
		{"reminders", (*customers.Service).ChooseReminders, func(m models.Membership) bool { return m.RemindersOff },
			reminded, func(m models.Membership) bool { return m.QuotesOff || m.ReceiptsOff }},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			w := newWorld(t, oneCurrency())
			c := w.dana(t)
			dana := w.contact(t, c.ID)
			who := audit.Person(dana.Person, c.ID)

			got, m, err := tt.choose(w.svc, t.Context(), who, c.Slug, dana.Person.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			stored := w.contact(t, c.ID)
			if !tt.off(m.Membership) || !tt.off(stored.Membership) || tt.others(m.Membership) ||
				slices.Contains(tt.to(got, []models.Member{stored}), c.Email) {
				t.Fatalf("%s still go to %v", tt.field, tt.to(got, []models.Member{stored}))
			}
			if got.RemindersOff || w.stored(t, c.ID).RemindersOff {
				t.Fatal("the customer was left out of reminders")
			}
			want := `customer Dana Whitlock customers.changed {"fields":["` + tt.field + `"],"name":"Harbor & Pine Dental"}`
			if said := w.lastSaid(t); said != want {
				t.Errorf("the trail says %s", said)
			}
			before := len(w.entries(t))
			if _, m, err := tt.choose(w.svc, t.Context(), who, c.Slug, dana.Person.ID, false); err != nil ||
				!tt.off(m.Membership) || len(w.entries(t)) != before {
				t.Fatalf("off again: %v, %v", m, err)
			}
			if _, m, err := tt.choose(w.svc, t.Context(), who, c.Slug, dana.Person.ID, true); err != nil ||
				tt.off(m.Membership) || tt.off(w.contact(t, c.ID).Membership) {
				t.Fatalf("on again: %v, %v", m, err)
			}
			if _, _, err := tt.choose(w.svc, t.Context(), who, "nobody", dana.Person.ID, true); err == nil {
				t.Error("chose for a customer there is none of")
			}
		})
	}
}

// A person no longer one of the customer's people, taken out while signed
// in, is asked to sign in again by each switch, which changes nothing.
func TestChooseAsSomebodyTakenOut(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	dana := w.contact(t, c.ID)
	who := audit.Person(dana.Person, c.ID)
	if err := w.db.Where("id = ?", dana.Membership.ID).Delete(&models.Membership{}).Error; err != nil {
		t.Fatal(err)
	}
	type choice func(*customers.Service, context.Context, audit.Actor, string, uint64, bool) (*models.Customer,
		*models.Member, error)
	for name, choose := range map[string]choice{
		"invoices": (*customers.Service).ChooseInvoices, "quotes": (*customers.Service).ChooseQuotes,
		"receipts": (*customers.Service).ChooseReceipts, "reminders": (*customers.Service).ChooseReminders,
	} {
		t.Run(name, func(t *testing.T) {
			before := len(w.entries(t))
			_, _, err := choose(w.svc, t.Context(), who, c.Slug, dana.Person.ID, false)
			if e, _ := refusal(t, err); e.Code != apierr.CodeUnauthorized {
				t.Errorf("= %v, want to sign in again", err)
			}
			if got := w.stored(t, c.ID); got.RemindersOff || len(got.SendTo) != 1 || len(w.entries(t)) != before {
				t.Error("a change was made")
			}
		})
	}
}

// A customer chooses what they are billed in only when the business lets
// customers choose, from the currencies it offers, and only before their
// first invoice.
func TestChooseCurrency(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	who := audit.Contact(*c)
	if _, err := w.svc.ChooseCurrency(t.Context(), who, c.Slug, "CAD"); err == nil {
		t.Error("chose a currency with one for everyone")
	} else if e, field := refusal(t, err); field != "currency" || e.Message != "Fjord Works bills everyone in USD." {
		t.Errorf("one for everyone: %q under %q", e.Message, field)
	}
	entries := len(w.entries(t))
	if got, err := w.svc.ChooseCurrency(t.Context(), who, c.Slug, "usd"); err != nil || got.Currency != "USD" ||
		len(w.entries(t)) != entries {
		t.Errorf("choosing the one they have: %v, %v", got, err)
	}

	w = newWorld(t, choosing())
	c = w.dana(t)
	who = audit.Contact(*c)
	if _, err := w.svc.ChooseCurrency(t.Context(), who, c.Slug, "EUR"); err == nil {
		t.Error("chose a currency not offered")
	} else if _, field := refusal(t, err); field != "currency" {
		t.Errorf("a currency not offered, under %q", field)
	}
	got, err := w.svc.ChooseCurrency(t.Context(), who, c.Slug, " cad ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Currency != "CAD" || w.stored(t, c.ID).Currency != "CAD" {
		t.Errorf("billed in %s", got.Currency)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.changed {"fields":["currency"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}

	// Sent an invoice, void or not, they are billed in it from then on.
	if by, err := w.svc.Fixed(t.Context(), c.ID); err != nil || by != "" {
		t.Errorf("before any invoice, Fixed = %q, %v", by, err)
	}
	w.invoiced(t, c, models.InvoiceVoid, "2026-12-06", "CAD", 0)
	if by, err := w.svc.Fixed(t.Context(), c.ID); err != nil || by != customers.FixedByInvoices {
		t.Errorf("after an invoice, Fixed = %q, %v", by, err)
	}
	stays := func(w *world, c *models.Customer, after string) {
		t.Helper()
		if _, err := w.svc.ChooseCurrency(t.Context(), audit.Contact(*c), c.Slug, "USD"); err == nil {
			t.Errorf("changed the currency after %s", after)
		} else if e, _ := refusal(t, err); e.Code != apierr.CodeConflict ||
			e.Message != "Your invoices and payments are in CAD, so it stays." {
			t.Errorf("after %s: %s %q", after, e.Code, e.Message)
		}
	}
	stays(w, c, "the first invoice")

	// So are they once they have paid, though never sent an invoice: what a
	// payment that went to no invoice brought is credit in its currency.
	w = newWorld(t, choosing())
	c = w.dana(t)
	if _, err := w.svc.ChooseCurrency(t.Context(), audit.Contact(*c), c.Slug, "CAD"); err != nil {
		t.Fatal(err)
	}
	w.held(t, c, models.PaymentSucceeded, "CAD", 5000)
	if by, err := w.svc.Fixed(t.Context(), c.ID); err != nil || by != customers.FixedByPayments {
		t.Errorf("after a payment, Fixed = %q, %v", by, err)
	}
	stays(w, c, "a payment")
}

// A customer chooses the language they are written to in from those the
// business offers, and may keep one it no longer offers.
func TestChooseLanguage(t *testing.T) {
	st := oneCurrency()
	w := newWorld(t, st)
	c := w.dana(t)
	who := audit.Contact(*c)
	for _, language := range []string{"de", "French", ""} {
		if _, err := w.svc.ChooseLanguage(t.Context(), who, c.Slug, language); err == nil {
			t.Errorf("chose %q, which is not offered", language)
		} else if e, field := refusal(t, err); field != "language" ||
			e.Message != strconv.Quote(language)+" is not one of the languages offered." {
			t.Errorf("%q: %q under %q", language, e.Message, field)
		}
	}
	entries := len(w.entries(t))
	if got, err := w.svc.ChooseLanguage(t.Context(), who, c.Slug, "en"); err != nil || got.Language != "en" ||
		len(w.entries(t)) != entries {
		t.Errorf("choosing the one they have: %v, %v", got, err)
	}
	got, err := w.svc.ChooseLanguage(t.Context(), who, c.Slug, " fr ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Language != "fr" || w.stored(t, c.ID).Language != "fr" {
		t.Errorf("written to in %q", got.Language)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.changed {"fields":["language"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}

	// French offered no longer, it is still theirs to keep, and nobody
	// else's to choose.
	st.v.General.LanguagesOffered = "en"
	if got, err := w.svc.ChooseLanguage(t.Context(), who, c.Slug, "fr"); err != nil || got.Language != "fr" {
		t.Errorf("keeping one no longer offered: %v, %v", got, err)
	}
	if _, err := w.svc.ChooseLanguage(t.Context(), who, c.Slug, "es"); err == nil {
		t.Error("chose Spanish, which is no longer offered")
	}
}

// Each statement a change in the portal sends, failed, is an error that says
// what was being done, and changes nothing; a name taken between looking and
// saving is refused as one taken before.
func TestAPortalChangeWhenTheDatabaseFails(t *testing.T) {
	rename := func(w *world, c *models.Customer) error {
		in := card()
		in.Name = "Harbor & Pine Family Dental"
		_, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, in)
		return err
	}
	choose := func(w *world, c *models.Customer) error {
		_, err := w.svc.ChooseCurrency(t.Context(), audit.Contact(*c), c.Slug, "CAD")
		return err
	}
	fixedBy := func(w *world, c *models.Customer) error {
		_, err := w.svc.Fixed(t.Context(), c.ID)
		return err
	}
	// The person signed in is the contact, whom quotes reads before the
	// fault holds.
	var person uint64
	quotes := func(w *world, c *models.Customer) error {
		_, _, err := w.svc.ChooseQuotes(t.Context(), audit.Contact(*c), c.Slug, person, false)
		return err
	}
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
		do    func(*world, *models.Customer) error
		says  string
	}{
		{"reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, rename, "read the customer"},
		{"looking for the name", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, rename, "look for a customer with that name"},
		{"the customer", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, rename, "change the customer"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, rename, "record customers.changed"},
		{"whether they were billed, choosing", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, choose, "find whether the customer was billed"},
		{"whether they have paid, choosing", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, choose, "find whether the customer has paid"},
		{"whether they were billed", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, fixedBy, "find whether the customer was billed"},
		{"whether they have paid", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, fixedBy, "find whether the customer has paid"},
		{"the person's place", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, quotes, "read the person's place at the customer"},
		{"the person", testsupport.Fault{Op: testsupport.Query, Table: "people"}, quotes, "read the person"},
		{"changing their place", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}, quotes, "change what the person is at the customer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, choosing())
			c := w.dana(t)
			person = w.contact(t, c.ID).Person.ID
			before := w.snapshot(t)
			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tc.fault)
				if err := tc.do(w, c); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tc.says) {
					t.Errorf("= %v, want the failure, saying %q", err, tc.says)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}

	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "customers", Err: gorm.ErrDuplicatedKey})
	if e, field := refusal(t, rename(w, c)); e.Code != apierr.CodeValidation || field != "name" {
		t.Errorf("a name taken meanwhile: %s under %q", e.Code, field)
	}
}
