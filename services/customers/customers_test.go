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
	"slices"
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

// A new customer needs only a name and an email. The rest starts from the
// business's settings: its currency and language, Net 30, invoices to the
// contact's email, and today, where the business is, as the day they became
// a customer. Activity says who added them, about them.
func TestAddACustomerWithWhatItNeeds(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())

	got := w.stored(t, c.ID)
	if got.Slug != "harbor-pine-dental" || got.Name != "Harbor & Pine Dental" || got.Email != "office@harborpine.example" ||
		!slices.Equal(got.SendTo, []string{"office@harborpine.example"}) || got.TermsDays != 30 ||
		got.Currency != "USD" || got.Language != "en" || got.Since != "2026-12-06" || got.AddedBy != "Sam Ortiz" ||
		got.ArchivedAt != nil || !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
		t.Errorf("added %+v", got)
	}
	if got.NameKey != "harbor & pine dental" || got.EmailKey != "office@harborpine.example" {
		t.Errorf("keys %q and %q", got.NameKey, got.EmailKey)
	}

	entries := w.entries(t)
	if len(entries) != 1 {
		t.Fatalf("%d entries, want the one", len(entries))
	}
	e := entries[0]
	if e.Action != customers.ActionAdded || e.ActorName != "Sam Ortiz" || e.SubjectKind != models.SubjectCustomer ||
		*e.SubjectID != c.ID || *e.CustomerID != c.ID || e.Details != `{"name":"Harbor & Pine Dental"}` {
		t.Errorf("entry %+v", e)
	}
}

// A new customer starts on the terms Settings › Invoices & quotes gives new
// customers as they stand when the customer is added, unless the form says
// others; a change to them later leaves the customers there are as they are.
func TestANewCustomerStartsOnTheBusinesssTerms(t *testing.T) {
	st := oneCurrency()
	w := newWorld(t, st)
	st.v.Invoicing.PaymentTerms = 15
	added := w.add(t, harbor())
	typed := harbor()
	typed.Name, typed.Email, typed.TermsDays = "Juniper Ridge Veterinary", "front@juniperridge.example", ptr(45)
	other := w.add(t, typed)
	st.v.Invoicing.PaymentTerms = 0
	if got := w.stored(t, added.ID).TermsDays; got != 15 {
		t.Errorf("added on %d days, want the 15 new customers were given", got)
	}
	if got := w.stored(t, other.ID).TermsDays; got != 45 {
		t.Errorf("added on %d days, want the 45 the form said", got)
	}
}

// Everything on the form is kept as invoices will print it: spaces tidied,
// the country by its code and a US state by its postal code, each address
// to send to once.
func TestAddKeepsTheFormTidied(t *testing.T) {
	w := newWorld(t, oneCurrency())
	in := customers.Input{
		Name: "  Harbor   &  Pine Dental ", Contact: " Dana  Whitfield ", Email: " office@harborpine.example ",
		SendTo: []string{"office@harborpine.example", " Jamie.Cole@bookkeeping.example ", "OFFICE@harborpine.example", " "},
		Phone:  " (207) 555-0148 ", TaxID: " 01-2345678 ",
		Address:   customers.Address{Line1: " 12 Commercial St ", Line2: " Suite 4 ", City: " Portland ", Region: "maine", Postcode: " 04101 ", Country: "us"},
		TermsDays: ptr(15), Language: "en",
	}
	c := w.add(t, in)
	got := w.stored(t, c.ID)
	want := models.Customer{
		Name: "Harbor & Pine Dental", Contact: "Dana Whitfield", Email: "office@harborpine.example",
		Phone: "(207) 555-0148", TaxID: "01-2345678", AddressLine1: "12 Commercial St", AddressLine2: "Suite 4",
		City: "Portland", Region: "ME", Postcode: "04101", Country: "US", TermsDays: 15,
	}
	if got.Name != want.Name || got.Contact != want.Contact || got.Email != want.Email || got.Phone != want.Phone ||
		got.TaxID != want.TaxID || got.AddressLine1 != want.AddressLine1 || got.AddressLine2 != want.AddressLine2 ||
		got.City != want.City || got.Region != want.Region || got.Postcode != want.Postcode || got.Country != want.Country ||
		got.TermsDays != want.TermsDays {
		t.Errorf("kept %+v", got)
	}
	if !slices.Equal(got.SendTo, []string{"office@harborpine.example", "Jamie.Cole@bookkeeping.example"}) {
		t.Errorf("send to %q", got.SendTo)
	}
	if got.Place() != "Portland, ME" {
		t.Errorf("place %q", got.Place())
	}
}

