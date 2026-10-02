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

package payments_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// paymentFields adds the business's own fields as Settings › Custom fields
// would: on customers, PO required; on payments, the drawing's Deposit slip,
// a cheque batch required always, a buyer required while the customer's PO
// required is yes, and a yes-or-no field that is required, which always
// holds an answer.
func (w *world) paymentFields(t *testing.T) {
	t.Helper()
	svc := customfields.New(w.db, customfields.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	for _, in := range []customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required"},
		{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Deposit slip", OnPDF: true},
		{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Cheque batch", Required: true},
		{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Buyer", Required: true, RequiredWhen: "po_required"},
		{On: models.FieldOnPayment, Kind: models.FieldYesNo, Name: "Banked", Required: true},
	} {
		if _, err := svc.Add(t.Context(), sam, in); err != nil {
			t.Fatalf("add the field %s: %v", in.Name, err)
		}
	}
}

// entered is values as a form sends them, by variable.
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

// heldValues is how many values the records hold in every field.
func (w *world) heldValues(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.CustomValue{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// held says what a payment's page lists of the fields: each name and what
// it holds, in their order.
func held(fs []customfields.Held) string {
	var b strings.Builder
	for _, h := range fs {
		b.WriteString(h.Name + "=" + h.Value + ";")
	}
	return b.String()
}

// A payment recorded keeps what it holds in the fields on payments, which
// its page lists, every field in its order. One without a field required of
// it is refused, naming the field and why, and nothing of it is recorded:
// not the payment, its number, its shares or its values.
func TestRecordingAPaymentWithTheFields(t *testing.T) {
	w := newWorld(t)
	w.paymentFields(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")

	refused := func(t *testing.T, in payments.Input, field, says string) {
		t.Helper()
		before, values := w.snapshot(t), w.heldValues(t)
		_, err := w.svc.Record(t.Context(), sam, in)
		if e, got := refusal(t, err); e.Code != apierr.CodeValidation || got != field || e.Message != says {
			t.Fatalf("got %s %q %q, want %q under %s", e.Code, got, e.Message, says, field)
		}
		if after := w.snapshot(t); after != before || w.heldValues(t) != values {
			t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
		}
	}
	in := check(c, inv, 50000)
	in.Fields = entered(t, map[string]any{"deposit_slip": "DS-1207"})
	refused(t, in, "fields.cheque_batch", "Cheque batch is required.")
	in.Fields = entered(t, map[string]any{"cheque_batch": []string{"B-7"}})
	refused(t, in, "fields.cheque_batch", "Cheque batch takes text, as a form types it.")

	in.Fields = entered(t, map[string]any{"deposit_slip": " DS-1207 ", "cheque_batch": "B-7"})
	f := w.record(t, in)
	const want = "Deposit slip=DS-1207;Cheque batch=B-7;Buyer=;Banked=;"
	if got := held(f.Fields); got != want {
		t.Errorf("recorded holding %s, want %s", got, want)
	}
	if again, err := w.svc.Get(t.Context(), f.Payment.Number); err != nil || held(again.Fields) != want {
		t.Errorf("its page holds %+v (%v), want %s", again, err, want)
	}

	// The customer's yes makes the buyer required of their next payment.
	if _, err := customfields.Set(t.Context(), w.db, models.FieldOnCustomer, c.ID,
		entered(t, map[string]any{"po_required": "yes"}), now); err != nil {
		t.Fatal(err)
	}
	in = check(c, inv, 20000)
	in.Fields = entered(t, map[string]any{"cheque_batch": "B-8"})
	refused(t, in, "fields.buyer", "Buyer is required: Copperline Logistics's PO required is yes.")
	in.Fields = entered(t, map[string]any{"cheque_batch": "B-8", "buyer": "Ines Duarte", "banked": "yes"})
	if got := held(w.record(t, in).Fields); got != "Deposit slip=;Cheque batch=B-8;Buyer=Ines Duarte;Banked=yes;" {
		t.Errorf("the second holding %s", got)
	}
}

// A customer's open invoices say which of the business's fields a payment
// from them must hold, in their order, for a form that asks for no other:
// each required always, and each required while the customer holds yes in
// the field it depends on, once they do. A yes-or-no field, which always
// holds an answer, and one that is not required are never asked.
func TestTheOpenInvoicesSayWhatAPaymentFromThemMustHold(t *testing.T) {
	w := newWorld(t)
	w.paymentFields(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	tests := []struct {
		name string
		// theirs is what the customer holds in their PO required, "" for
		// nothing.
		theirs string
		want   []string
	}{
		{"before they hold anything", "", []string{"Cheque batch"}},
		{"while they hold no", "no", []string{"Cheque batch"}},
		{"once they hold yes", "yes", []string{"Cheque batch", "Buyer"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.theirs != "" {
				if _, err := customfields.Set(t.Context(), w.db, models.FieldOnCustomer, c.ID,
					entered(t, map[string]any{"po_required": tt.theirs}), now); err != nil {
					t.Fatal(err)
				}
			}
			o, err := w.svc.Open(t.Context(), c.Slug)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range o.Asked {
				if !f.Required || f.Kind == models.FieldYesNo {
					t.Errorf("%s is asked, but is not required or is yes or no", f.Name)
				}
				got = append(got, f.Name)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("asked for %v, want %v", got, tt.want)
			}
		})
	}
}

// A receipt is drawn with what its payment holds in the fields when it is
// drawn: each that holds something, a yes-or-no field always answered, for
// the receipt to print those that show on the PDF. A field that cannot be
// read is an error that says so.
func TestAReceiptWithThePaymentsFields(t *testing.T) {
	w := newWorld(t)
	w.paymentFields(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	in := check(c, w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14"), 50000)
	in.Fields = entered(t, map[string]any{"deposit_slip": "DS-1207", "cheque_batch": "B-7"})
	p := w.record(t, in).Payment
	if _, err := w.svc.Receipt(t.Context(), p.Number); err != nil {
		t.Fatal(err)
	}
	want := []models.SentField{
		{Name: "Deposit slip", Kind: models.FieldText, Value: "DS-1207", OnPDF: true},
		{Name: "Cheque batch", Kind: models.FieldText, Value: "B-7"},
		{Name: "Banked", Kind: models.FieldYesNo, Value: "no"},
	}
	if got := w.paper.drawn[len(w.paper.drawn)-1].Fields; !reflect.DeepEqual(got, want) {
		t.Errorf("the receipt is drawn with %+v\nwant %+v", got, want)
	}

	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"})
		_, err := w.svc.Receipt(t.Context(), p.Number)
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read the custom fields on payments") {
			t.Fatalf("got %v, want the failure, saying what was read", err)
		}
	})
}

// Each statement the fields add to recording a payment, failed in turn, is an
// error that says what was being done, and leaves the payments, their values
// and the trail as they were.
func TestEveryStatementOfAPaymentsFieldsThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the fields", q("custom_fields", 0), "read the custom fields on payments"},
		{"what it holds", q("custom_values", 0), "read what the custom fields hold"},
		{"a value", testsupport.Fault{Op: testsupport.Create, Table: "custom_values"}, "keep what Deposit slip holds"},
		{"what is required", q("custom_fields", 1), "read the custom fields on payments"},
		{"whose yes requires it", q("custom_fields", 2), "read the custom fields on customers"},
		{"reading them back", q("custom_fields", 3), "read the custom fields on payments"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.paymentFields(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			in := check(c, w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14"), 50000)
			in.Fields = entered(t, map[string]any{"deposit_slip": "DS-1207", "cheque_batch": "B-7"})
			before, values := w.snapshot(t), w.heldValues(t)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.Record(t.Context(), sam, in)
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
