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
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// csvDry is the CSV file data, holding kind, called name, through its dry
// run as choices say: ready, or with the problems that stop it.
func (l *lab) csvDry(t *testing.T, kind, name, data string, choices Choices) models.Import {
	t.Helper()
	ctx := context.Background()
	imp := l.countedCSV(t, kind, name, data)
	if _, err := l.svc.DryRun(ctx, l.alex, imp.ID, choices); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	return l.row(t, imp.ID)
}

// csvImported is the CSV file data through its dry run, then imported.
func (l *lab) csvImported(t *testing.T, kind, name, data string, choices Choices) models.Import {
	t.Helper()
	ctx := context.Background()
	ready := l.csvDry(t, kind, name, data, choices)
	if ready.Status != models.ImportReady {
		t.Fatalf("the dry run is %s: %v", ready.Status, resultOf(t, ready).Problems.List)
	}
	if _, err := l.svc.Import(ctx, l.alex, ready.ID, ready.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	return l.want(t, ready.ID, models.ImportImported)
}

// customer is the customer BillCycle holds with email.
func (l *lab) customer(t *testing.T, email string) models.Customer {
	t.Helper()
	var c models.Customer
	if err := l.db.Where("email_key = ?", utils.FoldEmail(email)).Take(&c).Error; err != nil {
		t.Fatalf("%s: %v", email, err)
	}
	return c
}

// valuesOf is what the customer with id holds in custom fields, by the
// fields' names.
func (l *lab) valuesOf(t *testing.T, id uint64) map[string]string {
	t.Helper()
	var rows []struct {
		Name  string
		Value string
	}
	if err := l.db.Table("custom_values").Select("custom_fields.name, custom_values.value").
		Joins("JOIN custom_fields ON custom_fields.id = custom_values.field_id").
		Where("custom_values.record_id = ? AND custom_fields.record_kind = ?", id, models.FieldOnCustomer).
		Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Name] = r.Value
	}
	return out
}

// newCustomers is a CSV file of two customers BillCycle does not hold, one
// of the sample's, written otherwise, and one row the sample's another
// holds, in the drawing's columns and more.
const newCustomers = "Company,Contact,Email,City,State,Country,Terms,Currency,Language,Client since," +
	"Account manager,PO required,Tax exempt,Fax\n" +
	"Alder & Finch Architects,Mira Alder,studio@alderfinch.example,Portsmouth,new hampshire,USA,Net 45,USD,English," +
	"03/02/2024,Alex Rivera,yes,no,\n" +
	"Brightwater Kayaks,,  Hello@Brightwater.EXAMPLE ,Bar Harbor,ME,United States,Due on receipt,,,,,no,yes," +
	"555-0100\n" +
	"Harbor and Pine,Dana W.,office@harborpine.example,,,,,,,,,,,\n"

func TestImportingCustomersFromACSVFile(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	before := l.rows(t, "customers")
	imp := l.csvImported(t, "customers", "customers.csv", newCustomers, Choices{})
	res := resultOf(t, imp)
	if res.Skipped != 1 || res.Updated != 0 || len(res.Brought) != 1 || res.Brought[0].Count != 2 {
		t.Fatalf("result %+v", res)
	}
	if n := l.rows(t, "customers"); n != before+2 {
		t.Fatalf("%d customers, want %d", n, before+2)
	}
	alder := l.customer(t, "studio@alderfinch.example")
	if alder.Name != "Alder & Finch Architects" || alder.Contact != "Mira Alder" || alder.City != "Portsmouth" ||
		alder.Region != "NH" || alder.Country != "US" || alder.TermsDays != 45 || alder.Currency != "USD" ||
		alder.Language != "en" || alder.Since != "2024-03-02" || alder.AddedBy != "Alex Rivera" ||
		!slices.Equal(alder.SendTo, []string{"studio@alderfinch.example"}) || alder.Autopay != models.AutopayOff {
		t.Errorf("Alder & Finch: %+v", alder)
	}
	if got := l.valuesOf(t, alder.ID); got["Account manager"] != "Alex Rivera" || got["PO required"] != "yes" ||
		len(got) != 2 {
		t.Errorf("Alder & Finch's fields: %v", got)
	}
	// An email is matched and kept without the case and the spaces round
	// it mattering; a contact with no name is called by their address.
	bright := l.customer(t, "hello@brightwater.example")
	if bright.Email != "Hello@Brightwater.EXAMPLE" || bright.Contact != "" || bright.TermsDays != 0 ||
		bright.Region != "ME" || !bright.TaxExempt || alder.TaxExempt || len(l.valuesOf(t, bright.ID)) != 0 {
		t.Errorf("Brightwater: %+v", bright)
	}
	var person models.Person
	if err := l.db.Where("email_key = ?", "hello@brightwater.example").Take(&person).Error; err != nil ||
		person.Name != "Hello@Brightwater.EXAMPLE" {
		t.Errorf("Brightwater's contact %+v, %v", person, err)
	}
	// The row whose customer BillCycle holds left them as they were.
	if harbor := l.customer(t, "office@harborpine.example"); harbor.Name != "Harbor & Pine Dental" ||
		harbor.Contact != "Dana Whitlock" {
		t.Errorf("Harbor & Pine: %+v", harbor)
	}
	// 03/02/2024 was read month first, as the business writes dates.
	if x := warningIn(res, WarnDates); x == nil || x.Count != 1 || x.Values["example"] != "03/02/2024" ||
		x.Values["day"] != "2024-03-02" || x.Values["first"] != "month" {
		t.Errorf("dates: %+v", x)
	}
}

