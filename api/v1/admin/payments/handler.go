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

// Package payments is admin's Payments: every payment that came in, one
// payment's page, and recording a payment that came some other way than
// through a payment provider, shared between the customer's open invoices;
// the cards and bank accounts customers saved, which staff charge for an
// invoice with the customer's agreement, and may remove; and customers'
// account credit, which staff apply to their invoices; and each customer's
// autopay, which staff see, may turn off, and may turn on with a support
// code the customer reads back, or send the customer a link to turn it on
// themselves.
package payments

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	paysvc "github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the payments. Its subscriptions are a customer's, which
// their autopay pays.
type Handler struct {
	payments      *paysvc.Service
	subscriptions *subsvc.Service
	// portal sends the links that sign a customer's contact in to the
	// portal, one of which turns autopay on.
	portal *portal.Service
}

// NewHandler returns the handler.
func NewHandler(s *paysvc.Service, subs *subsvc.Service, p *portal.Service) *Handler {
	return &Handler{payments: s, subscriptions: subs, portal: p}
}

// paymentRequest is a payment as the page or the invoice's window records
// it. The field names are those a refusal names in its details, for the
// form to say what is wrong under the field. Amounts are in minor units of
// the customer's currency: the page turns what is typed into them, so no
// amount crosses as a fraction that could round.
type paymentRequest struct {
	// Customer is the slug of the customer it came from.
	Customer   string `json:"customer"`
	Amount     int64  `json:"amount"`
	ReceivedOn string `json:"received_on"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	// Invoices are what it pays: each open invoice by its number, and how
	// much goes to it.
	Invoices []applyRequest `json:"invoices"`
	// LeftOver is what is done with what of the amount goes to no invoice:
	// "credit" keeps it as the customer's account credit, and "give_back"
	// marks it to give back.
	LeftOver string `json:"left_over"`
	// EmailReceipt emails its receipt to every address the customer's
	// invoices go to, as it is recorded.
	EmailReceipt bool `json:"email_receipt"`
	// Fields are what it holds in the business's own fields on payments, by
	// variable: a string, or a list of choices for several of a list. A
	// refusal of one names it as fields.<variable>.
	Fields customfields.Entered `json:"fields"`
}

// applyRequest is how much of a payment goes to one invoice.
type applyRequest struct {
	Number string `json:"number"`
	Amount int64  `json:"amount"`
}

func (r paymentRequest) input() paysvc.Input {
	in := paysvc.Input{
		Customer: r.Customer, Amount: r.Amount, ReceivedOn: r.ReceivedOn, Method: r.Method, Reference: r.Reference,
		Invoices: make([]paysvc.Apply, 0, len(r.Invoices)), LeftOver: r.LeftOver, EmailReceipt: r.EmailReceipt,
		Fields: r.Fields,
	}
	for _, a := range r.Invoices {
		in.Invoices = append(in.Invoices, paysvc.Apply{Number: a.Number, Amount: a.Amount})
	}
	return in
}

// refundRequest is money to give back from a payment, as its window asks:
// how much, in minor units of the payment's currency, and whether the card
// fee goes back too, which the amount then counts in; why, one of the reasons
// the window offers, with what staff write; and the invoice it was asked for
// from, when it was, which it comes off first.
type refundRequest struct {
	Amount  int64  `json:"amount"`
	Fee     bool   `json:"fee"`
	Reason  string `json:"reason"`
	Note    string `json:"note"`
	Invoice string `json:"invoice"`
}

func (r refundRequest) input() paysvc.RefundInput {
	return paysvc.RefundInput{Amount: r.Amount, Fee: r.Fee, Reason: r.Reason, Note: r.Note, Invoice: r.Invoice}
}

// chargeRequest is a charge to a customer's saved card, bank account or
// PayPal account, as an invoice's window makes it: the invoice, by its
// number, all of whose balance it pays; the method, by its ID; and whether
// staff ticked that the customer agreed to it. What it comes to, the card or
// PayPal fee included, is the server's to work out, and never sent.
type chargeRequest struct {
	Invoice string `json:"invoice"`
	Method  uint64 `json:"method"`
	Agreed  bool   `json:"agreed"`
}

func (r chargeRequest) choice() paysvc.ChargeChoice {
	return paysvc.ChargeChoice{Method: r.Method, Agreed: r.Agreed}
}

// chargedResponse is what a charge made: the try's reference and status,
// and the payment, as its page shows it. A card or PayPal account the
// provider is still working on has made none yet (Payment null, Status
// processing): the payment is made when the provider's event says the money
// went through, and the invoice shows it then. A bank account's payment is
// made at once, clearing until the bank confirms it.
type chargedResponse struct {
	Reference string           `json:"reference"`
	Status    string           `json:"status"`
	Payment   *paymentResponse `json:"payment"`
}

func newChargedResponse(l utils.Locale, o *paysvc.Outcome) chargedResponse {
	out := chargedResponse{Reference: o.Try.Reference, Status: o.Try.Status}
	if o.Payment != nil {
		p := newPaymentResponse(l, o.Payment)
		out.Payment = &p
	}
	return out
}

// customerResponse is who a payment came from, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// listedResponse is a payment as the list shows it: its number, its
// receipt's, which shares it, and its status, who it came from, the day it
// came in, how it came and who recorded it, and what it paid towards
// invoices and the processing fee on top, in minor units of Currency. One
// paid online names the payment provider it came through, which says it
// was paid online rather than recorded, and the card's brand or the bank's
// name and the last four digits, which name it ("Visa ••4242", "Ledyard Bank
// ••3307"); all are empty for one recorded by hand.
//
// A bank payment is received the day it started. While it clears, ClearsOn
// is the day it should clear about, which the list says under its status;
// one the bank returned has failed, and Failure is why, in the bank's words
// as the provider gave them, which the list says there instead. Autopay is
// whether autopay charged it, by itself or when staff tried it now, which
// the list says under its number.
type listedResponse struct {
	Number     string           `json:"number"`
	Receipt    string           `json:"receipt"`
	Status     string           `json:"status"`
	Customer   customerResponse `json:"customer"`
	ReceivedOn string           `json:"received_on"`
	Method     string           `json:"method"`
	Reference  string           `json:"reference"`
	RecordedBy string           `json:"recorded_by"`
	Provider   string           `json:"provider"`
	Card       string           `json:"card"`
	Bank       string           `json:"bank"`
	Last4      string           `json:"last4"`
	Currency   string           `json:"currency"`
	Amount     int64            `json:"amount"`
	Fee        int64            `json:"fee"`
	ClearsOn   string           `json:"clears_on"`
	Failure    string           `json:"failure"`
	Autopay    bool             `json:"autopay"`
}

func newListedResponse(l utils.Locale, p *models.Payment, c *models.Customer, failure string) listedResponse {
	return listedResponse{
		Number: p.Number, Receipt: p.Receipt(), Status: p.Status, Customer: customerResponse{Slug: c.Slug, Name: c.Name},
		ReceivedOn: p.ReceivedOn, Method: p.Method, Reference: p.Reference, RecordedBy: p.RecordedBy,
		Provider: p.Provider, Card: p.CardBrand, Bank: p.BankName, Last4: p.Last4, Currency: p.Currency,
		Amount: p.Amount, Fee: p.Fee, ClearsOn: paysvc.ClearsOn(*p), Failure: apierr.Retold(l, failure),
		Autopay: p.Autopay,
	}
}

// paymentsResponse is a page of payments, with what the page says above
// them whatever its filters but whose payments they are: how many came in
// this year, how many of those autopay made and how many staff recorded by
// hand, and what they brought in, what came in over the last 30 days and
// in how many payments, and what the bank payments still clearing are for and
// how many there are, which the Clearing tab counts, each sum in every
// currency, the customer's or the business's first. A bank payment's money
// counts on the day it cleared.
//
// Fees are the processing fees customers paid on top this year, and FeesBy
// what they paid on cards and on PayPal; Kept is what the payment providers
// kept of this year's payments, in the currency each kept it in, and KeptBy
// what each provider kept, this server's first. Providers are this server's
// payment providers, the card provider's first, which the Provider filter
// offers.
//
// Refunds is how many refunds there have been of the payments, ever, and how
// many of the payments have money marked to give back, which the Refunds tab
// counts beside All; Failed how many of autopay's tries the bank declined,
// which the Failed tab counts.
type paymentsResponse struct {
	response.Page[listedResponse]
	ThisYear        int64                  `json:"this_year"`
	ThisYearAutopay int64                  `json:"this_year_autopay"`
	ThisYearByHand  int64                  `json:"this_year_by_hand"`
	Paid            []sumResponse          `json:"paid"`
	Fees            []sumResponse          `json:"fees"`
	FeesBy          []methodSumsResponse   `json:"fees_by"`
	Kept            []sumResponse          `json:"kept"`
	KeptBy          []providerSumsResponse `json:"kept_by"`
	Providers       []string               `json:"providers"`
	Collected       []sumResponse          `json:"collected"`
	CollectedCount  int64                  `json:"collected_count"`
	Clearing        []sumResponse          `json:"clearing"`
	ClearingCount   int64                  `json:"clearing_count"`
	Refunds         int64                  `json:"refunds"`
	Failed          int64                  `json:"failed"`
}

// methodSumsResponse is what payments made with one method came to, in each
// currency.
type methodSumsResponse struct {
	Method string        `json:"method"`
	Sums   []sumResponse `json:"sums"`
}

// providerSumsResponse is what one payment provider kept, by its name, in
// each currency.
type providerSumsResponse struct {
	Provider string        `json:"provider"`
	Sums     []sumResponse `json:"sums"`
}

// newMethodSums and newProviderSums are figures by method and by provider as
// the API says them.
func newMethodSums(in []paysvc.MethodSums) []methodSumsResponse {
	out := make([]methodSumsResponse, 0, len(in))
	for _, m := range in {
		out = append(out, methodSumsResponse{Method: m.Method, Sums: sums(m.Sums)})
	}
	return out
}

func newProviderSums(in []paysvc.ProviderSums) []providerSumsResponse {
	out := make([]providerSumsResponse, 0, len(in))
	for _, p := range in {
		out = append(out, providerSumsResponse{Provider: p.Provider, Sums: sums(p.Sums)})
	}
	return out
}

// refundsResponse is a page of refunds, with what this year's came to in
// each currency, the business's first; and every payment with money marked to
// give back, the one waiting longest first, with what that money comes to in
// each currency, the business's first.
type refundsResponse struct {
	response.Page[listedRefundResponse]
	ThisYear   []sumResponse      `json:"this_year"`
	ToGiveBack []giveBackResponse `json:"to_give_back"`
	GiveBack   []sumResponse      `json:"give_back"`
}

// giveBackResponse is money marked to give back as the Refunds tab lists it
// until a refund takes it: the number of the payment it is part of, whose it
// is, the day that payment came in and how, who recorded it, by name, and how
// much is to give back, in minor units of its currency.
type giveBackResponse struct {
	Payment    string           `json:"payment"`
	Customer   customerResponse `json:"customer"`
	ReceivedOn string           `json:"received_on"`
	Method     string           `json:"method"`
	Reference  string           `json:"reference"`
	RecordedBy string           `json:"recorded_by"`
	Currency   string           `json:"currency"`
	Amount     int64            `json:"amount"`
}

// listedRefundResponse is a refund as the Refunds tab lists it: the number of
// the payment it was of, and of the credit note whose credit it was, for a
// credit note's ("" for any other), whose it was, how that payment came,
// which is the way the money went back, how much went back in the payment's
// currency, why, the day and who gave it back. One paid online names the
// payment provider it came through, as the payments list does, and the
// money went back through it: to its card or bank account, named by the
// card's brand or the bank's name and the last four digits, or to its
// PayPal account. One recorded by hand, with no provider, staff gave back by
// hand.
type listedRefundResponse struct {
	Payment    string           `json:"payment"`
	CreditNote string           `json:"credit_note"`
	Customer   customerResponse `json:"customer"`
	Method     string           `json:"method"`
	Reference  string           `json:"reference"`
	Provider   string           `json:"provider"`
	Card       string           `json:"card"`
	Bank       string           `json:"bank"`
	Last4      string           `json:"last4"`
	Currency   string           `json:"currency"`
	Amount     int64            `json:"amount"`
	Reason     string           `json:"reason"`
	Note       string           `json:"note"`
	RefundedOn string           `json:"refunded_on"`
	RefundedBy string           `json:"refunded_by"`
}

// sums are some sums as the API says them.
func sums(in []paysvc.Sum) []sumResponse {
	out := make([]sumResponse, 0, len(in))
	for _, s := range in {
		out = append(out, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

// sumResponse is what payments come to in one currency, in its minor units.
type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// paymentResponse is a payment as its page shows it: as the list has it,
// with when it was recorded, what it paid, what went back of it, the first
// first, and how much more can, its trail, the latest first, and the emails
// that carried its receipt, the first first. Refundable is what can still
// go back, the card fee counted in, and RefundableFee how much of that is the
// fee, which goes back only when staff ask for it too; both are nothing for a
// payment none of whose money can go back: one still clearing, one that
// failed, and one all of which went back already.
//
// One paid online has the provider's own ID for it, which the page shows
// with Copy, for finding it at the provider, and its ID for what moved the
// money, ProviderCharge: PayPal's capture, which the page shows in its place,
// as PayPal's own pages and receipts name the payment by it, or Stripe's
// charge; "" before anything has moved. PayerEmail is the PayPal account it
// was paid from, "" for any other way. ProviderFee is what the provider kept
// of it as its own fee, in minor units of ProviderFeeCurrency, which may not
// be the payment's: null for one recorded by hand, and until the provider
// says. DisputeFee is what the provider kept for the payment's disputes,
// its fees less any it gave back, in minor units of DisputeFeeCurrency,
// which may not be the payment's either: null until a dispute of it has
// moved money, as the provider says it. It has the terms of the fee it was
// charged, as they were when it was paid, which name the fee ("Card
// processing fee, 3%"): FeePercent a percent, FeeFixed in minor units. Its
// events are what the provider said of it, the latest first, which its trail
// joins in. DashboardURL is its own page at the provider, where a dispute is
// answered, while the server takes payments through that provider, and ""
// otherwise.
//
// A bank payment that cleared has the day it did in ClearedOn, as YYYY-MM-DD
// in the business's time; every other payment has "". Contact is who staff
// deal with at the customer, by name, whom the page names as the one told
// when the bank returns a payment still clearing. BankEmails are the emails
// that told the customer a bank payment started, and that the bank returned
// it, the first first, which its trail says apart from its receipt's.
// AutopaySince is the agreement autopay charges the PayPal account it was
// paid from under, while it does, which the page says under the account:
// since when it is saved for autopay, and who agreed; null for any other
// payment. Saved is the card it was paid with as the customer has it saved
// now, whose expiry the page says under the card; null for any other way,
// and for a card they have not saved. Fields are the business's own fields
// on payments, every one in its order, with what the payment holds in each,
// as staff see them all.
type paymentResponse struct {
	listedResponse
	ProviderPayment string         `json:"provider_payment"`
	ProviderCharge  string         `json:"provider_charge"`
	PayerEmail      string         `json:"payer_email"`
	FeePercent      float64        `json:"fee_percent"`
	FeeFixed        int64          `json:"fee_fixed"`
	CreatedAt       time.Time      `json:"created_at"`
	Paid            []paidResponse `json:"paid"`
	// Credit is what of the payment went to no invoice, and is kept as the
	// customer's account credit, once the payment is in hand; GiveBack is
	// what of it is marked to give back, which no refund has taken yet; and
	// LeftOver is what staff said becomes of what went to no invoice as they
	// recorded it, "give_back" or "credit", or "" for a payment made online,
	// whose left over is always kept as credit.
	Credit        int64                   `json:"credit"`
	GiveBack      int64                   `json:"give_back"`
	LeftOver      string                  `json:"left_over"`
	Refunds       []refundResponse        `json:"refunds"`
	Refundable    int64                   `json:"refundable"`
	RefundableFee int64                   `json:"refundable_fee"`
	Trail         []trailResponse         `json:"trail"`
	ReceiptEmails []receiptEmailResponse  `json:"receipt_emails"`
	Events        []providerEventResponse `json:"events"`
	DashboardURL  string                  `json:"dashboard_url"`
	ClearedOn     string                  `json:"cleared_on"`
	Contact       string                  `json:"contact"`
	BankEmails    []bankEmailResponse     `json:"bank_emails"`
	AutopaySince  *agreementResponse      `json:"autopay_since"`
	Saved         *savedResponse          `json:"saved"`
	// ProviderFee and DisputeFee are pointers so that a fee of nothing is
	// told apart from one not known yet.
	ProviderFee         *int64        `json:"provider_fee"`
	ProviderFeeCurrency string        `json:"provider_fee_currency"`
	Fields              []sheet.Field `json:"fields"`
	DisputeFee          *int64        `json:"dispute_fee"`
	DisputeFeeCurrency  string        `json:"dispute_fee_currency"`
}

// bankEmailResponse is one email that told the customer of a bank payment,
// as its trail says it: which it was, by its template, "bank_started" or
// "bank_returned", who it went to, by name and address, and whether it has
// gone and when.
type bankEmailResponse struct {
	Template string     `json:"template"`
	Name     string     `json:"name"`
	To       string     `json:"to"`
	Status   string     `json:"status"`
	SentAt   *time.Time `json:"sent_at"`
}

// providerEventResponse is one event the payment provider sent about a
// payment, as its trail says it: the provider's ID for it, which Payment
// events opens it by, the provider, the event's name there, where it stands,
// whether staff marked it handled, and when BillCycle took it in.
type providerEventResponse struct {
	Event      string    `json:"event"`
	Provider   string    `json:"provider"`
	Type       string    `json:"type"`
	Status     string    `json:"status"`
	Handled    bool      `json:"handled"`
	ReceivedAt time.Time `json:"received_at"`
}

// refundResponse is money given back from a payment: how much, in minor
// units of the payment's currency, and how much of that was the card fee,
// why, with what staff wrote, the day it went back and who gave it, by name,
// and how much came off each invoice, in the order it came off them.
type refundResponse struct {
	Amount     int64          `json:"amount"`
	Fee        int64          `json:"fee"`
	Reason     string         `json:"reason"`
	Note       string         `json:"note"`
	RefundedOn string         `json:"refunded_on"`
	RefundedBy string         `json:"refunded_by"`
	Invoices   []paidResponse `json:"invoices"`
	// ReversedOn is the day the money a lost dispute took came back, "" for
	// a refund that stands: the page lists the loss, marked reversed, and
	// counts it as gone nowhere else.
	ReversedOn string `json:"reversed_on"`
}

// receiptEmailResponse is one email that carried a payment's receipt, as the
// page says where the receipt went: the address, whether it has gone and
// when, and why it failed, for a failure nobody has dealt with, which the
// page leads to on Emails. ID is the email's, which Emails opens it by.
type receiptEmailResponse struct {
	ID     uint64     `json:"id"`
	To     string     `json:"to"`
	Status string     `json:"status"`
	SentAt *time.Time `json:"sent_at"`
	Error  string     `json:"error"`
}

// paidResponse is how much of a payment went to one invoice, and what the
// invoice was for: as the payment came in, or, from the account credit it
// left (FromCredit), on the day AppliedOn, as AppliedBy, by name, applied it.
// RunSent is when the subscription's run that made the invoice sent it,
// which the payment's trail starts with ("INV-2026-0395 issued by its
// subscription"); null for an invoice no run sent: one made otherwise, or a
// run's draft staff sent.
type paidResponse struct {
	Number     string     `json:"number"`
	Title      string     `json:"title"`
	Amount     int64      `json:"amount"`
	FromCredit bool       `json:"from_credit"`
	AppliedOn  string     `json:"applied_on"`
	AppliedBy  string     `json:"applied_by"`
	RunSent    *time.Time `json:"run_sent"`
}

// trailResponse is one thing that happened to a payment: who did what, and
// when. Details are what the action's words need, by the names the action
// gave them.
type trailResponse struct {
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

// newPaymentResponse is f as its page shows it. Its times are written in UTC,
// as each engine hands them back in a zone of its own (PostgreSQL in the
// session's), so that the same moment always reads the same.
func newPaymentResponse(l utils.Locale, f *paysvc.Found) paymentResponse {
	out := paymentResponse{
		listedResponse: newListedResponse(l, &f.Payment, &f.Customer, f.Failure), ProviderPayment: f.Payment.ProviderPayment,
		ProviderCharge: f.Payment.ProviderCharge, PayerEmail: f.Payment.PayerEmail,
		ProviderFee: f.Payment.ProviderFee, ProviderFeeCurrency: f.Payment.ProviderFeeCurrency,
		DisputeFee: f.Payment.DisputeFee, DisputeFeeCurrency: f.Payment.DisputeFeeCurrency,
		FeePercent: float64(f.Payment.FeeRate) / 1000, FeeFixed: f.Payment.FeeFixed, CreatedAt: f.Payment.CreatedAt.UTC(),
		Refunds: make([]refundResponse, 0, len(f.Refunds)), Trail: make([]trailResponse, 0, len(f.Trail)),
		ReceiptEmails: make([]receiptEmailResponse, 0, len(f.Emails)),
		Events:        make([]providerEventResponse, 0, len(f.Events)),
		DashboardURL:  f.DashboardURL, ClearedOn: f.Payment.ClearedOn, Contact: f.Customer.Contact,
		BankEmails: make([]bankEmailResponse, 0, len(f.Told)), Credit: f.Payment.Credit(),
		GiveBack: f.Payment.GiveBack, LeftOver: f.Payment.LeftOver,
	}
	if a := f.AutopaySince; a != nil {
		out.AutopaySince = &agreementResponse{How: a.How, AgreedBy: a.AgreedBy, AgreedAt: a.AgreedAt.UTC()}
	}
	if f.Saved != nil {
		saved := savedOf(*f.Saved)
		out.Saved = &saved
	}
	for _, e := range f.Events {
		out.Events = append(out.Events, providerEventResponse{
			Event: e.EventID, Provider: e.Provider, Type: e.EventType, Status: e.Status, Handled: e.HandledAt != nil,
			ReceivedAt: e.ReceivedAt.UTC(),
		})
	}
	for _, e := range f.Told {
		r := bankEmailResponse{Template: e.Template, Name: e.ToName, To: e.ToAddress, Status: e.Status}
		if e.SentAt != nil {
			at := e.SentAt.UTC()
			r.SentAt = &at
		}
		out.BankEmails = append(out.BankEmails, r)
	}
	for _, e := range f.Emails {
		r := receiptEmailResponse{ID: e.ID, To: e.ToAddress, Status: e.Status}
		if e.SentAt != nil {
			at := e.SentAt.UTC()
			r.SentAt = &at
		}
		// A failure somebody has dealt with, by sending it again or marking
		// it handled, is no longer the page's to report.
		if e.Status == models.EmailFailed && e.HandledAt == nil {
			r.Error = e.LastError
		}
		out.ReceiptEmails = append(out.ReceiptEmails, r)
	}
	out.Paid = newPaidResponses(f.Paid)
	held := make([]models.SentField, len(f.Fields))
	for i, h := range f.Fields {
		held[i] = h.Sent(h.Value)
	}
	out.Fields = sheet.Fields(held)
	for _, g := range f.Refunds {
		out.Refunds = append(out.Refunds, refundResponse{
			Amount: g.Refund.Amount, Fee: g.Refund.Fee, Reason: g.Refund.Reason, Note: g.Refund.Note,
			RefundedOn: g.Refund.RefundedOn, RefundedBy: g.Refund.RefundedBy, Invoices: newPaidResponses(g.Off),
			ReversedOn: g.Refund.ReversedOn,
		})
	}
	amount, fee := f.Left()
	out.Refundable, out.RefundableFee = amount+fee, fee
	for _, a := range f.Trail {
		// The details are written as a JSON object (services/audit), and
		// sent as they are; an entry whose details are not one has none to
		// give.
		details := json.RawMessage(a.Details)
		if !json.Valid(details) {
			details = json.RawMessage("{}")
		}
		out.Trail = append(out.Trail, trailResponse{
			OccurredAt: a.OccurredAt.UTC(), ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action,
			Details: details,
		})
	}
	return out
}

// newPaidResponses is how much went to each invoice, or came off it, in
// order; every invoice a payment paid has its number, as it was sent.
func newPaidResponses(in []paysvc.Paid) []paidResponse {
	out := make([]paidResponse, 0, len(in))
	for _, p := range in {
		number := ""
		if p.Invoice.Number != nil {
			number = *p.Invoice.Number
		}
		r := paidResponse{
			Number: number, Title: p.Invoice.Title, Amount: p.Amount, FromCredit: p.Credit, AppliedOn: p.AppliedOn,
			AppliedBy: p.AppliedBy,
		}
		// A run sends its invoice as BillCycle, which nobody scheduled
		// (services/invoices scheduleRun); a draft of a run staff sent says
		// who did.
		if inv := p.Invoice; inv.SubscriptionID != nil && inv.SentAt != nil && inv.SentBy == audit.System.Name {
			at := inv.SentAt.UTC()
			r.RunSent = &at
		}
		out = append(out, r)
	}
	return out
}

// creditRequest is account credit applied to an invoice from its page: the
// invoice's number, and how much, in minor units of its currency.
type creditRequest struct {
	Invoice string `json:"invoice"`
	Amount  int64  `json:"amount"`
}

// creditResponse is a customer's account credit: how much, in minor units of
// the currency they are billed in, and where it is held: the payments it was
// left over from and the credit notes that gave it, the oldest first, which is
// the order it is spent in.
type creditResponse struct {
	Amount   int64                `json:"amount"`
	Currency string               `json:"currency"`
	From     []creditFromResponse `json:"from"`
}

// creditFromResponse is a payment that holds account credit: its number, the
// day it was received, and how much of the credit it holds; or, when
// CreditNote, a credit note that does: its number, the day it was issued,
// why it was given (Reason), and how much it holds.
type creditFromResponse struct {
	Number     string `json:"number"`
	ReceivedOn string `json:"received_on"`
	CreditNote bool   `json:"credit_note"`
	IssuedOn   string `json:"issued_on"`
	Reason     string `json:"reason"`
	Amount     int64  `json:"amount"`
}

func newCreditResponse(c *paysvc.Credit) creditResponse {
	held := c.Held()
	out := creditResponse{Amount: c.Amount, Currency: c.Currency, From: make([]creditFromResponse, 0, len(held))}
	for _, h := range held {
		from := creditFromResponse{Number: h.Number(), Amount: h.Amount()}
		if n := h.Note; n != nil {
			from.CreditNote, from.IssuedOn, from.Reason = true, n.IssuedOn, n.Reason
		} else {
			from.ReceivedOn = h.Payment.ReceivedOn
		}
		out.From = append(out.From, from)
	}
	return out
}

// appliedResponse is an invoice as account credit applied to it left it, on
// today, the business's day: where it stands, what it was paid, and of that
// what credit paid, what is left to pay, and the day it was paid in full, ""
// while it is not.
type appliedResponse struct {
	Number       string `json:"number"`
	Status       string `json:"status"`
	AmountPaid   int64  `json:"amount_paid"`
	AmountCredit int64  `json:"amount_credit"`
	Balance      int64  `json:"balance"`
	PaidOn       string `json:"paid_on"`
}

func newAppliedResponse(inv *models.Invoice, today string) appliedResponse {
	return appliedResponse{
		Number: *inv.Number, Status: inv.Standing(today), AmountPaid: inv.AmountPaid, AmountCredit: inv.AmountCredit,
		Balance: inv.Balance(), PaidOn: inv.PaidOn,
	}
}

// choicesResponse is what recording a payment offers: the customers it can
// come from, by name; the ways it can have come, in the order offered; and
// Today, the business's day, which it is received on unless another is
// chosen and which it can be received on at the latest.
type choicesResponse struct {
	Customers []customerResponse `json:"customers"`
	Methods   []string           `json:"methods"`
	Today     string             `json:"today"`
}

// openResponse is a customer's open invoices, the soonest due first, the
// order a payment fills them in; the customer's currency, which a payment
// from them is in; Next, the number the payment would take; Today, the
// business's day, which says what is late; SendTo, every address the
// payment's receipt is emailed to (models.Customer.ReceiptsTo); and
// PaymentFields, the business's own fields a payment from them must hold
// (customfields.Asked), which the window recording a payment from each of
// several customers asks for. Record a payment asks for every field itself,
// and says when what is left over as credit comes off, NextInvoice, the day
// the customer's next invoice is made ("" when none of their subscriptions
// will make one), and that the payment shows in their portal at once only
// where they have the portal, Portal.
type openResponse struct {
	Customer      customerResponse     `json:"customer"`
	Currency      string               `json:"currency"`
	Invoices      []openInvoice        `json:"invoices"`
	Next          string               `json:"next"`
	Today         string               `json:"today"`
	SendTo        []string             `json:"send_to"`
	PaymentFields []fieldAskedResponse `json:"payment_fields"`
	NextInvoice   string               `json:"next_invoice"`
	Portal        bool                 `json:"portal"`
}

// fieldAskedResponse is one of the business's own fields as a form asks for
// it, as an invoice's page gives it: by its variable, which the value travels
// by, with its name, its type and the choices of a list. Every field asked
// of a payment is required of it, so Required is always true and
// RequiredWhen, the variable of the customer's field it depends on, always
// "": the server has already seen that the customer's answer makes it
// required.
type fieldAskedResponse struct {
	Var          string   `json:"var"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Choices      []string `json:"choices"`
	Required     bool     `json:"required"`
	RequiredWhen string   `json:"required_when"`
}

