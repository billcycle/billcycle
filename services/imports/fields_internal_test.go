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
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// fieldOf is the file's custom field with id.
func fieldOf(t *testing.T, f *importfile.File, id string) *importfile.CustomField {
	t.Helper()
	for i := range f.CustomFields {
		if f.CustomFields[i].ID == id {
			return &f.CustomFields[i]
		}
	}
	t.Fatalf("no custom field %s", id)
	return nil
}

// customerOf is the file's customer with id.
func customerOf(t *testing.T, f *importfile.File, id string) *importfile.Customer {
	t.Helper()
	for i := range f.Customers {
		if f.Customers[i].ID == id {
			return &f.Customers[i]
		}
	}
	t.Fatalf("no customer %s", id)
	return nil
}

// byHand adds the fields ins under Settings › Custom fields, as Alex does
// by hand, and gives back the first.
func (l *lab) byHand(t *testing.T, ins ...customfields.Input) *models.CustomField {
	t.Helper()
	svc := customfields.New(l.db, customfields.Options{Now: func() time.Time { return testNow }},
		testsupport.Logger())
	var first *models.CustomField
	for _, in := range ins {
		f, err := svc.Add(context.Background(), l.alex, in)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = f
		}
	}
	return first
}

// heldBy is what the record of kind on with id holds in the field called
// name, "" for nothing, read through tx.
func heldBy(t *testing.T, tx *gorm.DB, on string, id uint64, name string) string {
	t.Helper()
	held, err := customfields.Holding(context.Background(), tx, on, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range held {
		if h.Name == name {
			return h.Value
		}
	}
	t.Fatalf("no field %s on %s", name, on)
	return ""
}

func TestCheckTheCustomFieldsAndWhatTheRecordsHold(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f *importfile.File)
		says   string
	}{
		{"a list without choices", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-account-manager").Choices = []string{" "}
		}, "custom_fields.jsonl, line 2, cf-account-manager: choices is missing: a one_of field offers its choices."},
		{"choices on a field of another type", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-po-number").Choices = []string{"PO-1"}
		}, "custom_fields.jsonl, line 5, cf-po-number: choices are for one_of and several_of fields alone."},
		{"a customer let change a field on invoices", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-po-number").CustomerEdits = true
		}, "custom_fields.jsonl, line 5, cf-po-number: customer_edits is for a field on customers that the portal " +
			"shows."},
		{"a customer let change a field the portal does not show", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-account-manager").CustomerEdits = true
		}, "custom_fields.jsonl, line 2, cf-account-manager: customer_edits is for a field on customers that the " +
			"portal shows."},
		{"a choice listed twice", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-account-manager").Choices = []string{"Alex Rivera", "alex  rivera", "Sam Ortiz"}
		}, "custom_fields.jsonl, line 2, cf-account-manager: choices: “alex rivera” is listed twice."},
		{"a name that makes no variable", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-site-visits").Name = "№"
		}, "custom_fields.jsonl, line 6, cf-site-visits: name: a field's name needs a letter or a digit, to make " +
			"its variable from."},
		{"two fields called the same", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-site-visits").Name = "po  NUMBER"
		}, "custom_fields.jsonl, line 6, cf-site-visits: its name is that of cf-po-number, on line 5: each field on " +
			"invoices is called as no other is."},
		{"two fields making the same variable", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-site-visits").Name = "PO-number"
		}, "custom_fields.jsonl, line 6, cf-site-visits: its variable, {{invoice.po_number}}, is that of " +
			"cf-po-number, on line 5: each field on invoices makes its own."},
		{"the same name on other records", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-wanted-by").Name = "PO number"
		}, ""},
		{"a field on other records", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-bluebird").Fields = importfile.Fields{"cf-po-number": "PO-1"}
		}, "customers.jsonl, line 5, cus-bluebird: fields.cf-po-number is a field on invoices, and a customer holds " +
			"those on customers."},
		{"text for yes or no", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-copperline").Fields["cf-po-required"] = "yes"
		}, "customers.jsonl, line 2, cus-copperline: fields.cf-po-required should be true or false: PO required is " +
			"a yes_no field."},
		{"yes or no for text", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0003").Fields["cf-po-number"] = true
		}, "invoices.jsonl, line 5, inv-2026-0003: fields.cf-po-number should be text: PO number is a text field."},
		{"text for several of a list", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-juniper-ridge").Fields["cf-services"] = "Website care"
		}, "customers.jsonl, line 3, cus-juniper-ridge: fields.cf-services should be a list of its choices: " +
			"Services is a several_of field."},
		{"a list for one of a list", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-juniper-ridge").Fields["cf-account-manager"] = []string{"Sam Ortiz"}
		}, "customers.jsonl, line 3, cus-juniper-ridge: fields.cf-account-manager should be text: Account manager " +
			"is a one_of field."},
		{"not a number", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0012").Fields["cf-site-visits"] = "two"
		}, "invoices.jsonl, line 14, inv-2026-0012: fields.cf-site-visits: Site visits takes a number, such as 12 " +
			"or 3.5."},
		{"not a day", func(t *testing.T, f *importfile.File) {
			quoteOf(t, f, "q-copperline-it").Fields["cf-wanted-by"] = "12/01/2026"
		}, "quotes.jsonl, line 1, q-copperline-it: fields.cf-wanted-by: Wanted by takes a date, as YYYY-MM-DD."},
		{"not one of the choices", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-harbor-pine").Fields["cf-account-manager"] = "Jo Park"
		}, "customers.jsonl, line 1, cus-harbor-pine: fields.cf-account-manager: Account manager has no choice " +
			"“Jo Park”."},
		{"not among the choices", func(t *testing.T, f *importfile.File) {
			customerOf(t, f, "cus-harbor-pine").Fields["cf-services"] = []string{"Managed IT", "Gardening"}
		}, "customers.jsonl, line 1, cus-harbor-pine: fields.cf-services: Services has no choice “Gardening”."},
		{"too long", func(t *testing.T, f *importfile.File) {
			paymentOf(t, f, "pay-2025-0397").Fields["cf-deposit-slip"] = strings.Repeat("x", 501)
		}, "payments.jsonl, line 2, pay-2025-0397: fields.cf-deposit-slip: Deposit slip is 500 characters at most."},
		{"required while a customer's field says yes", func(t *testing.T, f *importfile.File) {
			po := fieldOf(t, f, "cf-po-number")
			po.Required, po.RequiredWhen = true, "cf-po-required"
		}, ""},
		{"a condition on a field not required", func(t *testing.T, f *importfile.File) {
			fieldOf(t, f, "cf-po-number").RequiredWhen = "cf-po-required"
		}, "custom_fields.jsonl, line 5, cf-po-number: required_when is given, and required is not: it says when a " +
			"required field is required."},
		{"required by a field that is not yes or no", func(t *testing.T, f *importfile.File) {
			po := fieldOf(t, f, "cf-po-number")
			po.Required, po.RequiredWhen = true, "cf-account-manager"
		}, "custom_fields.jsonl, line 5, cf-po-number: required_when is cf-account-manager, and a field is required " +
			"only by a yes_no field on customers other than itself."},
		{"required by a field on invoices", func(t *testing.T, f *importfile.File) {
			po := fieldOf(t, f, "cf-po-number")
			po.Required, po.RequiredWhen = true, "cf-site-visits"
			visits := fieldOf(t, f, "cf-site-visits")
			visits.Kind, visits.Name = models.FieldYesNo, "Visited"
			for i := range f.Invoices {
				if _, ok := f.Invoices[i].Fields["cf-site-visits"]; ok {
					f.Invoices[i].Fields["cf-site-visits"] = true
				}
			}
		}, "custom_fields.jsonl, line 5, cf-po-number: required_when is cf-site-visits, and a field is required " +
			"only by a yes_no field on customers other than itself."},
		{"required by itself", func(t *testing.T, f *importfile.File) {
			po := fieldOf(t, f, "cf-po-required")
			po.Required, po.RequiredWhen = true, "cf-po-required"
		}, "custom_fields.jsonl, line 1, cf-po-required: required_when is cf-po-required, and a field is required " +
			"only by a yes_no field on customers other than itself."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(t, f)
			w := l.workOut(t, fileOf(t, f), Choices{}, nil)
			if got := said(w); got != tc.says {
				t.Errorf("said %q,\nwant %q", got, tc.says)
			}
		})
	}
}