// What the form gets wrong is refused, naming the field, before anything is
// written.
func TestAddRefusesWhatTheFormGotWrong(t *testing.T) {
	long := strings.Repeat("x", 256)
	tooLongAddress := strings.Repeat("a", 250) + "@b.co"
	var many []string
	for i := range 21 {
		many = append(many, "billing"+strings.Repeat("x", i)+"@example.com")
	}
	tests := []struct {
		name  string
		edit  func(*customers.Input)
		rules func() *rules
		field string
		says  string
	}{
		{"no name", func(in *customers.Input) { in.Name = "   " }, oneCurrency, "name", "needs a name"},
		{"a name too long", func(in *customers.Input) { in.Name = long }, oneCurrency, "name", "too long"},
		{"a name that is not text", func(in *customers.Input) { in.Name = "Harbor \xff" }, oneCurrency, "name", "not text"},
		{"a contact too long", func(in *customers.Input) { in.Contact = long }, oneCurrency, "contact", "too long"},
		{"no email", func(in *customers.Input) { in.Email = " " }, oneCurrency, "email", "needs an email address"},
		{"a name with the address", func(in *customers.Input) { in.Email = "Dana <office@harborpine.example>" }, oneCurrency, "email", "is not an email address"},
		{"an address with no dot in its domain", func(in *customers.Input) { in.Email = "office@harborpine" }, oneCurrency, "email", "is not an email address"},
		{"an address too long to deliver", func(in *customers.Input) { in.Email = tooLongAddress }, oneCurrency, "email", "too long to be delivered"},
		{"an address to send to that is not one", func(in *customers.Input) { in.SendTo = []string{"front desk"} }, oneCurrency, "send_to", "is not an email address"},
		{"too many to send to", func(in *customers.Input) { in.SendTo = many }, oneCurrency, "send_to", "20 addresses at most"},
		{"a phone too long", func(in *customers.Input) { in.Phone = long }, oneCurrency, "phone", "too long"},
		{"a tax ID too long", func(in *customers.Input) { in.TaxID = long }, oneCurrency, "tax_id", "too long"},
		{"an address line too long", func(in *customers.Input) { in.Address.Line1 = long }, oneCurrency, "address_line1", "too long"},
		{"a second line too long", func(in *customers.Input) { in.Address.Line2 = long }, oneCurrency, "address_line2", "too long"},
		{"a city too long", func(in *customers.Input) { in.Address.City = long }, oneCurrency, "city", "too long"},
		{"a state too long", func(in *customers.Input) { in.Address.Region = long }, oneCurrency, "region", "too long"},
		{"a postcode too long", func(in *customers.Input) { in.Address.Postcode = long }, oneCurrency, "postcode", "too long"},
		{"a country nobody knows", func(in *customers.Input) { in.Address.Country = "Narnia" }, oneCurrency, "country", "no country"},
		{"terms before receipt", func(in *customers.Input) { in.TermsDays = ptr(-1) }, oneCurrency, "terms_days", "from 0 days"},
		{"terms over a year", func(in *customers.Input) { in.TermsDays = ptr(366) }, oneCurrency, "terms_days", "from 0 days"},
		{"a currency of its own, when everyone has one", func(in *customers.Input) { in.Currency = "CAD" }, oneCurrency, "currency", "billed in USD"},
		{"a currency not offered", func(in *customers.Input) { in.Currency = "EUR" }, choosing, "currency", "not one of the currencies offered"},
		{"a language BillCycle does not write", func(in *customers.Input) { in.Language = "tlh" }, oneCurrency, "language", "does not write in"},
		{"a language not offered", func(in *customers.Input) { in.Language = "pl" }, oneCurrency, "language", "not one of the languages offered"},
		{"an exemption with no certificate, when one is asked for", func(in *customers.Input) { in.Exempt = true }, asking, "exemption_certificate", "needs their certificate's number"},
		{"a certificate number too long", func(in *customers.Input) { in.Exempt, in.Certificate = true, long }, oneCurrency, "exemption_certificate", "too long"},
		{"a certificate number that is not text", func(in *customers.Input) { in.Exempt, in.Certificate = true, "EX-\xff" }, oneCurrency, "exemption_certificate", "not text"},
		{"a certificate's expiry that is not a day", func(in *customers.Input) {
			in.Exempt, in.Certificate, in.Expires = true, "EX-1", "next June"
		}, asking, "exemption_expires", "Give the last day the certificate holds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, tt.rules())
			in := harbor()
			tt.edit(&in)
			_, err := w.svc.Add(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("Add = %v (field %q), want %q refused, saying %q", err, field, tt.field, tt.says)
			}
			if n := len(w.entries(t)); n != 0 {
				t.Errorf("%d entries after a refusal", n)
			}
		})
	}
}

