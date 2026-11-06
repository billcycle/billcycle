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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/testsupport"
)

// fields adds the drawing's fields on customers through Settings › Custom
// fields, then those of extra.
func (w *world) fields(t *testing.T, extra ...customfields.Input) {
	t.Helper()
	svc := customfields.New(w.db, customfields.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	for _, in := range append([]customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required"},
		{
			On: models.FieldOnCustomer, Kind: models.FieldOneOf, Name: "Account manager",
			Choices: []string{"Alex Rivera", "Sam Ortiz", "Priya Nair"},
		},
		{On: models.FieldOnCustomer, Kind: models.FieldDate, Name: "Contract renews"},
	}, extra...) {
		if _, err := svc.Add(t.Context(), sam, in); err != nil {
			t.Fatalf("add the field %s: %v", in.Name, err)
		}
	}
}

// entered is values as the form sends them, by variable.
func entered(t *testing.T, values map[string]any) customfields.Entered {
	t.Helper()
	out := customfields.Entered{}
	for v, value := range values {
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		out[v] = b
	}
	return out
}

// own is what the customer with id holds in the fields, as their form
// shows it.
func (w *world) own(t *testing.T, id uint64) map[string]any {
	t.Helper()
	got, err := w.svc.Fields(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The form's fields are kept with the customer it adds, and a change names
// the fields that changed in the trail, the business's own by their names
// after the form's: a field left out keeps what it holds, and a change of
// nothing writes nothing.
func TestTheCustomersOwnFields(t *testing.T) {
	w := newWorld(t, oneCurrency())
	w.fields(t)
	in := harbor()
	in.Fields = entered(t, map[string]any{
		"account_manager": "priya nair", "contract_renews": "2027-04-11", "po_required": "yes",
	})
	c := w.add(t, in)
	want := map[string]any{"account_manager": "Priya Nair", "contract_renews": "2027-04-11", "po_required": "yes"}
	if got := w.own(t, c.ID); !maps.Equal(got, want) {
		t.Fatalf("added holding %v, want %v", got, want)
	}
	if e := w.entries(t); len(e) != 4 || e[3].Action != customers.ActionAdded ||
		e[3].Details != `{"name":"Harbor & Pine Dental"}` {
		t.Fatalf("adding wrote %+v after the fields", e[3:])
	}

	tests := []struct {
		name   string
		change func(in *customers.Input)
		// trail is the change's entry's details; "" is no entry.
		trail string
		holds map[string]any
	}{
		{"a field and the form's", func(in *customers.Input) {
			in.Phone = "(207) 555-0186"
			in.Fields = entered(t, map[string]any{"account_manager": "Sam Ortiz"})
		}, `{"fields":["phone","Account manager"],"name":"Harbor & Pine Dental"}`, map[string]any{
			"account_manager": "Sam Ortiz", "contract_renews": "2027-04-11", "po_required": "yes",
		}},
		{"a field alone, emptied", func(in *customers.Input) {
			in.Phone = "(207) 555-0186"
			in.Fields = entered(t, map[string]any{"po_required": "no", "contract_renews": ""})
		}, `{"fields":["PO required","Contract renews"],"name":"Harbor & Pine Dental"}`,
			map[string]any{"account_manager": "Sam Ortiz"}},
		{"the fields as they are", func(in *customers.Input) {
			in.Phone = "(207) 555-0186"
			in.Fields = entered(t, map[string]any{"account_manager": "Sam Ortiz", "po_required": "no"})
		}, "", map[string]any{"account_manager": "Sam Ortiz"}},
		{"the fields left out", func(in *customers.Input) {
			in.Phone = "(207) 555-0186"
		}, "", map[string]any{"account_manager": "Sam Ortiz"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w.clock = w.clock.Add(time.Hour)
			before := len(w.entries(t))
			in := harbor()
			tt.change(&in)
			saved, err := w.svc.Change(t.Context(), admin, c.Slug, in)
			if err != nil {
				t.Fatal(err)
			}
			if got := w.own(t, c.ID); !maps.Equal(got, tt.holds) {
				t.Errorf("holding %v, want %v", got, tt.holds)
			}
			entries := w.entries(t)
			if tt.trail == "" {
				if len(entries) != before {
					t.Errorf("a change of nothing wrote %+v", entries[before:])
				}
				return
			}
			if len(entries) != before+1 || entries[before].Details != tt.trail {
				t.Fatalf("the trail %+v, want %s", entries[before:], tt.trail)
			}
			if !saved.UpdatedAt.Equal(w.clock) || !w.stored(t, c.ID).UpdatedAt.Equal(w.clock) {
				t.Errorf("updated at %v, want %v", saved.UpdatedAt, w.clock)
			}
		})
	}
}

// A value a field does not take, and a field required of the customer that
// holds nothing, refuse the form under the field, and nothing of it is
// kept: neither a customer being added nor a change.
func TestTheCustomersFieldsRefused(t *testing.T) {
	required := []customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Cost centre", Required: true},
		{
			On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Approver", Required: true,
			RequiredWhen: "po_required",
		},
	}
	tests := []struct {
		name   string
		values map[string]any
		field  string
		says   string
	}{
		{"a date that is not one", map[string]any{"cost_centre": "Dental", "contract_renews": "April"},
			"fields.contract_renews", "Contract renews takes a date, as YYYY-MM-DD."},
		{"a choice not on the list", map[string]any{"cost_centre": "Dental", "account_manager": "Nobody"},
			"fields.account_manager", "Account manager has no choice “Nobody”."},
		{"a field required always", map[string]any{"account_manager": "Sam Ortiz"},
			"fields.cost_centre", "Cost centre is required."},
		{"a field required while PO required is yes", map[string]any{"cost_centre": "Dental", "po_required": "yes"},
			"fields.approver", "Approver is required: Harbor & Pine Dental's PO required is yes."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refused := func(t *testing.T, err error) {
				t.Helper()
				e, field := refusal(t, err)
				if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
					t.Fatalf("got %v under %q, want %q under %s", err, field, tt.says, tt.field)
				}
			}

			t.Run("adding", func(t *testing.T) {
				w := newWorld(t, oneCurrency())
				w.fields(t, required...)
				in := harbor()
				in.Fields = entered(t, tt.values)
				_, err := w.svc.Add(t.Context(), sam, in)
				refused(t, err)
				if snap := w.snapshot(t); !strings.HasPrefix(snap, "[]") || w.values(t) != "[]" {
					t.Errorf("after the refusal %s %s, want nothing", snap, w.values(t))
				}
			})

			// A customer added before the fields were is refused the
			// same until the form gives them.
			t.Run("changing", func(t *testing.T) {
				w := newWorld(t, oneCurrency())
				c := w.add(t, harbor())
				w.fields(t, required...)
				before, values := w.snapshot(t), w.values(t)
				in := harbor()
				in.Phone = "(207) 555-0186"
				in.Fields = entered(t, tt.values)
				_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
				refused(t, err)
				if after := w.snapshot(t); after != before || w.values(t) != values {
					t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
				}
			})
		})
	}

	t.Run("given them", func(t *testing.T) {
		w := newWorld(t, oneCurrency())
		w.fields(t, required...)
		in := harbor()
		in.Fields = entered(t, map[string]any{"cost_centre": "Dental", "po_required": "yes", "approver": "Dana"})
		c := w.add(t, in)
		in.Fields = entered(t, map[string]any{"po_required": "no", "approver": nil})
		if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
			t.Fatalf("with PO required no, the approver is not needed: %v", err)
		}
		if got, want := w.own(t, c.ID), map[string]any{"cost_centre": "Dental"}; !maps.Equal(got, want) {
			t.Errorf("holding %v, want %v", got, want)
		}
	})
}

