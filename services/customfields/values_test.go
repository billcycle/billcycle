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

package customfields_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
)

// fieldsOf adds a field of each type on customers, as a world of its own.
func fieldsOf(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	for _, in := range []customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Cost centre"},
		{On: models.FieldOnCustomer, Kind: models.FieldNumber, Name: "Seats"},
		contractRenews(),
		poRequired(),
		accountManager(),
		{
			On: models.FieldOnCustomer, Kind: models.FieldSeveralOf, Name: "Preferred contact",
			Choices: []string{"Email", "Phone", "Text message"},
		},
	} {
		w.add(t, in)
	}
	return w
}

// Each type keeps what it takes in its own form: text tidied, a number and a
// date as typed, yes as yes, a choice as listed whatever its case, and
// several choices as a JSON list in the list's order. Set says which fields
// changed, by name, in their order.
func TestSettingValues(t *testing.T) {
	w := fieldsOf(t)
	names, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"cost_centre":       typed(t, "  North   east "),
		"seats":             typed(t, "-12.50"),
		"contract_renews":   typed(t, "2027-04-11"),
		"po_required":       typed(t, "YES"),
		"account_manager":   typed(t, "priya NAIR"),
		"preferred_contact": typed(t, []string{"Text message", " email ", "Email", " "}),
		"no_such_field":     typed(t, "passed over"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Cost centre", "Seats", "Contract renews", "PO required", "Account manager", "Preferred contact"}; !slices.Equal(names, want) {
		t.Errorf("changed %q, want %q", names, want)
	}
	want := []string{
		"cost_centre:41=North east", "seats:41=-12.50", "contract_renews:41=2027-04-11", "po_required:41=yes",
		"account_manager:41=Priya Nair", `preferred_contact:41=["Email","Text message"]`,
	}
	if got := w.values(t); !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}

	// What the form shows of it: strings, and a list for several.
	held, err := customfields.Holding(t.Context(), w.db, models.FieldOnCustomer, 41)
	if err != nil {
		t.Fatal(err)
	}
	form := customfields.Form(held)
	if !reflect.DeepEqual(form, map[string]any{
		"cost_centre": "North east", "seats": "-12.50", "contract_renews": "2027-04-11", "po_required": "yes",
		"account_manager": "Priya Nair", "preferred_contact": []string{"Email", "Text message"},
	}) {
		t.Errorf("form = %#v", form)
	}

	// The same again changes nothing; emptying each takes its row away; a
	// field not named keeps its value; and "no" over yes is the row gone.
	w.clock = now.Add(time.Hour)
	if names, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"cost_centre": typed(t, "North east"), "preferred_contact": typed(t, []string{"Email", "Text message"}),
	}); err != nil || len(names) != 0 {
		t.Errorf("the same again changed %q, %v", names, err)
	}
	names, err = w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"cost_centre": typed(t, ""), "seats": typed(t, nil), "preferred_contact": typed(t, []string{}),
		"po_required": typed(t, "no"), "account_manager": typed(t, "Sam Ortiz"),
	})
	if err != nil || !slices.Equal(names, []string{"Cost centre", "Seats", "PO required", "Account manager", "Preferred contact"}) {
		t.Errorf("emptied %q, %v", names, err)
	}
	if got := w.values(t); !slices.Equal(got, []string{"contract_renews:41=2027-04-11", "account_manager:41=Sam Ortiz"}) {
		t.Errorf("kept %q", got)
	}
	if held, err = customfields.Holding(t.Context(), w.db, models.FieldOnCustomer, 41); err != nil {
		t.Fatal(err)
	}
	if form := customfields.Form(held); !reflect.DeepEqual(form, map[string]any{
		"contract_renews": "2027-04-11", "account_manager": "Sam Ortiz",
	}) {
		t.Errorf("the form after = %#v", form)
	}
	var row models.CustomValue
	if err := w.db.Where("field_id = ?", w.fieldID(t, "account_manager")).Take(&row).Error; err != nil ||
		!row.UpdatedAt.Equal(w.clock) {
		t.Errorf("the changed row = %+v, %v", row, err)
	}
	// No over nothing is no change.
	if names, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{"po_required": typed(t, "No")}); err != nil || len(names) != 0 {
		t.Errorf("no over nothing changed %q, %v", names, err)
	}
	if names, err := w.set(t, models.FieldOnCustomer, 41, nil); err != nil || names != nil {
		t.Errorf("nothing entered = %q, %v", names, err)
	}
	// A record of a kind with no fields holds nothing, whatever is sent.
	if names, err := w.set(t, models.FieldOnInvoice, 41, customfields.Entered{"po_number": typed(t, "PO-1")}); err != nil ||
		names != nil {
		t.Errorf("an invoice = %q, %v", names, err)
	}
}

