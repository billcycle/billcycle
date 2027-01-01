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

package quotes_test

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
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// ownFields adds the business's own fields as Settings › Custom fields
// would: on customers, PO required, which the PDF and the portal show; on
// quotes, a PO number, shown on both and required while the customer's PO
// required is yes, Wanted by, a date on the PDF alone, and a staff note,
// Batch.
func (w *world) ownFields(t *testing.T) {
	t.Helper()
	svc := customfields.New(w.db, customfields.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	for _, in := range []customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required", OnPDF: true, InPortal: true},
		{
			On: models.FieldOnQuote, Kind: models.FieldText, Name: "PO number", OnPDF: true, InPortal: true,
			Required: true, RequiredWhen: "po_required",
		},
		{On: models.FieldOnQuote, Kind: models.FieldDate, Name: "Wanted by", OnPDF: true},
		{On: models.FieldOnQuote, Kind: models.FieldText, Name: "Batch"},
	} {
		if _, err := svc.Add(t.Context(), w.as("sam"), in); err != nil {
			t.Fatalf("add the field %s: %v", in.Name, err)
		}
	}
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
func (w *world) hold(t *testing.T, c models.Customer, values map[string]any) {
	t.Helper()
	if _, err := customfields.Set(t.Context(), w.db, models.FieldOnCustomer, c.ID, typed(t, values), w.clock); err != nil {
		t.Fatal(err)
	}
}

// heldValues is how many values the records hold in every field, with what
// each holds.
func (w *world) heldValues(t *testing.T) string {
	t.Helper()
	var rows []models.CustomValue
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := fmt.Sprint(len(rows))
	for _, r := range rows {
		out += " " + r.Value
	}
	return out
}

// A quote keeps what it holds in the fields on quotes as it is made and
// changed, and gives it back as the editor shows it; a change to the fields
// alone is a change, one to nothing writes nothing, and deleting the draft
// takes its values with it.
func TestAQuotesOwnFields(t *testing.T) {
	w := newWorld(t)
	w.ownFields(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	in := store(c)
	in.Fields = typed(t, map[string]any{"po_number": "PO-4471", "wanted_by": "2027-01-15"})
	o := w.create(t, w.as("sam"), in)
	want := map[string]any{"po_number": "PO-4471", "wanted_by": "2027-01-15"}
	if !maps.Equal(o.Fields, want) {
		t.Fatalf("made holding %v, want %v", o.Fields, want)
	}
	got, err := w.svc.Get(t.Context(), o.Quote.Number)
	if err != nil || !maps.Equal(got.Fields, want) {
		t.Fatalf("read back holding %v (%v), want %v", got.Fields, err, want)
	}

	t.Run("a field changed alone is a change", func(t *testing.T) {
		in.Fields = typed(t, map[string]any{"batch": "B-7", "wanted_by": ""})
		changed, err := w.svc.Change(t.Context(), w.as("sam"), o.Quote.Number, in)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"po_number": "PO-4471", "batch": "B-7"}
		if !maps.Equal(changed.Fields, want) {
			t.Errorf("changed holding %v, want %v", changed.Fields, want)
		}
		if got := w.trail(t); !slices.Equal(got, []string{"quotes.draft_made QUO-2026-0001",
			"quotes.draft_changed QUO-2026-0001"}) {
			t.Errorf("the trail says %v", got)
		}
	})
	t.Run("nothing changed writes nothing", func(t *testing.T) {
		before := w.sendRows(t) + w.heldValues(t)
		in.Fields = typed(t, map[string]any{"batch": "B-7"})
		same, err := w.svc.Change(t.Context(), w.as("sam"), o.Quote.Number, in)
		if err != nil || same.Fields["batch"] != "B-7" {
			t.Fatalf("changed to the same: %v holding %v", err, same.Fields)
		}
		if after := w.sendRows(t) + w.heldValues(t); after != before {
			t.Errorf("a change of nothing wrote %s, from %s", after, before)
		}
	})
	t.Run("a value the field does not take", func(t *testing.T) {
		in.Fields = typed(t, map[string]any{"wanted_by": "soon"})
		_, err := w.svc.Change(t.Context(), w.as("sam"), o.Quote.Number, in)
		if fieldOf(err) != "fields.wanted_by" || !isCode(err, apierr.CodeValidation) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("deleting the draft", func(t *testing.T) {
		if err := w.svc.Delete(t.Context(), w.as("sam"), o.Quote.Number); err != nil {
			t.Fatal(err)
		}
		if got := w.heldValues(t); got != "0" {
			t.Errorf("values left behind: %s", got)
		}
	})
}

// A quote is not sent without a field required of it, which the refusal
// names, unless the editor sending it fills it in; sent, it keeps what it and
// its customer held in the fields, as a customer is shown them, and sent
// again, what they hold then.
func TestSendingAQuoteWithTheFields(t *testing.T) {
	w := newWorld(t)
	w.ownFields(t)
	c := w.customer(t, "Copperline Logistics", "Burlington", "USD")
	w.hold(t, c, map[string]any{"po_required": "yes"})
	in := store(c)
	in.Fields = typed(t, map[string]any{"batch": "B-7"})
	o := w.create(t, w.as("sam"), in)

	before := w.sendRows(t) + w.heldValues(t)
	_, err := w.svc.Send(t.Context(), w.as("sam"), o.Quote.Number, letter("owner@copperline.example"))
	if e, ok := apierr.As(err); !ok || fieldOf(err) != "fields.po_number" ||
		e.Message != "PO number is required: Copperline Logistics's PO required is yes." {
		t.Fatalf("got %v", err)
	}
	// The editor's changes are not kept by a send refused.
	in.Fields = typed(t, map[string]any{"batch": "B-8"})
	send := letter("owner@copperline.example")
	send.Quote = &in
	if _, err := w.svc.Send(t.Context(), w.as("sam"), o.Quote.Number, send); fieldOf(err) != "fields.po_number" {
		t.Fatalf("sent from the editor without one: %v", err)
	}
	if after := w.sendRows(t) + w.heldValues(t); after != before {
		t.Errorf("the refusals left %s, from %s", after, before)
	}

	in.Fields = typed(t, map[string]any{"po_number": "PO-4471"})
	sent, err := w.svc.Send(t.Context(), w.as("sam"), o.Quote.Number, send)
	if err != nil {
		t.Fatal(err)
	}
	wantOwn := `[{"name":"PO number","kind":"text","value":"PO-4471","on_pdf":true,"in_portal":true},` +
		`{"name":"Batch","kind":"text","value":"B-7"}]`
	wantTheirs := `[{"name":"PO required","kind":"yes_no","value":"yes","on_pdf":true,"in_portal":true}]`
	kept := w.fresh(t, o.Quote.Number).SentAs
	if got, theirs := jsonOf(t, kept.Fields), jsonOf(t, kept.CustomerFields); got != wantOwn || theirs != wantTheirs {
		t.Fatalf("sent with %s and %s,\nwant %s and %s", got, theirs, wantOwn, wantTheirs)
	}
	if want := map[string]any{"po_number": "PO-4471", "batch": "B-7"}; !maps.Equal(sent.Fields, want) {
		t.Errorf("sent holding %v, want %v", sent.Fields, want)
	}

	// Sent again, it keeps what it holds then.
	w.hold(t, c, map[string]any{"po_required": "no"})
	w.sent(t, o.Quote.Number, "owner@copperline.example")
	want := `[{"name":"PO required","kind":"yes_no","value":"no","on_pdf":true,"in_portal":true}]`
	if got := jsonOf(t, w.fresh(t, o.Quote.Number).SentAs.CustomerFields); got != want {
		t.Errorf("sent again with %s, want %s", got, want)
	}
}

// A draft's PDF is drawn with what it and its customer hold in the fields
// now, as sending it now would keep them; a quote sent, with what it kept,
// whatever either holds after.
func TestAQuotesPDFWithTheFields(t *testing.T) {
	w := newWorld(t)
	w.ownFields(t)
	c := w.customer(t, "Copperline Logistics", "Burlington", "USD")
	in := store(c)
	in.Fields = typed(t, map[string]any{"wanted_by": "2027-01-15", "batch": "B-7"})
	o := w.create(t, w.as("sam"), in)
	drawn := func(t *testing.T) (string, string) {
		t.Helper()
		if _, err := w.svc.PDF(t.Context(), o.Quote.Number); err != nil {
			t.Fatal(err)
		}
		d := w.lastDrawn(t)
		return jsonOf(t, d.Fields), jsonOf(t, d.CustomerFields)
	}
	wantOwn := `[{"name":"Wanted by","kind":"date","value":"2027-01-15","on_pdf":true},` +
		`{"name":"Batch","kind":"text","value":"B-7"}]`
	wantTheirs := `[{"name":"PO required","kind":"yes_no","value":"no","on_pdf":true,"in_portal":true}]`
	if own, theirs := drawn(t); own != wantOwn || theirs != wantTheirs {
		t.Fatalf("the draft is drawn with %s and %s,\nwant %s and %s", own, theirs, wantOwn, wantTheirs)
	}

	w.sent(t, o.Quote.Number, "owner@copperline.example")
	w.hold(t, c, map[string]any{"po_required": "yes"})
	if _, err := customfields.Set(t.Context(), w.db, models.FieldOnQuote, o.Quote.ID,
		typed(t, map[string]any{"wanted_by": "2027-02-01"}), w.clock); err != nil {
		t.Fatal(err)
	}
	if own, theirs := drawn(t); own != wantOwn || theirs != wantTheirs {
		t.Errorf("the quote sent is drawn with %s and %s,\nwant %s and %s", own, theirs, wantOwn, wantTheirs)
	}
}

// jsonOf is v as JSON, which compares the way a test reads it.
func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Each statement the fields add to making, changing, reading, drawing,
// deleting and sending a quote, failed in turn, is an error that says what
// was being done, and leaves the quotes, their values and the trail as they
// were.
func TestEveryStatementOfAQuotesFieldsThatFailsChangesNothing(t *testing.T) {
	q, on := queryFault, opFault
	withFields := func(t *testing.T, values map[string]any) quotes.Input {
		in := store(models.Customer{Slug: "northwind-cycles"})
		in.Fields = typed(t, values)
		return in
	}
	create := func(ctx context.Context, t *testing.T, w *world) error {
		_, err := w.svc.Create(ctx, w.as("sam"), withFields(t, map[string]any{"batch": "B-8"}))
		return err
	}
	change := func(ctx context.Context, t *testing.T, w *world) error {
		_, err := w.svc.Change(ctx, w.as("sam"), "QUO-2026-0001", withFields(t, map[string]any{"batch": "B-8"}))
		return err
	}
	get := func(ctx context.Context, _ *testing.T, w *world) error {
		_, err := w.svc.Get(ctx, "QUO-2026-0001")
		return err
	}
	del := func(ctx context.Context, _ *testing.T, w *world) error {
		return w.svc.Delete(ctx, w.as("sam"), "QUO-2026-0001")
	}
	send := func(ctx context.Context, _ *testing.T, w *world) error {
		_, err := w.svc.Send(ctx, w.as("sam"), "QUO-2026-0001", letter("owner@northwind-cycles.example"))
		return err
	}
	pdfOf := func(ctx context.Context, _ *testing.T, w *world) error {
		_, err := w.svc.PDF(ctx, "QUO-2026-0001")
		return err
	}
	fromEditor := func(ctx context.Context, t *testing.T, w *world) error {
		in := withFields(t, map[string]any{"batch": "B-8"})
		s := letter("owner@northwind-cycles.example")
		s.Quote = &in
		_, err := w.svc.Send(ctx, w.as("sam"), "QUO-2026-0001", s)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(ctx context.Context, t *testing.T, w *world) error
		says  string
	}{
		{"create: the fields", q("custom_fields", 0), create, "read the custom fields on quotes"},
		{"create: a value", on(testsupport.Create, "custom_values", 0), create, "keep what Batch holds"},
		{"create: reading them back", q("custom_fields", 1), create, "read the custom fields on quotes"},
		{"change: the fields", q("custom_fields", 0), change, "read the custom fields on quotes"},
		{"change: a value", on(testsupport.Update, "custom_values", 0), change, "keep what Batch holds"},
		{"change: reading them back", q("custom_fields", 1), change, "read the custom fields on quotes"},
		{"get: what it holds", q("custom_fields", 0), get, "read the custom fields on quotes"},
		{"delete: what it holds", on(testsupport.Delete, "custom_values", 0), del,
			"take away what the quote's custom fields hold"},
		{"send: what is required", q("custom_fields", 0), send, "read the custom fields on quotes"},
		{"send: whose yes requires it", q("custom_fields", 1), send, "read the custom fields on customers"},
		{"send: reading it to work out", q("custom_fields", 2), send, "read the custom fields on quotes"},
		{"send: what it holds", q("custom_fields", 3), send, "read the custom fields on quotes"},
		{"send: what the customer holds", q("custom_fields", 4), send, "read the custom fields on customers"},
		{"send: what its email says", q("custom_fields", 5), send, "read the custom fields in emails"},
		{"send: reading it back", q("custom_fields", 6), send, "read the custom fields on quotes"},
		{"pdf: what the draft holds", q("custom_fields", 1), pdfOf, "read the custom fields on quotes"},
		{"pdf: what the customer holds", q("custom_fields", 2), pdfOf, "read the custom fields on customers"},
		{"send from the editor: the fields", q("custom_fields", 0), fromEditor, "read the custom fields on quotes"},
		{"send from the editor: a value", on(testsupport.Update, "custom_values", 0), fromEditor,
			"keep what Batch holds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.ownFields(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			in := store(c)
			in.Fields = typed(t, map[string]any{"batch": "B-7"})
			w.create(t, w.as("sam"), in)
			before := w.sendRows(t) + w.heldValues(t)
			w.clock = now.Add(time.Hour)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t.Context(), t, w)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.sendRows(t) + w.heldValues(t); after != before {
				t.Errorf("a failed statement left %s, from %s", after, before)
			}
		})
	}
}