// csvWork is a CSV file of kind read as its dry run reads it, its columns
// matched as choices say or as they were found, ready to be checked.
func (l *lab) csvWork(t *testing.T, kind, data string, choices Choices) *work {
	t.Helper()
	ctx := context.Background()
	b, ps, err := CSVSource().Read(ctx, Staged{Name: kind + ".csv", Data: []byte(data), Holds: kind}, choices)
	if err != nil || ps.Count() > 0 {
		t.Fatalf("%v, %v", ps.List, err)
	}
	found, err := l.svc.csvFound(ctx, b.CSV)
	if err != nil {
		t.Fatal(err)
	}
	if choices, err = csvChoices(kind, found, choices); err != nil {
		t.Fatal(err)
	}
	b.CSV.Columns, b.CSV.Existing = choices.Columns, choices.Existing
	return l.svc.newWork(b, l.alex)
}

// workOutCSV is a CSV file of kind checked, as its dry run checks it.
func (l *lab) workOutCSV(t *testing.T, kind, data string, choices Choices) *work {
	t.Helper()
	w := l.csvWork(t, kind, data, choices)
	if err := w.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestUpdatingCustomersFromACSVFile(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	harbor, copperline := l.customer(t, "office@harborpine.example"), l.customer(t, "ap@copperline.example")
	kestrel, mapleton := l.customer(t, "billing@kestrellaw.example"), l.customer(t, "friends@mapletonlibrary.example")
	l.change(t, "customers", mapleton.ID, "exemption_copy_id", 7)
	data := "Email,Company,Contact,Street,City,Terms,Account manager,PO required,Contract renews,Services,Tax exempt\n" +
		// Each cell given changes the customer, and each empty one nothing.
		" OFFICE@HarborPine.example,Harbor & Pine Family Dental,Dana Whitlock-Reyes,12 Wharf St,,Net 15,Alex Rivera," +
		"yes,,Backups; managed it,\n" +
		// No in a yes-or-no field takes yes away.
		"ap@copperline.example,,,,,,,no,,,\n" +
		// A row that says what the customer holds already changes nothing.
		"billing@kestrellaw.example,Kestrel Law,,,,,Sam Ortiz,no,2027-06-30,,\n" +
		"friends@mapletonlibrary.example,,,,,,,,,,no\n" +
		"new@cedar.example,Cedar Row Books,,,,,,,,,\n"
	imp := l.csvImported(t, "customers", "update.csv", data, Choices{Existing: ExistingUpdate})
	res := resultOf(t, imp)
	if res.Updated != 3 || res.Unchanged != 1 || res.Skipped != 0 || res.Brought[0].Count != 1 {
		t.Fatalf("result %+v", res)
	}
	got := l.customer(t, "office@harborpine.example")
	if got.Name != "Harbor & Pine Family Dental" || got.NameKey != "harbor & pine family dental" ||
		got.Contact != "Dana Whitlock-Reyes" || got.AddressLine1 != "12 Wharf St" || got.City != harbor.City ||
		got.TermsDays != 15 || got.Email != harbor.Email || got.Currency != harbor.Currency ||
		!got.UpdatedAt.Equal(testNow) {
		t.Errorf("Harbor & Pine: %+v", got)
	}
	var dana models.Person
	if err := l.db.Where("email_key = ?", harbor.EmailKey).Take(&dana).Error; err != nil ||
		dana.Name != "Dana Whitlock-Reyes" {
		t.Errorf("the contact %+v, %v", dana, err)
	}
	if v := l.valuesOf(t, harbor.ID); v["Account manager"] != "Alex Rivera" || v["PO required"] != "yes" ||
		v["Contract renews"] != "2027-04-11" || v["Services"] != `["Managed IT","Backups"]` {
		t.Errorf("Harbor & Pine's fields %v", v)
	}
	if v := l.valuesOf(t, copperline.ID); v["PO required"] != "" || v["Account manager"] != "Alex Rivera" {
		t.Errorf("Copperline's fields %v", v)
	}
	if got := l.customer(t, "ap@copperline.example"); !got.UpdatedAt.Equal(copperline.UpdatedAt) {
		t.Errorf("Copperline's row changed: %+v", got)
	}
	if got := l.customer(t, "billing@kestrellaw.example"); !got.UpdatedAt.Equal(kestrel.UpdatedAt) {
		t.Errorf("Kestrel's row changed: %+v", got)
	}
	if got := l.customer(t, "friends@mapletonlibrary.example"); got.TaxExempt || got.ExemptionCertificate != "" ||
		got.ExemptionExpires != "" || got.ExemptionCopyID != nil {
		t.Errorf("Mapleton: %+v", got)
	}
	l.customer(t, "new@cedar.example")
}

func TestCSVCustomersRefused(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	l.rules.v.General.CustomersChoose, l.rules.v.General.CurrenciesOffered = true, "USD,CAD"
	for _, c := range []struct {
		name, data string
		existing   string
		want       []string
	}{
		{"what cannot be kept", "Name,Email,Terms,Client since,Country,Currency,Account manager," +
			"More emails for invoices\n" +
			"A,not-an-email,,,,,,\n" +
			"B,b@x.example,Net 400,,,,,\n" +
			"C,c@x.example,,13/25/2026,,,,\n" +
			"D,d@x.example,,,Atlantis,,,\n" +
			"E,e@x.example,,,,EUR,,\n" +
			"F,f@x.example,,,,,Nobody,\n" +
			"G,g@x.example,,,,,,g2@x.example; nope\n" +
			"H,,,,,,,\n" +
			"I,b@X.example,,,,,,\n",
			"", []string{
				`customers.csv, line 2: Email is "not-an-email", which is not an email address.`,
				`customers.csv, line 3: Terms is "Net 400", and terms are from 0 days to 365.`,
				`customers.csv, line 4: Client since is "13/25/2026", which is not a date with the month first, ` +
					`as Settings › General's date format has it.`,
				`customers.csv, line 5: Country is "Atlantis", which is not a country BillCycle knows`,
				`customers.csv, line 7: Account manager is "Nobody": `,
				`customers.csv, line 8: More emails for invoices holds "nope", which is not an email address.`,
				`customers.csv, line 9: Email is empty, and each customer is matched by their email.`,
				`customers.csv, line 10: Email is b@X.example, as on line 3: a customer is on one row.`,
				`customers.csv, line 6: Currency is EUR, which is not among those Settings › General offers: USD, CAD.`,
			}},
		{"names taken", "Name,Email\nKestrel Law,new@kestrel.example\nNew,new2@x.example\nnew,new3@x.example\n" +
			"Juniper Ridge Veterinary,office@harborpine.example\n",
			ExistingUpdate, []string{
				`customers.csv, line 5: Name is Juniper Ridge Veterinary, and a customer BillCycle holds already is ` +
					`called that: each customer's name is its own.`,
				`customers.csv, line 2: Name is Kestrel Law, and a customer BillCycle holds already is called that`,
				`customers.csv, line 4: Name is new, as on line 3: each customer's name is its own.`,
			}},
		{"an empty name", "Name,Email\n,new@x.example\n", "",
			[]string{`customers.csv, line 2: Name is empty, and a new customer needs a name.`}},
		{"no names", "Email\nnew@x.example\nnew2@x.example\noffice@harborpine.example\n", "",
			[]string{`customers.csv: a new customer needs a name, and the file adds 2: match a column to Name.`}},
		{"a currency billed in", "Email,Currency\noffice@harborpine.example,CAD\n", ExistingUpdate,
			[]string{`customers.csv, line 2: Currency is CAD, and Harbor & Pine Dental has invoices or payments in USD, ` +
				`so it stays: nothing is ever converted.`}},
		{"a currency not offered", "Email,Currency\noffice@harborpine.example,EUR\n", ExistingUpdate,
			[]string{`customers.csv, line 2: Currency is EUR, which is not among those Settings › General offers`}},
		{"too long", "Email,Phone\noffice@harborpine.example," + strings.Repeat("5", 65) + "\n", ExistingUpdate,
			[]string{`customers.csv, line 2: Phone is 65 characters long, and 64 at most are kept.`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "customers", c.data, Choices{Existing: c.existing})
			got := said(w)
			for _, want := range c.want {
				if !strings.Contains(got, want) {
					t.Errorf("said:\n%s\nwant:\n%s", got, want)
				}
			}
			if w.problems.Count() != len(c.want) {
				t.Errorf("%d problems, want %d:\n%s", w.problems.Count(), len(c.want), got)
			}
		})
	}
}