func TestWriteTheCustomFieldsAndWhatTheRecordsHold(t *testing.T) {
	l := newLab(t)
	// Fields set by hand before the import stay first in their lists; a
	// yes-or-no field on invoices holds no on each one sent.
	l.byHand(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region"},
		customfields.Input{On: models.FieldOnInvoice, Kind: models.FieldYesNo, Name: "Signed off", OnPDF: true})
	w := l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, w *work) {
		var fields []models.CustomField
		if err := tx.Order("record_kind, sort_no").Find(&fields).Error; err != nil {
			t.Fatal(err)
		}
		var order []string
		for _, f := range fields {
			order = append(order, f.RecordKind+" "+f.Name)
		}
		if !slices.Equal(order, []string{"customer Region", "customer PO required", "customer Account manager",
			"customer Contract renews", "customer Services", "invoice Signed off", "invoice PO number",
			"invoice Site visits", "payment Deposit slip", "quote Wanted by"}) {
			t.Errorf("fields %v", order)
		}
		services := fields[4]
		if services.VarName != "services" || services.Kind != models.FieldSeveralOf || !services.OnPDF ||
			!services.InPortal || services.InEmails || !slices.Equal(services.Choices,
			[]string{"Managed IT", "Website care", "Backups", "Phones"}) || services.AddedBy != "Alex Rivera" ||
			!services.CreatedAt.Equal(testNow) {
			t.Errorf("Services: %+v", services)
		}
		customer := func(id string) uint64 { return w.ids["customers"][id] }
		for _, tc := range []struct {
			on    string
			id    uint64
			field string
			want  string
		}{
			{models.FieldOnCustomer, customer("cus-copperline"), "PO required", models.FieldYes},
			{models.FieldOnCustomer, customer("cus-kestrel-law"), "PO required", ""},
			{models.FieldOnCustomer, customer("cus-kestrel-law"), "Services", `["Managed IT","Backups","Phones"]`},
			{models.FieldOnCustomer, customer("cus-copperline"), "Contract renews", "2027-01-31"},
			{models.FieldOnCustomer, customer("cus-juniper-ridge"), "Account manager", "Sam Ortiz"},
			{models.FieldOnCustomer, customer("cus-juniper-ridge"), "Region", ""},
			{models.FieldOnInvoice, w.ids["invoices"]["inv-2026-0012"], "Site visits", "2"},
			{models.FieldOnQuote, w.ids["quotes"]["q-copperline-it"], "Wanted by", "2026-12-01"},
			{models.FieldOnPayment, w.ids["payments"]["pay-2025-0397"], "Deposit slip", "DS-1212"},
		} {
			if got := heldBy(t, tx, tc.on, tc.id, tc.field); got != tc.want {
				t.Errorf("%s %d holds %q in %s, want %q", tc.on, tc.id, got, tc.field, tc.want)
			}
		}
		// A sent invoice keeps its fields, and its customer's that a customer
		// is shown, as sending it would have.
		harbor := invoicesOf(t, tx)["INV-2026-0013"]
		services2 := `["Managed IT","Website care"]`
		wantCustomer := []models.SentField{
			{Name: "Services", Kind: models.FieldSeveralOf, Value: services2, OnPDF: true, InPortal: true},
		}
		if harbor.SentAs == nil || !slices.Equal(harbor.SentAs.Fields, []models.SentField{
			{Name: "Signed off", Kind: models.FieldYesNo, Value: models.FieldNo, OnPDF: true},
			{Name: "PO number", Kind: models.FieldText, Value: "HP-2026-12", OnPDF: true, InPortal: true},
			{Name: "Site visits", Kind: models.FieldNumber, Value: "1", InPortal: true},
		}) || !slices.Equal(harbor.SentAs.CustomerFields, wantCustomer) {
			t.Errorf("INV-2026-0013 was sent as %+v", harbor.SentAs)
		}
		refresh := quotesOf(t, tx)["QUO-2026-0007"]
		if refresh.SentAs == nil || !slices.Equal(refresh.SentAs.Fields, []models.SentField{
			{Name: "Wanted by", Kind: models.FieldDate, Value: "2026-12-19", OnPDF: true, InPortal: true},
		}) || !slices.Equal(refresh.SentAs.CustomerFields, wantCustomer) {
			t.Errorf("QUO-2026-0007 was sent as %+v", refresh.SentAs)
		}
		// Every value the import wrote is noted as its own, and no other.
		var values int64
		tx.Model(&models.CustomValue{}).Count(&values)
		if values != 24 || len(w.wrote["custom_values"]) != 24 || len(w.wrote["custom_fields"]) != 8 {
			t.Errorf("%d values, %d noted, %d fields noted", values, len(w.wrote["custom_values"]),
				len(w.wrote["custom_fields"]))
		}
	})
	if said(w) != "" {
		t.Fatal(said(w))
	}
	// Two of the sample's fields name somebody not on Team.
	if x := warning(w, WarnUsers); x == nil || !slices.ContainsFunc(x.Examples, func(e map[string]string) bool {
		return e["username"] == "sortiz"
	}) {
		t.Errorf("users: %+v", x)
	}
}

