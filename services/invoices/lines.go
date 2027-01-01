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
	"context"

	"github.com/billcycle/billcycle/models"
)

// Checked is lines as an invoice keeps them, each with what it comes to, and
// the slug of the product each was filled in from ("" for one typed), in the
// same order, with whether each is billed every month; Subtotal is what
// those billed once come to before tax, and Worked all they come to, the tax
// with them when they were worked out for a customer.
type Checked struct {
	Lines    []models.InvoiceLine
	Products []string
	Monthly  []bool
	// From is the place of each line among the lines as they were typed,
	// which those with nothing typed on them, left out, no longer match.
	From     []int
	Subtotal int64
	Worked   Worked
}

// CheckLines checks lines as a draft's are, refusing a part as saving the
// draft would (lines.2.unit_price for the third line's price), finds the
// products they name, and works out what each comes to and what they come to
// before tax. Lines with nothing typed on them are left out.
//
// It is how a subscription keeps the lines it bills at each run: checked by
// the rules each invoice made from them will be, so that a run never makes an
// invoice that saving it would refuse, and without tax, which each invoice
// takes from its customer's rates on the day it is made.
func (s *Service) CheckLines(ctx context.Context, in []LineInput) (Checked, error) {
	return s.WorkLines(ctx, nil, "", in)
}

// WorkLines checks lines as CheckLines does, and works them out for c on the
// day on, as a draft to c dated that day is worked out: taxed by c's rates
// then, on the taxable lines billed once. Lines may be billed every month
// (LineInput.Monthly), which are worked out apart, before tax (Worked.Monthly).
// c nil works them out without tax, which waits for a customer (NoCustomer).
//
// It is how a quote's lines are worked out, on the day the quote is dated,
// for the customer it is to.
func (s *Service) WorkLines(ctx context.Context, c *models.Customer, on string, in []LineInput) (Checked, error) {
	lines, err := tidyLines(in, true)
	if err != nil {
		return Checked{}, err
	}
	if err := productsOf(ctx, s.db, lines); err != nil {
		return Checked{}, err
	}
	worked, err := s.work(ctx, c, on, lines)
	if err != nil {
		return Checked{}, err
	}
	out := Checked{
		Subtotal: worked.Subtotal, Worked: worked, Lines: []models.InvoiceLine{}, Products: []string{}, Monthly: []bool{},
		From: []int{},
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, l.InvoiceLine)
		out.Products = append(out.Products, l.product)
		out.Monthly = append(out.Monthly, l.monthly)
		out.From = append(out.From, l.typed)
	}
	return out, nil
}
