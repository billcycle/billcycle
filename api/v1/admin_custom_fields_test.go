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

package v1_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/testsupport"
)

type customFieldBody struct {
	ID            uint64   `json:"id"`
	On            string   `json:"on"`
	Kind          string   `json:"kind"`
	Name          string   `json:"name"`
	Var           string   `json:"var"`
	Choices       []string `json:"choices"`
	OnPDF         bool     `json:"on_pdf"`
	InPortal      bool     `json:"in_portal"`
	InEmails      bool     `json:"in_emails"`
	CustomerEdits bool     `json:"customer_edits"`
	Required      bool     `json:"required"`
	RequiredWhen  string   `json:"required_when"`
	AddedBy       string   `json:"added_by"`
	AddedAt       string   `json:"added_at"`
	Values        int64    `json:"values"`
}

type customFieldsBody struct {
	Items []customFieldBody `json:"items"`
}

// drawnFields are the drawing's fields, as the window sends each, in the
// order they were added there: the invoice's PO number is required while
// the customer's PO required is yes.
func drawnFields() []map[string]any {
	return []map[string]any{
		{"on": "invoice", "kind": "text", "name": "PO number", "on_pdf": true, "in_portal": true, "in_emails": true},
		{"on": "customer", "kind": "yes_no", "name": "PO required"},
		{"on": "customer", "kind": "one_of", "name": "Account manager",
			"choices": []string{"Alex Rivera", "Sam Ortiz", "Priya Nair"}},
		{"on": "customer", "kind": "date", "name": "Contract renews"},
		{"on": "quote", "kind": "date", "name": "Wanted by", "on_pdf": true, "in_portal": true},
		{"on": "payment", "kind": "text", "name": "Deposit slip"},
	}
}

// addFields adds each of fields as cookie's, and answers the list as the
// last left it.
func (a *api) addFields(cookie *http.Cookie, fields ...map[string]any) customFieldsBody {
	a.t.Helper()
	var out customFieldsBody
	for _, f := range fields {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/custom-fields", cookie: cookie, body: f})
		expect(a.t, rec, http.StatusCreated, "")
		out = decode[customFieldsBody](a.t, rec)
	}
	return out
}

func (a *api) customFields(cookie *http.Cookie) customFieldsBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/custom-fields", cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[customFieldsBody](a.t, rec)
}

// vars are the fields' variables, as a template writes them, in the list's
// order.
func (b customFieldsBody) vars() []string {
	out := []string{}
	for _, f := range b.Items {
		out = append(out, fmt.Sprintf("{{%s.%s}}", f.On, f.Var))
	}
	return out
}

// field is the listed field with the variable v.
func (b customFieldsBody) field(t *testing.T, v string) customFieldBody {
	t.Helper()
	at := slices.IndexFunc(b.Items, func(f customFieldBody) bool { return f.Var == v })
	if at < 0 {
		t.Fatalf("no field %s in %+v", v, b.Items)
	}
	return b.Items[at]
}