// When customers choose their currency, staff can choose one of those
// offered for a new customer, in any case.
func TestAddInACurrencyOffered(t *testing.T) {
	w := newWorld(t, choosing())
	in := harbor()
	in.Currency = " cad "
	if c := w.add(t, in); c.Currency != "CAD" {
		t.Errorf("currency %q, want CAD", c.Currency)
	}
}

// A name or an email another customer has, in any case or spacing, is
// caught: as the form asks, and on saving. The refusal names the customer
// who has it, who added them and when, for the form to offer them instead.
func TestAClashIsCaught(t *testing.T) {
	w := newWorld(t, oneCurrency())
	first := w.add(t, customers.Input{Name: "Café Ortíz", Email: "dana@cafe.example"})
	other := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example"})

	tests := []struct {
		name   string
		in     customers.Input
		fields []string
		says   string
	}{
		// "Café" with its é as e and an accent, in capitals, spaced apart.
		{"the name", customers.Input{Name: " CAFÉ   ortíz ", Email: "new@cafe.example"}, []string{"name"}, "A customer has this name."},
		{"the email", customers.Input{Name: "Cafe Two", Email: "DANA@cafe.example"}, []string{"email"}, "Used by Café Ortíz."},
		{"both, with two customers", customers.Input{Name: "Café Ortíz", Email: "billing@juniper.example"}, []string{"name", "email"}, "A customer has this name."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, err := w.svc.Check(t.Context(), tt.in.Name, tt.in.Email, 0)
			if err != nil {
				t.Fatal(err)
			}
			var fields []string
			for _, c := range found {
				fields = append(fields, c.Field)
			}
			if !slices.Equal(fields, tt.fields) {
				t.Errorf("Check found %q, want %q", fields, tt.fields)
			}

			_, err = w.svc.Add(t.Context(), sam, tt.in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeConflict || e.Message != tt.says || field != tt.fields[0] {
				t.Fatalf("Add = %v, want a conflict over %s saying %q", err, tt.fields[0], tt.says)
			}
			b, _ := json.Marshal(e.Details["clashes"])
			clash := `{"added_at":"2026-12-07T00:05:00Z","added_by":"Sam Ortiz","field":"name","name":"Café Ortíz","slug":"cafe-ortiz"}`
			if tt.fields[0] == "email" {
				clash = strings.Replace(clash, `"field":"name"`, `"field":"email"`, 1)
			}
			if !strings.Contains(string(b), clash) {
				t.Errorf("clashes %s, want %s among them", b, clash)
			}
		})
	}

	t.Run("not with itself", func(t *testing.T) {
		found, err := w.svc.Check(t.Context(), first.Name, first.Email, first.ID)
		if err != nil || len(found) != 0 {
			t.Errorf("Check of a customer's own name and email = %v, %v, want nothing", found, err)
		}
	})
	t.Run("nothing asked", func(t *testing.T) {
		found, err := w.svc.Check(t.Context(), " ", "", 0)
		if err != nil || len(found) != 0 {
			t.Errorf("Check of nothing = %v, %v, want nothing", found, err)
		}
	})
	if n := len(w.entries(t)); n != 2 {
		t.Errorf("%d entries, want the two customers added (%s, %s)", n, first.Name, other.Name)
	}
}