// A field required only while a customer's yes-or-no field says yes is
// written so, naming the field it is required by, which may come after
// it in the file.
func TestWriteAFieldRequiredByAnother(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	po := fieldOf(t, f, "cf-po-number")
	po.Required, po.RequiredWhen = true, "cf-po-required"
	// The field it is required by comes after it.
	slices.Reverse(f.CustomFields)
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
		var number, required models.CustomField
		if err := tx.Where("name = ?", "PO number").Take(&number).Error; err != nil {
			t.Fatal(err)
		}
		if err := tx.Where("name = ?", "PO required").Take(&required).Error; err != nil {
			t.Fatal(err)
		}
		if !number.Required || number.RequiredWhenID == nil || *number.RequiredWhenID != required.ID ||
			required.RequiredWhenID != nil {
			t.Errorf("PO number is %+v, PO required %+v", number, required)
		}
	})
	if said(w) != "" {
		t.Fatal(said(w))
	}
}

func TestTheImportClashesWithFieldsSetByHand(t *testing.T) {
	l := newLab(t)
	l.byHand(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "account  MANAGER"},
		customfields.Input{On: models.FieldOnInvoice, Kind: models.FieldText, Name: "PO-number"},
		// Called as one of the file's on other records, it is no clash.
		customfields.Input{On: models.FieldOnInvoice, Kind: models.FieldDate, Name: "Wanted by"})
	// The write finds them, and writes nothing more.
	w, err := l.tryWorkOut(Sample(), Choices{}, nil)
	if !errors.Is(err, errRolledBack) {
		t.Fatalf("err = %v", err)
	}
	want := "custom_fields.jsonl, line 2, cf-account-manager: Settings › Custom fields has a field on customers " +
		"called account MANAGER already: a field the file brings is called as none there is.\n" +
		"custom_fields.jsonl, line 5, cf-po-number: its variable, {{invoice.po_number}}, is that of PO-number, a " +
		"field on invoices under Settings › Custom fields: a field the file brings makes a variable of its own."
	if got := said(w); got != want {
		t.Errorf("said %q,\nwant %q", got, want)
	}
	// The page's dry run says so, and so does the command's import.
	imp := l.counted(t, Sample())
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	if got := resultOf(t, l.want(t, imp.ID, models.ImportProblems)); got.Problems.Count() != 2 {
		t.Errorf("the dry run came to %+v", got)
	}
	run, err := l.direct(t, false, nil)
	if err != nil || run.Import != 0 || run.Result.Problems.Count() != 2 {
		t.Errorf("the import came to %+v, %v", run, err)
	}
	for table, n := range map[string]int64{"custom_fields": 3, "custom_values": 0, "customers": 0} {
		if got := l.rows(t, table); got != n {
			t.Errorf("%d rows in %s, want %d", got, table, n)
		}
	}
}

