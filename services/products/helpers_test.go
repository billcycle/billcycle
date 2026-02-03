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

package products_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock.
var now = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars and charges tax by where each customer is.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York"},
		Taxes:   settings.Taxes{By: "location"},
	}}
}

// world is a service over a database of its own.
type world struct {
	db    *gorm.DB
	svc   *products.Service
	rules *rules
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), clock: now}
	w.svc = products.New(gdb, w.rules, products.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	return w
}

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// websiteCare is a product as the form would send it.
func websiteCare() products.Input {
	return products.Input{
		Name: "Website care", SKU: "WEB-CARE", Kind: models.ProductRecurring, Unit: "month", Price: 7900,
		Description: "Updates, backups and security patches, and an hour of changes each month.",
	}
}

// workstation is a taxable product with no description.
func workstation() products.Input {
	return products.Input{
		Name: "Desktop workstation 7020", SKU: "HW-7020", Kind: models.ProductGoods, Unit: "each", Price: 62000,
		Taxable: true,
	}
}

// add adds in, failing the test if it cannot.
func (w *world) add(t *testing.T, in products.Input) *models.Product {
	t.Helper()
	p, err := w.svc.Add(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("add %q: %v", in.Name, err)
	}
	return p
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

// stored is the product as the database has it.
func (w *world) stored(t *testing.T, id uint64) models.Product {
	t.Helper()
	var p models.Product
	if err := w.db.First(&p, id).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var ps []models.Product
	var n int64
	if err := w.db.Order("id").Find(&ps).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Activity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	// As JSON, which writes the SKU key a product points to rather than where.
	rows, err := json.Marshal(ps)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s\n%d entries", rows, n)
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
