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

package settings

import "github.com/billcycle/billcycle/services/invoices"

// lateFeeFiguresResponse is what Settings › Late fees says of the fees added
// (invoices.LateFeeFigures): how many this year, where the business is, and
// what they come to in each currency, the business's first, in its minor
// units; and the invoice it works the rule out on, null when there is none.
type lateFeeFiguresResponse struct {
	Count   int64                   `json:"count"`
	Totals  []lateFeeTotalResponse  `json:"totals"`
	Example *lateFeeExampleResponse `json:"example"`
}

type lateFeeTotalResponse struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

// lateFeeExampleResponse is the invoice the rule is worked out on, by its
// number, and its customer: Base, in minor units of Currency, is what a fee
// is a percent of, and DueOn the day it was due. Fee is the fee the latest
// standing was, which the page says came of the rule: the day it was added,
// and the percent, to three places, and the smallest fee it was worked out
// by. It is null for an invoice no fee was added to, which the page says
// what one would be.
type lateFeeExampleResponse struct {
	Number   string                   `json:"number"`
	Customer expiringCustomerResponse `json:"customer"`
	Currency string                   `json:"currency"`
	DueOn    string                   `json:"due_on"`
	Base     int64                    `json:"base"`
	Fee      *lateFeeAddedResponse    `json:"fee"`
}

type lateFeeAddedResponse struct {
	AddedOn  string  `json:"added_on"`
	Percent  float64 `json:"percent"`
	Smallest int64   `json:"smallest"`
}

// lateFeeFigures are f as the page says them.
func lateFeeFigures(f invoices.LateFeeFigures) *lateFeeFiguresResponse {
	out := &lateFeeFiguresResponse{Count: f.Count, Totals: make([]lateFeeTotalResponse, 0, len(f.Totals))}
	for _, t := range f.Totals {
		out.Totals = append(out.Totals, lateFeeTotalResponse{Currency: t.Currency, Total: t.Total})
	}
	// The example is a sent invoice, which always has its number.
	if e := f.Example; e != nil {
		out.Example = &lateFeeExampleResponse{
			Number: *e.Invoice.Number, Customer: expiringCustomerResponse{Slug: e.Customer.Slug, Name: e.Customer.Name},
			Currency: e.Invoice.Currency, DueOn: e.Invoice.DueOn, Base: e.Base,
		}
		if e.Fee != nil {
			out.Example.Fee = &lateFeeAddedResponse{
				AddedOn: e.Fee.AddedOn, Percent: float64(e.Fee.Rate) / 1000, Smallest: e.Fee.Smallest,
			}
		}
	}
	return out
}