// keptResponse is a customer's saved cards, bank accounts and PayPal
// account as staff see them, the newest first; the payment provider that
// keeps cards and bank accounts, and whether it takes payments now; the
// customer's currency, the ways a saved one may be charged by as Settings ›
// Payments offers them in it, PayPal among them only while PayPal takes
// payments; the card fee a charge to a card adds and the PayPal fee one to a
// PayPal account adds, each a percent to two decimal places and a fixed
// amount in minor units, both 0 when there is none; whether the customer may
// save a PayPal account in the portal now (paypal); and Contact, who at the
// customer agrees to a charge, by name: their contact, or the customer's
// name when they name none.
type keptResponse struct {
	Saved     []savedResponse `json:"saved"`
	Provider  string          `json:"provider"`
	Ready     bool            `json:"ready"`
	Currency  string          `json:"currency"`
	Methods   []string        `json:"methods"`
	CardFee   feeResponse     `json:"card_fee"`
	PayPalFee feeResponse     `json:"paypal_fee"`
	PayPal    bool            `json:"paypal"`
	Contact   string          `json:"contact"`
}

// feeResponse is a processing fee: a percent of what is charged, and a
// fixed amount in minor units.
type feeResponse struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
}

// savedResponse is a saved card, bank account or PayPal account as staff
// see it: its ID, which charges and removes it; the way it pays, "card",
// "bank_account" or "paypal"; the card's brand and expiry, or the account's
// bank, "" when the provider did not say; the last four digits; a PayPal
// account's address (email); when it was saved, and by whom at the
// customer, in the portal; and the payment provider that keeps it, which a
// PayPal account and a card do not share.
type savedResponse struct {
	ID       uint64    `json:"id"`
	Method   string    `json:"method"`
	Brand    string    `json:"brand"`
	Bank     string    `json:"bank"`
	Last4    string    `json:"last4"`
	ExpMonth int       `json:"exp_month"`
	ExpYear  int       `json:"exp_year"`
	Email    string    `json:"email"`
	SavedAt  time.Time `json:"saved_at"`
	SavedBy  string    `json:"saved_by"`
	Provider string    `json:"provider"`
}

