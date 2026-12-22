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
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: a few minutes past midnight on December 7 in UTC,
// which is still December 6 where the business is (New York).
var now = time.Date(2026, 12, 7, 0, 5, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// oneCurrency is a business that bills everyone in US dollars and writes in
// English, in New York, and gives new customers Net 30.
func oneCurrency() *rules {
	return &rules{v: settings.Values{
		General: settings.General{
			BusinessName: "Fjord Works", Currency: "USD", CurrenciesOffered: "USD", Language: "en",
			LanguagesOffered: "en,es,fr", TimeZone: "America/New_York",
		},
		Invoicing: settings.Invoicing{PaymentTerms: 30},
	}}
}

// choosing is a business whose customers choose their currency from US and
// Canadian dollars, starting in US dollars.
func choosing() *rules {
	r := oneCurrency()
	r.v.General.CustomersChoose = true
	r.v.General.CurrenciesOffered = "USD,CAD"
	return r
}

// asking is a business that needs an exempt customer's certificate number
// (Settings › Taxes).
func asking() *rules {
	r := oneCurrency()
	r.v.Taxes.AskCertificate = true
	return r
}

// world is a service over a database of its own.
type world struct {
	db  *gorm.DB
	svc *customers.Service
	// files keep the copies of certificates.
	files *files.Service
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T, st customers.Settings) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, clock: now}
	clock := func() time.Time { return w.clock }
	w.files = files.New(gdb, files.Options{Now: clock}, testsupport.Logger())
	w.svc = customers.New(gdb, st, customers.Options{Now: clock, Files: w.files}, testsupport.Logger())
	return w
}

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// admin is sam as the service is told of an Admin or of Billing, whose role
// gives a customer's people a sign-in and bills it. pat's does neither, as
// Staff's does not.
var (
	admin = customers.Who{Actor: sam, SignIns: true, Bills: true}
	pat   = customers.Who{Actor: audit.Staff(8, "Pat Reyes")}
)

// harbor is a customer as the form would send it, with only what it needs.
func harbor() customers.Input {
	return customers.Input{Name: "Harbor & Pine Dental", Email: "office@harborpine.example"}
}

// add adds in, failing the test if it cannot.
func (w *world) add(t *testing.T, in customers.Input) *models.Customer {
	t.Helper()
	c, err := w.svc.Add(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("add %q: %v", in.Name, err)
	}
	return c
}

// entries are the activity entries, the first first.
func (w *world) entries(t *testing.T) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// stored is the customer as the database has it.
func (w *world) stored(t *testing.T, id uint64) models.Customer {
	t.Helper()
	var c models.Customer
	if err := w.db.First(&c, id).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// members are the customer with id's people, each as "name <address> role",
// with " contact" after the contact, and how many people there are in all.
func (w *world) members(t *testing.T, id uint64) ([]string, int64) {
	t.Helper()
	ms, err := people.Of(t.Context(), w.db, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range ms {
		s := m.Person.Name + " <" + m.Person.Email + "> " + m.Membership.Role
		if m.Membership.Contact {
			s += " contact"
		}
		out = append(out, s)
	}
	var n int64
	if err := w.db.Model(&models.Person{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return out, n
}

// contact is the contact of the customer with id, as one of its people.
func (w *world) contact(t *testing.T, id uint64) models.Member {
	t.Helper()
	m, err := people.ContactOf(t.Context(), w.db, id)
	if err != nil || m == nil {
		t.Fatalf("the contact: %v, %v", m, err)
	}
	return *m
}

// refusal is err as the API error it should be, with the field it names.
func refusal(t *testing.T, err error) (*apierr.Error, string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want an API error", err)
	}
	field, _ := e.Details["field"].(string)
	return e, field
}

func ptr[T any](v T) *T { return &v }
