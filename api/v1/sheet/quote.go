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

import (
	"github.com/billcycle/billcycle/models"
	qsvc "github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/taxes"
)

// QuoteLine is a quote's line as it was saved, as an invoice's is, and
// whether it is billed every month, when what it comes to is for a month.
type QuoteLine struct {
	Line
	Monthly bool `json:"monthly"`
}

// QuoteLines are a quote's lines as they were saved, each naming the product
// it was filled in from by its slug in products, when products has it.
func QuoteLines(lines []models.QuoteLine, products map[uint64]string) []QuoteLine {
	out := make([]QuoteLine, 0, len(lines))
	for _, l := range lines {
		product := ""
		if l.ProductID != nil {
			product = products[*l.ProductID]
		}
		out = append(out, QuoteLine{Line: Line{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		}, Monthly: l.Monthly})
	}
	return out
}

// QuoteTaxes are the taxes on a quote's lines billed once, as they were kept.
func QuoteTaxes(ts []models.QuoteTax) []Tax {
	out := make([]Tax, 0, len(ts))
	for _, x := range ts {
		out = append(out, Tax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
			Amount: x.Amount,
		})
	}
	return out
}

// Quote is a quote sent, as its customer reads it, by its link and in the
// portal: where it stands today, as the tabs name it (pending, approved,
// declined or expired); what it is for; the day it is dated and the last it
// can be approved, as 2026-12-31; its lines and the taxes on those billed
// once; what those come to before tax, the tax and the whole, and what it
// bills every month, before tax, each in minor units of its currency; the
// deposit approving it invoices, its percent of the one-time total and what
// that comes to, both 0 when it asks for none; its note; the day it was last
// sent, where the business is; and what it said of who it is from and to
// then, which the sheet prints.
type Quote struct {
	Number       string      `json:"number"`
	Status       string      `json:"status"`
	Title        string      `json:"title"`
	IssuedOn     string      `json:"issued_on"`
	ValidUntil   string      `json:"valid_until"`
	Currency     string      `json:"currency"`
	Note         string      `json:"note"`
	Lines        []QuoteLine `json:"lines"`
	Taxes        []Tax       `json:"taxes"`
	Subtotal     int64       `json:"subtotal"`
	TaxTotal     int64       `json:"tax_total"`
	Total        int64       `json:"total"`
	MonthlyTotal int64       `json:"monthly_total"`
	// DepositPercent and Deposit are 0 for a quote that asks for none.
	DepositPercent int    `json:"deposit_percent"`
	Deposit        int64  `json:"deposit"`
	SentOn         string `json:"sent_on"`
	SentAs         SentAs `json:"sent_as"`
}

// NewQuote is the quote o as the sheet is sent it, standing as it does on
// today, sent last on sentOn. Products are left out: they are staff's.
func NewQuote(o *qsvc.One, today, sentOn string) Quote {
	q := o.Quote
	return Quote{
		Number: q.Number, Status: q.Standing(today), Title: q.Title, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil,
		Currency: q.Currency, Note: q.Note, Lines: QuoteLines(o.Lines, nil), Taxes: QuoteTaxes(o.Taxes),
		Subtotal: q.Subtotal, TaxTotal: q.TaxTotal, Total: q.Total, MonthlyTotal: q.MonthlyTotal,
		DepositPercent: q.DepositPercent, Deposit: q.Deposit, SentOn: sentOn, SentAs: NewSentAs(q.SentAs),
	}
}
