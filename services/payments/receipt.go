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

package payments

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/links"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// Documents draws a payment's receipt as its PDF, and says what a payment
// was paid with as the receipt names it, which the email that carries the
// receipt says too (services/documents).
type Documents interface {
	Receipt(r documents.Receipt, opt documents.Options) (*documents.File, error)
	Method(lang string, p models.Payment) string
	Agreement(lang string, t documents.AgreementTerms) string
}

// Outbox queues email through the transaction of the change it is about
// (services/mail).
type Outbox interface {
	Queue(ctx context.Context, tx *gorm.DB, m mailer.Message) error
}

// Receipts is what a payment's receipt needs beside the payments: the PDF it
// is drawn as and the logo that heads it (nil heads it with none), the links
// that open it without signing in, and the outbox that emails it.
type Receipts struct {
	Documents Documents
	Logos     documents.Logos
	Links     *links.Service
	Outbox    Outbox
}

// Receipt is the receipt of the payment numbered number, drawn as its PDF, as
// staff open it from the payment's page. A bank payment still clearing has
// none until its bank confirms it, and one its bank returned none at all, as
// neither has brought any money in.
func (s *Service) Receipt(ctx context.Context, number string) (*documents.File, error) {
	p, err := s.numbered(ctx, number)
	if err != nil {
		return nil, err
	}
	switch p.Status {
	case models.PaymentPending:
		return nil, apierr.Conflict("%s is still clearing, so it has no receipt until the bank confirms it.", p.Number)
	case models.PaymentFailed:
		return nil, apierr.Conflict("The bank returned %s, so it has no receipt.", p.Number)
	}
	return s.drawReceipt(ctx, s.db, p, 0)
}

// Attachment is the receipt of the payment with id, as the email carrying it
// attaches it when it goes (mail.Documents): drawn as Receipt draws it, as
// Settings stand then. Only a receipt is drawn here.
func (s *Service) Attachment(ctx context.Context, kind string, id uint64) (*mailer.Attachment, error) {
	if kind != models.LinkReceipt {
		return nil, fmt.Errorf("draw a %q: only a receipt is drawn", kind)
	}
	var p models.Payment
	if err := s.db.WithContext(ctx).Take(&p, id).Error; err != nil {
		return nil, fmt.Errorf("find payment %d to draw: %w", id, err)
	}
	f, err := s.drawReceipt(ctx, s.db, p, 0)
	if err != nil {
		return nil, err
	}
	return &mailer.Attachment{Name: f.Name, Type: "application/pdf", Data: f.Data, Pages: f.Pages}, nil
}

// Linked is the number of the receipt the link token opens, without signing
// in: the page the link opens sends the browser on to its PDF. A token that
// opens nothing is not found; a link that has run out is refused, saying
// which receipt it opened, when it stopped, and the address it was sent to,
// masked.
func (s *Service) Linked(ctx context.Context, token string) (string, error) {
	p, err := s.linked(ctx, token)
	if err != nil {
		return "", err
	}
	return p.Receipt(), nil
}