// The Company card changes the business's own fields that the portal lets
// the customer change, and no other, as their contact's change, which the
// trail names; one required of them that they empty is refused under it,
// and saved unchanged, nothing is written. Their page is given the fields
// the portal shows them, with what they hold.
func TestTheCompanyCardsFields(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.dana(t)
	w.fields(t,
		customfields.Input{
			On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Cost centre", InPortal: true,
			CustomerEdits: true, Required: true,
		},
		customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldText, Name: "Sales region", InPortal: true},
	)
	save := func(t *testing.T, values map[string]any) error {
		t.Helper()
		in := card()
		if values != nil {
			in.Fields = entered(t, values)
		}
		_, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, in)
		return err
	}

	if err := save(t, map[string]any{"cost_centre": "Dental", "sales_region": "East", "account_manager": "Priya Nair"}); err != nil {
		t.Fatal(err)
	}
	if got, want := w.own(t, c.ID), map[string]any{"cost_centre": "Dental"}; !maps.Equal(got, want) {
		t.Errorf("holding %v, want %v", got, want)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.changed `+
		`{"fields":["phone","tax_id","address","Cost centre"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}

	before, held, entries := w.snapshot(t), w.values(t), len(w.entries(t))
	err := save(t, map[string]any{"cost_centre": " "})
	if e, field := refusal(t, err); field != "fields.cost_centre" || e.Message != "Cost centre is required." {
		t.Errorf("emptied: %v under %s", err, field)
	}
	if err := save(t, nil); err != nil {
		t.Fatal(err)
	}
	if w.snapshot(t) != before || w.values(t) != held || len(w.entries(t)) != entries {
		t.Errorf("a refusal and a save of nothing wrote something")
	}

	if err := save(t, map[string]any{"cost_centre": "Ortho"}); err != nil {
		t.Fatal(err)
	}
	if said := w.lastSaid(t); said !=
		`customer Dana Whitlock customers.changed {"fields":["Cost centre"],"name":"Harbor & Pine Dental"}` {
		t.Errorf("the trail says %s", said)
	}
	shown, err := w.svc.PortalFields(t.Context(), *c)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range shown {
		got = append(got, fmt.Sprintf("%s=%s %v", f.Name, f.Value, f.CustomerEdits))
	}
	if want := []string{"Cost centre=Ortho true", "Sales region= false"}; !slices.Equal(got, want) {
		t.Errorf("the portal shows %q, want %q", got, want)
	}
}

// values is what every record holds in the fields, as text.
func (w *world) values(t *testing.T) string {
	t.Helper()
	var rows []models.CustomValue
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%+v", rows)
}

// Each statement the fields add to a customer's form and to their Company
// card, failed in turn, is an error that says what was being done, and
// leaves the customers, what they hold and the trail as they were.
func TestEveryStatementOfTheFieldsThatFailsChangesNothing(t *testing.T) {
	values := map[string]any{"account_manager": "Priya Nair"}
	add := func(t *testing.T, w *world, _ *models.Customer) error {
		in := customers.Input{Name: "Birchwood Books", Email: "hello@birchwood.example"}
		in.Fields = entered(t, values)
		_, err := w.svc.Add(t.Context(), sam, in)
		return err
	}
	change := func(t *testing.T, w *world, c *models.Customer) error {
		in := harbor()
		in.Fields = entered(t, map[string]any{"account_manager": "Sam Ortiz"})
		_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
		return err
	}
	company := func(t *testing.T, w *world, c *models.Customer) error {
		in := card()
		in.Fields = entered(t, map[string]any{"account_manager": "Sam Ortiz"})
		_, err := w.svc.ChangeCompany(t.Context(), audit.Contact(*c), c.Slug, in)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(t *testing.T, w *world, c *models.Customer) error
		says  string
	}{
		{"add: the fields", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, add,
			"read the custom fields on customers"},
		{"add: what they hold", testsupport.Fault{Op: testsupport.Create, Table: "custom_values"}, add,
			"keep what Account manager holds"},
		{"add: what is required", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 1}, add,
			"read the custom fields on customers"},
		{"change: the fields", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, change,
			"read the custom fields on customers"},
		{"change: what they hold", testsupport.Fault{Op: testsupport.Update, Table: "custom_values"}, change,
			"keep what Account manager holds"},
		{"change: what is required", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 1},
			change, "read the custom fields on customers"},
		{"the company card: the fields", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, company,
			"read the custom fields on customers"},
		{"the company card: what is required", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 1},
			company, "read the custom fields on customers"},
		{"the portal's fields", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"},
			func(t *testing.T, w *world, c *models.Customer) error {
				_, err := w.svc.PortalFields(t.Context(), *c)
				return err
			}, "read the custom fields on customers"},
		{"reading what they hold", testsupport.Fault{Op: testsupport.Query, Table: "custom_values"},
			func(t *testing.T, w *world, c *models.Customer) error {
				_, err := w.svc.Fields(t.Context(), c.ID)
				return err
			}, "read what the custom fields hold"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, oneCurrency())
			w.fields(t)
			in := harbor()
			in.Fields = entered(t, values)
			c := w.add(t, in)
			before, held := w.snapshot(t), w.values(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, c)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before || w.values(t) != held {
				t.Errorf("the failure changed what was there:\nbefore %s %s\nafter  %s %s", before, held, after,
					w.values(t))
			}
		})
	}
}
