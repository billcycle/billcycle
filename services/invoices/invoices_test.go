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
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// A draft is saved with its lines, its taxes and its totals, in its
// customer's currency, with no number until it is sent; the trail says who
// made it, about the draft and its customer.
func TestCreate(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	p := w.product(t, "design-day", "Design, one day", 120000, false)

	d := w.make(t, redesign(c))
	inv := d.Invoice
	if inv.ID == 0 || inv.CustomerID != c.ID || inv.Status != models.InvoiceDraft || inv.Number != nil || inv.Currency != "USD" {
		t.Errorf("made %+v", inv)
	}
	if inv.Subtotal != 219600 || inv.TaxTotal != 7812 || inv.Total != 227412 {
		t.Errorf("totals %d + %d = %d", inv.Subtotal, inv.TaxTotal, inv.Total)
	}
	if inv.CreatedBy != "Sam Ortiz" || !inv.CreatedAt.Equal(now) || !inv.UpdatedAt.Equal(now) {
		t.Errorf("made by %q at %v, saved %v", inv.CreatedBy, inv.CreatedAt, inv.UpdatedAt)
	}
	if d.Customer.ID != c.ID || d.Products[p.ID] != "design-day" || len(d.Products) != 1 {
		t.Errorf("customer %d, products %v", d.Customer.ID, d.Products)
	}
	if d.Lines[0].ProductID == nil || *d.Lines[0].ProductID != p.ID || d.Lines[1].ProductID != nil {
		t.Errorf("the first line is from product %v, the second %v", d.Lines[0].ProductID, d.Lines[1].ProductID)
	}
	wantTaxes := []string{"1 state VT/ 6000 on 111600 = 6696", "2 local VT/Burlington 1000 on 111600 = 1116"}
	if got := taxWords(d.Taxes); !slices.Equal(got, wantTaxes) {
		t.Errorf("taxes %q, want %q", got, wantTaxes)
	}

	// What was returned is what was kept.
	got, err := w.svc.Get(t.Context(), inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saidUTC(t, got) != saidUTC(t, d) {
		t.Errorf("read back\n%s\nwant\n%s", saidUTC(t, got), saidUTC(t, d))
	}

	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != invoices.ActionDraftMade || e.Customer == nil || *e.Customer != c.ID ||
		said(t, e.Details) != `{"currency":"USD","title":"Website redesign","total":227412}` {
		t.Errorf("recorded %+v", e)
	}
	var subject models.Activity
	if err := w.db.Last(&subject).Error; err != nil {
		t.Fatal(err)
	}
	if subject.SubjectKind != models.SubjectInvoice || subject.SubjectID == nil || *subject.SubjectID != inv.ID {
		t.Errorf("about %s %v, want the draft", subject.SubjectKind, subject.SubjectID)
	}
}

// A draft is to a customer on the lists, and its lines name products there
// are; nothing is saved otherwise.
func TestCreateRefuses(t *testing.T) {
	tests := []struct {
		name  string
		in    func(t *testing.T, w *world) invoices.Input
		field string
		says  string
	}{
		{"to nobody", func(t *testing.T, w *world) invoices.Input {
			return redesign(&models.Customer{Slug: " "})
		}, "customer", "Choose who the invoice is to."},
		{"to a customer nobody has", func(t *testing.T, w *world) invoices.Input {
			return redesign(&models.Customer{Slug: "nobody"})
		}, "customer", `There is no customer "nobody".`},
		{"to an archived customer", func(t *testing.T, w *world) invoices.Input {
			return redesign(w.customer(t, "Old Mill", "Burlington", "VT", func(c *models.Customer) { c.ArchivedAt = &now }))
		}, "customer", "Old Mill is archived: bring them back to bill them."},
		{"from a product nobody has", func(t *testing.T, w *world) invoices.Input {
			return redesign(w.kestrel(t))
		}, "lines.0.product", `There is no product "design-day".`},
		{"with a line that cannot be kept", func(t *testing.T, w *world) invoices.Input {
			in := redesign(w.kestrel(t))
			in.Lines[0].Quantity = 0
			return in
		}, "lines.0.quantity", "A quantity is above 0, and a million at most."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := tt.in(t, w)
			before := w.snapshot(t)
			_, err := w.svc.Create(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s), want %q (%s)", e.Code, e.Message, field, tt.says, tt.field)
			}
			if w.snapshot(t) != before {
				t.Error("a refused draft was saved")
			}
		})
	}
}