func newKeptResponse(k *paysvc.Kept) keptResponse {
	out := keptResponse{
		Saved: make([]savedResponse, 0, len(k.Saved)), Provider: k.Offer.Provider, Ready: k.Offer.Ready,
		Currency: k.Offer.Currency, Methods: k.Offer.Methods,
		CardFee:   feeResponse{Percent: k.Offer.FeePercent, Fixed: k.Offer.FeeFixed},
		PayPalFee: feeResponse{Percent: k.Offer.PayPalFeePercent, Fixed: k.Offer.PayPalFeeFixed},
		PayPal:    k.PayPal, Contact: k.Customer.Contact,
	}
	if out.Contact == "" {
		out.Contact = k.Customer.Name
	}
	for _, m := range k.Saved {
		out.Saved = append(out.Saved, savedOf(m))
	}
	return out
}

// savedOf is m as staff are sent a saved card, bank account or PayPal
// account.
func savedOf(m models.PaymentMethod) savedResponse {
	return savedResponse{
		ID: m.ID, Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4, ExpMonth: m.ExpMonth,
		ExpYear: m.ExpYear, Email: m.PayerEmail, SavedAt: m.CreatedAt, SavedBy: m.SavedBy, Provider: m.Provider,
	}
}

// openInvoice is an open invoice as the page lists it to be paid: its number
// and what it was for, the day it is due, its total and what can still be
// paid of it, in minor units of its currency. What can be paid leaves out
// what a bank payment still clearing brings it. LateFees is how many late
// fees stand on it, and FeesTotal what they add to its total.
type openInvoice struct {
	Number    string `json:"number"`
	Title     string `json:"title"`
	DueOn     string `json:"due_on"`
	Currency  string `json:"currency"`
	Total     int64  `json:"total"`
	Balance   int64  `json:"balance"`
	LateFees  int    `json:"late_fees"`
	FeesTotal int64  `json:"fees_total"`
}