// A value a field does not take is refused under the field, naming it, and
// nothing is kept, those before it included.
func TestSettingValuesRefused(t *testing.T) {
	w := fieldsOf(t)
	tests := []struct {
		name, field string
		value       any
		says        string
	}{
		{"a number as text", "cost_centre", 12, "Cost centre takes text"},
		{"a long text", "cost_centre", strings.Repeat("é", 501), "Cost centre is 500 characters at most."},
		{"not a number", "seats", "1,200", "Seats takes a number, such as 12 or 3.5."},
		{"an exponent", "seats", "1e3", "Seats takes a number"},
		{"no such day", "contract_renews", "2027-02-30", "Contract renews takes a date, as YYYY-MM-DD."},
		{"a date in words", "contract_renews", "Apr 11, 2027", "takes a date"},
		{"neither yes nor no", "po_required", "maybe", "PO required is yes or no."},
		{"no such choice", "account_manager", "Lee Chen", "Account manager has no choice “Lee Chen”."},
		{"a choice not listed", "preferred_contact", []string{"Email", "Fax"}, "Preferred contact has no choice “Fax”."},
		{"one where a list goes", "preferred_contact", "Email", "Preferred contact takes a list of its choices."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entered := customfields.Entered{"cost_centre": typed(t, "North east"), tt.field: typed(t, tt.value)}
			if tt.field == "cost_centre" {
				delete(entered, "seats")
			}
			_, err := w.set(t, models.FieldOnCustomer, 41, entered)
			e, field := refusal(t, err)
			if e.Status != 422 || field != "fields."+tt.field || !strings.Contains(e.Message, tt.says) {
				t.Errorf("refused %d %q under %q, want %q under fields.%s", e.Status, e.Message, field, tt.says, tt.field)
			}
			if got := w.values(t); len(got) != 0 {
				t.Errorf("kept %q", got)
			}
		})
	}
}

// Value keeps what a form sends of a field as Set keeps it, and refuses
// what Set refuses, under the field's variable.
func TestValue(t *testing.T) {
	services := &models.CustomField{
		Name: "Services", VarName: "services", Kind: models.FieldSeveralOf,
		Choices: []string{"Managed IT", "Website care", "Backups"},
	}
	visits := &models.CustomField{Name: "Site visits", VarName: "site_visits", Kind: models.FieldNumber}
	for _, tt := range []struct {
		name  string
		f     *models.CustomField
		typed any
		want  string
	}{
		{"several, in the list's order", services, []string{"backups", "Managed IT"}, `["Managed IT","Backups"]`},
		{"none of several", services, []string{" "}, ""},
		{"a number", visits, " 3.5 ", "3.5"},
		{"no number", visits, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := customfields.Value(tt.f, typed(t, tt.typed)); err != nil || got != tt.want {
				t.Errorf("Value = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
	_, err := customfields.Value(visits, typed(t, "two"))
	if e, field := refusal(t, err); field != "fields.site_visits" || e.Message != "Site visits takes a number, such as 12 or 3.5." {
		t.Errorf("refused %q under %q", e.Message, field)
	}
}

// A choice taken off the list stays on the record that holds it, and the
// form can send it back; it cannot be given to another record.
func TestAChoiceTakenOffTheList(t *testing.T) {
	w := fieldsOf(t)
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"account_manager": typed(t, "Alex Rivera"), "preferred_contact": typed(t, []string{"Phone", "Email"}),
	}); err != nil {
		t.Fatal(err)
	}
	listed, err := w.svc.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listed {
		if !l.Listed() {
			continue
		}
		in := customfields.Input{Name: l.Name, Choices: slices.DeleteFunc(slices.Clone(l.Choices), func(c string) bool {
			return c == "Alex Rivera" || c == "Phone"
		})}
		if _, err := w.svc.Change(t.Context(), sam, l.ID, in); err != nil {
			t.Fatal(err)
		}
	}
	names, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"account_manager": typed(t, "alex rivera"), "preferred_contact": typed(t, []string{"Text message", "Phone", "Email"}),
	})
	if err != nil || !slices.Equal(names, []string{"Preferred contact"}) {
		t.Fatalf("sent back %q, %v", names, err)
	}
	if got := w.values(t); !slices.Equal(got, []string{
		"account_manager:41=Alex Rivera", `preferred_contact:41=["Email","Text message","Phone"]`,
	}) {
		t.Errorf("kept %q", got)
	}
	_, err = w.set(t, models.FieldOnCustomer, 42, customfields.Entered{"account_manager": typed(t, "Alex Rivera")})
	if _, field := refusal(t, err); field != "fields.account_manager" {
		t.Errorf("given to another: %v", err)
	}
}

