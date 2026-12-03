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

// Package sheet is what an invoice's sheet prints, in the shape each page
// that draws one is sent it: admin's editor and invoice page, the page an
// invoice's link opens, and the portal's invoice page. The pages draw it with
// one component, so its shape is written in one place, rather than once by
// each resource that sends it.
package sheet

import (
	"context"

	"github.com/billcycle/billcycle/models"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/taxes"
)

// Line is a line as it was saved, with what it came to. Every amount is a
// whole number: the quantity in thousandths (1500 is one and a half), the
// price, a discount's amount and what the line comes to in minor units of
// the invoice's currency, a discount's below zero, and a discount's percent
// in thousandths of a percent (12500 is 12.5%). Product is the slug of the
// product the line was filled in from, which the editor offers again; it is
// empty where the invoice is printed as it was sent.
type Line struct {
	Kind            string `json:"kind"`
	Product         string `json:"product"`
	Description     string `json:"description"`
	Details         string `json:"details"`
	Quantity        int64  `json:"quantity"`
	UnitPrice       int64  `json:"unit_price"`
	Taxable         bool   `json:"taxable"`
	DiscountPercent int    `json:"discount_percent"`
	DiscountAmount  int64  `json:"discount_amount"`
	Amount          int64  `json:"amount"`
}

// Lines are lines as they were saved, each naming the product it was filled
// in from by its slug in products, when products has it.
func Lines(lines []models.InvoiceLine, products map[uint64]string) []Line {
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		product := ""
		if l.ProductID != nil {
			product = products[*l.ProductID]
		}
		out = append(out, Line{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		})
	}
	return out
}

// Tax is one tax under the subtotal: a state's (Region, VT), a town's
// (Region and Town), a tax of another country (Region, the place's code, and
// Name), or one of the business's named rates (Name), which the page writes
// in words; its rate as a percent, as the Taxes page writes it ("6.5"); what
// it is on; what it comes to; and the number the business collects it under,
// which the sheet prints under the business's address, "" for none.
type Tax struct {
	Kind         string `json:"kind"`
	Region       string `json:"region"`
	Town         string `json:"town"`
	Name         string `json:"name"`
	Rate         string `json:"rate"`
	Base         int64  `json:"base"`
	Amount       int64  `json:"amount"`
	Registration string `json:"registration"`
}

func newTax(x models.InvoiceTax) Tax {
	return Tax{
		Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
		Amount: x.Amount, Registration: x.Registration,
	}
}

// Taxes are an invoice's taxes as they were kept.
func Taxes(ts []models.InvoiceTax) []Tax {
	out := make([]Tax, 0, len(ts))
	for _, x := range ts {
		out = append(out, newTax(x))
	}
	return out
}

// CreditNoteTaxes are a credit note's taxes as they were kept.
func CreditNoteTaxes(ts []models.CreditNoteTax) []Tax {
	out := make([]Tax, 0, len(ts))
	for _, x := range ts {
		out = append(out, newTax(x.Invoiced()))
	}
	return out
}

// Worked are taxes as they were worked out for a draft as it is typed.
func Worked(ts []invsvc.Tax) []Tax {
	out := make([]Tax, 0, len(ts))
	for _, x := range ts {
		out = append(out, Tax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
			Amount: x.Amount, Registration: x.Registration,
		})
	}
	return out
}