// LinkPDF is the receipt the link token opens, drawn as its PDF, refused as
// Linked refuses it.
func (s *Service) LinkPDF(ctx context.Context, token string) (*documents.File, error) {
	p, err := s.linked(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.drawReceipt(ctx, s.db, p, 0)
}

// linked is the payment whose receipt the link token opens, while it opens
// it.
func (s *Service) linked(ctx context.Context, token string) (models.Payment, error) {
	var p models.Payment
	l, err := s.receipts.Links.Find(ctx, s.db, models.LinkReceipt, token)
	if errors.Is(err, links.ErrNoLink) {
		return p, noLink()
	}
	if err != nil {
		return p, err
	}
	err = s.db.WithContext(ctx).Take(&p, l.DocumentID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, noLink()
	}
	if err != nil {
		return p, fmt.Errorf("find the linked payment: %w", err)
	}
	if !s.receipts.Links.Opens(l) {
		return p, apierr.LinkExpired("This link to receipt %s has run out.", p.Receipt()).WithDetails(map[string]any{
			"number": p.Receipt(), "stopped_at": s.receipts.Links.Stops(l), "sent_to": links.SentTo(l),
		})
	}
	return p, nil
}

// noLink is the refusal of a token that opens nothing.
func noLink() error {
	return apierr.NotFound("This link opens nothing. Check that it was copied whole from the email.")
}

// mailReceipt queues p's receipt, through tx, to each address customer c's
// receipts go to (models.Customer.ReceiptsTo): where their invoices go, with
// or without each of their people's own by that person's Receipts switch,
// named when it is one of theirs. Each has a link of its own that opens it,
// and carries its PDF when Settings › Invoices & quotes says documents'
// emails do; each is queued once for its link. invs are the invoices p paid,
// as they stood before it, and shares how much went to each; what of p went
// to none is kept as the customer's account credit, which the email says. A
// bank payment's says it cleared, and on which day, beside the day it
// started, as the drawing's does; and one autopay made says so, and when
// autopay next charges an invoice the same way (autopayNext).
func (s *Service) mailReceipt(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer,
	invs []models.Invoice, shares []Apply,
) error {
	var left int64
	for i, inv := range invs {
		left += inv.Balance() - shares[i].Amount
	}
	numbers, invoice := []string{}, ""
	if len(invs) > 0 {
		var err error
		if numbers, invoice, err = naming(ctx, tx, invs); err != nil {
			return err
		}
	}
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	next, err := s.autopayNext(ctx, tx, p, c)
	if err != nil {
		return err
	}
	v := s.settings.Current()
	for _, address := range c.ReceiptsTo(members) {
		who := mail.Address{Name: c.NameAt(address, members), Address: address}
		l, err := s.receipts.Links.Make(ctx, tx, models.LinkReceipt, p.ID, address, who.Name)
		if err != nil {
			return err
		}
		params := map[string]any{
			"customer": c.Name, "first": utils.FirstName(c.Contact), "receipt": p.Receipt(),
			"amount": utils.Money(p.Gross(), p.Currency), "paid": utils.WriteDay(v.General.DateFormat, p.ReceivedOn),
			"method": s.receipts.Documents.Method(c.Language, p), "numbers": numbers,
			"several": len(numbers) > 1, "link": s.receipts.Links.URL(l),
		}
		if len(invs) > 0 {
			params["invoice"], params["left"] = invoice, utils.Money(left, p.Currency)
		}
		// What the invoices did not take is kept as credit, or is to be
		// given back, as staff said when they recorded the payment.
		if credit := p.Amount - sumOf(shares); credit > 0 {
			kept := "credit"
			if p.LeftOver == LeftGiveBack {
				kept = "give_back"
			}
			params[kept] = utils.Money(credit, p.Currency)
		}
		if p.Method == models.MethodBankAccount && p.ClearedOn != "" {
			params["cleared"] = utils.MonthDay(p.ClearedOn)
		}
		// A customer whose fees are waived is told nothing of fees, not
		// even that a bank payment carries none, as their receipt says.
		if c.FeesOff {
			params["fees_off"] = true
		}
		if p.Autopay {
			params["autopay"] = true
		}
		if next != "" {
			params["autopay_next"] = utils.FullDay(next)
		}
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateReceipt, Language: c.Language, To: who, CustomerID: &c.ID, Params: params,
			Document:  &mailer.Document{Kind: models.LinkReceipt, ID: p.ID, AttachPDF: v.Invoicing.AttachPDF},
			DedupeKey: fmt.Sprintf("receipt:%d:link:%d", p.ID, l.ID),
		}); err != nil {
			return err
		}
	}
	return nil
}