// A customer in the portal changes only their fields that the portal shows
// and lets them change; the rest are passed over.
func TestSettingValuesAsTheCustomer(t *testing.T) {
	w := newWorld(t)
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Cost centre", InPortal: true, CustomerEdits: true})
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region", InPortal: true})
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Rating"})
	var names []string
	err := w.db.Transaction(func(tx *gorm.DB) error {
		var err error
		names, err = customfields.SetByCustomer(t.Context(), tx, 41, customfields.Entered{
			"cost_centre": typed(t, "North"), "region": typed(t, "East"), "rating": typed(t, "A"),
		}, now)
		return err
	})
	if err != nil || !slices.Equal(names, []string{"Cost centre"}) ||
		!slices.Equal(w.values(t), []string{"cost_centre:41=North"}) {
		t.Errorf("changed %q, kept %q, %v", names, w.values(t), err)
	}
}

// A field required always must hold something; one required while the
// customer's yes-or-no field is yes, only while it is, and the refusal says
// why, under the field. A yes-or-no field is always answered.
func TestMissing(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.add(t, customfields.Input{On: models.FieldOnInvoice, Kind: models.FieldYesNo, Name: "Signed", Required: true})
	copperline := models.Customer{ID: 41, Name: "Copperline Logistics"}
	missing := func(on string, id uint64) error {
		return customfields.Missing(t.Context(), w.db, on, id, copperline)
	}
	if err := missing(models.FieldOnInvoice, 7); err != nil {
		t.Errorf("PO required never set: %v", err)
	}
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{"po_required": typed(t, "yes")}); err != nil {
		t.Fatal(err)
	}
	err := missing(models.FieldOnInvoice, 7)
	if e, field := refusal(t, err); e.Message != "PO number is required: Copperline Logistics's PO required is yes." ||
		field != "fields.po_number" {
		t.Errorf("PO required is yes: %v", err)
	}
	if _, err := w.set(t, models.FieldOnInvoice, 7, customfields.Entered{"po_number": typed(t, "PO-4471")}); err != nil {
		t.Fatal(err)
	}
	if err := missing(models.FieldOnInvoice, 7); err != nil {
		t.Errorf("with a PO number: %v", err)
	}

	// A customer's field required always, and another required by their own
	// yes-or-no field.
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Buyer", Required: true, RequiredWhen: "po_required"})
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Batch", Required: true})
	err = missing(models.FieldOnCustomer, 41)
	if e, field := refusal(t, err); e.Message != "Buyer is required: Copperline Logistics's PO required is yes." ||
		field != "fields.buyer" {
		t.Errorf("a customer's own: %v", err)
	}
	err = missing(models.FieldOnPayment, 9)
	if e, field := refusal(t, err); e.Message != "Batch is required." || field != "fields.batch" {
		t.Errorf("always: %v", err)
	}
	if err := missing(models.FieldOnQuote, 3); err != nil {
		t.Errorf("nothing required of quotes: %v", err)
	}
}