// The drawing's fields are added, listed by record with their variables,
// changed and removed through the API, each step in the trail under
// Settings.
func TestCustomFieldsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	if got := a.customFields(sam); got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("before any field: %+v", got)
	}

	got := a.addFields(sam, drawnFields()...)
	if want := []string{
		"{{customer.po_required}}", "{{customer.account_manager}}", "{{customer.contract_renews}}",
		"{{invoice.po_number}}", "{{quote.wanted_by}}", "{{payment.deposit_slip}}",
	}; !slices.Equal(got.vars(), want) {
		t.Fatalf("listed %q, want %q", got.vars(), want)
	}
	manager := got.field(t, "account_manager")
	if manager.Kind != "one_of" || !slices.Equal(manager.Choices, []string{"Alex Rivera", "Sam Ortiz", "Priya Nair"}) ||
		manager.AddedBy != "Sam Ortiz" || manager.AddedAt == "" || manager.OnPDF || manager.Required || manager.Values != 0 {
		t.Fatalf("the account manager %+v", manager)
	}
	if po := got.field(t, "po_number"); po.Choices == nil || len(po.Choices) != 0 || !po.OnPDF || !po.InPortal ||
		!po.InEmails || po.Required {
		t.Fatalf("the PO number %+v", po)
	}

	// The PO number made required while the customer's PO required is yes;
	// its record, type and variable stay whatever is sent.
	po := got.field(t, "po_number")
	path := fmt.Sprintf("/api/v1/admin/custom-fields/%d", po.ID)
	rec := a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{
		"on": "quote", "kind": "number", "name": "Purchase order number", "on_pdf": true, "in_portal": true,
		"in_emails": true, "required": true, "required_when": "po_required",
	}})
	expect(t, rec, http.StatusOK, "")
	po = decode[customFieldsBody](t, rec).field(t, "po_number")
	if po.On != "invoice" || po.Kind != "text" || po.Name != "Purchase order number" || !po.Required ||
		po.RequiredWhen != "po_required" {
		t.Fatalf("changed %+v", po)
	}

	// A second field on customers called the same, whatever its case, is
	// refused under the name, naming the first.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/custom-fields", cookie: sam,
		body: map[string]any{"on": "customer", "kind": "text", "name": "account  MANAGER"}})
	expect(t, rec, http.StatusConflict, "conflict")
	if refused := decode[errorBody](t, rec); refused.Error != "Another field on the same kind of record is called that." ||
		refused.Details["field"] != "name" || refused.Details["id"] != float64(manager.ID) {
		t.Fatalf("the second %s", rec.Body)
	}

	// PO required stays while the PO number is required by it.
	required := fmt.Sprintf("/api/v1/admin/custom-fields/%d", got.field(t, "po_required").ID)
	rec = a.do(request{method: http.MethodDelete, path: required, cookie: sam})
	expect(t, rec, http.StatusConflict, "conflict")
	if refused := decode[errorBody](t, rec); refused.Error !=
		"Purchase order number is required while PO required is yes. Change that first." ||
		refused.Details["field"] != "required_when" {
		t.Fatalf("removing PO required %s", rec.Body)
	}

	// Removed, the account manager goes from the list.
	rec = a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/custom-fields/%d", manager.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if left := decode[customFieldsBody](t, rec); len(left.Items) != 5 ||
		slices.Contains(left.vars(), "{{customer.account_manager}}") {
		t.Fatalf("after removing %+v", left)
	}

	// Each step is on the Activity page, under Settings.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=settings", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	trail := decode[struct {
		Items []struct {
			Action  string         `json:"action"`
			Details map[string]any `json:"details"`
		} `json:"items"`
	}](t, rec)
	var actions []string
	for _, e := range trail.Items {
		actions = append(actions, e.Action)
	}
	if want := []string{
		"settings.field_removed", "settings.field_changed", "settings.field_added", "settings.field_added",
		"settings.field_added", "settings.field_added", "settings.field_added", "settings.field_added",
	}; !slices.Equal(actions, want) {
		t.Fatalf("the trail %q, want %q", actions, want)
	}
	if d := trail.Items[1].Details; d["name"] != "Purchase order number" || d["var"] != "po_number" ||
		fmt.Sprint(d["fields"]) != "[name required]" {
		t.Fatalf("the change %+v", d)
	}
}