// autopayResponse is a customer's autopay as staff see it: its status (on,
// paused or off); the saved card or bank account it charges, null while it is
// off or paused; the day it charges each invoice (issued or due), and whether
// Settings › Autopay fixes that day for everyone (fixed) rather than the
// customer choosing it; the agreement in force, null while it is off or
// paused; the customer's subscriptions that have not ended, each with whether
// autopay pays it; the next charge, null while there is none to make;
// Contact, who at the customer turns it on, by name: their contact, or the
// customer's name when they name none; Retries, the days after a declined
// first try that it is tried again, as Settings › Autopay & retries has them
// now, none for one try; and Kinds, the ways the customer can save a method
// for autopay now (paysvc.Autopay's Offer), which the customer's form names
// while autopay is off.
type autopayResponse struct {
	Status        string              `json:"status"`
	Method        *savedResponse      `json:"method"`
	ChargeOn      string              `json:"charge_on"`
	Fixed         bool                `json:"fixed"`
	Agreement     *agreementResponse  `json:"agreement"`
	Subscriptions []autopaidResponse  `json:"subscriptions"`
	Next          *nextChargeResponse `json:"next"`
	Contact       string              `json:"contact"`
	Retries       []int               `json:"retries"`
	Kinds         []string            `json:"kinds"`
	// Codes is whether Settings lets staff turn autopay on with a support
	// code; Code is the code sent that still works, and ByCode what a code
	// turns autopay on with, each null while there is none, and while
	// autopay is on.
	Codes  bool            `json:"codes"`
	Code   *codeResponse   `json:"code"`
	ByCode *byCodeResponse `json:"by_code"`
	// GaveUp and LeftOut are why it is paused: the number of the invoice
	// whose last try was declined, when that paused it; and what keeps
	// autopay from the method they chose, which stays saved, when that pauses
	// it: its kind, which Settings leaves out (bank_account or paypal), or
	// that it can't pay the currency they are billed in (currency). Both are
	// "" when the method it charged is gone, as they are while autopay is on
	// or off.
	GaveUp  string `json:"gave_up"`
	LeftOut string `json:"left_out"`
	// ThisYear is what its charges came to this year, which the customer's
	// Autopay card says: "12 charges, none failed".
	ThisYear autopayYearResponse `json:"this_year"`
}