// theirsToo adds fields on customers the portal shows: a buyer the customer
// can change, required while PO required, which is kept from them, is yes; a
// cost centre they can change, required always; a rating for staff, required
// always; a yes-or-no Wants paper they can change, with a paper address
// required while it is yes; and a sales region they are shown and cannot
// change.
func (w *world) theirsToo(t *testing.T) {
	t.Helper()
	for _, in := range []customfields.Input{
		{
			On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Buyer", InPortal: true, CustomerEdits: true,
			Required: true, RequiredWhen: "po_required",
		},
		{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Cost centre", InPortal: true, CustomerEdits: true, Required: true},
		{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Rating", Required: true},
		{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "Wants paper", InPortal: true, CustomerEdits: true},
		{
			On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Paper address", InPortal: true,
			CustomerEdits: true, Required: true, RequiredWhen: "wants_paper",
		},
		{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Sales region", InPortal: true},
	} {
		w.add(t, in)
	}
}

// A customer saving their fields in the portal is asked only for those they
// can change there, a field for staff left to staff; why one is required is
// said only by a field the portal shows them.
func TestMissingByCustomer(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.theirsToo(t)
	copperline := models.Customer{ID: 41, Name: "Copperline Logistics"}
	steps := []struct {
		name       string
		set        map[string]any
		says, what string
	}{
		{"nothing held", nil, "Cost centre is required.", "fields.cost_centre"},
		{"a cost centre", map[string]any{"cost_centre": "North"}, "", ""},
		{"PO required, kept from them", map[string]any{"po_required": "yes"}, "Buyer is required.", "fields.buyer"},
		{"a buyer", map[string]any{"buyer": "Ines Duarte"}, "", ""},
		{"Wants paper, theirs", map[string]any{"wants_paper": "yes"},
			"Paper address is required: Copperline Logistics's Wants paper is yes.", "fields.paper_address"},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			entered := customfields.Entered{}
			for v, value := range s.set {
				entered[v] = typed(t, value)
			}
			if _, err := w.set(t, models.FieldOnCustomer, 41, entered); err != nil {
				t.Fatal(err)
			}
			err := customfields.MissingByCustomer(t.Context(), w.db, copperline)
			if s.says == "" {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				return
			}
			if e, field := refusal(t, err); e.Message != s.says || field != s.what {
				t.Errorf("got %q under %s, want %q under %s", e.Message, field, s.says, s.what)
			}
		})
	}
	// Staff are asked for the rating, which the customer never is.
	if err := customfields.Missing(t.Context(), w.db, models.FieldOnCustomer, 41, copperline); err == nil {
		t.Error("staff were not asked for the rating")
	}
}

// The portal shows a customer the fields In the portal, with what they hold,
// in the list's order: one required while a field kept from them is yes is
// required as that field holds now, and one required while a field of theirs
// the portal shows is yes names it.
func TestPortal(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.theirsToo(t)
	copperline := models.Customer{ID: 41, Name: "Copperline Logistics"}
	shown := func(t *testing.T) string {
		t.Helper()
		got, err := customfields.Portal(t.Context(), w.db, copperline)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range got {
			out = append(out, fmt.Sprintf("%s=%s %v %v %q", f.Name, f.Value, f.CustomerEdits, f.Required, f.RequiredWhen))
		}
		return strings.Join(out, "; ")
	}
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"po_required": typed(t, "yes"), "buyer": typed(t, "Ines Duarte"), "rating": typed(t, "A"),
	}); err != nil {
		t.Fatal(err)
	}
	want := `Buyer=Ines Duarte true true ""; Cost centre= true true ""; Wants paper= true false ""; ` +
		`Paper address= true true "wants_paper"; Sales region= false false ""`
	if got := shown(t); got != want {
		t.Errorf("shown\n%s\nwant\n%s", got, want)
	}
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{"po_required": typed(t, "no")}); err != nil {
		t.Fatal(err)
	}
	if got := shown(t); !strings.HasPrefix(got, `Buyer=Ines Duarte true false ""; `) {
		t.Errorf("with PO required no, shown %s", got)
	}
}

