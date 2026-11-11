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
	"context"
	"time"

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
// today, sent last on sentOn, with the logo it was sent with, which logos
// say where to find. Products are left out, as staff's, and so are the
// fields its customer is not shown in the portal.
func NewQuote(ctx context.Context, o *qsvc.One, today, sentOn string, logos Logos) Quote {
	q := o.Quote
	return Quote{
		Number: q.Number, Status: q.Standing(today), Title: q.Title, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil,
		Currency: q.Currency, Note: q.Note, Lines: QuoteLines(o.Lines, nil), Taxes: QuoteTaxes(o.Taxes),
		Subtotal: q.Subtotal, TaxTotal: q.TaxTotal, Total: q.Total, MonthlyTotal: q.MonthlyTotal,
		DepositPercent: q.DepositPercent, Deposit: q.Deposit, SentOn: sentOn,
		SentAs: NewSentAs(ctx, q.SentAs, logos).Theirs(),
	}
}

// TheirQuote is a quote as its customer reads it, by its link and in the
// portal: the sheet, and what the page needs to answer it or says once it is
// answered.
//
// Version is the version it was last sent as, which an answer names, so
// that one given on a page that showed an older one is refused. OneTimeAs
// and MonthlyAs are what approving it does with what it bills once
// ("deposit", "invoice" or "later") and every month ("add" or "own"), and
// Subscription the subscription what it bills every month is added to, or,
// once it is approved, was added to or started; null while it starts one of
// its own. While it waits, Terms are the words approving it agrees to now,
// and Signer the name the box to sign it starts with, "" for none. BilledIn
// is the currency the customer is billed in now: while it is not the quote's,
// the quote cannot be approved until it is sent again.
//
// Once it is answered, Decision is the answer, null for a quote approved
// before answers were kept; and once it is approved, Started the invoices
// its approval made, the first first, and BilledFrom the days its parts
// are billed from, which notes beside its lines say.
type TheirQuote struct {
	Quote
	Version      int                `json:"version"`
	OneTimeAs    string             `json:"one_time_as"`
	MonthlyAs    string             `json:"monthly_as"`
	Subscription *TheirSubscription `json:"subscription"`
	Terms        string             `json:"terms"`
	Signer       string             `json:"signer"`
	BilledIn     string             `json:"billed_in"`
	Decision     *TheirDecision     `json:"decision"`
	Started      []TheirInvoice     `json:"started"`
	BilledFrom   BilledFrom         `json:"billed_from"`
}

// BilledFrom are the days an approved quote's parts are billed from by the
// subscription it made or grew: the first run billing its monthly lines,
// and the run billing its one-time part with them, for a quote billing it
// so; each "" when it has no such part, or the day is not known.
type BilledFrom struct {
	Monthly string `json:"monthly"`
	Once    string `json:"once"`
}

// NewBilledFrom is st as the pages read it.
func NewBilledFrom(st qsvc.Starts) BilledFrom {
	return BilledFrom{Monthly: st.Monthly, Once: st.Once}
}

// TheirSubscription is the subscription a quote's monthly lines join, as its
// customer reads of it: what it is called, where it stands, what it bills a
// month before tax, the day it starts, whether the quote's approval made it,
// and the card, bank account or PayPal account autopay pays it with, null
// while each of its invoices is emailed to pay.
type TheirSubscription struct {
	Name     string         `json:"name"`
	Status   string         `json:"status"`
	Monthly  int64          `json:"monthly"`
	StartsOn string         `json:"starts_on"`
	Made     bool           `json:"made"`
	Method   *ChargedMethod `json:"method"`
}

// ChargedMethod is a saved card, bank account or PayPal account autopay
// charges, as it is shown: the way it pays (card, bank_account or paypal),
// the card's brand or the account's bank, and the last four digits, each ""
// for a PayPal account.
type ChargedMethod struct {
	Method string `json:"method"`
	Brand  string `json:"brand"`
	Bank   string `json:"bank"`
	Last4  string `json:"last4"`
}

// TheirDecision is the customer's answer to a quote, as they read it back:
// "approved" or "declined"; who answered, and the name they typed to sign a
// yes given online; how it came ("link", "portal", or "staff" for a yes
// given to staff, with how they gave it and the day); when it was kept; and
// why they declined it, "" when they did not say. Where it came from, by
// address and device, is the business's alone.
type TheirDecision struct {
	Answer    string    `json:"answer"`
	By        string    `json:"by"`
	TypedName string    `json:"typed_name"`
	Through   string    `json:"through"`
	GivenAs   string    `json:"given_as"`
	GivenOn   string    `json:"given_on"`
	DecidedAt time.Time `json:"decided_at"`
	Reason    string    `json:"reason"`
}

// TheirInvoice is an invoice a quote's approval made, as its customer reads
// of it: the part of the quote it bills ("deposit" or "one_time"), its
// number once it is sent, "" before, its total, and where it goes: the first
// address, and how many others.
type TheirInvoice struct {
	Part   string `json:"part"`
	Number string `json:"number"`
	Total  int64  `json:"total"`
	To     string `json:"to"`
	Others int    `json:"others"`
}

// NewTheirQuote is the quote s as its customer reads it, standing as it
// does on today, sent last on sentOn, with the logo it was sent with, which
// logos say where to find.
func NewTheirQuote(ctx context.Context, s *qsvc.Shown, today, sentOn string, logos Logos) TheirQuote {
	q := s.Quote
	out := TheirQuote{
		Quote: NewQuote(ctx, &s.One, today, sentOn, logos), Version: q.Version, OneTimeAs: q.OneTimeAs,
		MonthlyAs: q.MonthlyAs, Terms: s.Terms, Signer: s.Signer, BilledIn: s.BilledIn, Started: []TheirInvoice{},
	}
	if j := s.Joins; j != nil {
		sub := j.Subscription
		out.BilledFrom = NewBilledFrom(qsvc.StartsOf(q, &sub, j.Lines, s.Invoices))
		out.Subscription = &TheirSubscription{
			Name: sub.Name, Status: sub.Status, Monthly: sub.Monthly, StartsOn: sub.StartsOn,
			Made: sub.QuoteID != nil && *sub.QuoteID == q.ID,
		}
		if ch := j.Charges; ch != nil && ch.Status == models.AutopayOn && ch.Method != nil {
			m := ch.Method
			out.Subscription.Method = &ChargedMethod{Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4}
		}
	}
	if d := s.Decision; d != nil {
		out.Decision = &TheirDecision{
			Answer: d.Answer, By: d.ByName, TypedName: d.TypedName, Through: d.Through, GivenAs: d.GivenAs,
			GivenOn: d.GivenOn, DecidedAt: d.DecidedAt, Reason: d.Reason,
		}
	}
	for _, inv := range s.Invoices {
		number, to := "", ""
		if inv.Number != nil {
			number = *inv.Number
		}
		if len(inv.SendTo) > 0 {
			to = inv.SendTo[0]
		}
		out.Started = append(out.Started, TheirInvoice{
			Part: inv.QuotePart, Number: number, Total: inv.Total, To: to, Others: max(len(inv.SendTo)-1, 0),
		})
	}
	return out
}