// autopayNext is the day autopay next charges customer c an invoice the way
// it charged p, read through tx, which the email with p's receipt names: ""
// for a payment autopay did not make, while c's autopay is off or charges
// another method now, while nothing is to come, and while the runs to come
// are not given (ChargeWith). A method is the one p came from when it is of
// the same kind and ends in the same four digits, as a PayPal account, which
// has none, is the one saved.
func (s *Service) autopayNext(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer,
) (string, error) {
	if !p.Autopay || c.Autopay != models.AutopayOn || c.AutopayMethodID == nil || s.charging.Coming == nil {
		return "", nil
	}
	var m models.PaymentMethod
	err := tx.WithContext(ctx).Take(&m, *c.AutopayMethodID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("find the method autopay charges: %w", err)
	case m.Kind != p.Method || m.Last4 != p.Last4:
		return "", nil
	}
	return s.charging.Coming.AutopayNext(ctx, tx, c)
}

// drawReceipt is p's receipt drawn as its PDF, read through tx: from the
// business and the customer as they are now, with each invoice p went to and
// what was left to pay of it once p had paid, and what p holds in the
// business's own fields now, on the paper, with the stamps and under the
// file name Settings › Invoices & quotes gives documents now; and with the
// address customers sign in at, where the receipt of a payment autopay made
// says autopay can be changed or turned off.
//
// What was left is what the invoice was owed less what p and the payments
// recorded before it paid, so that a receipt drawn again says what it said
// when it was given, whatever was paid since; and for that reason, too, the
// account credit p left, which it says was kept, is kept on it, whatever
// invoices the credit paid since.
//
// It names each invoice p went to, or, given one with only, that one alone:
// what p paid of the others is then one sum, which names none. An only of 0
// is every one.
func (s *Service) drawReceipt(ctx context.Context, tx *gorm.DB, p models.Payment, only uint64) (*documents.File, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the payment's customer: %w", err)
	}
	all, err := paidBy(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	paid := slices.DeleteFunc(all, func(x Paid) bool { return x.Credit })
	ids := make([]uint64, len(paid))
	for i, x := range paid {
		ids[i] = x.Invoice.ID
	}
	before, err := paidUpTo(ctx, tx, p, ids)
	if err != nil {
		return nil, err
	}
	titles, err := titlesOf(ctx, tx, paid)
	if err != nil {
		return nil, err
	}
	fields, err := customfields.Own(ctx, tx, models.FieldOnPayment, p.ID)
	if err != nil {
		return nil, err
	}
	v := s.settings.Current()
	r := documents.Receipt{
		Business: v.Sent(), Customer: c.Sent(), Language: c.Language, Payment: p, FeesOff: c.FeesOff,
		Fields: fields, Site: s.site,
	}
	for _, x := range paid {
		if only != 0 && x.Invoice.ID != only {
			r.Others += x.Amount
			continue
		}
		r.Lines = append(r.Lines, documents.ReceiptLine{
			Number: numberOf(x.Invoice), Title: titles[x.Invoice.ID], Total: x.Invoice.Total, Paid: x.Amount,
			Left: x.Invoice.Total - before[x.Invoice.ID],
		})
	}
	opt, err := documents.Headed(ctx, s.receipts.Logos, documents.Options{
		Paper: v.Invoicing.PaperSize, Stamps: v.Invoicing.Stamps, Name: v.Invoicing.PDFName,
	}, r.Business.Logo)
	if err != nil {
		return nil, err
	}
	return s.receipts.Documents.Receipt(r, opt)
}