// A form that asks only for what is required asks for each field required
// always, and each required by the customer's yes-or-no field while it is
// yes: never a yes-or-no field, nor one that is not required.
func TestAsked(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldYesNo, Name: "Signed", Required: true})
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Batch", Required: true})
	w.add(t, customfields.Input{
		On: models.FieldOnPayment, Kind: models.FieldText, Name: "Buyer", Required: true, RequiredWhen: "po_required",
	})
	copperline := models.Customer{ID: 41, Name: "Copperline Logistics"}
	asked := func(on string) []string {
		t.Helper()
		fields, err := customfields.Asked(t.Context(), w.db, on, copperline)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, f := range fields {
			names = append(names, f.Name)
		}
		return names
	}
	if got := asked(models.FieldOnPayment); !slices.Equal(got, []string{"Batch"}) {
		t.Errorf("PO required never set: asked %q", got)
	}
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{"po_required": typed(t, "yes")}); err != nil {
		t.Fatal(err)
	}
	if got := asked(models.FieldOnPayment); !slices.Equal(got, []string{"Batch", "Buyer"}) {
		t.Errorf("PO required is yes: asked %q", got)
	}
	if got := asked(models.FieldOnQuote); !slices.Equal(got, []string{}) {
		t.Errorf("nothing required of quotes: asked %q", got)
	}
}

