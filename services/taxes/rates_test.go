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

package taxes_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// defaults are the named rates as kept, "name=rate" each with a * for the
// default, by name.
func (w *world) defaults(t *testing.T) string {
	t.Helper()
	var rows []models.TaxRate
	if err := w.db.Order("name_key").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		s := r.Name + "=" + taxes.FormatRate(r.Rate)
		if r.IsDefault {
			s += "*"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// The first rate is the default, whatever was asked; another is the default
// only when asked, and then the one before is not. Two rates never share a
// name, however it is written.
func TestAddingARate(t *testing.T) {
	w := newWorld(t, oneRate())
	sales := w.addRate(t, "  Sales   tax ", "6.25", false)
	if sales.Name != "Sales tax" || sales.NameKey != "sales tax" || sales.Rate != 6250 || !sales.IsDefault {
		t.Errorf("first rate = %+v, want the default", sales)
	}
	if e := w.last(t); e.Action != taxes.ActionRateAdded || said(t, e.Details) != `{"name":"Sales tax","rate":"6.25"}` {
		t.Errorf("entry = %+v", e)
	}
	w.addRate(t, "Reduced", "2", false)
	if got := w.defaults(t); got != "Reduced=2 Sales tax=6.25*" {
		t.Errorf("rates = %s", got)
	}
	w.addRate(t, "Città", "4", true)
	if got := w.defaults(t); got != "Città=4* Reduced=2 Sales tax=6.25" {
		t.Errorf("rates = %s", got)
	}

	_, err := w.svc.AddRate(t.Context(), sam, taxes.RateInput{Name: "SALES TAX", Rate: "7"})
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "name" ||
		e.Message != "There is a rate named Sales tax already." {
		t.Errorf("a name taken = %v (%s)", err, field)
	}
}

// What a rate's form refuses, each under the field it is about.
func TestARateRefuses(t *testing.T) {
	w := newWorld(t, oneRate())
	sales := w.addRate(t, "Sales tax", "6", false)
	tests := []struct {
		name  string
		in    taxes.RateInput
		field string
		says  string
	}{
		{"no name", taxes.RateInput{Name: "  ", Rate: "6"}, "name", "A rate needs a name, which documents print beside it."},
		{"a name too long", taxes.RateInput{Name: strings.Repeat("x", 256), Rate: "6"}, "name", "A rate's name is 255 characters at most."},
		{"a name that is not text", taxes.RateInput{Name: "Sales \xfftax", Rate: "6"}, "name", "A rate's name is 255 characters at most."},
		{"no rate", taxes.RateInput{Name: "Reduced"}, "rate", "A rate is a percentage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for verb, err := range map[string]error{
				"add":  func() error { _, err := w.svc.AddRate(t.Context(), sam, tt.in); return err }(),
				"edit": func() error { _, err := w.svc.EditRate(t.Context(), sam, sales.ID, tt.in); return err }(),
			} {
				e, field := refusal(t, err)
				if e.Code != apierr.CodeValidation || field != tt.field || !strings.HasPrefix(e.Message, tt.says) {
					t.Errorf("%s = %v under %q; want %q under %q", verb, err, field, tt.says, tt.field)
				}
			}
		})
	}
	if got := w.defaults(t); got != "Sales tax=6*" {
		t.Errorf("a refusal changed the rates: %s", got)
	}
}

