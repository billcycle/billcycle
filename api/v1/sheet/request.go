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

import invsvc "github.com/billcycle/billcycle/services/invoices"

// LineRequest is one line as an editor sends it: an invoice's, a
// subscription's or a quote's, each written with the same lines. Every
// amount is a whole number, worked out by the page from what was typed, so
// that nothing crosses as a fraction that could round: the quantity in
// thousandths (1500 is one and a half), the price and a discount's amount in
// minor units of the customer's currency, and a discount's percent in
// thousandths of a percent (12500 is 12.5%).
type LineRequest struct {
	// Kind is item or discount; empty is an item.
	Kind string `json:"kind"`
	// Product is the slug of the product the line was filled in from.
	Product         string `json:"product"`
	Description     string `json:"description"`
	Details         string `json:"details"`
	Quantity        int64  `json:"quantity"`
	UnitPrice       int64  `json:"unit_price"`
	Taxable         bool   `json:"taxable"`
	DiscountPercent int    `json:"discount_percent"`
	DiscountAmount  int64  `json:"discount_amount"`
}

// Input is the line as the invoices service takes it, billed once.
func (l LineRequest) Input() invsvc.LineInput {
	return invsvc.LineInput{
		Kind: l.Kind, Product: l.Product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
		UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount,
	}
}

// Inputs are lines as the invoices service takes them, in their order: an
// empty list for none.
func Inputs(ls []LineRequest) []invsvc.LineInput {
	out := make([]invsvc.LineInput, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Input())
	}
	return out
}
