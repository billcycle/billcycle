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
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// leaveDocuments brings the sample's customers, products and tax rates,
// and leaves its quotes, subscriptions and invoices out, and with them its
// payments.
var leaveDocuments = Choices{Leave: []string{"quotes", "subscriptions", "invoices"}}

func TestWriteCustomersAndProducts(t *testing.T) {
	l := newLab(t)
	l.workOut(t, Sample(), leaveDocuments, func(tx *gorm.DB, w *work) {
		var cs []models.Customer
		if err := tx.Order("id").Find(&cs).Error; err != nil {
			t.Fatal(err)
		}
		if len(cs) != 8 {
			t.Fatalf("%d customers", len(cs))
		}
		harbor := cs[0]
		if harbor.Slug != "harbor-pine-dental" || harbor.Name != "Harbor & Pine Dental" ||
			harbor.NameKey != "harbor & pine dental" || harbor.Autopay != models.AutopayOff ||
			harbor.Language != "en" || harbor.UpdatedAt.Unix() != testNow.Unix() || harbor.AddedBy != "Alex Rivera" {
			t.Errorf("Harbor & Pine: %+v", harbor)
		}
		var places []models.Membership
		if err := tx.Where("customer_id = ?", harbor.ID).Order("id").Find(&places).Error; err != nil {
			t.Fatal(err)
		}
		var roles []string
		for _, p := range places {
			roles = append(roles, p.Role)
		}
		if !places[0].Contact || !slices.Equal(roles, []string{"owner", "pays", "email", "quotes"}) {
			t.Errorf("Harbor & Pine's people: %v, the first the contact: %v", roles, places[0].Contact)
		}
		var notes []models.CustomerNote
		if err := tx.Order("id").Find(&notes).Error; err != nil {
			t.Fatal(err)
		}
		if len(notes) == 0 || notes[0].AuthorName == "" {
			t.Errorf("notes %+v", notes)
		}
		var mapleton, highline models.Customer
		tx.Where("name = ?", "Mapleton Library Foundation").Take(&mapleton)
		tx.Where("name = ?", "Highline Fitness").Take(&highline)
		if !mapleton.TaxExempt || mapleton.ExemptionCertificate != "ME-EX-20417" || mapleton.ExemptionExpires != "2027-06-30" {
			t.Errorf("Mapleton: %+v", mapleton)
		}
		if highline.ArchivedAt == nil {
			t.Error("Highline is not archived")
		}
		var ps []models.Product
		if err := tx.Order("id").Find(&ps).Error; err != nil {
			t.Fatal(err)
		}
		if len(ps) != 6 || ps[0].Slug != "mit-seat" || ps[0].SKUKey == nil || ps[0].Price <= 0 {
			t.Errorf("products %+v", ps)
		}
		// Every row written is noted, once, with the sum of what it holds.
		var rows []models.ImportRow
		if err := tx.Order("id").Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{}
		for _, r := range rows {
			counts[r.Table]++
			if len(r.RowSum) != 64 {
				t.Errorf("%s %d has the sum %q", r.Table, r.RowID, r.RowSum)
			}
		}
		var tables []int64
		for _, m := range []any{&models.CustomField{}, &models.Product{}, &models.Customer{}, &models.Person{},
			&models.Membership{}, &models.CustomerNote{}, &models.CustomValue{}} {
			var n int64
			tx.Model(m).Count(&n)
			tables = append(tables, n)
		}
		got := []int64{int64(counts["custom_fields"]), int64(counts["products"]), int64(counts["customers"]),
			int64(counts["people"]), int64(counts["customer_people"]), int64(counts["customer_notes"]),
			int64(counts["custom_values"])}
		if !slices.Equal(got, tables) || tables[0] != 8 || tables[6] != 12 {
			t.Errorf("noted %v, the tables hold %v", got, tables)
		}
		if rows[0].FileID != "cf-po-required" {
			t.Errorf("the first row noted is %+v", rows[0])
		}
		// The sums are what reading the rows again gives.
		for _, tb := range carried {
			sums, err := sumsOf(context.Background(), tx, tb, w.idsOf(tb.name))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.Table == tb.name && sums[r.RowID] != r.RowSum {
					t.Errorf("%s %d sums to %s, noted %s", r.Table, r.RowID, sums[r.RowID], r.RowSum)
				}
			}
		}
		if w.before["customers"] != 0 || len(w.before) != len(carried) {
			t.Errorf("before %v", w.before)
		}
	})
}