// customerSet is what w changes of the customer with id, column by column.
func customerSet(w *work, id uint64) map[string]any {
	for _, ch := range w.beside.changes {
		if ch.table == "customers" && ch.id == id {
			return ch.set
		}
	}
	return nil
}

func TestWhatACSVRowChanges(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	harbor, mapleton := l.customer(t, "office@harborpine.example"), l.customer(t, "friends@mapletonlibrary.example")
	l.change(t, "customers", mapleton.ID, "exemption_copy_id", 7)
	for _, c := range []struct {
		name, data string
		id         uint64
		want       map[string]any
		warn       string
	}{
		{"a phone and a tax ID", "Email,Phone,VAT number\noffice@harborpine.example,207-555-0101,US-123\n",
			harbor.ID, map[string]any{"phone": "207-555-0101", "tax_id": "US-123"}, ""},
		{"more emails", "Email,More emails for invoices\n" +
			"office@harborpine.example,ap@harborpine.example; OFFICE@harborpine.example\n",
			harbor.ID, map[string]any{"send_to": []string{"office@harborpine.example", "ap@harborpine.example"}}, ""},
		{"the day they became a customer", "Email,Client since\noffice@harborpine.example,2019-05-01\n",
			harbor.ID, map[string]any{"since": "2019-05-01"}, ""},
		{"a street", "Email,Street,\"Street, second line\"\noffice@harborpine.example,12 Wharf St,Suite 4\n",
			harbor.ID, map[string]any{"address_line1": "12 Wharf St", "address_line2": "Suite 4"}, ""},
		{"the address it has", "Email,City,State,Country\noffice@harborpine.example,Portland,Maine,United States\n",
			harbor.ID, nil, ""},
		{"the terms it has", "Email,Terms\noffice@harborpine.example,Net 30\n", harbor.ID, nil, ""},
		{"exempt from tax", "Email,Tax exempt\noffice@harborpine.example,yes\n",
			harbor.ID, map[string]any{"tax_exempt": true}, WarnTaxExempt},
		{"no longer exempt", "Email,Tax exempt\nfriends@mapletonlibrary.example,no\n", mapleton.ID,
			map[string]any{"tax_exempt": false, "exemption_certificate": "", "exemption_expires": "",
				"exemption_copy_id": (*uint64)(nil)}, ""},
		{"exempt already", "Email,Tax exempt\nfriends@mapletonlibrary.example,yes\n", mapleton.ID, nil, ""},
		{"another language", "Email,Language\noffice@harborpine.example,Französisch\n",
			harbor.ID, map[string]any{"language": "fr"}, ""},
		{"the language it has", "Email,Language\noffice@harborpine.example,en-US\n", harbor.ID, nil, ""},
		{"a language with no words", "Email,Language\noffice@harborpine.example,Swedish\n", harbor.ID, nil,
			WarnOtherLanguage},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "customers", c.data, Choices{Existing: ExistingUpdate})
			if w.problems.Count() > 0 {
				t.Fatal(said(w))
			}
			got := customerSet(w, c.id)
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("set %v, want %v", got, c.want)
			}
			if updated := c.want != nil; w.beside.updated != btoi(updated) || w.beside.unchanged != btoi(!updated) {
				t.Errorf("updated %d, unchanged %d", w.beside.updated, w.beside.unchanged)
			}
			if c.warn != "" && warning(w, c.warn) == nil {
				t.Errorf("no warning %s: %v", c.warn, w.warnings)
			}
		})
	}
	w := l.workOutCSV(t, "customers", "Email,Language\noffice@harborpine.example,Swedish\n",
		Choices{Existing: ExistingUpdate})
	if x := warning(w, WarnOtherLanguage); x == nil || x.Examples[0]["name"] != "Harbor & Pine Dental" ||
		x.Examples[0]["language"] != "Swedish" {
		t.Errorf("another language: %+v", x)
	}
}

