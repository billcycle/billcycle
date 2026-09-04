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

package imports

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// product is the product BillCycle holds called name.
func (l *lab) product(t *testing.T, name string) models.Product {
	t.Helper()
	var p models.Product
	if err := l.db.Where("name = ?", name).Take(&p).Error; err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return p
}

func TestImportingProductsFromACSVFile(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	before := l.rows(t, "products")
	data := "Name,SKU,Kind,Description,Unit,Price,Currency,Taxable\n" +
		"Network audit,NET-AUDIT,Service,\"Every device, port and password,\nwritten up.\",audit,\"$1,250.00\",USD,no\n" +
		"Backup appliance,,product,,each,449,,\n" +
		// The products BillCycle holds, by name and by SKU, are left as they are.
		"website care,,,,,99,,\n" +
		",MIT-SEAT,,,,,,\n"
	imp := l.csvImported(t, "products", "products.csv", data, Choices{})
	if res := resultOf(t, imp); res.Skipped != 2 || len(res.Brought) != 1 || res.Brought[0] != (Brought{
		Kind: "products", Count: 2,
	}) {
		t.Fatalf("result %+v", res)
	}
	if n := l.rows(t, "products"); n != before+2 {
		t.Fatalf("%d products, want %d", n, before+2)
	}
	audit := l.product(t, "Network audit")
	if audit.SKU != "NET-AUDIT" || *audit.SKUKey != "net-audit" || audit.Kind != models.ProductService ||
		audit.Description != "Every device, port and password,\nwritten up." || audit.Unit != "audit" ||
		audit.Price != 125000 || audit.Currency != "USD" || audit.Taxable || audit.Slug != "net-audit" {
		t.Errorf("Network audit: %+v", audit)
	}
	backup := l.product(t, "Backup appliance")
	if backup.SKU != "" || backup.SKUKey != nil || backup.Kind != models.ProductGoods || backup.Price != 44900 ||
		!backup.Taxable || backup.Slug != "backup-appliance" {
		t.Errorf("Backup appliance: %+v", backup)
	}
	if care := l.product(t, "Website care"); care.Price != 7900 {
		t.Errorf("Website care: %+v", care)
	}
}

func TestUpdatingProductsFromACSVFile(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	seat, onsite := l.product(t, "Managed IT, per seat"), l.product(t, "On-site visit")
	firewall := l.product(t, "Firewall appliance")
	emails, lines := l.rows(t, "emails"), l.billed(t, seat.ID)
	data := "SKU,Name,Price,Unit,Description,Taxable,Kind\n" +
		"MIT-SEAT,,70.00,,,,\n" +
		"web-care,Website care plus,,,,yes,\n" +
		// Matched by its name, as no product has the SKU, which it takes.
		"VISIT,On-site visit,,,,,\n" +
		"FW-60,Firewall appliance,890.00,each,,yes,product\n"
	imp := l.csvImported(t, "products", "products.csv", data, Choices{Existing: ExistingUpdate})
	res := resultOf(t, imp)
	if res.Updated != 3 || res.Unchanged != 1 || res.Skipped != 0 || len(res.Brought) != 0 {
		t.Fatalf("result %+v", res)
	}
	if got := l.product(t, "Managed IT, per seat"); got.Price != 7000 || got.Unit != seat.Unit ||
		!got.UpdatedAt.Equal(testNow) {
		t.Errorf("seat: %+v", got)
	}
	if got := l.product(t, "Website care plus"); got.NameKey != "website care plus" || !got.Taxable ||
		got.SKU != "WEB-CARE" {
		t.Errorf("care: %+v", got)
	}
	if got := l.product(t, "On-site visit"); got.ID != onsite.ID || got.SKU != "VISIT" || *got.SKUKey != "visit" {
		t.Errorf("visit: %+v", got)
	}
	if got := l.product(t, "Firewall appliance"); !got.UpdatedAt.Equal(firewall.UpdatedAt) {
		t.Errorf("firewall changed: %+v", got)
	}
	// Nothing is set off by a price changed: the subscriptions that bill
	// the product go on at the price they had, and nobody is emailed.
	if x := warningIn(res, WarnPricesKept); x == nil || x.Count != len(lines) || len(lines) == 0 {
		t.Errorf("prices kept: %+v, %d billed", x, len(lines))
	}
	if got := l.billed(t, seat.ID); fmt.Sprint(got) != fmt.Sprint(lines) {
		t.Errorf("billed %v, was %v", got, lines)
	}
	if n := l.rows(t, "emails"); n != emails {
		t.Errorf("%d emails, was %d", n, emails)
	}
}

// billed are what the running subscriptions that bill the product with
// id bill it at, by subscription.
func (l *lab) billed(t *testing.T, id uint64) map[uint64]int64 {
	t.Helper()
	var lines []models.SubscriptionLine
	if err := l.db.Where("product_id = ? AND subscription_id IN (?)", id,
		l.db.Model(&models.Subscription{}).Select("id").Where("status IN ?",
			[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused})).
		Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	out := map[uint64]int64{}
	for _, line := range lines {
		out[line.SubscriptionID] = line.UnitPrice
	}
	return out
}