// A document sent keeps its own fields that hold something, staff's alone
// among them, and its customer's that a customer is shown; a yes-or-no field
// is always answered, no until it is yes.
func TestFrozen(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Buyer", OnPDF: true})
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Portal note", InPortal: true})
	w.add(t, customfields.Input{On: models.FieldOnInvoice, Kind: models.FieldYesNo, Name: "Signed"})
	w.add(t, customfields.Input{On: models.FieldOnInvoice, Kind: models.FieldText, Name: "Cost centre"})
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
		"buyer": typed(t, "Ines Duarte"), "account_manager": typed(t, "Priya Nair"), "po_required": typed(t, "yes"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.set(t, models.FieldOnInvoice, 7, customfields.Entered{"po_number": typed(t, "PO-4471")}); err != nil {
		t.Fatal(err)
	}
	own, theirs, err := customfields.Frozen(t.Context(), w.db, models.FieldOnInvoice, 7, models.Customer{ID: 41})
	if err != nil {
		t.Fatal(err)
	}
	wantOwn := []models.SentField{
		{Name: "PO number", Kind: models.FieldText, Value: "PO-4471", OnPDF: true, InPortal: true},
		{Name: "Signed", Kind: models.FieldYesNo, Value: "no"},
	}
	wantTheirs := []models.SentField{{Name: "Buyer", Kind: models.FieldText, Value: "Ines Duarte", OnPDF: true}}
	if !reflect.DeepEqual(own, wantOwn) || !reflect.DeepEqual(theirs, wantTheirs) {
		t.Errorf("frozen %+v and %+v", own, theirs)
	}
	b, err := json.Marshal(models.SentAs{Fields: own[:1]})
	if err != nil || !strings.Contains(string(b), `"fields":[{"name":"PO number","kind":"text","value":"PO-4471","on_pdf":true,"in_portal":true}]`) ||
		strings.Contains(string(b), "customer_fields") {
		t.Errorf("as kept: %s, %v", b, err)
	}
}

// A record's own fields, as a document of it keeps them, are each that holds
// something, staff's alone among them, in the list's order, a yes-or-no field
// always answered; another record's are not among them, and a record that
// holds nothing has only its yes-or-no answers.
func TestOwn(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldYesNo, Name: "Banked", OnPDF: true})
	w.add(t, customfields.Input{
		On: models.FieldOnPayment, Kind: models.FieldSeveralOf, Name: "Checked by", Choices: []string{"Ana", "Ben"},
		InPortal: true,
	})
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Note"})
	if _, err := w.set(t, models.FieldOnPayment, 9, customfields.Entered{
		"deposit_slip": typed(t, "DS-0193"), "checked_by": typed(t, []string{"Ben", "Ana"}),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.set(t, models.FieldOnPayment, 10, customfields.Entered{"note": typed(t, "Paid at the desk")}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		id   uint64
		want []models.SentField
	}{
		{"holding some", 9, []models.SentField{
			{Name: "Deposit slip", Kind: models.FieldText, Value: "DS-0193"},
			{Name: "Banked", Kind: models.FieldYesNo, Value: "no", OnPDF: true},
			{Name: "Checked by", Kind: models.FieldSeveralOf, Value: `["Ana","Ben"]`, InPortal: true},
		}},
		{"holding nothing", 11, []models.SentField{{Name: "Banked", Kind: models.FieldYesNo, Value: "no", OnPDF: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := customfields.Own(t.Context(), w.db, models.FieldOnPayment, tt.id)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Own = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

// A record that goes takes what it holds with it, and nothing of another
// record's or another kind's.
func TestForget(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	for on, entered := range map[string]customfields.Entered{
		models.FieldOnInvoice:  {"po_number": typed(t, "PO-1")},
		models.FieldOnQuote:    {"wanted_by": typed(t, "2027-01-15")},
		models.FieldOnCustomer: {"account_manager": typed(t, "Sam Ortiz")},
	} {
		for _, id := range []uint64{7, 8} {
			if _, err := w.set(t, on, id, entered); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := customfields.Forget(t.Context(), w.db, models.FieldOnInvoice, 7); err != nil {
		t.Fatal(err)
	}
	if got := w.values(t); !slices.Equal(got, []string{
		"account_manager:7=Sam Ortiz", "account_manager:8=Sam Ortiz", "po_number:8=PO-1", "wanted_by:7=2027-01-15",
		"wanted_by:8=2027-01-15",
	}) {
		t.Errorf("left %q", got)
	}
}

// An email about records can say each of their fields with In emails
// ticked that holds something: the customer's first, then the document's,
// each record's in their order, and as the record keeps it, several choices
// in the list's order. Nothing of a record the email is not about, of a
// field not ticked, or of one holding nothing; nothing at all for an email
// about no record.
func TestInEmails(t *testing.T) {
	w := newWorld(t)
	w.drawn(t)
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldSeveralOf, Name: "Services",
		Choices: []string{"IT", "Web"}, InEmails: true})
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region", InEmails: true})
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Batch", InEmails: true})
	for _, s := range []struct {
		on      string
		id      uint64
		entered customfields.Entered
	}{
		{models.FieldOnCustomer, 41, customfields.Entered{
			"po_required": typed(t, "yes"), "region": typed(t, "North"), "services": typed(t, []string{"Web", "IT"}),
		}},
		{models.FieldOnCustomer, 42, customfields.Entered{"region": typed(t, "South")}},
		{models.FieldOnInvoice, 7, customfields.Entered{"po_number": typed(t, "PO-4471")}},
		{models.FieldOnInvoice, 8, customfields.Entered{"po_number": typed(t, "PO-9")}},
	} {
		if _, err := w.set(t, s.on, s.id, s.entered); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		ids  map[string]uint64
		want string
	}{
		{"a customer and an invoice", map[string]uint64{models.FieldOnInvoice: 7, models.FieldOnCustomer: 41},
			`customer.services=["IT","Web"]; customer.region=North; invoice.po_number=PO-4471`},
		{"another customer", map[string]uint64{models.FieldOnCustomer: 42}, "customer.region=South"},
		{"a payment holding nothing", map[string]uint64{models.FieldOnPayment: 3}, ""},
		{"a quote, with no field in emails", map[string]uint64{models.FieldOnQuote: 5}, ""},
		{"nothing", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := customfields.InEmails(t.Context(), w.db, tt.ids)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, h := range got {
				said = append(said, h.RecordKind+"."+h.VarName+"="+h.Value)
			}
			if s := strings.Join(said, "; "); s != tt.want {
				t.Errorf("InEmails = %s, want %s", s, tt.want)
			}
		})
	}
}

// The fields an email template can write are those with In emails ticked,
// the records in Records' order and each one's fields in theirs, whatever
// order they were added in.
func TestForEmails(t *testing.T) {
	w := newWorld(t)
	if got, err := customfields.ForEmails(t.Context(), w.db); err != nil || len(got) != 0 {
		t.Fatalf("ForEmails = %v, %v; want none before any is added", got, err)
	}
	w.add(t, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Batch", InEmails: true})
	w.drawn(t)
	w.add(t, customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region", InEmails: true})
	w.add(t, customfields.Input{On: models.FieldOnQuote, Kind: models.FieldText, Name: "Site", InEmails: true})
	got, err := customfields.ForEmails(t.Context(), w.db)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, f := range got {
		said = append(said, f.RecordKind+"."+f.VarName)
	}
	if s, want := strings.Join(said, " "), "customer.region invoice.po_number quote.site payment.batch"; s != want {
		t.Errorf("ForEmails = %s, want %s", s, want)
	}
}