// paidUpTo is how much each of the invoices with ids had been paid once p
// was, by p and the payments whose money came in before it, by invoice: a
// bank payment's came in when it cleared, and any other's when it was
// recorded, so that a card that paid what was left while a bank payment
// cleared counts on the bank payment's receipt, and not the other way round.
// Account credit paid an invoice when it was applied, a credit note's
// included. A bank payment still clearing, or one the bank returned, paid
// nothing.
func paidUpTo(ctx context.Context, tx *gorm.DB, p models.Payment, ids []uint64) (map[uint64]int64, error) {
	var sums []struct {
		InvoiceID uint64
		Paid      int64
	}
	at := p.CreatedAt
	if p.ClearedAt != nil {
		at = *p.ClearedAt
	}
	if err := tx.WithContext(ctx).Model(&models.PaymentAllocation{}).
		Select("payment_allocations.invoice_id, SUM(payment_allocations.amount) AS paid").
		Joins("JOIN payments ON payments.id = payment_allocations.payment_id").
		Where("payment_allocations.invoice_id IN ? AND payments.status IN ?", ids, collected).
		Where(cameIn+" < ? OR ("+cameIn+" = ? AND payments.id <= ?)", at, at, p.ID).
		Group("payment_allocations.invoice_id").Scan(&sums).Error; err != nil {
		return nil, fmt.Errorf("find what the invoices had been paid: %w", err)
	}
	out := make(map[uint64]int64, len(sums))
	for _, x := range sums {
		out[x.InvoiceID] = x.Paid
	}
	// A credit note's share applied at the same moment as p came in counts
	// after it, as nothing tells the two apart.
	var credited []models.CreditNoteAllocation
	if err := tx.WithContext(ctx).Where("invoice_id IN ? AND applied_at < ?", ids, at).
		Find(&credited).Error; err != nil {
		return nil, fmt.Errorf("find what credit notes had paid of the invoices: %w", err)
	}
	for _, x := range credited {
		out[x.InvoiceID] += x.Amount
	}
	return out, nil
}

// cameIn is the moment a share of a payment paid its invoice, as SQL reads it
// from the share and its payment's row: when account credit was applied, and
// otherwise when the payment's money came in, when a bank payment cleared, and
// when any other was recorded.
const cameIn = "COALESCE(payment_allocations.applied_at, payments.cleared_at, payments.created_at)"

// naming is how an email about a payment names invs, the invoices it went
// to, read through tx: their numbers, and in one line, one invoice with what
// it was for, as the drawing's email names it, or several by their numbers.
func naming(ctx context.Context, tx *gorm.DB, invs []models.Invoice) (numbers []string, line string, err error) {
	numbers = make([]string, len(invs))
	paid := make([]Paid, len(invs))
	for i, inv := range invs {
		numbers[i], paid[i] = numberOf(inv), Paid{Invoice: inv}
	}
	titles, err := titlesOf(ctx, tx, paid)
	if err != nil {
		return nil, "", err
	}
	line = strings.Join(numbers, ", ")
	if title := titles[invs[0].ID]; len(invs) == 1 && title != "" {
		line += " · " + title
	}
	return numbers, line, nil
}

// titlesOf is what each invoice paid was for, by invoice, as a statement says
// it: its title, or, for one without, what its first line was.
func titlesOf(ctx context.Context, tx *gorm.DB, paid []Paid) (map[uint64]string, error) {
	out := make(map[uint64]string, len(paid))
	var untitled []uint64
	for _, x := range paid {
		if x.Invoice.Title != "" {
			out[x.Invoice.ID] = x.Invoice.Title
		} else {
			untitled = append(untitled, x.Invoice.ID)
		}
	}
	if len(untitled) == 0 {
		return out, nil
	}
	var firsts []models.InvoiceLine
	if err := tx.WithContext(ctx).Select("invoice_id", "description").
		Where("invoice_id IN ? AND line_no = 1", untitled).Find(&firsts).Error; err != nil {
		return nil, fmt.Errorf("find what the invoices were for: %w", err)
	}
	for _, l := range firsts {
		out[l.InvoiceID] = l.Description
	}
	return out, nil
}

// numberOf is a sent invoice's number; nothing for a draft, which no payment
// pays.
func numberOf(inv models.Invoice) string {
	if inv.Number == nil {
		return ""
	}
	return *inv.Number
}