// A customer's address name comes from its name, and is one customer's: a
// second whose name makes the same one gets the next number, and neither
// takes one of admin's own addresses.
func TestEachCustomerHasAnAddressOfItsOwn(t *testing.T) {
	w := newWorld(t, oneCurrency())
	tests := []struct{ name, slug string }{
		{"Harbor & Pine Dental", "harbor-pine-dental"},
		{"Harbor Pine Dental", "harbor-pine-dental-2"},
		{"Harbor -- Pine -- Dental!", "harbor-pine-dental-3"},
		{"Café Ortíz", "cafe-ortiz"},
		{"New", "new-2"},
		{"Checks", "checks-2"},
		{"Choices", "choices-2"},
		{"Invitations", "invitations-2"},
		{"東京", "customer"},
		{"大阪", "customer-2"},
		{"3M Company", "3m-company"},
		{strings.Repeat("Long name ", 20), strings.TrimSuffix(strings.Repeat("long-name-", 8), "-")},
	}
	for i, tt := range tests {
		c := w.add(t, customers.Input{Name: tt.name, Email: strings.Repeat("a", i+1) + "@example.com"})
		if c.Slug != tt.slug {
			t.Errorf("%q has the address %q, want %q", tt.name, c.Slug, tt.slug)
		}
		if got, err := w.svc.Get(t.Context(), tt.slug); err != nil || got.ID != c.ID {
			t.Errorf("Get(%q) = %v, %v, want %q", tt.slug, got, err, tt.name)
		}
	}
	_, err := w.svc.Get(t.Context(), "nobody")
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound || e.Message != `There is no customer "nobody".` {
		t.Errorf("Get of nobody = %v", err)
	}
}

// Changing a customer saves the form over them, keeps their address name,
// and says on Activity which fields changed. Saving with nothing changed
// writes nothing.
func TestChangeACustomer(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	w.clock = now.Add(time.Hour)

	in := harbor()
	in.Name, in.Contact = "Harbor and Pine Dental", "Dana Whitfield"
	in.Address = customers.Address{City: "Portland", Region: "ME", Country: "US"}
	in.TermsDays = ptr(15)
	got, err := w.svc.Change(t.Context(), admin, c.Slug, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Slug != "harbor-pine-dental" || got.Name != "Harbor and Pine Dental" || got.NameKey != "harbor and pine dental" ||
		got.TermsDays != 15 || !got.UpdatedAt.Equal(w.clock) || !got.CreatedAt.Equal(now) || got.Since != "2026-12-06" {
		t.Errorf("changed %+v", got)
	}
	if stored := w.stored(t, c.ID); stored.Contact != "Dana Whitfield" || stored.City != "Portland" {
		t.Errorf("stored %+v", stored)
	}
	entries := w.entries(t)
	last := entries[len(entries)-1]
	if last.Action != customers.ActionChanged || *last.CustomerID != c.ID ||
		last.Details != `{"fields":["name","contact","address","terms_days"],"name":"Harbor and Pine Dental"}` {
		t.Errorf("entry %+v", last)
	}

	// The same form again, with the terms and currency left out: nothing
	// changes, and nothing is written.
	in.TermsDays, in.Currency, in.Language = nil, "", ""
	if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
		t.Fatal(err)
	}
	if n := len(w.entries(t)); n != len(entries) {
		t.Errorf("%d entries after saving nothing new, want %d", n, len(entries))
	}
}