// A product archived since it was put on a line still names the line, so
// that a draft written before keeps it; two lines from one product are
// found once.
func TestALineFromAnArchivedProduct(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	p := w.product(t, "design-day", "Design, one day", 120000, false)
	if err := w.db.Model(p).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	in := redesign(c)
	in.Lines[1].Product = "design-day"
	d := w.make(t, in)
	if *d.Lines[0].ProductID != p.ID || *d.Lines[1].ProductID != p.ID || len(d.Products) != 1 {
		t.Errorf("lines from %v and %v, products %v", d.Lines[0].ProductID, d.Lines[1].ProductID, d.Products)
	}
	got, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Products[p.ID] != "design-day" || len(got.Products) != 1 {
		t.Errorf("read back products %v", got.Products)
	}
}

// Saving a draft replaces what it says, its lines and its taxes, and works
// out its totals again; the trail says what it came to before when that
// changed.
func TestChange(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(c))

	w.clock = now.Add(time.Hour)
	in := redesign(c)
	in.Title = "Website redesign, first half"
	in.Lines = []invoices.LineInput{in.Lines[1], item("Setup", 2000, 5000, false)}
	got, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	inv := got.Invoice
	if inv.ID != d.Invoice.ID || inv.Title != "Website redesign, first half" || inv.Subtotal != 134000 ||
		inv.TaxTotal != 8680 || inv.Total != 142680 || !inv.UpdatedAt.Equal(w.clock) || !inv.CreatedAt.Equal(now) ||
		inv.CreatedBy != "Sam Ortiz" || inv.Status != models.InvoiceDraft || inv.Number != nil {
		t.Errorf("saved %+v", inv)
	}
	if want := []string{"1 item Desktop workstation 124000", "2 item Setup 10000"}; !slices.Equal(lineWords(got.Lines), want) {
		t.Errorf("lines %q, want %q", lineWords(got.Lines), want)
	}
	read, err := w.svc.Get(t.Context(), inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saidUTC(t, read) != saidUTC(t, got) {
		t.Errorf("read back\n%s\nwant\n%s", saidUTC(t, read), saidUTC(t, got))
	}
	var lines, taxes int64
	w.db.Model(&models.InvoiceLine{}).Count(&lines)
	w.db.Model(&models.InvoiceTax{}).Count(&taxes)
	if lines != 2 || taxes != 2 {
		t.Errorf("%d lines and %d taxes kept, want only the draft's own 2 and 2", lines, taxes)
	}
	e := w.last(t)
	if e.Action != invoices.ActionDraftChanged || *e.Customer != c.ID ||
		said(t, e.Details) != `{"currency":"USD","title":"Website redesign, first half","total":142680,"total_before":227412}` {
		t.Errorf("recorded %+v", e)
	}

	// The same total, saved again with other words, says no total before.
	in.Note = "Half now, half when it is done."
	if _, err := w.svc.Change(t.Context(), sam, inv.ID, in); err != nil {
		t.Fatal(err)
	}
	if e := w.last(t); said(t, e.Details) != `{"currency":"USD","title":"Website redesign, first half","total":142680}` {
		t.Errorf("recorded %v", e.Details)
	}
}

// Saving a draft as it is writes nothing: not its lines, not the time it
// was saved, not the trail.
func TestChangeThatChangesNothing(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(c))
	before := w.snapshot(t)
	w.clock = now.Add(time.Hour)
	got, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, redesign(c))
	if err != nil {
		t.Fatal(err)
	}
	if w.snapshot(t) != before {
		t.Error("a save that changed nothing wrote")
	}
	if saidUTC(t, got) != saidUTC(t, d) {
		t.Errorf("returned\n%s\nwant\n%s", saidUTC(t, got), saidUTC(t, d))
	}
}

