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
	"errors"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

func TestTheSamplesTotalsMatch(t *testing.T) {
	l := newLab(t)
	w := l.workOut(t, Sample(), Choices{}, nil)
	if got := said(w); got != "" {
		t.Fatalf("problems:\n%s", got)
	}
	if want := []Open{{Currency: "USD", Outstanding: 579165, Count: 4}}; !reflect.DeepEqual(w.open, want) {
		t.Errorf("open: %+v, want %+v", w.open, want)
	}
}

func TestTotalsThatDiffer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(t *importfile.Totals)
		says   string
	}{
		{"what was billed", func(t *importfile.Totals) {
			usd := t.Invoices["USD"]
			usd.Total = "18056.66"
			t.Invoices["USD"] = usd
		}, "manifest.json: totals.invoices.USD.total is 18056.66, and the invoices imported come to 18056.65."},
		{"what is outstanding", func(t *importfile.Totals) {
			usd := t.Invoices["USD"]
			usd.Outstanding = "5791.00"
			t.Invoices["USD"] = usd
		}, "totals.invoices.USD.outstanding is 5791.00, and the invoices imported leave 5791.65 outstanding."},
		{"how many are open", func(t *importfile.Totals) {
			usd := t.Invoices["USD"]
			usd.Open = 5
			t.Invoices["USD"] = usd
		}, "totals.invoices.USD.open is 5, and 4 of the invoices imported are open."},
		{"a currency nothing is in", func(t *importfile.Totals) {
			t.Invoices["CAD"] = importfile.InvoiceTotals{Total: "1.00", Outstanding: "0.00"}
		}, "totals.invoices.CAD.total is 1.00, and the invoices imported come to 0.00."},
		{"a currency left out", func(t *importfile.Totals) { delete(t.Invoices, "USD") },
			"totals.invoices.USD.total is 0.00, and the invoices imported come to 18056.65."},
		{"what was paid", func(t *importfile.Totals) {
			usd := t.Payments["USD"]
			usd.Amount = "12415.01"
			t.Payments["USD"] = usd
		}, "totals.payments.USD.amount is 12415.01, and the payments imported come to 12415.00."},
		{"the account credit", func(t *importfile.Totals) {
			usd := t.Payments["USD"]
			usd.Unapplied = "0.00"
			t.Payments["USD"] = usd
		}, "totals.payments.USD.unapplied is 0.00, and the payments imported leave 150.00 unapplied."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(&f.Manifest.Totals)
			w := l.workOut(t, fileOf(t, f), Choices{}, nil)
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

func TestTotalsOfKindsLeftOut(t *testing.T) {
	for _, leave := range []string{"payments", "tax_rates"} {
		t.Run(leave, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			f.Manifest.Totals.Payments["USD"] = importfile.PaymentTotals{Amount: "1.00", Unapplied: "1.00"}
			if leave == "tax_rates" {
				f.Manifest.Totals.Invoices["USD"] = importfile.InvoiceTotals{Total: "1.00", Outstanding: "1.00", Open: 1}
			}
			w := l.workOut(t, fileOf(t, f), Choices{Leave: []string{leave}}, func(*gorm.DB, *work) {})
			if got := said(w); got != "" {
				t.Errorf("problems:\n%s", got)
			}
		})
	}
}

func TestAddingUpFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
		{"what is outstanding", testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1}},
		{"the payments", testsupport.Fault{Op: testsupport.Query, Table: "payments"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}