// The contact is one of the customer's people from the moment the customer
// is added: an owner, marked as the contact, named as the form names them,
// or by their address when it names nobody. Renaming the contact renames
// them there, and a new address moves the contact to the person who has it:
// the one before stays a person, but no longer the customer's.
func TestTheContactIsOneOfTheirPeople(t *testing.T) {
	w := newWorld(t, oneCurrency())
	in := harbor()
	in.Contact = "Dana Whitlock"
	c := w.add(t, in)
	steps := []struct {
		name, contact, email string
		want                 string
		people               int64
	}{
		{"added", "Dana Whitlock", "office@harborpine.example",
			"Dana Whitlock <office@harborpine.example> owner contact", 1},
		{"renamed", "Dana Whitfield", "office@harborpine.example",
			"Dana Whitfield <office@harborpine.example> owner contact", 1},
		{"named by nobody", "", "Office@HarborPine.example",
			"Office@HarborPine.example <Office@HarborPine.example> owner contact", 1},
		{"at a new address", "Jamie Ortiz", "jamie@harborpine.example",
			"Jamie Ortiz <jamie@harborpine.example> owner contact", 2},
		{"back at the first", "Dana Whitlock", "office@harborpine.example",
			"Dana Whitlock <office@harborpine.example> owner contact", 2},
	}
	for i, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			if i > 0 {
				in.Contact, in.Email, in.SendTo = step.contact, step.email, nil
				if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
					t.Fatal(err)
				}
			}
			got, n := w.members(t, c.ID)
			if len(got) != 1 || got[0] != step.want || n != step.people {
				t.Errorf("people %q of %d, want %q of %d", got, n, step.want, step.people)
			}
		})
	}
}

// Every field the trail names is one the form can change.
func TestChangeNamesEachField(t *testing.T) {
	tests := []struct {
		field string
		edit  func(*customers.Input)
	}{
		// The chips still hold the old address, as the form shows them.
		{"email", func(in *customers.Input) {
			in.Email, in.SendTo = "billing@harborpine.example", []string{"office@harborpine.example"}
		}},
		{"send_to", func(in *customers.Input) {
			in.SendTo = []string{"office@harborpine.example", "front@harborpine.example"}
		}},
		{"phone", func(in *customers.Input) { in.Phone = "207-555-0148" }},
		{"tax_id", func(in *customers.Input) { in.TaxID = "01-2345678" }},
		{"currency", func(in *customers.Input) { in.Currency = "CAD" }},
		{"reminders", func(in *customers.Input) { in.Reminders = ptr(false) }},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			w := newWorld(t, choosing())
			c := w.add(t, harbor())
			in := harbor()
			tt.edit(&in)
			if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
				t.Fatal(err)
			}
			entries := w.entries(t)
			var d struct{ Fields []string }
			if err := json.Unmarshal([]byte(entries[len(entries)-1].Details), &d); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Fields, []string{tt.field}) {
				t.Errorf("fields %q, want %q", d.Fields, tt.field)
			}
		})
	}
}

// A customer is in reminders unless the form leaves them out, from the
// start or later; a form that says nothing of it leaves them as they are.
func TestACustomerLeftOutOfReminders(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	if c.RemindersOff {
		t.Fatalf("added with nothing said = %+v, want them in reminders", c)
	}
	in := harbor()
	in.Reminders = ptr(false)
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || !got.RemindersOff {
		t.Fatalf("left out = %+v, %v", got, err)
	}
	entries := len(w.entries(t))
	in.Reminders = nil
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || !got.RemindersOff {
		t.Fatalf("saved saying nothing of it = %+v, %v; want them left out still", got, err)
	}
	if n := len(w.entries(t)); n != entries {
		t.Errorf("%d entries after saving nothing new, want %d", n, entries)
	}
	in.Reminders = ptr(true)
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || got.RemindersOff {
		t.Fatalf("put back = %+v, %v", got, err)
	}

	out := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example", Reminders: ptr(false)})
	if stored := w.stored(t, out.ID); !stored.RemindersOff {
		t.Errorf("added left out = %+v", stored)
	}
}