func TestLeavingTheCustomFieldsOut(t *testing.T) {
	l := newLab(t)
	w := l.workOut(t, Sample(), Choices{Leave: []string{"custom_fields"}}, func(tx *gorm.DB, w *work) {
		var values int64
		tx.Model(&models.CustomValue{}).Count(&values)
		if values != 0 || len(w.fields) != 0 {
			t.Errorf("%d values, %d fields", values, len(w.fields))
		}
	})
	if said(w) != "" || unlinked(w, "custom_values") != 15 {
		t.Errorf("said %q, %d records come without their values", said(w), unlinked(w, "custom_values"))
	}
}

func TestWritingCustomFieldsFails(t *testing.T) {
	// only is the sample with only the records of kind holding anything in
	// custom fields, so that theirs is the first value written, and, when
	// required, with its PO number required while PO required says yes.
	only := func(t *testing.T, kind string, required bool) []byte {
		f := sample(t)
		if required {
			po := fieldOf(t, f, "cf-po-number")
			po.Required, po.RequiredWhen = true, "cf-po-required"
		}
		for i := range f.Customers {
			if kind != "customers" {
				f.Customers[i].Fields = nil
			}
		}
		for i := range f.Quotes {
			if kind != "quotes" {
				f.Quotes[i].Fields = nil
			}
		}
		for i := range f.Invoices {
			if kind != "invoices" {
				f.Invoices[i].Fields = nil
			}
		}
		for i := range f.Payments {
			if kind != "payments" {
				f.Payments[i].Fields = nil
			}
		}
		return fileOf(t, f)
	}
	for _, tc := range []struct {
		name     string
		kind     string
		required bool
		leave    []string
		fault    testsupport.Fault
		says     string
	}{
		{"reading the fields set by hand", "customers", false, nil, testsupport.Fault{Op: testsupport.Query,
			Table: "custom_fields"}, ""},
		{"a field", "customers", false, nil, testsupport.Fault{Op: testsupport.Create, Table: "custom_fields"},
			"write custom field cf-"},
		// The field another requires it by is named once both are written.
		{"when a field is required", "customers", true, nil, testsupport.Fault{Op: testsupport.Update,
			Table: "custom_fields"}, "write when custom field cf-po-number is required: "},
		{"what the customers hold", "customers", false, nil, testsupport.Fault{Op: testsupport.Create,
			Table: "custom_values"}, ""},
		{"what a quote holds", "quotes", false, nil, testsupport.Fault{Op: testsupport.Create,
			Table: "custom_values"}, ""},
		{"what an invoice holds", "invoices", false, nil, testsupport.Fault{Op: testsupport.Create,
			Table: "custom_values"}, ""},
		{"what the payments hold", "payments", false, nil, testsupport.Fault{Op: testsupport.Create,
			Table: "custom_values"}, ""},
		// With no document sent, nothing reads what the records hold before
		// it is read back.
		{"reading what they hold back", "customers", false, leaveDocuments.Leave, testsupport.Fault{
			Op: testsupport.Query, Table: "custom_values"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			data := only(t, tc.kind, tc.required)
			testsupport.Fail(t, l.db, tc.fault)
			_, err := l.tryWorkOut(data, Choices{Leave: tc.leave}, nil)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("err = %v, want the injected failure, saying %q", err, tc.says)
			}
		})
	}
}