// Everybody who reads customers lists the fields, which their forms ask;
// only those whose role changes Settings › Custom fields (Admin and
// Billing) add, change and remove them; nobody signed out reaches any of
// it.
func TestWhoReachesTheCustomFields(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	listed := a.addFields(sam, drawnFields()...)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	list := "/api/v1/admin/custom-fields"
	one := fmt.Sprintf("%s/%d", list, listed.field(t, "deposit_slip").ID)
	another := map[string]any{"on": "payment", "kind": "text", "name": "Batch"}
	slip := map[string]any{"on": "payment", "kind": "text", "name": "Deposit slip number"}

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: list}, http.StatusOK},
		{"a Viewer adds one", kim, request{method: http.MethodPost, path: list, body: another}, http.StatusForbidden},
		{"a Viewer changes one", kim, request{method: http.MethodPut, path: one, body: slip}, http.StatusForbidden},
		{"a Viewer removes one", kim, request{method: http.MethodDelete, path: one}, http.StatusForbidden},
		{"Staff list them", lee, request{method: http.MethodGet, path: list}, http.StatusOK},
		{"Staff add one", lee, request{method: http.MethodPost, path: list, body: another}, http.StatusForbidden},
		{"Staff change one", lee, request{method: http.MethodPut, path: one, body: slip}, http.StatusForbidden},
		{"Staff remove one", lee, request{method: http.MethodDelete, path: one}, http.StatusForbidden},
		{"Billing add one", pat, request{method: http.MethodPost, path: list, body: another}, http.StatusCreated},
		{"Billing change one", pat, request{method: http.MethodPut, path: one, body: slip}, http.StatusOK},
		{"Billing remove one", pat, request{method: http.MethodDelete, path: one}, http.StatusOK},
		{"nobody lists them", nil, request{method: http.MethodGet, path: list}, http.StatusUnauthorized},
		{"nobody adds one", nil, request{method: http.MethodPost, path: list, body: another}, http.StatusUnauthorized},
		{"nobody removes one", nil, request{method: http.MethodDelete, path: one}, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: a body that is
// not the window, a record or a type there is none of, a list with no
// choices, an address that is not a field's, and a field nobody added.
func TestTheCustomFieldsRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	listed := a.addFields(sam, drawnFields()...)
	entries := a.rows(&models.Activity{})
	list := "/api/v1/admin/custom-fields"
	one := fmt.Sprintf("%s/%d", list, listed.field(t, "account_manager").ID)

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"a field that is not an object", request{method: http.MethodPost, path: list, body: "PO number"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a change that is not an object", request{method: http.MethodPut, path: one, body: []string{"Account lead"}},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a record there is none of", request{method: http.MethodPost, path: list,
			body: map[string]any{"on": "timesheet", "kind": "text", "name": "Phase"}}, http.StatusUnprocessableEntity,
			"validation_failed", "on"},
		{"a type there is none of", request{method: http.MethodPost, path: list,
			body: map[string]any{"on": "invoice", "kind": "money", "name": "Budget"}}, http.StatusUnprocessableEntity,
			"validation_failed", "kind"},
		{"a list with no choices", request{method: http.MethodPut, path: one,
			body: map[string]any{"name": "Account manager", "choices": []string{" "}}}, http.StatusUnprocessableEntity,
			"validation_failed", "choices"},
		{"required by a field that is not yes or no", request{method: http.MethodPost, path: list,
			body: map[string]any{"on": "invoice", "kind": "text", "name": "Cost centre", "required": true,
				"required_when": "account_manager"}}, http.StatusUnprocessableEntity, "validation_failed", "required_when"},
		{"an address that is not a field's", request{method: http.MethodPut, path: list + "/manager",
			body: map[string]any{"name": "Account lead"}}, http.StatusBadRequest, "bad_request", ""},
		{"changing nothing", request{method: http.MethodPut, path: list + "/999",
			body: map[string]any{"name": "Account lead"}}, http.StatusNotFound, "not_found", ""},
		{"removing nothing", request{method: http.MethodDelete, path: list + "/999"}, http.StatusNotFound,
			"not_found", ""},
		{"removing what is not a field's", request{method: http.MethodDelete, path: list + "/0"},
			http.StatusBadRequest, "bad_request", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if got := decode[errorBody](t, rec).Details["field"]; tt.field != "" && got != tt.field {
				t.Fatalf("refused under %v, want %s: %s", got, tt.field, rec.Body)
			}
		})
	}
	if got := a.customFields(sam); !slices.Equal(got.vars(), listed.vars()) ||
		got.field(t, "account_manager").Name != "Account manager" {
		t.Fatalf("the fields after the refusals: %+v", got)
	}
	if now := a.rows(&models.Activity{}); now != entries {
		t.Fatalf("%d entries on the trail, want %d", now, entries)
	}
}