// autopayYearResponse is how many charges autopay made at a customer's
// invoices this year, declined ones too, and how many of them failed
// (paysvc.AutopayYear).
type autopayYearResponse struct {
	Charges int64 `json:"charges"`
	Failed  int64 `json:"failed"`
}

// codeResponse is a support code sent: the address it went to, when, and
// until when it works. The code itself is never answered.
type codeResponse struct {
	SentTo string    `json:"sent_to"`
	SentAt time.Time `json:"sent_at"`
	Until  time.Time `json:"until"`
	Tries  int       `json:"tries"`
}

// byCodeResponse is what a support code turns autopay on with: the address
// the code goes to, the account owner's; the saved method; the day it
// charges, and whether Settings fixes it; and the first charge it would
// make, null while nothing is due.
type byCodeResponse struct {
	SendTo   string              `json:"send_to"`
	Method   savedResponse       `json:"method"`
	ChargeOn string              `json:"charge_on"`
	Fixed    bool                `json:"fixed"`
	Next     *nextChargeResponse `json:"next"`
}

// codeRequest is the support code the customer read back, as staff typed
// it: spaces and dashes are let be.
type codeRequest struct {
	Code string `json:"code"`
}

// linkRequest is the subscription a link to turn autopay on opens, by its
// ID: the one whose form it was sent from.
type linkRequest struct {
	Subscription uint64 `json:"subscription" binding:"required"`
}