// Business is who an invoice is from: what the sheet prints at its head and
// its foot, how it writes a date in English (month_day_year,
// day_month_year, numeric or iso), and where the logo it heads with is
// served: the business's own, as it was when the document was sent, or as a
// draft would be sent now; "" for BillCycle's, which the page draws as it is
// built.
type Business struct {
	Name       string `json:"name"`
	LegalName  string `json:"legal_name"`
	Address    string `json:"address"`
	TaxNumber  string `json:"tax_number"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Website    string `json:"website"`
	DateFormat string `json:"date_format"`
	Logo       string `json:"logo"`
}

// Logos say where a logo kept for the brand is served (services/brand), the
// business's own that a document heads with, "" for BillCycle's: the one
// kept as file id, which a sent document names, and the one chosen now,
// which a draft heads with.
type Logos interface {
	LogoAt(ctx context.Context, id uint64) string
	LogoNow(ctx context.Context) string
}

// Billed is who a sent invoice was to, as it printed them: by the names the
// customer form gives them, so that the sheet prints a customer kept and a
// customer as they were sent alike.
type Billed struct {
	Name         string `json:"name"`
	Contact      string `json:"contact"`
	Email        string `json:"email"`
	TaxID        string `json:"tax_id"`
	AddressLine1 string `json:"address_line1"`
	AddressLine2 string `json:"address_line2"`
	City         string `json:"city"`
	Region       string `json:"region"`
	Postcode     string `json:"postcode"`
	Country      string `json:"country"`
}

// SentAs is what a sent invoice said beside its lines: who it was from, who
// it was to, whether each line showed its rate, whether it was headed "Tax
// invoice" if it charges tax, the note at its foot, the language it was
// written in, and how it said it could be paid online, null when it could not
// be when it was sent. Fields are what it held in the business's own fields on
// its kind of document, and CustomerFields what its customer held in theirs
// that a customer is shown, each in the list's order, as they were when it was
// sent.
type SentAs struct {
	Business       Business `json:"business"`
	Customer       Billed   `json:"customer"`
	ShowRates      bool     `json:"show_rates"`
	TaxHeading     bool     `json:"tax_heading"`
	FootNote       string   `json:"foot_note"`
	Language       string   `json:"language"`
	Paying         *Paying  `json:"paying"`
	Fields         []Field  `json:"fields"`
	CustomerFields []Field  `json:"customer_fields"`
}

// Field is one of the business's own fields as a sent document kept it: its
// name and type then, what it held, as text, or for several of a list the
// list of its choices, and where a customer was shown it: on the PDF, and in
// the portal and on the page its link opens. One shown in neither is staff's
// alone, which only admin's pages are sent.
type Field struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Value    any    `json:"value"`
	OnPDF    bool   `json:"on_pdf"`
	InPortal bool   `json:"in_portal"`
}

// Fields are the fields a sent document kept, fs, as the sheet is sent them;
// none is an empty list.
func Fields(fs []models.SentField) []Field {
	out := make([]Field, 0, len(fs))
	for _, f := range fs {
		var value any = f.Value
		if f.Kind == models.FieldSeveralOf {
			value = append([]string{}, models.FieldChoices(f.Kind, f.Value)...)
		}
		out = append(out, Field{Name: f.Name, Kind: f.Kind, Value: value, OnPDF: f.OnPDF, InPortal: f.InPortal})
	}
	return out
}

// Theirs is s as a document's customer is sent it, on the portal's pages and
// the pages its links open: with only the fields shown there, so that one
// kept for staff, or for the PDF alone, never reaches the customer's
// browser.
func (s SentAs) Theirs() SentAs {
	keep := func(fs []Field) []Field {
		out := make([]Field, 0, len(fs))
		for _, f := range fs {
			if f.InPortal {
				out = append(out, f)
			}
		}
		return out
	}
	s.Fields, s.CustomerFields = keep(s.Fields), keep(s.CustomerFields)
	return s
}

// Paying is how a sent invoice said it could be paid online, in its note on
// paying: at Site, the portal's address as a customer types it, by Methods
// ("card", "paypal", then "bank_account"), a card with the fee set then, a
// percent to two places and a fixed amount in minor units, both 0 for none,
// and PayPal with its own, likewise. OnlineOnly is whether it said these ways
// alone, and nothing of paying by check.
type Paying struct {
	Site             string   `json:"site"`
	Methods          []string `json:"methods"`
	FeePercent       float64  `json:"fee_percent"`
	FeeFixed         int64    `json:"fee_fixed"`
	PayPalFeePercent float64  `json:"paypal_fee_percent"`
	PayPalFeeFixed   int64    `json:"paypal_fee_fixed"`
	OnlineOnly       bool     `json:"online_only"`
}

// NewSentAs is what a sent invoice said, a, as the sheet is sent it, with
// every field it kept, as staff see it (Theirs is a customer's), and the
// logo it was sent with, which logos say where to find. Every invoice is
// kept with it when it is sent, so a is nil only on a draft, which says
// nothing yet.
func NewSentAs(ctx context.Context, a *models.SentAs, logos Logos) SentAs {
	if a == nil {
		return SentAs{Fields: []Field{}, CustomerFields: []Field{}}
	}
	b, c := a.Business, a.Customer
	return SentAs{
		Business: Business{
			Name: b.Name, LegalName: b.LegalName, Address: b.Address, TaxNumber: b.TaxNumber, Email: b.Email,
			Phone: b.Phone, Website: b.Website, DateFormat: b.DateFormat, Logo: logos.LogoAt(ctx, b.Logo),
		},
		Customer: Billed{
			Name: c.Name, Contact: c.Contact, Email: c.Email, TaxID: c.TaxID, AddressLine1: c.AddressLine1,
			AddressLine2: c.AddressLine2, City: c.City, Region: c.Region, Postcode: c.Postcode, Country: c.Country,
		},
		ShowRates: a.ShowRates, TaxHeading: a.TaxHeading, FootNote: a.FootNote, Language: a.Language,
		Paying: NewPaying(a.Paying),
		Fields: Fields(a.Fields), CustomerFields: Fields(a.CustomerFields),
	}
}

// NewPaying is how an invoice said it could be paid online, p, as the sheet
// is sent it; nil, sent as null, when it could not be.
func NewPaying(p *models.SentPaying) *Paying {
	if p == nil {
		return nil
	}
	return &Paying{
		Site: p.Site, Methods: append([]string{}, p.Methods...), FeePercent: float64(p.FeeRate) / 1000,
		FeeFixed: p.FeeFixed, PayPalFeePercent: float64(p.PayPalFeeRate) / 1000, PayPalFeeFixed: p.PayPalFeeFixed,
		OnlineOnly: p.OnlineOnly,
	}
}

// Invoice is a sent invoice as the pages that show it to its customer are
// sent it, the page its link opens and the portal's: what the sheet prints,
// and where it stands on Today, the business's day: due, overdue, paid or
// void. The amounts are in minor units of Currency: AmountPaid is what
// payments have paid of Total, of which AmountCredit is what the customer's
// account credit paid, which the sheet prints apart, and Balance what is
// left to pay, nothing on a paid or void invoice; Clearing is what of
// Balance bank payments still
// clearing bring, which the invoice still owes until the bank answers; PaidOn
// is the day it was paid in full, where the business is, "" until it is. Its
// lines name no product, which is the business's own word for what it
// sells.
type Invoice struct {
	Number     string `json:"number"`
	Status     string `json:"status"`
	Today      string `json:"today"`
	Title      string `json:"title"`
	IssuedOn   string `json:"issued_on"`
	TermsDays  int    `json:"terms_days"`
	DueOn      string `json:"due_on"`
	Currency   string `json:"currency"`
	Note       string `json:"note"`
	TermsText  string `json:"terms_text"`
	Lines      []Line `json:"lines"`
	Taxes      []Tax  `json:"taxes"`
	Subtotal   int64  `json:"subtotal"`
	TaxTotal   int64  `json:"tax_total"`
	Total      int64  `json:"total"`
	AmountPaid int64  `json:"amount_paid"`
	// AmountCredit is the part of AmountPaid account credit paid.
	AmountCredit int64  `json:"amount_credit"`
	Balance      int64  `json:"balance"`
	Clearing     int64  `json:"clearing"`
	PaidOn       string `json:"paid_on"`
	SentAs       SentAs `json:"sent_as"`
	// LateFees are the late fees standing on it, which Total includes, the
	// first added first.
	LateFees []LateFee `json:"late_fees"`
	// Deposit is the deposit it takes off, which Total is less, as it bills
	// the rest of a quote; null when it takes none.
	Deposit *Deposit `json:"deposit"`
}

// Deposit is the deposit an invoice for the rest of a quote takes off: what
// the quote's deposit invoice billed, in minor units of the invoice's
// currency, and that invoice's number, "" until it has one.
type Deposit struct {
	Amount int64  `json:"amount"`
	Number string `json:"number"`
}

// NewDeposit is the deposit inv takes off, the deposit invoice numbered
// number; nil for an invoice that takes none.
func NewDeposit(inv models.Invoice, number string) *Deposit {
	if inv.Deposit == 0 {
		return nil
	}
	return &Deposit{Amount: inv.Deposit, Number: number}
}

// NewInvoice is o, a sent invoice, as its customer is shown it on today, the
// business's day, with only the fields shown them in the portal, and the
// logo it was sent with, which logos say where to find. Every sent invoice
// has its number.
func NewInvoice(ctx context.Context, o *invsvc.Opened, today string, logos Logos) Invoice {
	inv := o.Invoice
	return Invoice{
		Number: *inv.Number, Status: inv.Standing(today), Today: today, Title: inv.Title, IssuedOn: inv.IssuedOn,
		TermsDays: inv.TermsDays, DueOn: inv.DueOn, Currency: inv.Currency, Note: inv.Note, TermsText: inv.TermsText,
		Lines: Lines(o.Lines, nil), Taxes: Taxes(o.Taxes), Subtotal: inv.Subtotal, TaxTotal: inv.TaxTotal,
		Total: inv.Total, AmountPaid: inv.AmountPaid, AmountCredit: inv.AmountCredit, Balance: inv.Balance(),
		Clearing: inv.AmountClearing, PaidOn: inv.PaidOn, SentAs: NewSentAs(ctx, inv.SentAs, logos).Theirs(),
		LateFees: LateFees(o.Fees), Deposit: NewDeposit(inv, o.DepositNumber),
	}
}
