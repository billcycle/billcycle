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

package invoices

import (
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// feesInNewYork is a business in New York that adds late fees by the
// drawing's rule when on says, telling nobody.
type feesInNewYork struct{ on bool }

func (f feesInNewYork) Current() settings.Values {
	return settings.Values{
		General: settings.General{TimeZone: "America/New_York"},
		LateFees: settings.LateFees{
			AddFees: f.on, FeePercent: 1.5, FeeLeast: 2500, FeeAfter: 14, FeeEvery: 30, FeeMost: 3,
		},
	}
}

// A fee found due is added only if it is due still once its invoice is
// locked, by the rule it was sent under: one whose invoice was deleted, paid,
// voided, left out, or is being collected otherwise, whose customer was
// archived or left out, or whose fee another run added, is left alone, as is
// one whose invoice owes nothing but fees, and one with fees turned off
// meanwhile.
func TestAFeeNoLongerDueIsLeftAlone(t *testing.T) {
	yesterday := eight.Add(-24 * time.Hour)
	rule := models.SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}
	fee := func(no int, on string) models.LateFee {
		return models.LateFee{
			FeeNo: no, AddedOn: on, AddedAt: yesterday, Base: 120000, Rate: 1500, Smallest: 2500, Amount: 2500,
			Taxes: []models.LateFeeTax{}, Total: 2500,
		}
	}
	tests := []struct {
		name     string
		off      bool
		invoice  func(*models.Invoice)
		customer func(*models.Customer)
		fees     []models.LateFee
		want     bool
	}{
		{"due", false, nil, nil, nil, true},
		{"fees turned off", true, nil, nil, nil, false},
		{"paid", false, func(inv *models.Invoice) { inv.Status = models.InvoicePaid }, nil, nil, false},
		{"void", false, func(inv *models.Invoice) { inv.Status = models.InvoiceVoid }, nil, nil, false},
		{"not yet overdue", false, func(inv *models.Invoice) { inv.DueOn = "2026-12-09" }, nil, nil, false},
		{"left out", false, func(inv *models.Invoice) { inv.LateFeesOff = true }, nil, nil, false},
		{"a bank payment clearing", false, func(inv *models.Invoice) { inv.AmountClearing = 100 }, nil, nil, false},
		{"autopay collecting it", false, func(inv *models.Invoice) { inv.AutopayState = models.AutopayRetrying }, nil, nil,
			false},
		{"sent under no rule", false, func(inv *models.Invoice) { inv.SentAs.LateFee = nil }, nil, nil, false},
		{"its customer archived", false, nil, func(c *models.Customer) { c.ArchivedAt = &yesterday }, nil, false},
		{"its customer left out", false, nil, func(c *models.Customer) { c.LateFeesOff = true }, nil, false},
		{"added already", false, nil, nil, []models.LateFee{fee(1, "2026-12-09")}, false},
		{"owing nothing but fees", false, func(inv *models.Invoice) {
			inv.Total, inv.AmountFees, inv.AmountPaid = 122500, 2500, 120000
		}, nil, []models.LateFee{fee(1, "2026-11-01")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, gdb := bare(t)
			svc.settings = feesInNewYork{on: !tt.off}
			c := &models.Customer{
				Slug: "kestrel-law", Name: "Kestrel Law", NameKey: "kestrel law", Email: "billing@kestrel.example",
				EmailKey: "billing@kestrel.example", SendTo: []string{}, Country: "US", TermsDays: 30, Currency: "USD",
				Language: "en", Since: "2026-10-01", AddedBy: "Sam Ortiz", CreatedAt: eight, UpdatedAt: eight,
			}
			if tt.customer != nil {
				tt.customer(c)
			}
			keep(t, gdb, c)
			number := "INV-2026-0001"
			inv := draftFor(1)
			inv.CustomerID, inv.Status, inv.Number, inv.IssuedOn, inv.DueOn = c.ID, models.InvoiceDue, &number, "2026-10-01", "2026-10-31"
			inv.Subtotal, inv.Total, inv.SendTo, inv.SentAt = 120000, 120000, []string{"billing@kestrel.example"}, &yesterday
			inv.SentAs = &models.SentAs{LateFee: &rule}
			if tt.invoice != nil {
				tt.invoice(inv)
			}
			keep(t, gdb, inv)
			for _, f := range tt.fees {
				f.InvoiceID = inv.ID
				keep(t, gdb, &f)
			}
			got, err := svc.addFee(t.Context(), inv.ID, "2026-12-09")
			if got != tt.want || err != nil {
				t.Fatalf("addFee = %t, %v; want %t", got, err, tt.want)
			}
			var n int64
			if err := gdb.Model(&models.LateFee{}).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			if want := int64(len(tt.fees)) + map[bool]int64{true: 1, false: 0}[tt.want]; n != want {
				t.Fatalf("%d fees, want %d", n, want)
			}
		})
	}

	t.Run("gone", func(t *testing.T) {
		svc, _ := bare(t)
		svc.settings = feesInNewYork{on: true}
		if got, err := svc.addFee(t.Context(), 9999, "2026-12-09"); got || err != nil {
			t.Fatalf("addFee = %t, %v; want it left alone", got, err)
		}
	})
}

// An invoice nothing paid that a fee removed leaves owing nothing, which only
// one that came to nothing could be, is paid on the day it was removed.
func TestPaidInFullOnWithNothingPaid(t *testing.T) {
	svc, gdb := bare(t)
	if day, err := svc.paidInFullOn(t.Context(), gdb, 1); day != "2026-12-09" || err != nil {
		t.Fatalf("paidInFullOn = %q, %v; want today", day, err)
	}
}