// linkResponse is where a link to turn autopay on went: the customer's
// address, for the page to say.
type linkResponse struct {
	SentTo string `json:"sent_to"`
}

// askedResponse is where an ask for a payment method went: the account
// owner's address, for the page to say.
type askedResponse struct {
	SentTo string `json:"sent_to"`
}

// agreementResponse is the agreement autopay charges under: how it was given
// (portal, or support_code), by whom, and when.
type agreementResponse struct {
	How      string    `json:"how"`
	AgreedBy string    `json:"agreed_by"`
	AgreedAt time.Time `json:"agreed_at"`
}

// autopaidResponse is a subscription of the customer's that has not ended,
// as their autopay names it: what it bills before tax and how often, in its
// currency's minor units, its status, and whether autopay pays it (charges).
type autopaidResponse struct {
	ID         uint64 `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Currency   string `json:"currency"`
	Amount     int64  `json:"amount"`
	EveryCount int    `json:"every_count"`
	EveryUnit  string `json:"every_unit"`
	OnDay      int    `json:"on_day"`
	Charges    bool   `json:"charges"`
}

// nextChargeResponse is the next charge autopay makes: for the subscription
// whose next invoice it pays, on the day it charges it, the invoice's total
// with its tax, the fee the method adds, and what is charged, the two
// together, in minor units of currency.
type nextChargeResponse struct {
	Subscription uint64 `json:"subscription"`
	On           string `json:"on"`
	Total        int64  `json:"total"`
	Fee          int64  `json:"fee"`
	Amount       int64  `json:"amount"`
	Currency     string `json:"currency"`
}

// autopay answers with a's customer's autopay as staff see it, with their
// subscriptions that have not ended and the next charge, which is how its
// read and turning it off answer.
func (h *Handler) autopay(c *gin.Context, a *paysvc.StaffAutopay) {
	subs, err := h.subscriptions.Billing(c.Request.Context(), a.Customer)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := autopayResponse{
		Status: a.Status, ChargeOn: a.ChargeOn, Fixed: a.Fixed, Subscriptions: make([]autopaidResponse, 0, len(subs)),
		Contact: a.Customer.Contact, Retries: append([]int{}, a.Retries...),
		Kinds: append([]string{}, a.Offer.Methods...), GaveUp: a.GaveUp, LeftOut: a.LeftOut,
		ThisYear: autopayYearResponse{Charges: a.ThisYear.Charges, Failed: a.ThisYear.Failed},
	}
	if out.Contact == "" {
		out.Contact = a.Customer.Name
	}
	if m := a.Method; m != nil {
		saved := savedOf(*m)
		out.Method = &saved
	}
	if g := a.Agreement; g != nil {
		out.Agreement = &agreementResponse{How: g.How, AgreedBy: g.AgreedBy, AgreedAt: g.AgreedAt}
	}
	// What autopay charges is the next invoice of each subscription it
	// pays; what a support code would turn it on to charge is every one's,
	// as turning it on pays each that has not ended.
	var dues, all []paysvc.AutopayDue
	for _, p := range subs {
		sub := p.Subscription
		out.Subscriptions = append(out.Subscriptions, autopaidResponse{
			ID: sub.ID, Name: sub.Name, Status: sub.Status, Currency: sub.Currency, Amount: sub.Amount,
			EveryCount: sub.EveryCount, EveryUnit: sub.EveryUnit, OnDay: sub.OnDay, Charges: sub.ChargeItself,
		})
		if p.Next == nil {
			continue
		}
		// The day it is due is the invoice's as the run will make it, as
		// the portal says it.
		inv := p.Next.Sheet.Invoice
		due := paysvc.AutopayDue{
			Subscription: sub.ID, RunOn: p.Next.Run.On, DueOn: inv.DueOn, Total: inv.Total, Currency: sub.Currency,
		}
		all = append(all, due)
		if sub.ChargeItself {
			dues = append(dues, due)
		}
	}
	out.Next = nextChargeOf(h.payments.NextCharge(a.Customer, a.Autopay, dues))
	out.Codes = a.CodesOn
	if k := a.Code; k != nil {
		out.Code = &codeResponse{SentTo: k.SentTo, SentAt: k.CreatedAt, Until: k.ExpiresAt, Tries: k.Tries}
	}
	if o := a.ByCode; o != nil {
		out.ByCode = &byCodeResponse{
			SendTo: a.Customer.Email, Method: savedOf(o.Method), ChargeOn: o.ChargeOn, Fixed: o.Fixed,
			Next: nextChargeOf(h.payments.NextCharge(a.Customer, &paysvc.Autopay{
				Status: models.AutopayOn, Method: &o.Method, ChargeOn: o.ChargeOn,
			}, all)),
		}
	}
	response.OK(c, out)
}

// nextChargeOf is next as the page reads it, or null for none.
func nextChargeOf(next *paysvc.AutopayCharge) *nextChargeResponse {
	if next == nil {
		return nil
	}
	return &nextChargeResponse{
		Subscription: next.Subscription, On: next.On, Total: next.Total, Fee: next.Fee,
		Amount: next.Total + next.Fee, Currency: next.Currency,
	}
}

// autopayTryResponse is a try autopay made at an invoice: its number there,
// from 1 (ATT-1), when it was made, and what came of it (a payment try's
// status); what it charged, the card fee with it, in minor units of
// Currency; the card or bank account it charged, as the try kept them; the
// bank's code and words for one it declined; who tried it now, "" for
// autopay itself; and the number of the payment one that went through made.
type autopayTryResponse struct {
	Attempt  int       `json:"attempt"`
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	Amount   int64     `json:"amount"`
	Fee      int64     `json:"fee"`
	Currency string    `json:"currency"`
	Method   string    `json:"method"`
	Card     string    `json:"card"`
	Bank     string    `json:"bank"`
	Last4    string    `json:"last4"`
	Code     string    `json:"code"`
	Reason   string    `json:"reason"`
	By       string    `json:"by"`
	Payment  string    `json:"payment"`
	// PayerEmail is the PayPal account's address, by which pages name the
	// account as the emails do, "" for a card or a bank account.
	PayerEmail string `json:"payer_email"`
}

func newAutopayTryResponse(t paysvc.AutopayTry) autopayTryResponse {
	return autopayTryResponse{
		Attempt: t.Attempt, At: t.At, Status: t.Status, Amount: t.Amount, Fee: t.Fee, Currency: t.Currency,
		Method: t.Method, Card: t.CardBrand, Bank: t.BankName, Last4: t.Last4, Code: t.Code, Reason: t.Reason,
		By: t.By, Payment: t.Payment, PayerEmail: t.PayerEmail,
	}
}

// invoiceAutopayResponse is where autopay is with an invoice, for its
// Autopay card: the invoice and whose it is; State, "" for an invoice
// autopay never charged, or waiting, retrying, charged, kept_due,
// uncollectible or stopped; On, the day it charges it; each try it made, the
// first first; Next, the next try's day, "" when there is none; and Of, how
// many tries there are in all, by the retry days set now ("Try 2 of 4").
// Contact is who the customer's emails are to, by name; Asked, whether
// autopay emails them to update the card after a declined try; and
// AfterLast what it does with the invoice after the last, keep_due or
// uncollectible, as they are set now. Method is the card or bank account
// autopay charges for the customer now, null while there is none, and
// Paused whether their autopay is paused. Amount is what the next try
// charges, with the card fee a card adds, which is Fee, in minor units of
// the invoice's currency.
type invoiceAutopayResponse struct {
	Invoice   string               `json:"invoice"`
	Customer  customerResponse     `json:"customer"`
	State     string               `json:"state"`
	On        string               `json:"on"`
	Next      string               `json:"next"`
	Of        int                  `json:"of"`
	Tries     []autopayTryResponse `json:"tries"`
	Contact   string               `json:"contact"`
	Asked     bool                 `json:"asked"`
	AfterLast string               `json:"after_last"`
	Method    *savedResponse       `json:"method"`
	Paused    bool                 `json:"paused"`
	Amount    int64                `json:"amount"`
	Fee       int64                `json:"fee"`
}

// failedTryResponse is a try of autopay's the bank declined, as Payments'
// Failed tab lists it: the try, the invoice it was at and whose it is, and
// Next, the day of the invoice's next try, while this is its latest and
// autopay is retrying it; "" otherwise. Of is how many tries there are at the
// invoice in all, as invoiceAutopayResponse's.
type failedTryResponse struct {
	autopayTryResponse
	Invoice  string           `json:"invoice"`
	Customer customerResponse `json:"customer"`
	Next     string           `json:"next"`
	Of       int              `json:"of"`
}

// declinedTryResponse is one of autopay's tries the bank declined, as its
// page shows it: the try; the invoice it was at, what it was for and where
// it stands (an invoice's status), whose it is, and who the customer's
// emails are to, by name. State is where autopay is with the invoice now, as
// invoiceAutopayResponse's; Of how many tries there are in all; and Next the
// day of the next, while this is the latest (Latest) and autopay is retrying
// the invoice. Said is the day the next try was to be when this one was
// declined, as the customer was told, "" when it was the last; Paused is
// whether the customer's autopay is paused now.
//
// FeePercent and FeeFixed are the card fee's terms as they were when it was
// tried, and Provider the payment provider it went through. Charged is the
// saved card or bank account it charged, as it is saved now, for its
// expiry, null once it is saved no longer. Emails are those that told the
// customer it failed, the first first, and Events what the provider said of
// it, the latest first.
type declinedTryResponse struct {
	autopayTryResponse
	Invoice       string                  `json:"invoice"`
	Title         string                  `json:"title"`
	InvoiceStatus string                  `json:"invoice_status"`
	Customer      customerResponse        `json:"customer"`
	Contact       string                  `json:"contact"`
	State         string                  `json:"state"`
	Of            int                     `json:"of"`
	Next          string                  `json:"next"`
	Latest        bool                    `json:"latest"`
	Said          string                  `json:"said"`
	Paused        bool                    `json:"paused"`
	FeePercent    float64                 `json:"fee_percent"`
	FeeFixed      int64                   `json:"fee_fixed"`
	Provider      string                  `json:"provider"`
	Charged       *savedResponse          `json:"charged"`
	Emails        []failedEmailResponse   `json:"emails"`
	Events        []providerEventResponse `json:"events"`
}

// failedEmailResponse is an email that told the customer one of autopay's
// tries failed, as the try's trail says it: who it went to, by name and
// address, and whether it has gone and when.
type failedEmailResponse struct {
	Name   string     `json:"name"`
	To     string     `json:"to"`
	Status string     `json:"status"`
	SentAt *time.Time `json:"sent_at"`
}

// newDeclinedTryResponse is d as its page shows it. Its emails' and events'
// times are written in UTC, as a payment's are.
func newDeclinedTryResponse(d *paysvc.DeclinedTry) declinedTryResponse {
	t := d.Try
	out := declinedTryResponse{
		autopayTryResponse: newAutopayTryResponse(d.Tried), Invoice: d.Number, Title: d.Invoice.Title,
		InvoiceStatus: d.Invoice.Status, Contact: d.Customer.Contact, State: d.State, Of: d.Of,
		Customer: customerResponse{Slug: d.Customer.Slug, Name: d.Customer.Name}, Latest: d.Latest, Said: d.Said,
		Paused: d.Paused, FeePercent: float64(t.FeeRate) / 1000, FeeFixed: t.FeeFixed, Provider: t.Provider,
		Emails: make([]failedEmailResponse, 0, len(d.Emails)), Events: make([]providerEventResponse, 0, len(d.Events)),
	}
	if d.Latest {
		out.Next = d.Next
	}
	if d.Charged != nil {
		m := savedOf(*d.Charged)
		out.Charged = &m
	}
	for _, e := range d.Emails {
		r := failedEmailResponse{Name: e.ToName, To: e.ToAddress, Status: e.Status}
		if e.SentAt != nil {
			at := e.SentAt.UTC()
			r.SentAt = &at
		}
		out.Emails = append(out.Emails, r)
	}
	for _, e := range d.Events {
		out.Events = append(out.Events, providerEventResponse{
			Event: e.EventID, Provider: e.Provider, Type: e.EventType, Status: e.Status, Handled: e.HandledAt != nil,
			ReceivedAt: e.ReceivedAt.UTC(),
		})
	}
	return out
}