func TestCSVProductsRefused(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	for _, c := range []struct {
		name, data, existing, want string
	}{
		{"an empty name", "Name,Price\n,10\n", "", `line 2: Name is empty, and a new product needs a name.`},
		{"no names", "SKU,Price\nNEW-1,5\nMIT-SEAT,70\n", "",
			`products.csv: the file adds 1 product, and a new product needs a name: match a column to Name.`},
		{"a kind", "Name,Kind\nTea,beverage\n", "",
			`line 2: Kind is "beverage", which is not a kind of product: write Product, Service, Time or Recurring.`},
		{"a price below zero", "Name,Price\nTea,(5.00)\n", "", `line 2: Price is "(5.00)", which is below zero.`},
		{"a price too high", "Name,Price\nTea,\"1,000,000,000.00\"\n", "",
			`line 2: Price is "1,000,000,000.00", which is more than a price can be.`},
		{"no price", "Name,Price\nTea,abc\n", "", `line 2: Price is "abc", which is not an amount`},
		{"a currency", "Name,Currency,Price\nTea,EUR,1.234\n", "",
			`line 2: Currency is EUR, and Settings › General bills every customer in USD.`},
		{"a SKU twice", "Name,SKU\nTea,T-1\nCoffee,t-1\n", "", `line 3: SKU is t-1, as on line 2: each product's SKU is its own.`},
		{"a name twice", "Name\nTea\ntea\n", "", `line 3: Name is tea, as on line 2: each product's name is its own.`},
		{"a description too long", "Name,Description\nTea," + strings.Repeat("é", 2001) + "\n", "",
			`line 2: Description is 2001 characters long, and 2000 at most are kept.`},
		{"a product on two rows", "Name,SKU\nWebsite care,\n,WEB-CARE\n", "",
			`line 3: this row is for Website care, as line 2 is: a product is on one row.`},
		{"another's name", "SKU,Name\nWEB-CARE,Business workstation\n", ExistingUpdate,
			`line 2: Name is Business workstation, and a product BillCycle holds already is called that: ` +
				`each product's name is its own.`},
		{"a name another row gives", "SKU,Name\nWEB-CARE,Care\nNEW,Care\n", ExistingUpdate,
			`line 3: Name is Care, as on line 2: each product's name is its own.`},
		{"a SKU another row gives", "Name,SKU\nWebsite care,X-1\nOn-site visit,X-1\n", ExistingUpdate,
			`line 3: SKU is X-1, as on line 2: each product's SKU is its own.`},
		{"another currency", "SKU,Currency\nWEB-CARE,CAD\n", ExistingUpdate,
			`line 2: Currency is CAD, and Website care keeps the currency it was added in, USD: ` +
				`add a product of its own for CAD.`},
		{"an update's kind", "SKU,Kind\nWEB-CARE,monthly\n", ExistingUpdate, `line 2: Kind is "monthly"`},
		{"an update's price", "SKU,Price\nWEB-CARE,-1\n", ExistingUpdate, `line 2: Price is "-1", which is below zero.`},
		{"an update's yes or no", "SKU,Taxable\nWEB-CARE,maybe\n", ExistingUpdate,
			`line 2: Taxable is "maybe", which is not yes or no.`},
		{"an update's name", "SKU,Name\nWEB-CARE," + strings.Repeat("n", 256) + "\n", ExistingUpdate,
			`line 2: Name is 256 characters long, and 255 at most are kept.`},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "products", c.data, Choices{Existing: c.existing})
			if got := said(w); w.problems.Count() != 1 || !strings.Contains(got, c.want) {
				t.Errorf("said:\n%s\nwant: %s", got, c.want)
			}
		})
	}
}

func TestWhatACSVRowChangesOfAProduct(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	care := l.product(t, "Website care")
	for _, c := range []struct {
		name, data string
		want       map[string]any
	}{
		{"its unit and description", "SKU,Unit,Description\nWEB-CARE,site / month,Updates and backups.\n",
			map[string]any{"unit": "site / month", "description": "Updates and backups."}},
		{"its kind", "SKU,Kind\nWEB-CARE,Service\n", map[string]any{"kind": "service"}},
		{"what it has", "SKU,Kind,Currency,Price,Taxable\nWEB-CARE,recurring,usd,79,no\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "products", c.data, Choices{Existing: ExistingUpdate})
			var got map[string]any
			for _, ch := range w.beside.changes {
				if ch.table == "products" && ch.id == care.ID {
					got = ch.set
				}
			}
			if w.problems.Count() > 0 || fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("set %v, want %v: %s", got, c.want, said(w))
			}
		})
	}
}

func TestReadingProductsFromACSVFileFails(t *testing.T) {
	data := "SKU,Name,Price\nMIT-SEAT,Managed IT,70\nNEW,Tea,3\n"
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"by SKU", testsupport.Fault{Op: testsupport.Query, Table: "products"}},
		{"by name", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 1}},
		{"the names", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 2}},
		{"the subscriptions' lines", testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"}},
		{"the subscriptions", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			w := l.csvWork(t, "products", data, Choices{Existing: ExistingUpdate})
			testsupport.Fail(t, l.db, c.fault)
			if err := w.check(context.Background()); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}