// writing stands for the email templates staff wrote, which write the
// variables it holds, or fail to be read with err.
type writing struct {
	writes map[string]bool
	err    error
}

func (x writing) Writing(_ context.Context, _ *gorm.DB, variable string) (kind, lang string, err error) {
	if x.writes[variable] {
		return "invoice", "en", nil
	}
	return "", "", x.err
}

func TestUndoAndTheCustomFields(t *testing.T) {
	t.Run("fields set by hand stay", func(t *testing.T) {
		l := newLab(t)
		region := l.byHand(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region"})
		imp := l.imported(t)
		if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
			t.Fatal(err)
		}
		l.drain(context.Background())
		l.want(t, imp.ID, models.ImportUndone)
		var left []models.CustomField
		if err := l.db.Find(&left).Error; err != nil {
			t.Fatal(err)
		}
		if len(left) != 1 || left[0].ID != region.ID || l.rows(t, "custom_values") != 0 {
			t.Errorf("left %+v, %d values", left, l.rows(t, "custom_values"))
		}
	})
	t.Run("a field set by hand made required by one the import brought", func(t *testing.T) {
		l := newLab(t)
		po := l.byHand(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "PO contact"})
		imp := l.imported(t)
		required := l.idOf(t, imp, "custom_fields", "cf-po-required")
		l.change(t, "custom_fields", po.ID, "required_when_id", required)
		if reason, err := l.svc.Refusal(context.Background(), &imp); err != nil ||
			reason != "a custom field has been made required by one the import brought" {
			t.Errorf("Refusal = %q, %v", reason, err)
		}
	})
	for _, tc := range []struct {
		name      string
		templates writing
		says      string
		err       error
	}{
		{"an email template writing a field it brought",
			writing{writes: map[string]bool{"invoice.po_number": true}}, string(templated), nil},
		{"an email template writing a field of its own", writing{writes: map[string]bool{"invoice.total": true}}, "",
			nil},
		{"the templates not read", writing{err: testsupport.ErrInjected}, "", testsupport.ErrInjected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.imported(t)
			l.svc.uses.Templates = tc.templates
			reason, err := l.svc.Refusal(context.Background(), &imp)
			if string(reason) != tc.says || !errors.Is(err, tc.err) {
				t.Errorf("Refusal = %q, %v", reason, err)
			}
		})
	}
	t.Run("the fields not read", func(t *testing.T) {
		l := newLab(t)
		imp := l.imported(t)
		l.svc.uses.Templates = writing{}
		// After the look for fields added since and for one made to depend on
		// those it brought.
		testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 2})
		if _, err := l.svc.Refusal(context.Background(), &imp); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err = %v", err)
		}
	})
}