// Each change to a field is made whole or not at all: a database that fails
// partway answers 500 and leaves the fields and the trail as they were.
// Reading fails as plainly.
func TestCustomFieldsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	listed := a.addFields(sam, drawnFields()...)
	entries := a.rows(&models.Activity{})
	list := "/api/v1/admin/custom-fields"
	one := fmt.Sprintf("%s/%d", list, listed.field(t, "deposit_slip").ID)

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"listing them", request{method: http.MethodGet, path: list},
			testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}},
		{"adding one", request{method: http.MethodPost, path: list,
			body: map[string]any{"on": "payment", "kind": "text", "name": "Batch"}}, trail},
		// The list a change answers with is read once the change is made:
		// failing to read it fails the answer, not the change.
		{"listing them after adding one", request{method: http.MethodPost, path: list,
			body: map[string]any{"on": "payment", "kind": "text", "name": "Batch"}},
			testsupport.Fault{Op: testsupport.Query, Table: "custom_values"}},
		{"changing one", request{method: http.MethodPut, path: one,
			body: map[string]any{"name": "Deposit slip number"}}, trail},
		{"removing one", request{method: http.MethodDelete, path: one}, trail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}
	// The field added before the list failed to be read stays added: the
	// change was made, and only its answer failed.
	if got := a.customFields(sam); len(got.Items) != 7 || got.field(t, "deposit_slip").Name != "Deposit slip" {
		t.Fatalf("the fields after the failures: %+v", got)
	}
	if now := a.rows(&models.Activity{}); now != entries+1 {
		t.Fatalf("%d entries on the trail, want %d", now, entries+1)
	}
}

// A customer's fields travel in their own body: the form sends them by
// variable, their page reads them back, and the trail names those a change
// changed; a value a field does not take is refused under it, and a page
// whose fields cannot be read is not drawn without them.
func TestACustomersFieldsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	a.addFields(sam, append(drawnFields(), map[string]any{
		"on": "customer", "kind": "several_of", "name": "Services", "choices": []string{"Cleaning", "Whitening", "Implants"},
	})...)
	type fieldsBody struct {
		Slug   string         `json:"slug"`
		Fields map[string]any `json:"fields"`
	}

	body := harborPine()
	body["fields"] = map[string]any{
		"account_manager": "Priya Nair", "contract_renews": "2027-04-11", "services": []string{"Implants", "Cleaning"},
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	added := decode[fieldsBody](t, rec)
	path := "/api/v1/admin/customers/" + added.Slug
	read := func() string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		b, _ := json.Marshal(decode[fieldsBody](t, rec).Fields)
		return string(b)
	}
	if added.Fields != nil {
		t.Errorf("the answer to the form holds the fields %v, which the page reads again", added.Fields)
	}
	if got, want := read(), `{"account_manager":"Priya Nair","contract_renews":"2027-04-11",`+
		`"services":["Cleaning","Implants"]}`; got != want {
		t.Fatalf("read %s, want %s", got, want)
	}

	body["fields"] = map[string]any{"po_required": "yes", "services": []string{}}
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body}), http.StatusOK, "")
	if got, want := read(), `{"account_manager":"Priya Nair","contract_renews":"2027-04-11","po_required":"yes"}`; got !=
		want {
		t.Fatalf("after the change %s, want %s", got, want)
	}
	rec = a.do(request{method: http.MethodGet, path: path + "/activity", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if trail := decode[struct {
		Items []entryBody `json:"items"`
	}](t, rec); len(trail.Items) == 0 || fmt.Sprint(trail.Items[0].Details["fields"]) != "[PO required Services]" {
		t.Fatalf("the trail %+v", trail.Items)
	}

	tests := []struct {
		name   string
		fields any
		field  string
	}{
		{"a date that is not one", map[string]any{"contract_renews": "April"}, "fields.contract_renews"},
		{"choices that are not a list", map[string]any{"services": "Cleaning"}, "fields.services"},
		{"fields that are not an object", []string{"Priya Nair"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body["fields"] = tt.fields
			rec := a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if got := decode[errorBody](t, rec).Details["field"]; tt.field != "" && got != tt.field {
				t.Fatalf("refused under %v, want %s: %s", got, tt.field, rec.Body)
			}
		})
	}

	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"})
	failed(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}))
}

