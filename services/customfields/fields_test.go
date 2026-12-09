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
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/testsupport"
)

// A field's variable is its name lower-cased, each run of anything but a
// letter or a digit one underscore, as the window shows it while it is
// typed, with none at either end and no longer than the column.
func TestVarName(t *testing.T) {
	tests := []struct{ name, want string }{
		{"PO required", "po_required"},
		{"Preferred contact", "preferred_contact"},
		{"PO number", "po_number"},
		{"Wanted by", "wanted_by"},
		{"Deposit slip", "deposit_slip"},
		{"  Cost -- centre (UK)! ", "cost_centre_uk"},
		{"2nd contact", "2nd_contact"},
		{"Größe", "gr_e"},
		{"???", ""},
		{strings.Repeat("ab ", 30), strings.TrimRight(strings.Repeat("ab_", 22), "_")[:64]},
		{strings.Repeat("a", 63) + " b", strings.Repeat("a", 63)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := customfields.VarName(tt.name); got != tt.want {
				t.Errorf("VarName(%q) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

// A field is added as the window sent it, tidied, at the end of its
// record's, with its variable, who added it, and an entry on the trail.
func TestAddingAField(t *testing.T) {
	w := newWorld(t)
	w.add(t, poRequired())
	in := accountManager()
	in.Name, in.Choices = "  Account   manager ", []string{" Alex Rivera ", "", "Sam  Ortiz", "Priya Nair"}
	in.InEmails, in.CustomerEdits, in.Required = true, true, true
	f := w.add(t, in)

	got := w.stored(t, f.ID)
	if got.RecordKind != models.FieldOnCustomer || got.Name != "Account manager" || got.NameKey != "account manager" ||
		got.VarName != "account_manager" || got.Kind != models.FieldOneOf ||
		!slices.Equal(got.Choices, []string{"Alex Rivera", "Sam Ortiz", "Priya Nair"}) || got.OnPDF || got.InPortal ||
		!got.InEmails || got.CustomerEdits || !got.Required || got.RequiredWhenID != nil || got.SortNo != 2 ||
		got.AddedByID != 7 || got.AddedBy != "Sam Ortiz" || !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
		t.Fatalf("stored = %+v", got)
	}
	entries := w.entries(t)
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	e := entries[1]
	if e.Action != customfields.ActionAdded || e.ActorName != "Sam Ortiz" || e.SubjectKind != "" ||
		e.Details != `{"kind":"one_of","name":"Account manager","on":"customer","var":"account_manager"}` {
		t.Errorf("entry = %+v", e)
	}
}

// Each record numbers its own fields from 1; a type without choices keeps
// none whatever is typed; a field that nobody on the team added says so;
// the customer can change only a customer's field the portal shows; and a
// field on projects shows nowhere beyond admin, as a project has no PDF,
// portal page or email.
func TestAddingAFieldOfEachKind(t *testing.T) {
	w := newWorld(t)
	text := w.add(t, customfields.Input{
		On: models.FieldOnInvoice, Kind: models.FieldText, Name: "PO number", Choices: []string{"Email"},
		InPortal: true, CustomerEdits: true,
	})
	if got := w.stored(t, text.ID); got.SortNo != 1 || len(got.Choices) != 0 || got.CustomerEdits {
		t.Errorf("text = %+v", got)
	}
	hidden := customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region code", CustomerEdits: true}
	if got := w.add(t, hidden); got.CustomerEdits || got.SortNo != 1 {
		t.Errorf("not in the portal = %+v", got)
	}
	shown := customfields.Input{
		On: models.FieldOnCustomer, Kind: models.FieldSeveralOf, Name: "Preferred contact", InPortal: true,
		CustomerEdits: true, Choices: []string{"Email", "Phone", "Text message"},
	}
	if got := w.add(t, shown); !got.CustomerEdits || got.SortNo != 2 || len(got.Choices) != 3 {
		t.Errorf("in the portal = %+v", got)
	}
	f, err := w.svc.Add(t.Context(), audit.System, customfields.Input{On: models.FieldOnPayment, Kind: models.FieldNumber, Name: "Batch"})
	if err != nil || f.AddedByID != 0 || f.AddedBy != "BillCycle" {
		t.Errorf("added by the system = %+v, %v", f, err)
	}
	project := w.add(t, customfields.Input{
		On: models.FieldOnProject, Kind: models.FieldText, Name: "Cost centre", OnPDF: true, InPortal: true,
		InEmails: true, CustomerEdits: true, Required: true,
	})
	if got := w.stored(t, project.ID); got.RecordKind != models.FieldOnProject || got.VarName != "cost_centre" ||
		got.OnPDF || got.InPortal || got.InEmails || got.CustomerEdits || !got.Required || got.SortNo != 1 {
		t.Errorf("on projects = %+v", got)
	}
}

// What the window cannot keep is refused under the field it is about, and
// nothing is written.
// Make is the field as Add keeps one, without who added it, when, or where
// in its list, and refuses what Add refuses before it reads a thing.
func TestMakingAField(t *testing.T) {
	in := accountManager()
	in.Name, in.Choices = "  Account   manager ", []string{"Sam Ortiz", " ", "Priya  Nair"}
	in.InPortal, in.CustomerEdits, in.Required = true, true, true
	f, err := customfields.Make(in)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Account manager" || f.NameKey != "account manager" || f.VarName != "account_manager" ||
		f.RecordKind != models.FieldOnCustomer || !slices.Equal(f.Choices, []string{"Sam Ortiz", "Priya Nair"}) ||
		!f.InPortal || !f.CustomerEdits || !f.Required || f.ID != 0 || f.SortNo != 0 || f.AddedBy != "" {
		t.Errorf("made %+v", f)
	}
	for _, tt := range []struct {
		name  string
		in    customfields.Input
		field string
	}{
		{"no record", customfields.Input{On: "timesheet", Kind: models.FieldText, Name: "Region"}, "on"},
		{"no type", customfields.Input{On: models.FieldOnQuote, Kind: "colour", Name: "Region"}, "kind"},
		{"no choices", customfields.Input{On: models.FieldOnQuote, Kind: models.FieldOneOf, Name: "Region"}, "choices"},
		{"no variable", customfields.Input{On: models.FieldOnQuote, Kind: models.FieldText, Name: "???"}, "name"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := customfields.Make(tt.in)
			if e, field := refusal(t, err); e.Status != 422 || field != tt.field {
				t.Errorf("refused %d %q under %q, want under %q", e.Status, e.Message, field, tt.field)
			}
		})
	}
}

func TestAddingAFieldRefused(t *testing.T) {
	w := newWorld(t)
	w.add(t, poRequired())
	w.add(t, contractRenews())
	tests := []struct {
		name   string
		edit   func(*customfields.Input)
		status int
		field  string
		says   string
	}{
		{"no record", func(in *customfields.Input) { in.On = "timesheet" }, 422, "on", `There is no record "timesheet"`},
		{"no type", func(in *customfields.Input) { in.Kind = "colour" }, 422, "kind", `There is no type of field "colour"`},
		{"no name", func(in *customfields.Input) { in.Name = "   " }, 422, "name", "A field needs a name."},
		{"a long name", func(in *customfields.Input) { in.Name = strings.Repeat("é", 101) }, 422, "name", "100 characters at most"},
		{"not text", func(in *customfields.Input) { in.Name = "PO \xff" }, 422, "name", "That is not text."},
		{"no variable", func(in *customfields.Input) { in.Name = "???" }, 422, "name", "a letter or a digit"},
		{"no choices", func(in *customfields.Input) { in.Kind, in.Choices = models.FieldOneOf, []string{" ", ""} }, 422, "choices", "A list needs its choices"},
		{"a choice twice", func(in *customfields.Input) {
			in.Kind, in.Choices = models.FieldSeveralOf, []string{"Email", "EMAIL"}
		}, 422, "choices", "“EMAIL” is listed twice."},
		{"a long choice", func(in *customfields.Input) {
			in.Kind, in.Choices = models.FieldOneOf, []string{strings.Repeat("x", 101)}
		}, 422, "choices", "a choice is 100 characters at most"},
		{"a choice not text", func(in *customfields.Input) { in.Kind, in.Choices = models.FieldOneOf, []string{"\xff"} }, 422, "choices", "That is not text."},
		{"too many choices", func(in *customfields.Input) {
			in.Kind = models.FieldOneOf
			for i := range 101 {
				in.Choices = append(in.Choices, fmt.Sprintf("Choice %d", i+1))
			}
		}, 422, "choices", "too many choices: 100 at most"},
		{"required by no field", func(in *customfields.Input) { in.Required, in.RequiredWhen = true, "po_missing" }, 422, "required_when", "a yes-or-no field on customers"},
		{"required by a date", func(in *customfields.Input) { in.Required, in.RequiredWhen = true, "contract_renews" }, 422, "required_when", "a yes-or-no field on customers"},
		{"a name taken", func(in *customfields.Input) { in.Name = "po  REQUIRED" }, 409, "name", "Another field on the same kind of record is called that."},
		{"a variable taken", func(in *customfields.Input) { in.Name = "PO-required" }, 409, "name", "PO required has the variable {{customer.po_required}} already."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			in := customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Region code"}
			tt.edit(&in)
			_, err := w.svc.Add(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Status != tt.status || field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Errorf("refused %d %q under %q, want %d %q under %q", e.Status, e.Message, field, tt.status, tt.says, tt.field)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("a refusal wrote something:\n%s\n%s", before, after)
			}
		})
	}
	// The same name on another record is another field's.
	same := poRequired()
	same.On = models.FieldOnInvoice
	if f := w.add(t, same); f.VarName != "po_required" {
		t.Errorf("on invoices = %+v", f)
	}
}

// A field required while a customer's yes-or-no field is yes keeps which,
// and the list names it by its variable; a field not required keeps none,
// whatever was sent.
func TestRequiredWhen(t *testing.T) {
	w := newWorld(t)
	yes := w.add(t, poRequired())
	po := w.add(t, poNumber())
	if po.RequiredWhenID == nil || *po.RequiredWhenID != yes.ID || !po.Required {
		t.Fatalf("PO number = %+v", po)
	}
	loose := poNumber()
	loose.Name, loose.Required = "Cost centre", false
	if f := w.add(t, loose); f.RequiredWhenID != nil || f.Required {
		t.Errorf("not required = %+v", f)
	}
	always := poNumber()
	always.Name, always.RequiredWhen = "Order ref", ""
	if f := w.add(t, always); f.RequiredWhenID != nil || !f.Required {
		t.Errorf("always = %+v", f)
	}
	// A yes-or-no field cannot be required by itself.
	in := poRequired()
	in.Required, in.RequiredWhen = true, "po_required"
	_, err := w.svc.Change(t.Context(), sam, yes.ID, in)
	if _, field := refusal(t, err); field != "required_when" {
		t.Errorf("required by itself: %v", err)
	}
}

// The list is by record, customers first, then the first added first, each
// with the variable of the field it is required by and how many records
// hold something in it.
func TestListingTheFields(t *testing.T) {
	w := newWorld(t)
	if got, err := w.svc.List(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("no fields = %+v, %v", got, err)
	}
	w.add(t, customfields.Input{On: models.FieldOnProject, Kind: models.FieldText, Name: "Cost centre"})
	w.add(t, depositSlip())
	w.add(t, poRequired())
	w.add(t, wantedBy())
	w.add(t, poNumber())
	w.add(t, accountManager())
	fields, err := w.svc.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{"account_manager": typed(t, "Priya Nair")}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.set(t, models.FieldOnCustomer, 42, customfields.Entered{"account_manager": typed(t, "Sam Ortiz")}); err != nil {
		t.Fatal(err)
	}
	listed, err := w.svc.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range listed {
		got = append(got, l.Name+"|"+l.When+"|"+strings.Repeat("v", int(l.Values)))
	}
	want := []string{
		"PO required||", "Account manager||vv", "PO number|po_required|", "Wanted by||", "Deposit slip||",
		"Cost centre||",
	}
	if !slices.Equal(got, want) || len(fields) != 6 {
		t.Errorf("listed %q, want %q", got, want)
	}
}

// Changing a field changes its name, its choices, where it shows and whether
// it is required, never its record, its type or its variable; a choice taken
// off the list stays on the records that hold it; the trail names what
// changed; and nothing is written when nothing did.
func TestChangingAField(t *testing.T) {
	w := newWorld(t)
	w.add(t, poRequired())
	f := w.add(t, accountManager())
	if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{"account_manager": typed(t, "Sam Ortiz")}); err != nil {
		t.Fatal(err)
	}
	w.clock = now.Add(time.Hour)

	in := accountManager()
	in.On, in.Kind = models.FieldOnInvoice, models.FieldText
	in.Name, in.Choices, in.InPortal, in.CustomerEdits = "Account lead", []string{"Alex Rivera", "Priya Nair", "Lee Chen"}, true, true
	in.Required, in.RequiredWhen = true, "po_required"
	changed, err := w.svc.Change(t.Context(), sam, f.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	got := w.stored(t, f.ID)
	if got.RecordKind != models.FieldOnCustomer || got.Kind != models.FieldOneOf || got.VarName != "account_manager" ||
		got.Name != "Account lead" || got.NameKey != "account lead" ||
		!slices.Equal(got.Choices, []string{"Alex Rivera", "Priya Nair", "Lee Chen"}) || !got.InPortal ||
		!got.CustomerEdits || !got.Required || got.RequiredWhenID == nil || !got.UpdatedAt.Equal(w.clock) ||
		!got.CreatedAt.Equal(now) || changed.Name != "Account lead" {
		t.Fatalf("changed = %+v", got)
	}
	if v := w.values(t); len(v) != 1 || !strings.HasSuffix(v[0], ":41=Sam Ortiz") {
		t.Errorf("values = %q, want Sam Ortiz kept", v)
	}
	entries := w.entries(t)
	e := entries[len(entries)-1]
	if e.Action != customfields.ActionChanged ||
		e.Details != `{"fields":["name","choices","shows","customer_edits","required"],"name":"Account lead","on":"customer","var":"account_manager"}` {
		t.Errorf("entry = %+v", e)
	}

	// The same again writes nothing.
	before := w.snapshot(t)
	w.clock = now.Add(2 * time.Hour)
	if _, err := w.svc.Change(t.Context(), sam, f.ID, in); err != nil {
		t.Fatal(err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("nothing changed, yet:\n%s\n%s", before, after)
	}
	// A new case of the name is a change, with no clash with itself; another
	// field's name is refused.
	in.Name = "ACCOUNT LEAD"
	if _, err := w.svc.Change(t.Context(), sam, f.ID, in); err != nil {
		t.Fatal(err)
	}
	in.Name = "PO Required"
	_, err = w.svc.Change(t.Context(), sam, f.ID, in)
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "name" {
		t.Errorf("another's name: %v", err)
	}
	in.Name = ""
	if _, err := w.svc.Change(t.Context(), sam, f.ID, in); err == nil {
		t.Error("a change with no name was kept")
	}
	if _, err := w.svc.Change(t.Context(), sam, 999, in); !notFound(err) {
		t.Errorf("no such field: %v", err)
	}
}

// Removing a field takes what every record holds in it with it, on the
// trail with how many; a field another is required by stays until it is not.
func TestRemovingAField(t *testing.T) {
	w := newWorld(t)
	yes := w.add(t, poRequired())
	po := w.add(t, poNumber())
	am := w.add(t, accountManager())
	for id, who := range map[uint64]string{41: "Priya Nair", 42: "Sam Ortiz"} {
		if _, err := w.set(t, models.FieldOnCustomer, id, customfields.Entered{
			"account_manager": typed(t, who), "po_required": typed(t, "yes"),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.svc.Remove(t.Context(), sam, am.ID); err != nil {
		t.Fatal(err)
	}
	if v := w.values(t); len(v) != 2 || strings.Contains(strings.Join(v, ","), "Nair") {
		t.Errorf("values = %q, want PO required's alone", v)
	}
	entries := w.entries(t)
	if e := entries[len(entries)-1]; e.Action != customfields.ActionRemoved ||
		e.Details != `{"name":"Account manager","on":"customer","values":2,"var":"account_manager"}` {
		t.Errorf("entry = %+v", e)
	}

	err := w.svc.Remove(t.Context(), sam, yes.ID)
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "required_when" ||
		e.Message != "PO number is required while PO required is yes. Change that first." || e.Details["id"] != po.ID {
		t.Errorf("removing what PO number needs: %v", err)
	}
	if err := w.svc.Remove(t.Context(), sam, po.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Remove(t.Context(), sam, yes.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Remove(t.Context(), sam, yes.ID); !notFound(err) {
		t.Errorf("removed twice: %v", err)
	}
	if listed, err := w.svc.List(t.Context()); err != nil || len(listed) != 0 || len(w.values(t)) != 0 {
		t.Errorf("left %+v, %q, %v", listed, w.values(t), err)
	}
}

// writing is the email templates as services/mail keeps them: by the
// variable each writes, its kind and language. err is what reading them
// fails with.
type writing struct {
	by  map[string][2]string
	err error
}

func (w writing) Writing(_ context.Context, _ *gorm.DB, variable string) (kind, lang string, err error) {
	return w.by[variable][0], w.by[variable][1], w.err
}

// A field an email template writes stays in emails, and stays, while the
// template writes it: taken away, the template would no longer compile, and
// BillCycle's own would go in its place. The refusal names the template,
// for the page to say which. Anything else about it changes as before.
func TestAFieldATemplateWritesStays(t *testing.T) {
	w := newWorld(t)
	svc := customfields.New(w.db, customfields.Options{Now: func() time.Time { return w.clock },
		Templates: writing{by: map[string][2]string{"invoice.po_number": {"overdue", "en"}}}}, testsupport.Logger())
	w.add(t, poRequired())
	po := w.add(t, poNumber())
	am := w.add(t, accountManager())
	before := w.snapshot(t)

	err := svc.Remove(t.Context(), sam, po.ID)
	if e, field := refusal(t, err); e.Code != apierr.CodeInUse || field != "" || e.Details["template"] != "overdue" ||
		e.Details["language"] != "en" || e.Details["var"] != "invoice.po_number" || e.Message != "An email template "+
		"writes {{invoice.po_number}}: take it out of the template, under Settings › Email templates, before taking PO "+
		"number away." {
		t.Errorf("removing PO number: %v, %v", err, e.Details)
	}
	out := poNumber()
	out.InEmails = false
	_, err = svc.Change(t.Context(), sam, po.ID, out)
	if e, field := refusal(t, err); e.Code != apierr.CodeInUse || field != "in_emails" || e.Details["template"] != "overdue" ||
		!strings.HasSuffix(e.Message, "before taking PO number out of emails.") {
		t.Errorf("taking PO number out of emails: %v, %v", err, e.Details)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("refused, yet:\n%s\n%s", before, after)
	}

	renamed := poNumber()
	renamed.Name = "Purchase order"
	if _, err := svc.Change(t.Context(), sam, po.ID, renamed); err != nil {
		t.Fatalf("renaming PO number: %v", err)
	}
	in := accountManager()
	in.InEmails = true
	if _, err := svc.Change(t.Context(), sam, am.ID, in); err != nil {
		t.Fatal(err)
	}
	in.InEmails = false
	if _, err := svc.Change(t.Context(), sam, am.ID, in); err != nil {
		t.Fatalf("taking a field no template writes out of emails: %v", err)
	}
	if err := svc.Remove(t.Context(), sam, am.ID); err != nil {
		t.Fatalf("removing a field no template writes: %v", err)
	}

	// The templates that cannot be read stop the change, saying why.
	failed := errors.New("the database is away")
	broken := customfields.New(w.db, customfields.Options{Templates: writing{err: failed}}, testsupport.Logger())
	if err := broken.Remove(t.Context(), sam, po.ID); !errors.Is(err, failed) {
		t.Errorf("Remove = %v, want the failure", err)
	}
}