// btoi is 1 for true and 0 for false.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestCSVUpdatesRefused(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	var many []string
	for i := range models.MaxSendTo + 1 {
		many = append(many, fmt.Sprintf("a%d@harborpine.example", i))
	}
	for _, c := range []struct{ name, data, want string }{
		{"a currency, when everyone is billed in one", "Email,Currency\noffice@harborpine.example,CAD\n",
			`line 2: Currency is CAD, and Settings › General bills every customer in USD.`},
		{"yes or no", "Email,Tax exempt\noffice@harborpine.example,maybe\n",
			`line 2: Tax exempt is "maybe", which is not yes or no.`},
		{"terms", "Email,Terms\noffice@harborpine.example,soon\n", `line 2: Terms is "soon", which is not payment terms`},
		{"an address", "Email,Postcode\noffice@harborpine.example," + strings.Repeat("9", 40) + "\n",
			`line 2: the address: `},
		{"a date in a custom field", "Email,Contract renews\noffice@harborpine.example,someday\n",
			`line 2: Contract renews is "someday", which is not a date`},
		{"yes or no in a custom field", "Email,PO required\noffice@harborpine.example,perhaps\n",
			`line 2: PO required is "perhaps", which is not yes or no.`},
		{"one of several choices", "Email,Services\noffice@harborpine.example,Managed IT; Gardening\n",
			`line 2: Services is "Managed IT; Gardening": `},
		{"too many emails", "Email,More emails for invoices\noffice@harborpine.example," + strings.Join(many, ";") + "\n",
			`line 2: More emails for invoices holds 21 addresses, and invoices go to 20 at most.`},
		{"a name given twice", "Email,Name\noffice@harborpine.example,Cedar Row Books\nnew@cedar.example,Cedar Row Books\n",
			`line 3: Name is Cedar Row Books, as on line 2: each customer's name is its own.`},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "customers", c.data, Choices{Existing: ExistingUpdate})
			if got := said(w); w.problems.Count() != 1 || !strings.Contains(got, c.want) {
				t.Errorf("said:\n%s\nwant: %s", got, c.want)
			}
		})
	}
}

