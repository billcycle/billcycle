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
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/testsupport"
)

// The next fee comes on its day by the rule the invoice was sent under,
// worked out on what it owes less the fees standing, as it would be added
// today. A day passed is the day the morning's pass comes next. None comes
// for an invoice the morning's pass would add none to: fees turned off, the
// invoice or its customer left out, the customer archived, something else
// collecting it, no rule, not due, the most standing, or nothing owed but
// fees.
func TestTheNextLateFee(t *testing.T) {
	yesterday := eight.Add(-24 * time.Hour)
	fee := func(on string, removed bool) models.LateFee {
		f := models.LateFee{AddedOn: on, Amount: 2500, Total: 2500}
		if removed {
			f.RemovedAt = &yesterday
		}
		return f
	}
	early := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	// gone is as early, on a day whose pass has gone already, as when its
	// time was moved to later since.
	gone := early.Add(time.Minute)
	tests := []struct {
		name     string
		off      bool
		clock    time.Time
		invoice  func(*models.Invoice)
		customer func(*models.Customer)
		fees     []models.LateFee
		want     *NextFee
	}{
		{"the first, to come", false, eight, nil, nil, nil, &NextFee{On: "2026-12-14", Amount: 2500}},
		{"after one", false, eight, nil, nil, []models.LateFee{fee("2026-12-01", false)},
			&NextFee{On: "2026-12-31", Amount: 2500}},
		{"after one removed", false, eight, nil, nil, []models.LateFee{fee("2026-12-01", true)},
			&NextFee{On: "2026-12-31", Amount: 2500}},
		{"a percent more than the smallest", false, eight, func(inv *models.Invoice) {
			inv.Total, inv.AmountPaid = 1000000, 100
		}, nil, nil, &NextFee{On: "2026-12-14", Amount: 14999}},
		{"its day passed, after the morning's pass", false, eight, func(inv *models.Invoice) { inv.DueOn = "2026-10-31" },
			nil, nil, &NextFee{On: "2026-12-10", Amount: 2500}},
		{"its day passed, before the morning's pass", false, early, func(inv *models.Invoice) { inv.DueOn = "2026-10-31" },
			nil, nil, &NextFee{On: "2026-12-09", Amount: 2500}},
		{"its day passed, before the day's pass, which has gone", false, gone, func(inv *models.Invoice) {
			inv.DueOn = "2026-10-31"
		}, nil, nil, &NextFee{On: "2026-12-10", Amount: 2500}},
		{"fees turned off", true, eight, nil, nil, nil, nil},
		{"left out", false, eight, func(inv *models.Invoice) { inv.LateFeesOff = true }, nil, nil, nil},
		{"its customer left out", false, eight, nil, func(c *models.Customer) { c.LateFeesOff = true }, nil, nil},
		{"its customer archived", false, eight, nil, func(c *models.Customer) { c.ArchivedAt = &yesterday }, nil, nil},
		{"a bank payment clearing", false, eight, func(inv *models.Invoice) { inv.AmountClearing = 100 }, nil, nil, nil},
		{"autopay collecting it", false, eight, func(inv *models.Invoice) { inv.AutopayState = models.AutopayRetrying },
			nil, nil, nil},
		{"sent under no rule", false, eight, func(inv *models.Invoice) { inv.SentAs.LateFee = nil }, nil, nil, nil},
		{"paid", false, eight, func(inv *models.Invoice) { inv.Status = models.InvoicePaid }, nil, nil, nil},
		{"the most standing", false, eight, nil, nil, []models.LateFee{
			fee("2026-10-01", false), fee("2026-10-31", false), fee("2026-11-30", false),
		}, nil},
		{"owing nothing but fees", false, eight, func(inv *models.Invoice) {
			inv.Total, inv.AmountFees, inv.AmountPaid = 122500, 2500, 120000
		}, nil, []models.LateFee{fee("2026-12-01", false)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runs := &seenRuns{last: models.JobRun{Name: jobs.Reminders, DoneThrough: "2026-12-08"}}
			if tt.clock.Equal(gone) {
				runs.last.DoneThrough = "2026-12-09"
			}
			svc := New(nil, feesInNewYork{on: !tt.off}, nil, Sending{},
				Options{Now: func() time.Time { return tt.clock }, Runs: runs}, testsupport.Logger())
			c := &models.Customer{Name: "Kestrel Law", Currency: "USD"}
			if tt.customer != nil {
				tt.customer(c)
			}
			inv := &models.Invoice{
				Status: models.InvoiceDue, DueOn: "2026-11-30", Currency: "USD", Subtotal: 120000, Total: 120000,
				SentAs: &models.SentAs{LateFee: &models.SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}},
			}
			if tt.invoice != nil {
				tt.invoice(inv)
			}
			got, err := svc.nextFee(t.Context(), svc.settings.Current(), inv, c, tt.fees)
			if err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Errorf("nextFee = %+v, want %+v", got, tt.want)
			}
		})
	}
}
