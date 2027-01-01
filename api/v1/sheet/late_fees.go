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

package sheet

import "github.com/billcycle/billcycle/models"

// LateFee is a late fee standing on a sent invoice, as its sheet prints it
// between the taxes and the total: FeeNo is its place among the invoice's
// fees, from 1, which staff remove it by; AddedOn the day it was added;
// Amount the fee and Tax the tax on it, 0 for none; and Total what it added
// to the invoice's total, which with prices that include the tax is the fee
// alone, Tax being part of it. Amounts are in minor units of the invoice's
// currency.
type LateFee struct {
	FeeNo   int    `json:"fee_no"`
	AddedOn string `json:"added_on"`
	Amount  int64  `json:"amount"`
	Tax     int64  `json:"tax"`
	Total   int64  `json:"total"`
}

// LateFees are fees, the late fees standing on an invoice, the first added
// first, as the sheet is sent them: never null, so that a page reads none as
// an empty list.
func LateFees(fees []models.LateFee) []LateFee {
	out := make([]LateFee, 0, len(fees))
	for _, f := range fees {
		out = append(out, LateFee{FeeNo: f.FeeNo, AddedOn: f.AddedOn, Amount: f.Amount, Tax: f.Tax, Total: f.Total})
	}
	return out
}

// LateFeeRule is the late fee's rule as the pages that say it are sent it:
// Percent of what an invoice owes, to three places, never less than
// Smallest, in minor units; the first fee After days after the due date,
// then one every Every days, Most at most.
type LateFeeRule struct {
	Percent  float64 `json:"percent"`
	Smallest int64   `json:"smallest"`
	After    int     `json:"after"`
	Every    int     `json:"every"`
	Most     int     `json:"most"`
}

// NewLateFeeRule is the rule r as the pages are sent it; nil, sent as null,
// when there is none, as while late fees are off.
func NewLateFeeRule(r *models.SentLateFee) *LateFeeRule {
	if r == nil {
		return nil
	}
	return &LateFeeRule{
		Percent: float64(r.Rate) / 1000, Smallest: r.Smallest, After: r.After, Every: r.Every, Most: r.Most,
	}
}