func TestACSVFileChangesTheCurrencyOfACustomerNeverBilled(t *testing.T) {
	l := newLab(t)
	l.rules.v.General.CustomersChoose, l.rules.v.General.CurrenciesOffered = true, "USD,CAD"
	l.csvImported(t, "customers", "new.csv", "Name,Email\nCedar Row Books,books@cedarrow.example\n", Choices{})
	l.csvImported(t, "customers", "currency.csv", "Email,Currency\nbooks@cedarrow.example,cad\n",
		Choices{Existing: ExistingUpdate})
	if c := l.customer(t, "books@cedarrow.example"); c.Currency != "CAD" {
		t.Errorf("currency %s", c.Currency)
	}
}

func TestReadingDatesDayFirst(t *testing.T) {
	l := newLab(t)
	l.rules.v.General.DateFormat = "day_month_year"
	w := l.workOutCSV(t, "customers", "Name,Email,Client since\nA,a@x.example,03/02/2024\nB,b@x.example,04/02/2024\n"+
		"C,c@x.example,25/02/2024\n", Choices{})
	x := warning(w, WarnDates)
	if x == nil || x.Count != 2 || x.Values["example"] != "03/02/2024" || x.Values["day"] != "2024-02-03" ||
		x.Values["first"] != "day" || w.file.Customers[2].Since != "2024-02-25" {
		t.Errorf("dates: %+v", x)
	}
}