// keptFieldsBody is what a sent document kept of the fields, as a sheet is
// sent it: its own, and its customer's, each with what it held.
type keptFieldsBody struct {
	SentAs struct {
		Fields []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
		} `json:"fields"`
		CustomerFields []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
		} `json:"customer_fields"`
	} `json:"sent_as"`
}

// said is what the document kept of the fields, its own and then its
// customer's, as "name=value".
func (b keptFieldsBody) said() string {
	out := ""
	for _, f := range b.SentAs.Fields {
		out += fmt.Sprintf("%s=%v; ", f.Name, f.Value)
	}
	out += "|"
	for _, f := range b.SentAs.CustomerFields {
		out += fmt.Sprintf(" %s=%v;", f.Name, f.Value)
	}
	return out
}

// An invoice's and a quote's fields travel in their drafts' bodies; Send
// refuses one without a field required of it, naming the field; and once
// sent, staff's pages are sent every field it kept, and the pages its links
// open only those shown in the portal.
func TestADocumentsFieldsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	listed := a.addFields(sam, append(drawnFields(),
		map[string]any{"on": "customer", "kind": "text", "name": "Department", "on_pdf": true, "in_portal": true},
		map[string]any{"on": "invoice", "kind": "text", "name": "Batch"},
		map[string]any{"on": "quote", "kind": "several_of", "name": "Phases", "choices": []string{"Design", "Build"}},
	)...)
	po := listed.field(t, "po_number")
	expect(t, a.do(request{method: http.MethodPut, path: fmt.Sprintf("/api/v1/admin/custom-fields/%d", po.ID),
		cookie: sam, body: map[string]any{
			"name": "PO number", "on_pdf": true, "in_portal": true, "required": true, "required_when": "po_required",
		}}), http.StatusOK, "")
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := customfields.Set(t.Context(), a.db, models.FieldOnCustomer, kestrel.ID, customfields.Entered{
		"po_required": json.RawMessage(`"yes"`), "department": json.RawMessage(`"Litigation"`),
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	type holding struct {
		ID     uint64         `json:"id"`
		Number string         `json:"number"`
		Fields map[string]any `json:"fields"`
	}
	asJSON := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}

	t.Run("an invoice", func(t *testing.T) {
		body := redesignBody("kestrel-law")
		body["fields"] = map[string]any{"batch": "B-7"}
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: body})
		expect(t, rec, http.StatusCreated, "")
		d := decode[holding](t, rec)
		if got := asJSON(d.Fields); got != `{"batch":"B-7"}` {
			t.Fatalf("made holding %s", got)
		}
		path := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
		rec = a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam,
			body: sendBody("billing@kestrel.example")})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if e := decode[errorBody](t, rec); e.Details["field"] != "fields.po_number" ||
			e.Error != "PO number is required: Kestrel Law's PO required is yes." {
			t.Fatalf("refused: %s", rec.Body)
		}

		body["fields"] = map[string]any{"po_number": "PO-4471"}
		rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body})
		expect(t, rec, http.StatusOK, "")
		if got := asJSON(decode[holding](t, rec).Fields); got != `{"batch":"B-7","po_number":"PO-4471"}` {
			t.Fatalf("changed holding %s", got)
		}
		rec = a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam,
			body: sendBody("billing@kestrel.example")})
		expect(t, rec, http.StatusOK, "")
		number := decode[holding](t, rec).Number
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got, want := decode[keptFieldsBody](t, rec).said(),
			"PO number=PO-4471; Batch=B-7; | Department=Litigation;"; got != want {
			t.Errorf("staff's page: %s, want %s", got, want)
		}
		links := a.emailed()
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/links/" + tokenOf(t, links[len(links)-1])})
		expect(t, rec, http.StatusOK, "")
		if got, want := decode[keptFieldsBody](t, rec).said(), "PO number=PO-4471; | Department=Litigation;"; got != want {
			t.Errorf("the link's page: %s, want %s", got, want)
		}
	})

	t.Run("a quote", func(t *testing.T) {
		today := a.quoteToday(sam)
		body := planBody("kestrel-law", today)
		body["fields"] = map[string]any{"wanted_by": "2027-01-15", "phases": []string{"Build", "Design"}}
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
		expect(t, rec, http.StatusCreated, "")
		q := decode[holding](t, rec)
		if got := asJSON(q.Fields); got != `{"phases":["Design","Build"],"wanted_by":"2027-01-15"}` {
			t.Fatalf("made holding %s", got)
		}
		body["fields"] = map[string]any{"phases": []string{"Design"}}
		path := "/api/v1/admin/quotes/" + q.Number
		rec = a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
			"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya.", "quote": body,
		}})
		expect(t, rec, http.StatusOK, "")
		if got, want := decode[keptFieldsBody](t, rec).said(),
			"Wanted by=2027-01-15; Phases=[Design]; | Department=Litigation;"; got != want {
			t.Errorf("staff's page: %s, want %s", got, want)
		}
		links := a.quoteLinks()
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/" + quoteToken(t, links[len(links)-1])})
		expect(t, rec, http.StatusOK, "")
		if got, want := decode[keptFieldsBody](t, rec).said(),
			"Wanted by=2027-01-15; | Department=Litigation;"; got != want {
			t.Errorf("the link's page: %s, want %s", got, want)
		}
	})
}

