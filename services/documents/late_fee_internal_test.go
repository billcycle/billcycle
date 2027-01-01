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

package documents

import (
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// The terms of an invoice sent under the late fee's rule say the rule after
// the terms in words, as the editor's box shows them: a month for every 30
// days and the days otherwise, a fixed fee as its amount, and a rule of no
// smallest fee without one.
func TestLateFeeTerms(t *testing.T) {
	s := service(t)
	rule := models.SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}
	tests := []struct {
		name string
		lang utils.Locale
		days int
		with func(r *models.SentLateFee)
		want string
	}{
		{"as the drawing has it", "en", 15, func(*models.SentLateFee) {},
			"Payment is due within 15 days. A late fee of 1.5% a month, at least $25.00, is added from 14 days after the due date."},
		{"due on receipt, every two weeks", "en", 0, func(r *models.SentLateFee) { r.Every = 14 },
			"Payment is due on receipt. A late fee of 1.5% every 14 days, at least $25.00, is added from 14 days after the due date."},
		{"a day, daily, from the day after", "en", 1, func(r *models.SentLateFee) { r.Every, r.After = 1, 1 },
			"Payment is due within 1 day. A late fee of 1.5% every day, at least $25.00, is added from 1 day after the due date."},
		{"a fixed fee", "en", 30, func(r *models.SentLateFee) { r.Rate = 0 },
			"Payment is due within 30 days. A late fee of $25.00 a month is added from 14 days after the due date."},
		{"no smallest fee", "en", 30, func(r *models.SentLateFee) { r.Smallest = 0 },
			"Payment is due within 30 days. A late fee of 1.5% a month is added from 14 days after the due date."},
		{"one fee at most, in a language with no catalog", "sv", 30, func(r *models.SentLateFee) { r.Most = 1 },
			"Payment is due within 30 days. A late fee of 1.5%, at least $25.00, is added from 14 days after the due date."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := rule
			tt.with(&r)
			if got := s.LateFeeTerms(tt.lang, tt.days, r, "USD"); got != tt.want {
				t.Errorf("LateFeeTerms = %q, want %q", got, tt.want)
			}
		})
	}
}

// Each late fee standing on an invoice is a line of its totals between the
// taxes and the total, with the day it was added, and the tax on a taxed one
// on a line under it, as the drawing's sheet has the fee.
func TestTheLateFeesOnTheSheet(t *testing.T) {
	inv := sample(models.InvoiceDue)
	added := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	inv.Fees = []models.LateFee{
		{FeeNo: 1, AddedOn: "2026-12-31", AddedAt: added, Amount: 3506, Total: 3506},
		{FeeNo: 3, AddedOn: "2027-01-30", AddedAt: added, Amount: 3506, Tax: 193, Total: 3699},
	}
	inv.Invoice.Total += 3506 + 3699
	got := said(laidOut(t, inv, stamped)[0])
	i := slices.Index(got, "Subtotal")
	want := []string{
		"Subtotal", "$2,235.00", "Maine sales tax 5.5% on", "$1,860.00", "$102.30", "Late fee, added Dec 31", "$35.06",
		"Late fee, added Jan 30", "$35.06", "Tax on the late fee", "$1.93", "Total", "$2,409.35", "Balance due", "$2,409.35",
	}
	if i < 0 || len(got) < i+len(want) || !slices.Equal(got[i:i+len(want)], want) {
		t.Errorf("the totals say %q", got[i:])
	}
}

// The deposit an invoice for the rest of a quote takes off is a line of its
// totals after its taxes, naming the deposit invoice once it has a number,
// and the total is what is left.
func TestTheDepositTakenOffOnTheSheet(t *testing.T) {
	for _, tt := range []struct {
		name, number, says string
	}{
		{"numbered", "INV-2026-0042", "Deposit, INV-2026-0042"},
		{"still being sent", "", "Deposit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inv := sample(models.InvoiceDue)
			inv.Invoice.Deposit, inv.DepositNumber = 50000, tt.number
			inv.Invoice.Total -= 50000
			got := said(laidOut(t, inv, stamped)[0])
			i := slices.Index(got, "Subtotal")
			want := []string{
				"Subtotal", "$2,235.00", "Maine sales tax 5.5% on", "$1,860.00", "$102.30", tt.says, "\u2212$500.00",
				"Total", "$1,837.30", "Balance due", "$1,837.30",
			}
			if i < 0 || len(got) < i+len(want) || !slices.Equal(got[i:i+len(want)], want) {
				t.Errorf("the totals say %q", got[i:])
			}
		})
	}
}
