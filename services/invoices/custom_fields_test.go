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

package invoices_test

import (
	"context"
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
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// ownFields adds the business's own fields as Settings › Custom fields
// would: on customers, PO required, which the PDF and the portal show, and
// Account manager, which staff alone see; on invoices, a PO number, shown
// on both and required while the customer's PO required is yes, Wanted by,
// a date on the PDF alone, and a staff note, Batch. It is the service that
// adds them.
func (w *world) ownFields(t *testing.T) *customfields.Service {
	t.Helper()
	svc := customfields.New(w.db, customfields.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	for _, in := range []customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required", OnPDF: true, InPortal: true},
		{
			On: models.FieldOnCustomer, Kind: models.FieldOneOf, Name: "Account manager",
			Choices: []string{"Alex Rivera", "Priya Nair"},
		},
		{
			On: models.FieldOnInvoice, Kind: models.FieldText, Name: "PO number", OnPDF: true, InPortal: true,
			Required: true, RequiredWhen: "po_required",
		},
		{On: models.FieldOnInvoice, Kind: models.FieldDate, Name: "Wanted by", OnPDF: true},
		{On: models.FieldOnInvoice, Kind: models.FieldText, Name: "Batch"},
	} {
		if _, err := svc.Add(t.Context(), sam, in); err != nil {
			t.Fatalf("add the field %s: %v", in.Name, err)
		}
	}
	return svc
}

// typed is values as a form sends them, by variable.
func typed(t *testing.T, values map[string]any) customfields.Entered {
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

// hold has the customer c hold values in their fields, as their form would
// keep them.
func (w *world) hold(t *testing.T, c *models.Customer, values map[string]any) {
	t.Helper()
	if _, err := customfields.Set(t.Context(), w.db, models.FieldOnCustomer, c.ID, typed(t, values), w.clock); err != nil {
		t.Fatal(err)
	}
}

// heldValues is how many values the records hold in every field.
func (w *world) heldValues(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.CustomValue{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// A draft keeps what it holds in the fields on invoices as it is made and
// changed, and gives it back as the editor shows it; a change to the fields
// alone is a change, a field left out keeps what it holds, and deleting the
// draft takes its values with it.
func TestADraftsOwnFields(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.ownFields(t)
	in := redesign(w.kestrel(t))
	in.Fields = typed(t, map[string]any{"po_number": "PO-4471", "wanted_by": "2027-01-15"})
	d := w.make(t, in)
	want := map[string]any{"po_number": "PO-4471", "wanted_by": "2027-01-15"}
	if !maps.Equal(d.Fields, want) {
		t.Fatalf("made holding %v, want %v", d.Fields, want)
	}
	got, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil || !maps.Equal(got.Fields, want) {
		t.Fatalf("read back holding %v (%v), want %v", got.Fields, err, want)
	}

	t.Run("a field changed alone is a change", func(t *testing.T) {
		before := len(w.entries(t))
		in.Fields = typed(t, map[string]any{"batch": "B-7", "wanted_by": ""})
		changed, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"po_number": "PO-4471", "batch": "B-7"}
		if !maps.Equal(changed.Fields, want) {
			t.Errorf("changed holding %v, want %v", changed.Fields, want)
		}
		if all := w.entries(t); len(all) != before+1 || all[len(all)-1].Action != invoices.ActionDraftChanged {
			t.Errorf("the trail has %d entries after %d, want the change", len(all), before)
		}
	})
	t.Run("nothing changed writes nothing", func(t *testing.T) {
		before := w.snapshot(t)
		in.Fields = typed(t, map[string]any{"batch": "B-7"})
		same, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
		if err != nil || same.Fields["batch"] != "B-7" {
			t.Fatalf("changed to the same: %v holding %v", err, same.Fields)
		}
		if after := w.snapshot(t); after != before {
			t.Errorf("a change of nothing wrote:\nbefore %s\nafter  %s", before, after)
		}
	})
	t.Run("a value the field does not take", func(t *testing.T) {
		in.Fields = typed(t, map[string]any{"wanted_by": "soon"})
		_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
		if e, field := refusal(t, err); field != "fields.wanted_by" || e.Message != "Wanted by takes a date, as YYYY-MM-DD." {
			t.Errorf("got %q %q", field, e.Message)
		}
	})
	t.Run("deleting the draft", func(t *testing.T) {
		if err := w.svc.Delete(t.Context(), sam, d.Invoice.ID); err != nil {
			t.Fatal(err)
		}
		if n := w.heldValues(t); n != 0 {
			t.Errorf("%d values left behind", n)
		}
	})
}

// A draft is not sent, nor scheduled, without a field required of it, which
// the refusal names; sent, it keeps what it and its customer held in the
// fields, as a customer is shown them, and a change to a field or a value
// afterwards leaves what it was sent with as it was.
func TestSendingWithTheFields(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	fields := w.ownFields(t)
	c := w.customer(t, "Copperline Logistics", "Burlington", "VT")
	w.hold(t, c, map[string]any{"po_required": "yes", "account_manager": "Priya Nair"})
	in := redesign(c)
	in.Fields = typed(t, map[string]any{"batch": "B-7"})
	d := w.make(t, in)

	const says = "PO number is required: Copperline Logistics's PO required is yes."
	before := w.snapshot(t)
	_, err := w.svc.Send(t.Context(), sam, d.Invoice.ID, letter("billing@copperline.example"))
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "fields.po_number" || e.Message != says {
		t.Fatalf("send: got %s %q %q", e.Code, field, e.Message)
	}
	_, err = w.svc.Schedule(t.Context(), sam, d.Invoice.ID, later("2026-12-09T08:00", "billing@copperline.example"))
	if e, field := refusal(t, err); field != "fields.po_number" || e.Message != says {
		t.Fatalf("schedule: got %q %q", field, e.Message)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusals changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	in.Fields = typed(t, map[string]any{"po_number": "PO-4471"})
	if _, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in); err != nil {
		t.Fatal(err)
	}
	sent := w.send(t, d, "billing@copperline.example")
	wantOwn := []models.SentField{
		{Name: "PO number", Kind: models.FieldText, Value: "PO-4471", OnPDF: true, InPortal: true},
		{Name: "Batch", Kind: models.FieldText, Value: "B-7"},
	}
	wantTheirs := []models.SentField{
		{Name: "PO required", Kind: models.FieldYesNo, Value: "yes", OnPDF: true, InPortal: true},
	}
	kept := func(t *testing.T) *models.SentAs {
		t.Helper()
		var inv models.Invoice
		if err := w.db.Take(&inv, d.Invoice.ID).Error; err != nil {
			t.Fatal(err)
		}
		return inv.SentAs
	}
	if a := kept(t); said(t, a.Fields) != said(t, wantOwn) || said(t, a.CustomerFields) != said(t, wantTheirs) {
		t.Fatalf("sent with %s and %s,\nwant %s and %s", said(t, a.Fields), said(t, a.CustomerFields),
			said(t, wantOwn), said(t, wantTheirs))
	}
	if sent.Invoice.SentAs == nil || len(sent.Invoice.SentAs.Fields) != 2 {
		t.Errorf("the invoice sent says %+v", sent.Invoice.SentAs)
	}

	// What was sent stays as it was sent.
	listed, err := fields.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range listed {
		if f.VarName == "po_number" {
			if _, err := fields.Change(t.Context(), sam, f.ID, customfields.Input{Name: "Purchase order"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.hold(t, c, map[string]any{"po_required": "no"})
	if a := kept(t); said(t, a.Fields) != said(t, wantOwn) || said(t, a.CustomerFields) != said(t, wantTheirs) {
		t.Errorf("changed afterwards to %s and %s", said(t, a.Fields), said(t, a.CustomerFields))
	}
}

// A yes-or-no field holding nothing is sent as no, and a customer field
// staff alone see, or one holding nothing, is not kept with what was sent:
// only what a customer is shown is.
func TestWhatASentInvoiceKeepsOfTheFields(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.ownFields(t)
	c := w.kestrel(t)
	w.hold(t, c, map[string]any{"account_manager": "Priya Nair"})
	d := w.make(t, redesign(c))
	w.send(t, d, "billing@kestrel.example")
	var inv models.Invoice
	if err := w.db.Take(&inv, d.Invoice.ID).Error; err != nil {
		t.Fatal(err)
	}
	want := `[{"name":"PO required","kind":"yes_no","value":"no","on_pdf":true,"in_portal":true}]`
	if got := said(t, inv.SentAs.CustomerFields); got != want || len(inv.SentAs.Fields) != 0 {
		t.Errorf("sent with %s and %s, want only %s", said(t, inv.SentAs.Fields), got, want)
	}
}

// A scheduled send of a draft that lacks a field required of it by the time
// it goes is not made, and says why, as any other refused send is.
func TestAScheduledSendWithoutARequiredField(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.ownFields(t)
	c := w.kestrel(t)
	d := w.make(t, redesign(c))
	w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")
	w.hold(t, c, map[string]any{"po_required": "yes"})
	w.clock = tomorrow
	if _, err := w.svc.SendDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	sends := w.scheduled(t)
	if len(sends) != 1 || sends[0].FailedAt == nil ||
		sends[0].Problem != "PO number is required: Kestrel Law's PO required is yes." {
		t.Errorf("the scheduled sends are %+v", sends)
	}
}

// Coming up opens a scheduled draft's email, and a run's, with the invoice
// it would carry as the send would keep it now, holding what it and its
// customer hold in the fields: a run's invoice, not made yet, holds nothing
// in its own. Either one a field required of it would refuse is refused so,
// saying why, as its send would be; and a field that cannot be read is an
// error that says so.
func TestComingUpWithTheFields(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.ownFields(t)
	c := w.kestrel(t)
	in := redesign(c)
	in.Fields = typed(t, map[string]any{"wanted_by": "2027-01-15", "batch": "B-7"})
	d := w.schedule(t, w.make(t, in), "2026-12-09T08:00", "billing@kestrel.example")
	run := careRun()
	run.On = "2026-12-15"
	at := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	draft := func(ctx context.Context) (invoices.ComingEmail, error) {
		return w.svc.ComingInvoice(ctx, d.Invoice.ID, 14*24*time.Hour)
	}
	ran := func(ctx context.Context) (invoices.ComingEmail, error) { return w.svc.ComingRun(ctx, *c, run, at) }

	theirs := `[{"name":"PO required","kind":"yes_no","value":"no","on_pdf":true,"in_portal":true}]`
	tests := []struct {
		name string
		open func(ctx context.Context) (invoices.ComingEmail, error)
		own  string
	}{
		{"a scheduled draft", draft, `[{"name":"Wanted by","kind":"date","value":"2027-01-15","on_pdf":true},` +
			`{"name":"Batch","kind":"text","value":"B-7"}]`},
		{"a run", ran, "null"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.open(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if as := got.Invoice.SentAs; said(t, as.Fields) != tt.own || said(t, as.CustomerFields) != theirs {
				t.Errorf("opened holding %s and %s,\nwant %s and %s", said(t, as.Fields), said(t, as.CustomerFields),
					tt.own, theirs)
			}
			for i, says := range []string{"read the custom fields on invoices", "read the custom fields on customers",
				"read the custom fields on invoices", "read the custom fields on customers"} {
				t.Run(fmt.Sprintf("failing at read %d", i), func(t *testing.T) {
					testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: i})
					if _, err := tt.open(t.Context()); !errors.Is(err, testsupport.ErrInjected) ||
						!strings.Contains(err.Error(), says) {
						t.Errorf("got %v, want the failure, saying %q", err, says)
					}
				})
			}
		})
	}

	w.hold(t, c, map[string]any{"po_required": "yes"})
	for _, tt := range tests {
		t.Run(tt.name+" refused", func(t *testing.T) {
			_, err := tt.open(t.Context())
			if e, field := refusal(t, err); field != "fields.po_number" ||
				e.Message != "PO number is required: Kestrel Law's PO required is yes." {
				t.Errorf("got %v under %s", err, field)
			}
		})
	}
}

// A sent invoice's page says which of the business's own fields a payment
// towards it must hold, from its customer, for the window that records one
// to ask for them: each required always, and each required while the
// customer's PO required is yes, only then. One that may be left empty is
// not asked for there.
func TestWhatAPaymentTowardsItMustHold(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	fields := w.ownFields(t)
	for _, in := range []customfields.Input{
		{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Deposit slip"},
		{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Cheque batch", Required: true},
		{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Buyer", Required: true, RequiredWhen: "po_required"},
	} {
		if _, err := fields.Add(t.Context(), sam, in); err != nil {
			t.Fatal(err)
		}
	}
	c := w.kestrel(t)
	sent := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	names := func(s *invoices.Sent) []string {
		out := []string{}
		for _, f := range s.PaymentFields {
			out = append(out, f.Name)
		}
		return out
	}
	if got := names(sent); !slices.Equal(got, []string{"Cheque batch"}) {
		t.Errorf("asks for %q, want the cheque batch alone", got)
	}
	w.hold(t, c, map[string]any{"po_required": "yes"})
	again, err := w.svc.Sent(t.Context(), *sent.Invoice.Number)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(again); !slices.Equal(got, []string{"Cheque batch", "Buyer"}) {
		t.Errorf("with PO required, asks for %q, want the buyer too", got)
	}
}

// Each statement the fields add to making, changing, reading, deleting,
// scheduling and sending a draft, failed in turn, is an error that says what
// was being done, and leaves the invoices, their values and the trail as
// they were.
func TestEveryStatementOfADraftsFieldsThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string) testsupport.Fault { return testsupport.Fault{Op: o, Table: table} }
	withFields := func(c *models.Customer, values map[string]any) func(t *testing.T) invoices.Input {
		return func(t *testing.T) invoices.Input {
			in := redesign(c)
			in.Fields = typed(t, values)
			return in
		}
	}
	type call func(t *testing.T, w *world, d *invoices.Draft) error
	create := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Create(t.Context(), sam, withFields(&d.Customer, map[string]any{"batch": "B-8"})(t))
		return err
	}
	change := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, withFields(&d.Customer, map[string]any{"batch": "B-8"})(t))
		return err
	}
	get := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Get(t.Context(), d.Invoice.ID)
		return err
	}
	del := func(t *testing.T, w *world, d *invoices.Draft) error {
		return w.svc.Delete(t.Context(), sam, d.Invoice.ID)
	}
	send := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Send(t.Context(), sam, d.Invoice.ID, letter("billing@kestrel.example"))
		return err
	}
	schedule := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Schedule(t.Context(), sam, d.Invoice.ID, later("2026-12-09T08:00", "billing@kestrel.example"))
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"create: the fields", q("custom_fields", 0), create, "read the custom fields on invoices"},
		{"create: a value", op(testsupport.Create, "custom_values"), create, "keep what Batch holds"},
		{"create: reading them back", q("custom_fields", 1), create, "read the custom fields on invoices"},
		{"change: the fields", q("custom_fields", 0), change, "read the custom fields on invoices"},
		{"change: a value", op(testsupport.Update, "custom_values"), change, "keep what Batch holds"},
		{"change: reading them back", q("custom_fields", 1), change, "read the custom fields on invoices"},
		{"get: what it holds", q("custom_fields", 0), get, "read the custom fields on invoices"},
		{"delete: what it holds", op(testsupport.Delete, "custom_values"), del,
			"take away what the invoice's custom fields hold"},
		{"send: what is required", q("custom_fields", 0), send, "read the custom fields on invoices"},
		{"send: whose yes requires it", q("custom_fields", 1), send, "read the custom fields on customers"},
		{"send: what it holds", q("custom_fields", 2), send, "read the custom fields on invoices"},
		{"send: what the customer holds", q("custom_fields", 3), send, "read the custom fields on customers"},
		{"send: what its email says", q("custom_fields", 4), send, "read the custom fields in emails"},
		{"send: what a payment must hold", q("custom_fields", 5), send, "read the custom fields on payments"},
		{"schedule: what is required", q("custom_fields", 0), schedule, "read the custom fields on invoices"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			w.ownFields(t)
			c := w.kestrel(t)
			d := w.make(t, withFields(c, map[string]any{"batch": "B-7"})(t))
			before := w.snapshot(t)
			values := w.heldValues(t)
			w.clock = now.Add(time.Hour)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, d)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before || w.heldValues(t) != values {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