// A payment recorded through the API keeps what it holds in the fields on
// payments, which its page lists, every field in its order; one without a
// field required of it is refused under that field. A sent invoice's page,
// and the customer's open invoices, say which fields a payment towards it
// must hold, for the windows recording one to ask.
func TestAPaymentsFieldsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.addFields(sam, append(drawnFields(),
		map[string]any{"on": "payment", "kind": "text", "name": "Cheque batch", "required": true})...)
	asJSON := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	type made struct {
		ID     uint64 `json:"id"`
		Number string `json:"number"`
	}
	type page struct {
		Number        string           `json:"number"`
		PaymentFields []map[string]any `json:"payment_fields"`
		Fields        []map[string]any `json:"fields"`
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")})
	expect(t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodPost, cookie: sam, body: sendBody("billing@kestrel.example"),
		path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", decode[made](t, rec).ID)})
	expect(t, rec, http.StatusOK, "")
	number := decode[made](t, rec).Number
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	const asked = `[{"choices":[],"kind":"text","name":"Cheque batch","required":true,"required_when":"","var":"cheque_batch"}]`
	if got := asJSON(decode[page](t, rec).PaymentFields); got != asked {
		t.Errorf("the invoice asks for %s, want %s", got, asked)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := asJSON(decode[page](t, rec).PaymentFields); got != asked {
		t.Errorf("the open invoices ask for %s, want %s", got, asked)
	}

	record := func(fields map[string]any) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: map[string]any{
			"customer": "kestrel-law", "amount": 10000, "method": "check", "reference": "3134",
			"invoices": []map[string]any{{"number": number, "amount": 10000}}, "fields": fields,
		}})
	}
	rec = record(map[string]any{"deposit_slip": "DS-1207"})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if e := decode[errorBody](t, rec); e.Details["field"] != "fields.cheque_batch" || e.Error != "Cheque batch is required." {
		t.Fatalf("refused: %s", rec.Body)
	}
	rec = record(map[string]any{"deposit_slip": "DS-1207", "cheque_batch": "B-7"})
	expect(t, rec, http.StatusCreated, "")
	const want = `[{"in_portal":false,"kind":"text","name":"Deposit slip","on_pdf":false,"value":"DS-1207"},` +
		`{"in_portal":false,"kind":"text","name":"Cheque batch","on_pdf":false,"value":"B-7"}]`
	paid := decode[page](t, rec)
	if got := asJSON(paid.Fields); got != want {
		t.Errorf("recorded holding %s, want %s", got, want)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + paid.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := asJSON(decode[page](t, rec).Fields); got != want {
		t.Errorf("its page holds %s, want %s", got, want)
	}
}