// An exempt customer keeps the certificate that says so, its number needed
// only when Settings › Taxes asks for it; one not exempt keeps none, whatever
// the form sent. The trail names the exemption and the certificate apart.
func TestAnExemptCustomer(t *testing.T) {
	r := oneCurrency()
	w := newWorld(t, r)
	in := harbor()
	in.Exempt = true
	c := w.add(t, in)
	if !c.TaxExempt || c.ExemptionCertificate != "" || c.ExemptionExpires != "" {
		t.Errorf("exempt with no certificate, none asked for = %+v", c)
	}

	r.v.Taxes.AskCertificate = true
	in.Certificate, in.Expires = "  ST-5   0042 ", " 2027-06-30 "
	got, err := w.svc.Change(t.Context(), admin, c.Slug, in)
	if err != nil || got.ExemptionCertificate != "ST-5 0042" || got.ExemptionExpires != "2027-06-30" {
		t.Fatalf("the certificate given = %+v, %v", got, err)
	}
	fieldsOf := func() []string {
		t.Helper()
		entries := w.entries(t)
		var d struct{ Fields []string }
		if err := json.Unmarshal([]byte(entries[len(entries)-1].Details), &d); err != nil {
			t.Fatal(err)
		}
		return d.Fields
	}
	if f := fieldsOf(); !slices.Equal(f, []string{"exemption_certificate"}) {
		t.Errorf("fields %q, want the certificate alone", f)
	}
	in.Expires = ""
	if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
		t.Fatal(err)
	}
	if f := fieldsOf(); !slices.Equal(f, []string{"exemption_certificate"}) {
		t.Errorf("fields %q, want the certificate alone when its expiry goes", f)
	}

	in.Exempt = false
	got, err = w.svc.Change(t.Context(), admin, c.Slug, in)
	if err != nil || got.TaxExempt || got.ExemptionCertificate != "" || got.ExemptionExpires != "" {
		t.Fatalf("no longer exempt = %+v, %v; want the certificate gone with it", got, err)
	}
	if f := fieldsOf(); !slices.Equal(f, []string{"tax_exempt", "exemption_certificate"}) {
		t.Errorf("fields %q, want the exemption and the certificate", f)
	}
}

// A change is refused for what the form gets wrong, for a name or an email
// another customer has, and for a currency the business does not let staff
// choose; a customer nobody has is not found.
func TestChangeRefuses(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	other := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example"})
	tests := []struct {
		name  string
		slug  string
		edit  func(*customers.Input)
		code  apierr.Code
		field string
		says  string
	}{
		{"a name another has", c.Slug, func(in *customers.Input) { in.Name = other.Name }, apierr.CodeConflict, "name", "A customer has this name."},
		{"an email another has", c.Slug, func(in *customers.Input) { in.Email = other.Email }, apierr.CodeConflict, "email", "Used by Juniper Ridge Veterinary."},
		{"a currency of its own", c.Slug, func(in *customers.Input) { in.Currency = "CAD" }, apierr.CodeValidation, "currency", "billed in USD"},
		{"no name", c.Slug, func(in *customers.Input) { in.Name = "" }, apierr.CodeValidation, "name", "needs a name"},
		{"a customer nobody has", "nobody", func(*customers.Input) {}, apierr.CodeNotFound, "", "There is no customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := harbor()
			tt.edit(&in)
			_, err := w.svc.Change(t.Context(), admin, tt.slug, in)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("Change = %v (field %q), want %s over %q saying %q", err, field, tt.code, tt.field, tt.says)
			}
		})
	}
	if stored := w.stored(t, c.ID); stored.Name != "Harbor & Pine Dental" || stored.Email != "office@harborpine.example" {
		t.Errorf("after the refusals %+v", stored)
	}
	if n := len(w.entries(t)); n != 2 {
		t.Errorf("%d entries, want the two adds alone", n)
	}
}

// A customer billed in a currency the business no longer lets staff choose,
// from when customers chose, keeps it when the form is saved with it.
func TestChangeKeepsACurrencyChosenBefore(t *testing.T) {
	st := choosing()
	w := newWorld(t, st)
	in := harbor()
	in.Currency = "CAD"
	c := w.add(t, in)
	st.v.General.CustomersChoose = false
	in.Phone = "207-555-0148"
	got, err := w.svc.Change(t.Context(), admin, c.Slug, in)
	if err != nil || got.Currency != "CAD" {
		t.Fatalf("Change = %+v, %v, want it in CAD still", got, err)
	}
}