// Editing a rate names each field that changed, before and after, under
// the name it had; nothing is written when nothing changed. The default
// stays the default until another is made it.
func TestEditingARate(t *testing.T) {
	w := newWorld(t, oneRate())
	sales := w.addRate(t, "Sales tax", "6", false)
	reduced := w.addRate(t, "Reduced", "2", false)
	edit := func(id uint64, in taxes.RateInput) (*models.TaxRate, error) {
		return w.svc.EditRate(t.Context(), sam, id, in)
	}

	w.clock = now.Add(time.Hour)
	if got, err := edit(sales.ID, taxes.RateInput{Name: "Sales tax", Rate: "6.000", Default: true}); err != nil ||
		!got.UpdatedAt.Equal(now) || len(w.entries(t)) != 2 {
		t.Errorf("nothing changed, yet %+v, %v", got, err)
	}

	got, err := edit(sales.ID, taxes.RateInput{Name: "State sales tax", Rate: "6.5", Default: true})
	if err != nil || got.Name != "State sales tax" || got.NameKey != "state sales tax" || got.Rate != 6500 ||
		!got.UpdatedAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("edited = %+v, %v", got, err)
	}
	if e := w.last(t); e.Action != taxes.ActionRateChanged || said(t, e.Details) !=
		`{"changes":[{"after":"State sales tax","before":"Sales tax","field":"name"},{"after":"6.5","before":"6","field":"rate"}],"name":"Sales tax"}` {
		t.Errorf("entry = %+v", e)
	}

	// Made the default, the one before is not.
	if _, err := edit(reduced.ID, taxes.RateInput{Name: "Reduced", Rate: "2", Default: true}); err != nil {
		t.Fatal(err)
	}
	if got := w.defaults(t); got != "Reduced=2* State sales tax=6.5" {
		t.Errorf("rates = %s", got)
	}
	if e := w.last(t); said(t, e.Details) != `{"changes":[{"after":true,"before":false,"field":"default"}],"name":"Reduced"}` {
		t.Errorf("entry = %+v", e)
	}

	// The default cannot be turned off.
	_, err = edit(reduced.ID, taxes.RateInput{Name: "Reduced", Rate: "2"})
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "default" ||
		e.Message != "One rate is always the default: make another the default instead." {
		t.Errorf("the default turned off = %v (%s)", err, field)
	}

	// A name another rate has is refused; the rate's own, written another
	// way, is not.
	_, err = edit(reduced.ID, taxes.RateInput{Name: "state SALES tax", Rate: "2", Default: true})
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "name" ||
		e.Message != "There is a rate named state SALES tax already." {
		t.Errorf("a name taken = %v (%s)", err, field)
	}
	if _, err := edit(reduced.ID, taxes.RateInput{Name: "REDUCED", Rate: "2", Default: true}); err != nil {
		t.Errorf("a rate's own name written another way = %v", err)
	}

	if _, err := edit(reduced.ID+100, taxes.RateInput{Name: "Reduced", Rate: "2"}); err == nil {
		t.Error("EditRate found a rate never added")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound || e.Message != "There is no such rate." {
		t.Errorf("EditRate of a rate never added = %v", err)
	}
}

// A rate is taken off; the default only when it is the last.
func TestRemovingARate(t *testing.T) {
	w := newWorld(t, oneRate())
	sales := w.addRate(t, "Sales tax", "6", false)
	reduced := w.addRate(t, "Reduced", "2", false)

	err := w.svc.RemoveRate(t.Context(), sam, sales.ID)
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "" ||
		e.Message != "Sales tax is the default: make another rate the default before removing it." {
		t.Errorf("the default removed = %v (%s)", err, field)
	}
	if err := w.svc.RemoveRate(t.Context(), sam, reduced.ID); err != nil {
		t.Fatal(err)
	}
	if e := w.last(t); e.Action != taxes.ActionRateRemoved || said(t, e.Details) != `{"name":"Reduced","rate":"2"}` {
		t.Errorf("entry = %+v", e)
	}
	if err := w.svc.RemoveRate(t.Context(), sam, sales.ID); err != nil {
		t.Errorf("the last rate, the default, removed = %v", err)
	}
	if got := w.defaults(t); got != "" {
		t.Errorf("rates left = %s", got)
	}
	if err := w.svc.RemoveRate(t.Context(), sam, sales.ID); err == nil {
		t.Error("RemoveRate took off a rate twice")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
		t.Errorf("RemoveRate again = %v", err)
	}
}

// A rate saved with a name someone else gave another at the same moment is
// told the name is taken, as the form would have said a moment later.
func TestARateNamedAtTheSameMoment(t *testing.T) {
	w := newWorld(t, oneRate())
	sales := w.addRate(t, "Sales tax", "6", false)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "tax_rates", Err: errDuplicate})
	_, err := w.svc.AddRate(t.Context(), sam, taxes.RateInput{Name: "Reduced", Rate: "2"})
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "name" {
		t.Errorf("AddRate = %v, want the name taken", err)
	}
	// The default's edit makes the others not the default first, then saves.
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "tax_rates", After: 1, Err: errDuplicate})
	_, err = w.svc.EditRate(t.Context(), sam, sales.ID, taxes.RateInput{Name: "Reduced", Rate: "6", Default: true})
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "name" {
		t.Errorf("EditRate = %v, want the name taken", err)
	}
}