// A draft is in reminders unless it is left out, when it is made or later;
// a save that says nothing of it leaves it as it is, and writes nothing.
func TestADraftLeftOutOfReminders(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	on, off := true, false
	if d := w.make(t, redesign(c)); d.Invoice.RemindersOff {
		t.Fatalf("made with nothing said = %+v, want it in reminders", d.Invoice)
	}

	in := redesign(c)
	in.Reminders = &off
	d := w.make(t, in)
	if !d.Invoice.RemindersOff {
		t.Fatalf("made left out = %+v", d.Invoice)
	}
	before := w.snapshot(t)
	got, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, redesign(c))
	if err != nil || !got.Invoice.RemindersOff {
		t.Fatalf("saved saying nothing of it = %+v, %v; want it left out still", got, err)
	}
	if w.snapshot(t) != before {
		t.Error("a save that changed nothing wrote")
	}
	in.Reminders = &on
	if got, err = w.svc.Change(t.Context(), sam, d.Invoice.ID, in); err != nil || got.Invoice.RemindersOff {
		t.Fatalf("put back = %+v, %v", got, err)
	}
}

// Each difference is a change: to any part of the draft, any part of a
// line, or the taxes alone, as when a town's rate moves to the state.
func TestEachDifferenceIsAChange(t *testing.T) {
	tests := []struct {
		name string
		edit func(t *testing.T, w *world, in *invoices.Input)
	}{
		{"who it is to", func(t *testing.T, w *world, in *invoices.Input) {
			in.Customer = w.customer(t, "Birch Books", "Burlington", "VT").Slug
		}},
		{"a recipient", func(_ *testing.T, _ *world, in *invoices.Input) { in.SendTo = []string{"maya@kestrel.example"} }},
		{"the terms", func(_ *testing.T, _ *world, in *invoices.Input) { in.TermsDays = 30 }},
		{"the due date alone", func(_ *testing.T, _ *world, in *invoices.Input) { in.DueOn = "2026-12-24" }},
		{"the date", func(_ *testing.T, _ *world, in *invoices.Input) { in.IssuedOn = "2026-12-09" }},
		{"the terms text", func(_ *testing.T, _ *world, in *invoices.Input) { in.TermsText = "Due in 15 days." }},
		{"left out of reminders", func(_ *testing.T, _ *world, in *invoices.Input) {
			off := false
			in.Reminders = &off
		}},
		{"a line's details", func(_ *testing.T, _ *world, in *invoices.Input) { in.Lines[1].Details = "Two." }},
		{"a line's product", func(_ *testing.T, _ *world, in *invoices.Input) { in.Lines[0].Product = "" }},
		{"a line's product, for another", func(t *testing.T, w *world, in *invoices.Input) {
			w.product(t, "design-week", "Design, one week", 120000, false)
			in.Lines[0].Product = "design-week"
		}},
		{"a line more", func(_ *testing.T, _ *world, in *invoices.Input) {
			in.Lines = append(in.Lines, amountOff(0+1))
		}},
		{"the taxes alone", func(t *testing.T, w *world, _ *invoices.Input) {
			// Vermont down to 5% and Burlington up to 2%: 7% in all, as
			// before, on two lines, as before.
			var region models.TaxRegion
			if err := w.db.Where("region = ?", "VT").Take(&region).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&models.TaxRegionRate{}).Where("region_id = ?", region.ID).Update("rate", 5000).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&models.TaxLocalRate{}).Where("region_id = ?", region.ID).Update("rate", 2000).Error; err != nil {
				t.Fatal(err)
			}
		}},
		{"a tax line fewer", func(t *testing.T, w *world, _ *invoices.Input) {
			if err := w.db.Where("1 = 1").Delete(&models.TaxLocalRate{}).Error; err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			c := w.kestrel(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			d := w.make(t, redesign(c))
			in := redesign(c)
			tt.edit(t, w, &in)
			if _, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in); err != nil {
				t.Fatal(err)
			}
			if e := w.last(t); e.Action != invoices.ActionDraftChanged {
				t.Errorf("last entry %s, want the change", e.Action)
			}
		})
	}
}