func TestReadingCustomersFromACSVFileFails(t *testing.T) {
	data := "Email,Name,Contact,Currency,PO required\noffice@harborpine.example,Harbor & Pine,Dana W.,CAD,yes\n" +
		"new@cedar.example,Cedar Row Books,,,\n"
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the fields", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}},
		{"the customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"the names", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
		{"the contacts", testsupport.Fault{Op: testsupport.Query, Table: "people"}},
		{"the values", testsupport.Fault{Op: testsupport.Query, Table: "custom_values"}},
		{"whether they were billed", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			l.rules.v.General.CustomersChoose, l.rules.v.General.CurrenciesOffered = true, "USD,CAD"
			w := l.csvWork(t, "customers", data, Choices{Existing: ExistingUpdate})
			testsupport.Fail(t, l.db, c.fault)
			if err := w.check(context.Background()); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestAFieldGoneBeforeTheDryRun(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	imp := l.countedCSV(t, "customers", "customers.csv", "Email,PO required\noffice@harborpine.example,yes\n")
	if err := l.db.Exec("DELETE FROM custom_values").Error; err != nil {
		t.Fatal(err)
	}
	if err := l.db.Where("name = ?", "PO required").Delete(&models.CustomField{}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{Existing: ExistingUpdate}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	got := l.want(t, imp.ID, models.ImportProblems)
	if ps := resultOf(t, got).Problems.List; len(ps) != 1 || !strings.Contains(ps[0].String(),
		"PO required goes to a custom field that is no longer under Settings › Custom fields.") {
		t.Errorf("problems %v", ps)
	}
}

func TestWritingChanges(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	harbor := l.customer(t, "office@harborpine.example")
	var value models.CustomValue
	if err := l.db.Where("record_id = ?", harbor.ID).Order("id").Take(&value).Error; err != nil {
		t.Fatal(err)
	}
	changes := func() []*change {
		return []*change{
			{table: "customers", id: harbor.ID, set: map[string]any{"name": "Harbor & Pine Family Dental",
				"send_to": []string{"office@harborpine.example"}}},
			{table: "custom_values", id: value.ID, gone: true},
		}
	}
	w := l.svc.newWork(&Batch{File: &importfile.File{}}, l.alex)
	w.beside = &beside{changes: changes()}
	err := db.WithTx(context.Background(), l.db, 0, func(tx *gorm.DB) error {
		if err := w.writeChanges(context.Background(), tx); err != nil {
			return err
		}
		return errKept
	})
	if !errors.Is(err, errKept) {
		t.Fatal(err)
	}
	var earlier map[string]any
	if err := json.Unmarshal([]byte(w.beside.changes[0].earlier), &earlier); err != nil ||
		earlier["name"] != "Harbor & Pine Dental" || earlier["updated_at"] == nil || len(earlier) != 3 {
		t.Errorf("earlier %v, %v", earlier, err)
	}
	if err := json.Unmarshal([]byte(w.beside.changes[1].earlier), &earlier); err != nil ||
		earlier["value"] != value.Value || earlier["field_id"] != float64(value.FieldID) {
		t.Errorf("earlier %v, %v", earlier, err)
	}
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"reading the row", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"changing it", testsupport.Fault{Op: testsupport.Update, Table: "customers"}},
		{"deleting one", testsupport.Fault{Op: testsupport.Delete, Table: "custom_values"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w.beside.changes = changes()
			failingWhile(t, l.db, func() {
				if err := w.writeChanges(context.Background(), l.db); !errors.Is(err, testsupport.ErrInjected) {
					t.Errorf("err = %v", err)
				}
			}, c.fault)
		})
	}
}

func TestWritingCustomersFromACSVFileFails(t *testing.T) {
	data := "Email,Name,PO required\noffice@harborpine.example,Harbor & Pine Family Dental,yes\n"
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a change", testsupport.Fault{Op: testsupport.Update, Table: "customers"}},
		{"a value", testsupport.Fault{Op: testsupport.Create, Table: "custom_values"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			w := l.workOutCSV(t, "customers", data, Choices{Existing: ExistingUpdate})
			if w.problems.Count() > 0 {
				t.Fatal(said(w))
			}
			testsupport.Fail(t, l.db, c.fault)
			err := db.WithTx(context.Background(), l.db, 0, func(tx *gorm.DB) error {
				return w.write(context.Background(), tx)
			})
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// A row's record is known by its line, which import_rows keeps whatever
// the row holds: an email longer than any id an import file gives.
func TestACSVRecordIsKnownByItsLine(t *testing.T) {
	l := newLab(t)
	email := strings.Repeat("accounts-payable.", 4) + "dept@juniper-ridge-veterinary.example"
	imp := l.csvImported(t, "customers", "customers.csv", "Name,Email\nJuniper Ridge,"+email+"\n", Choices{})
	if got := l.idOf(t, imp, "customers", "line 2"); got != l.customer(t, email).ID {
		t.Errorf("line 2 is customer %d", got)
	}
}