func TestAPersonOfSeveralCustomersIsOne(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	// Jamie Cole pays for Copperline too, named otherwise there.
	f.Customers[1].People = append(f.Customers[1].People, importfile.Person{
		Contact: importfile.Contact{Name: "J. Cole", Email: f.Customers[0].People[0].Email}, Role: "pays",
	})
	// Somebody who has a person already is found by their address.
	orphan := models.Person{Name: "Lena Fields", Email: "LENA@harborpine.example", EmailKey: "lena@harborpine.example",
		CreatedAt: testNow, UpdatedAt: testNow}
	if err := l.db.Create(&orphan).Error; err != nil {
		t.Fatal(err)
	}
	f.Customers[0].People[2].Email = "lena@harborpine.example"
	w := l.workOut(t, fileOf(t, f), leaveDocuments, func(tx *gorm.DB, w *work) {
		var jamie []models.Person
		tx.Where("email_key = ?", strings.ToLower(f.Customers[0].People[0].Email)).Find(&jamie)
		var places int64
		tx.Model(&models.Membership{}).Where("person_id = ?", jamie[0].ID).Count(&places)
		if len(jamie) != 1 || jamie[0].Name != f.Customers[0].People[0].Name || places != 2 {
			t.Errorf("Jamie: %+v, at %d customers", jamie, places)
		}
		var lena int64
		tx.Model(&models.Membership{}).Where("person_id = ?", orphan.ID).Count(&lena)
		if lena != 1 {
			t.Errorf("the person found is at %d customers", lena)
		}
		for _, r := range w.wrote["people"] {
			if r.id == orphan.ID {
				t.Error("the person found is noted as the import's")
			}
		}
	})
	x := warning(w, WarnPersonNames)
	if x == nil || x.Count != 1 || x.Examples[0]["other"] != "J. Cole" || x.Examples[0]["name"] != "Jamie Cole" {
		t.Errorf("person names: %+v", x)
	}
}

func TestWhatAFileLeavesUnsaid(t *testing.T) {
	// Late in the evening in New York, which is the next day in UTC.
	evening := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ zone, since string }{
		{"America/New_York", "2026-12-08"},
		{"Nowhere/Else", "2026-12-09"},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			l := newLab(t)
			l.rules.v.General.TimeZone = tc.zone
			l.svc.now = func() time.Time { return evening }
			f := sample(t)
			for i := range f.Customers {
				f.Customers[i].Since, f.Customers[i].AddedBy, f.Customers[i].Notes = "", "", nil
			}
			for i := range f.CustomFields {
				f.CustomFields[i].AddedBy = ""
			}
			f.Customers[0].RemindersOff = true
			f.Products[0].SKU = ""
			w := l.workOut(t, fileOf(t, f), leaveDocuments, func(tx *gorm.DB, w *work) {
				var c models.Customer
				tx.Order("id").Take(&c)
				if c.Since != tc.since || c.AddedBy != "Alex Rivera" {
					t.Errorf("since %s, added by %s", c.Since, c.AddedBy)
				}
				var p models.Product
				tx.Order("id").Take(&p)
				if p.Slug != "managed-it-per-seat" || p.SKUKey != nil {
					t.Errorf("product %+v", p)
				}
				var notes int64
				tx.Model(&models.CustomerNote{}).Count(&notes)
				if notes != 0 || len(w.wrote["customer_notes"]) != 0 {
					t.Errorf("%d notes", notes)
				}
				var f models.CustomField
				tx.Order("id").Take(&f)
				if f.AddedBy != "Alex Rivera" || f.AddedByID == 0 {
					t.Errorf("the field was added by %s (%d)", f.AddedBy, f.AddedByID)
				}
			})
			if warning(w, WarnUsers) != nil {
				t.Error("a username nobody on Team has")
			}
			if x := warning(w, WarnOptOuts); x == nil || x.Count != 2 {
				t.Errorf("opt-outs: %+v", x)
			}
		})
	}
}

func TestCustomersAndProductsThatStopTheImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(l *lab, f *importfile.File)
		says   string
	}{
		{"a name another customer has", func(_ *lab, f *importfile.File) {
			f.Customers[1].Name = strings.ToUpper(f.Customers[0].Name)
		}, "customers.jsonl, line 2, cus-copperline: its name is that of cus-harbor-pine, on line 1"},
		{"a contact's email another customer has", func(_ *lab, f *importfile.File) {
			f.Customers[2].Contact.Email = strings.ToUpper(f.Customers[0].Contact.Email)
		}, "its contact's email is that of cus-harbor-pine's, on line 1"},
		{"too many addresses", func(_ *lab, f *importfile.File) {
			f.Customers[0].SendTo = nil
			for i := range 21 {
				f.Customers[0].SendTo = append(f.Customers[0].SendTo, strings.Repeat("a", i+1)+"@harborpine.example")
			}
		}, "send_to has 21 addresses, and invoices go to 20 at most."},
		{"a country there is not", func(_ *lab, f *importfile.File) {
			f.Customers[0].Address.Country = "XX"
		}, `address: there is no country "XX".`},
		{"terms too long", func(_ *lab, f *importfile.File) { f.Customers[0].TermsDays = 400 },
			"terms_days is 400, and terms are from 0 days to 365."},
		{"a currency not billed in", func(_ *lab, f *importfile.File) { f.Customers[0].Currency = "EUR" },
			"currency is EUR, and Settings › General bills every customer in USD."},
		{"a currency not offered", func(l *lab, f *importfile.File) {
			l.rules.v.General.CustomersChoose, l.rules.v.General.CurrenciesOffered = true, "USD,CAD"
			f.Customers[0].Currency = "EUR"
		}, "currency is EUR, which is not among those Settings › General offers: USD, CAD."},
		{"a person twice", func(_ *lab, f *importfile.File) {
			f.Customers[0].People = append(f.Customers[0].People, importfile.Person{
				Contact: importfile.Contact{Name: "Again", Email: f.Customers[0].Contact.Email}, Role: "email",
			})
		}, "people[4] is " + "office@harborpine.example, who is one of its people already"},
		{"a product's name another has", func(_ *lab, f *importfile.File) {
			f.Products[1].Name = f.Products[0].Name
		}, "products.jsonl, line 2, prd-web-care: its name is that of prd-mit-seat, on line 1"},
		{"a SKU another has", func(_ *lab, f *importfile.File) { f.Products[1].SKU = strings.ToLower(f.Products[0].SKU) },
			"its SKU is that of prd-mit-seat, on line 1"},
		{"a price with too many places", func(_ *lab, f *importfile.File) { f.Products[0].Price = "10.555" },
			"price has more places than USD has."},
		{"a price below 0", func(_ *lab, f *importfile.File) { f.Products[0].Price = "-1.00" }, "price is below 0."},
		{"a price too high", func(_ *lab, f *importfile.File) { f.Products[0].Price = "1000000000.00" },
			"price is more than a price can be."},
		{"a product's currency not billed in", func(_ *lab, f *importfile.File) { f.Products[0].Currency = "GBP" },
			"products.jsonl, line 1, prd-mit-seat: currency is GBP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(l, f)
			w := l.workOut(t, fileOf(t, f), leaveDocuments, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

func TestCustomersWorthKnowing(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	f.Customers[0].Language = "sv"
	f.Customers[1].Language = "pt"
	f.Customers[2].Language = ""
	l.rules.v.General.Language = "de"
	w := l.workOut(t, fileOf(t, f), Choices{Leave: []string{"products", "invoices"}}, nil)
	if x := warning(w, WarnOtherLanguage); x == nil || x.Count != 1 || x.Examples[0]["language"] != "sv" {
		t.Errorf("another language: %+v", x)
	}
	if x := warning(w, WarnLanguages); x == nil || x.Count != 1 {
		t.Errorf("languages: %+v", x)
	}
	// One BillCycle does not write in, and one the file does not say, are
	// written to as new customers are.
	for i, want := range []string{"de", "pt-BR", "de"} {
		if got := w.customers[i].row.Language; got != want {
			t.Errorf("customer %d is written to in %q, want %q", i+1, got, want)
		}
	}
	// The sample's other user, sortiz, is not on this Team.
	if x := warning(w, WarnUsers); x == nil || x.Examples[0]["username"] != "sortiz" || x.Values["name"] != "Alex Rivera" {
		t.Errorf("users: %+v", x)
	}
	if x := warning(w, WarnTaxExempt); x == nil || x.Count != 1 {
		t.Errorf("exempt: %+v", x)
	}
	if x := warning(w, WarnOptOuts); x == nil || x.Count == 0 {
		t.Errorf("opt-outs: %+v", x)
	}

	l = newLab(t)
	w = l.workOut(t, Sample(), Choices{Leave: []string{"products"}}, nil)
	if x := warning(w, WarnLanguages); x == nil || x.Count != 1 {
		t.Errorf("languages: %+v", x)
	}
	if x := warning(w, WarnUnlinked); x == nil || x.Count != 7 || x.Values["link"] != "invoice_products" {
		t.Errorf("unlinked: %+v", x)
	}
}

func TestAWarningKeepsTenExamples(t *testing.T) {
	x := &Warning{Code: WarnUsers}
	for range 12 {
		x.example(map[string]string{"username": "u"})
	}
	if x.Count != 12 || len(x.Examples) != maxExamples || x.More != 2 {
		t.Errorf("%+v", x)
	}
}

func TestWritingCustomersAndProductsFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"reading the team", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{"reading the highest", testsupport.Fault{Op: testsupport.Row}},
		{"a product's address", testsupport.Fault{Op: testsupport.Query, Table: "products"}},
		{"a product", testsupport.Fault{Op: testsupport.Create, Table: "products"}},
		{"a customer's address", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"a customer", testsupport.Fault{Op: testsupport.Create, Table: "customers"}},
		{"finding a person", testsupport.Fault{Op: testsupport.Query, Table: "people"}},
		{"a person", testsupport.Fault{Op: testsupport.Create, Table: "people"}},
		{"a person's place", testsupport.Fault{Op: testsupport.Create, Table: "customer_people"}},
		{"the notes", testsupport.Fault{Op: testsupport.Create, Table: "customer_notes"}},
		{"reading the notes back", testsupport.Fault{Op: testsupport.Query, Table: "customer_notes"}},
		{"reading a table to sum it", testsupport.Fault{Op: testsupport.Query, Table: "customer_notes", After: 1}},
		{"noting the rows", testsupport.Fault{Op: testsupport.Create, Table: "import_rows"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			_, err := l.tryWorkOut(Sample(), leaveDocuments, nil)
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

func TestInstants(t *testing.T) {
	at := time.Date(2026, 12, 4, 15, 15, 0, 0, time.UTC)
	if got := instant("2026-12-04T10:15:00-05:00", testNow); !got.Equal(at) || got.Location() != time.UTC {
		t.Errorf("instant = %v", got)
	}
	if got := instant("", testNow); !got.Equal(testNow) {
		t.Errorf("instant of nothing = %v", got)
	}
	if instantOrNil("") != nil {
		t.Error("an instant of nothing")
	}
}