// Only a draft is changed or deleted, and only one there is.
func TestOnlyADraftChanges(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	sent := w.make(t, redesign(c))
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", sent.Invoice.ID).
		Updates(map[string]any{"status": "sent", "number": "INV-2026-0001"}).Error; err != nil {
		t.Fatal(err)
	}
	before := w.snapshot(t)
	tests := []struct {
		name string
		do   func(id uint64) error
	}{
		{"change", func(id uint64) error {
			_, err := w.svc.Change(t.Context(), sam, id, redesign(c))
			return err
		}},
		{"delete", func(id uint64) error { return w.svc.Delete(t.Context(), sam, id) }},
	}
	for _, tt := range tests {
		t.Run(tt.name+" a sent invoice", func(t *testing.T) {
			e, _ := refusal(t, tt.do(sent.Invoice.ID))
			if e.Code != apierr.CodeConflict || e.Message != "This invoice was sent, and is kept as it was sent." {
				t.Errorf("refused %s %q", e.Code, e.Message)
			}
		})
		t.Run(tt.name+" a draft nobody has", func(t *testing.T) {
			e, _ := refusal(t, tt.do(9999))
			if e.Code != apierr.CodeNotFound || e.Message != "There is no draft invoice 9999." {
				t.Errorf("refused %s %q", e.Code, e.Message)
			}
		})
	}
	t.Run("read a sent invoice as a draft", func(t *testing.T) {
		_, err := w.svc.Get(t.Context(), sent.Invoice.ID)
		if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
			t.Errorf("refused %s %q", e.Code, e.Message)
		}
	})
	t.Run("change to a customer that cannot be billed", func(t *testing.T) {
		in := redesign(c)
		in.Customer = ""
		_, err := w.svc.Change(t.Context(), sam, sent.Invoice.ID, in)
		if _, field := refusal(t, err); field != "customer" {
			t.Errorf("refused %v", err)
		}
	})
	if w.snapshot(t) != before {
		t.Error("a refusal wrote")
	}
}

// Deleting a draft takes its lines and taxes with it, and the trail keeps
// what it was.
func TestDelete(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	gone := w.make(t, redesign(c))
	kept := w.make(t, redesign(c))
	if err := w.svc.Delete(t.Context(), sam, gone.Invoice.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Get(t.Context(), gone.Invoice.ID); err == nil {
		t.Error("the deleted draft is still there")
	}
	var lines, taxes []string
	w.db.Model(&models.InvoiceLine{}).Distinct().Pluck("invoice_id", &lines)
	w.db.Model(&models.InvoiceTax{}).Distinct().Pluck("invoice_id", &taxes)
	want := []string{fmt.Sprint(kept.Invoice.ID)}
	if !slices.Equal(lines, want) || !slices.Equal(taxes, want) {
		t.Errorf("lines of %v and taxes of %v kept, want only the other draft's", lines, taxes)
	}
	e := w.last(t)
	if e.Action != invoices.ActionDraftDeleted || *e.Customer != c.ID ||
		said(t, e.Details) != `{"currency":"USD","title":"Website redesign","total":227412}` {
		t.Errorf("recorded %+v", e)
	}
}

// Saves of one draft at the same moment each replace all of its lines in
// turn: it ends with one save's lines, never some of each, and the trail has
// every save.
func TestSavesAtOnceEachReplaceTheLines(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(c))
	const n = 6
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			in := redesign(c)
			in.Lines = nil
			for j := range 3 {
				in.Lines = append(in.Lines, item(fmt.Sprintf("Save %d, line %d", i, j+1), 1000, int64(100*(i+1)), false))
			}
			_, errs[i] = w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	got, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 3 {
		t.Fatalf("%d lines kept, want one save's 3: %q", len(got.Lines), lineWords(got.Lines))
	}
	var save int
	if _, err := fmt.Sscanf(got.Lines[0].Description, "Save %d", &save); err != nil {
		t.Fatal(err)
	}
	for j, l := range got.Lines {
		if l.Description != fmt.Sprintf("Save %d, line %d", save, j+1) || l.LineNo != j+1 {
			t.Errorf("line %d is %q, want save %d's", j+1, l.Description, save)
		}
	}
	if got.Invoice.Total != int64(300*(save+1)) {
		t.Errorf("total %d, want save %d's", got.Invoice.Total, save)
	}
	changed := 0
	for _, e := range w.entries(t) {
		if e.Action == invoices.ActionDraftChanged {
			changed++
		}
	}
	if changed != n {
		t.Errorf("%d changes recorded, want %d", changed, n)
	}
}