// Staff cannot change the currency a customer is billed in once anything
// fixes it, as the customer cannot in the portal: an invoice sent them, void
// or not, or a payment they made, whatever became of it. The form saved with
// the same currency still saves what else changed; and a failure to find out
// is an error that says what was being done, and changes nothing.
func TestChangeKeepsACurrencyOnceFixed(t *testing.T) {
	for _, tc := range []struct {
		name string
		fix  func(*world, *models.Customer)
	}{
		{"by an invoice", func(w *world, c *models.Customer) {
			w.invoiced(t, c, models.InvoiceVoid, "2026-12-06", "USD", 0)
		}},
		{"by a payment", func(w *world, c *models.Customer) { w.held(t, c, models.PaymentFailed, "USD", 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, choosing())
			c := w.add(t, harbor())
			tc.fix(w, c)
			in := harbor()
			in.Currency = "CAD"
			_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
			if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "currency" ||
				e.Message != "Harbor & Pine Dental has invoices or payments in USD, so it stays: nothing is ever converted." {
				t.Errorf("= %s %q under %q", e.Code, e.Message, field)
			}
			in.Currency, in.Phone = "USD", "207-555-0148"
			if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || got.Currency != "USD" ||
				got.Phone != "207-555-0148" {
				t.Errorf("the same currency: %+v, %v", got, err)
			}
		})
	}

	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"whether they were billed", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find whether the customer was billed"},
		{"whether they have paid", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, "find whether the customer has paid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, choosing())
			c := w.add(t, harbor())
			before := w.snapshot(t)
			in := harbor()
			in.Currency = "CAD"
			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tc.fault)
				if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); !errors.Is(err, testsupport.ErrInjected) ||
					!strings.Contains(err.Error(), tc.says) {
					t.Errorf("= %v, want the failure, saying %q", err, tc.says)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Archiving takes a customer off the lists and restoring puts them back,
// each said on Activity once; doing either twice does nothing the second
// time.
func TestArchiveAndRestore(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	w.clock = now.Add(time.Hour)

	for range 2 {
		got, err := w.svc.Archive(t.Context(), admin, c.Slug)
		if err != nil || got.ArchivedAt == nil || !got.ArchivedAt.Equal(w.clock) || !got.Archived() {
			t.Fatalf("Archive = %+v, %v", got, err)
		}
	}
	if stored := w.stored(t, c.ID); stored.ArchivedAt == nil || !stored.UpdatedAt.Equal(w.clock) {
		t.Errorf("stored %+v", stored)
	}
	for range 2 {
		got, err := w.svc.Restore(t.Context(), sam, c.Slug)
		if err != nil || got.ArchivedAt != nil {
			t.Fatalf("Restore = %+v, %v", got, err)
		}
	}
	var actions []string
	for _, e := range w.entries(t) {
		actions = append(actions, e.Action)
	}
	if want := []string{customers.ActionAdded, customers.ActionArchived, customers.ActionRestored}; !slices.Equal(actions, want) {
		t.Errorf("actions %q, want %q", actions, want)
	}
	if _, err := w.svc.Archive(t.Context(), admin, "nobody"); err == nil {
		t.Error("archived a customer nobody has")
	}
}

// ending stands in for the subscriptions, which archiving asks to end the
// customer's: it says what it was asked, and what it found through the
// archive's transaction, and fails when it is told to.
type ending struct {
	asked []string
	fail  error
}

func (e *ending) EndAll(ctx context.Context, tx *gorm.DB, by audit.Actor, customer uint64) error {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, customer).Error; err != nil {
		return err
	}
	var entries int64
	if err := tx.WithContext(ctx).Model(&models.Activity{}).Where("action = ?", customers.ActionArchived).
		Count(&entries).Error; err != nil {
		return err
	}
	e.asked = append(e.asked, fmt.Sprintf("%s's, by %s: archived %v, %d archive on the trail", c.Name, by.Name,
		c.Archived(), entries))
	return e.fail
}