// Company details in the portal shows a customer the fields on customers that
// are In the portal, with what they hold, and saves those they may change:
// one required of them left empty is refused under it, and any other
// variable is passed over.
func TestCompanyDetailsWithTheFields(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.addFields(sam,
		map[string]any{"on": "customer", "kind": "yes_no", "name": "PO required"},
		map[string]any{
			"on": "customer", "kind": "text", "name": "Cost centre", "in_portal": true, "customer_edits": true,
			"required": true,
		},
		map[string]any{
			"on": "customer", "kind": "several_of", "name": "Sites", "choices": []string{"Burlington", "Montpelier"},
			"in_portal": true, "customer_edits": true,
		},
		map[string]any{"on": "customer", "kind": "text", "name": "Sales region", "in_portal": true},
	)
	cookie := a.kestrelSignedIn()
	type account struct {
		Fields []map[string]any `json:"fields"`
	}
	asJSON := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/account", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	want := `[{"choices":[],"edits":true,"kind":"text","name":"Cost centre","required":true,"required_when":"",` +
		`"value":"","var":"cost_centre"},{"choices":["Burlington","Montpelier"],"edits":true,"kind":"several_of",` +
		`"name":"Sites","required":false,"required_when":"","value":[],"var":"sites"},{"choices":[],"edits":false,` +
		`"kind":"text","name":"Sales region","required":false,"required_when":"","value":"","var":"sales_region"}]`
	if got := asJSON(decode[account](t, rec).Fields); got != want {
		t.Fatalf("shown %s,\nwant %s", got, want)
	}

	save := func(fields map[string]any) *httptest.ResponseRecorder {
		body := kestrelCard()
		body["fields"] = fields
		return a.do(request{method: http.MethodPut, path: "/api/v1/portal/account/company", cookie: cookie, body: body})
	}
	rec = save(map[string]any{"sites": []string{"Montpelier"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if e := decode[errorBody](t, rec); e.Details["field"] != "fields.cost_centre" || e.Error != "Cost centre is required." {
		t.Fatalf("refused: %s", rec.Body)
	}
	rec = save(map[string]any{
		"cost_centre": "Litigation", "sites": []string{"Montpelier", "Burlington"}, "sales_region": "North",
		"po_required": "yes",
	})
	expect(t, rec, http.StatusOK, "")
	want = `[{"name":"Cost centre","value":"Litigation"},{"name":"Sites","value":["Burlington","Montpelier"]},` +
		`{"name":"Sales region","value":""}]`
	var got []map[string]any
	for _, f := range decode[account](t, rec).Fields {
		got = append(got, map[string]any{"name": f["name"], "value": f["value"]})
	}
	if asJSON(got) != want {
		t.Errorf("saved holding %s,\nwant %s", asJSON(got), want)
	}
	var held int64
	if err := a.db.Model(&models.CustomValue{}).Count(&held).Error; err != nil || held != 2 {
		t.Errorf("%d values kept (%v), want the cost centre and the sites alone", held, err)
	}
}
