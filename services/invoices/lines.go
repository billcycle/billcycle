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
// same order; Subtotal is what they come to before tax.
type Checked struct {
	Lines    []models.InvoiceLine
	Products []string
	Subtotal int64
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
	lines, err := tidyLines(in)
	if err != nil {
		return Checked{}, err
	}
	if err := productsOf(ctx, s.db, lines); err != nil {
		return Checked{}, err
	}
	worked, err := s.work(ctx, nil, "", lines)
	if err != nil {
		return Checked{}, err
	}
	out := Checked{Subtotal: worked.Subtotal, Lines: []models.InvoiceLine{}, Products: []string{}}
	for _, l := range lines {
		out.Lines = append(out.Lines, l.InvoiceLine)
		out.Products = append(out.Products, l.product)
	}
	return out, nil
}