// Archiving asks the subscriptions to end the customer's, through its own
// transaction, after it is on the trail; bringing them back asks nothing.
// The subscriptions failing to, the customer stays on the lists.
func TestArchivingEndsTheSubscriptions(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	subs := &ending{fail: testsupport.ErrInjected}
	w.svc.ArchiveWith(subs)

	if _, err := w.svc.Archive(t.Context(), admin, c.Slug); !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("got %v, want the subscriptions' failure", err)
	}
	if got := w.stored(t, c.ID); got.ArchivedAt != nil || len(w.entries(t)) != 1 {
		t.Fatalf("the failure archived %+v, with %d entries", got, len(w.entries(t)))
	}

	subs.fail = nil
	if _, err := w.svc.Archive(t.Context(), admin, c.Slug); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Restore(t.Context(), sam, c.Slug); err != nil {
		t.Fatal(err)
	}
	asked := "Harbor & Pine Dental's, by Sam Ortiz: archived true, 1 archive on the trail"
	if want := []string{asked, asked}; !slices.Equal(subs.asked, want) {
		t.Errorf("the subscriptions were asked %q, want %q", subs.asked, want)
	}
}

// Archiving ends a customer's subscriptions for good, which takes a role that
// bills. So a customer with one that has not ended, whatever it is doing, is
// archived by such a role alone, and stays as they are otherwise; with none
// left, they are archived by whoever changes customers. Bringing them back
// starts nothing, and is anybody's of those.
func TestWhoArchivesACustomerWithASubscription(t *testing.T) {
	for _, tt := range []struct {
		name string
		// theirs are how the customer's subscriptions stand, and others
		// how another customer's do.
		theirs, others []string
		held           bool
	}{
		{"none", nil, nil, false},
		{"another customer's", nil, []string{models.SubscriptionActive}, false},
		{"active", []string{models.SubscriptionActive}, nil, true},
		{"scheduled", []string{models.SubscriptionScheduled}, nil, true},
		{"paused", []string{models.SubscriptionPaused}, nil, true},
		{"ended", []string{models.SubscriptionEnded, models.SubscriptionEnded}, nil, false},
		{"one ended and one active", []string{models.SubscriptionEnded, models.SubscriptionActive}, nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, oneCurrency())
			subs := &ending{}
			w.svc.ArchiveWith(subs)
			c := w.add(t, harbor())
			other := w.add(t, customers.Input{Name: "Kestrel Law", Email: "billing@kestrel.example"})
			for id, all := range map[uint64][]string{c.ID: tt.theirs, other.ID: tt.others} {
				for _, status := range all {
					if err := w.db.Create(&models.Subscription{CustomerID: id, Name: "Managed IT", Status: status,
						CreatedAt: now, UpdatedAt: now}).Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			before := w.snapshot(t)
			_, err := w.svc.Archive(t.Context(), pat, c.Slug)
			if tt.held {
				var ae *apierr.Error
				if !errors.As(err, &ae) || ae.Code != apierr.CodeForbidden || ae.Message != "Only Admins and Billing can "+
					"archive a customer with a subscription, as archiving ends it for good." {
					t.Fatalf("= %v, want it refused", err)
				}
				if w.snapshot(t) != before || len(subs.asked) != 0 {
					t.Fatalf("a refused archive changed something, or ended %q", subs.asked)
				}
				_, err = w.svc.Archive(t.Context(), admin, c.Slug)
			}
			if err != nil || w.stored(t, c.ID).ArchivedAt == nil || len(subs.asked) != 1 {
				t.Fatalf("archived with %v, ending %q", err, subs.asked)
			}
			// Archived already, there is nothing to refuse.
			if _, err := w.svc.Archive(t.Context(), pat, c.Slug); err != nil {
				t.Fatalf("again: %v", err)
			}
			if _, err := w.svc.Restore(t.Context(), pat.Actor, c.Slug); err != nil {
				t.Fatalf("bringing them back: %v", err)
			}
		})
	}

	t.Run("not read", func(t *testing.T) {
		w := newWorld(t, oneCurrency())
		c := w.add(t, harbor())
		t.Run("failing", func(t *testing.T) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
			if _, err := w.svc.Archive(t.Context(), pat, c.Slug); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), "find whether the customer has a subscription") {
				t.Fatalf("= %v, want the failure", err)
			}
		})
		if w.stored(t, c.ID).ArchivedAt != nil {
			t.Fatal("the failure archived the customer")
		}
	})
}
