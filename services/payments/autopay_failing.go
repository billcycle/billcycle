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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// AutopayTry is a try autopay made at an invoice, as staff's pages show it:
// its number there, from 1, when it was made, what came of it, what it
// charged or asked for, the card fee with it, to which card, bank account or
// PayPal account, by its address for a PayPal account, as the emails name
// it, what the bank said of one declined, who tried it now, "" for autopay
// itself, and the payment one that went through made.
type AutopayTry struct {
	Attempt   int
	At        time.Time
	Status    string
	Amount    int64
	Fee       int64
	Currency  string
	Method    string
	CardBrand string
	BankName  string
	Last4     string
	Code      string
	Reason    string
	By        string
	Payment   string
	// PayerEmail is the PayPal account's address, "" for a card or a bank
	// account, and for a PayPal account PayPal did not say it of.
	PayerEmail string
}

// InvoiceAutopay is where autopay is with an invoice, for its Autopay card:
// the invoice and whose it is; its state (models.Invoice.AutopayState), as
// autopay stands with it now (AutopayStands), and the day it charges it; the
// tries it made, the first first; the next try's day, "" when there is none;
// and how many tries there are in all, by the retry days Settings › Autopay &
// retries sets now, or as many as were made when it sets fewer since. Asked
// is whether autopay emails the customer to
// update the card after a declined try, and AfterLast what it does with the
// invoice after the last (settings.Autopay.AfterLast), as they are set now.
// Method is the card, bank account or PayPal account autopay charges for the
// customer now, which the next try charges, nil while there is none
// (AutopayMethodsIn); Paused is whether their autopay is paused, as the last
// try leaves it until they choose another, and as it is while Settings keeps
// autopay from theirs. Amount is what the next try charges, as a try's Amount
// says what it charged: all that can be paid of the invoice now, with the
// fee its method adds, a card's or PayPal's, which is Fee, as autopay's
// tries work them out.
type InvoiceAutopay struct {
	Number    string
	Customer  models.Customer
	State     string
	On        string
	Tries     []AutopayTry
	Next      string
	Of        int
	Asked     bool
	AfterLast string
	Method    *models.PaymentMethod
	Paused    bool
	Amount    int64
	Fee       int64
}

// InvoiceAutopay is where autopay is with the invoice numbered number. An
// invoice autopay never charged has no state and no tries.
func (s *Service) InvoiceAutopay(ctx context.Context, number string) (*InvoiceAutopay, error) {
	inv, err := s.sentInvoice(ctx, number)
	if err != nil {
		return nil, err
	}
	return s.autopayAt(ctx, inv)
}

// sentInvoice is the invoice numbered number, which is not found while it is
// a draft, as a draft has no number to find it by.
func (s *Service) sentInvoice(ctx context.Context, number string) (models.Invoice, error) {
	var inv models.Invoice
	number = strings.TrimSpace(number)
	err := s.db.WithContext(ctx).Where("number = ? AND status <> ?", number, models.InvoiceDraft).Take(&inv).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return inv, apierr.NotFound("There is no invoice %q.", number)
	case err != nil:
		return inv, fmt.Errorf("find invoice %s: %w", number, err)
	}
	return inv, nil
}

// autopayAt is where autopay is with inv, as it stands now (AutopayStands).
func (s *Service) autopayAt(ctx context.Context, inv models.Invoice) (*InvoiceAutopay, error) {
	number := numberOf(inv)
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the customer of %s: %w", number, err)
	}
	charged, err := s.AutopayMethodsIn(ctx, s.db, c)
	if err != nil {
		return nil, err
	}
	m, on := charged[c.ID]
	if err := s.AutopayStands(ctx, s.db, &inv); err != nil {
		return nil, err
	}
	set := s.settings.Current().Autopay
	retries := set.Retries()
	out := &InvoiceAutopay{
		Number: number, Customer: c, State: inv.AutopayState, On: inv.AutopayOn,
		Of: max(len(retries)+1, inv.AutopayTries), Tries: []AutopayTry{}, Asked: set.EmailFailed,
		AfterLast: set.AfterLast, Paused: c.AutopayStatus(on) == models.AutopayPaused,
	}
	if on {
		out.Method = &m
	}
	if next, ok := inv.NextAutopayTry(retries); ok && inv.AutopayState == models.AutopayRetrying {
		out.Next = next
	}
	if out.Method != nil {
		out.Fee = FeeFor(s.paymentsFor(c), out.Method.Kind, inv.Payable())
	}
	out.Amount = inv.Payable() + out.Fee
	var tries []models.PaymentTry
	if err := s.db.WithContext(ctx).Where("autopay = ? AND failure_code <> ?", true, codeUnanswered).
		Where("id IN (?)", s.db.Model(&models.PaymentTryInvoice{}).Select("try_id").Where("invoice_id = ?", inv.ID)).
		Order("attempt").Order("id").Find(&tries).Error; err != nil {
		return nil, fmt.Errorf("find autopay's tries at %s: %w", number, err)
	}
	made, err := s.paymentNumbers(ctx, tries)
	if err != nil {
		return nil, err
	}
	for _, t := range tries {
		out.Tries = append(out.Tries, autopayTryOf(t, made))
	}
	return out, nil
}

// autopayTryOf is try as staff's pages show it, with the number of the
// payment it made, from made, by the payment's id.
func autopayTryOf(t models.PaymentTry, made map[uint64]string) AutopayTry {
	out := AutopayTry{
		Attempt: t.Attempt, At: t.CreatedAt, Status: t.Status, Amount: t.Gross(), Fee: t.Fee, Currency: t.Currency,
		Method: t.Method, CardBrand: t.CardBrand, BankName: t.BankName, Last4: t.Last4, Code: t.FailureCode,
		Reason: t.FailureMessage, By: t.ChargedBy, PayerEmail: t.PayerEmail,
	}
	if t.PaymentID != nil {
		out.Payment = made[*t.PaymentID]
	}
	return out
}

// paymentNumbers are the numbers of the payments tries made, by the
// payment's id.
func (s *Service) paymentNumbers(ctx context.Context, tries []models.PaymentTry) (map[uint64]string, error) {
	ids := []uint64{}
	for _, t := range tries {
		if t.PaymentID != nil {
			ids = append(ids, *t.PaymentID)
		}
	}
	out := map[uint64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var ps []models.Payment
	if err := s.db.WithContext(ctx).Select("id", "number").Where("id IN ?", ids).Find(&ps).Error; err != nil {
		return nil, fmt.Errorf("find the payments autopay's tries made: %w", err)
	}
	for _, p := range ps {
		out[p.ID] = p.Number
	}
	return out, nil
}

// FailedTry is a try of autopay's the bank declined, as Payments' Failed
// tab lists it: the try, the invoice it was at and whose it is, and the
// invoice's next try, while this was its latest and autopay is retrying it
// (AutopayStands), and how many tries there are at the invoice in all, as
// InvoiceAutopay counts them ("the 3rd of 4").
type FailedTry struct {
	AutopayTry
	Invoice  string
	Customer models.Customer
	Next     string
	Of       int
}

// declinedTries narrows a query of payment tries to autopay's the bank
// declined. A try given up unanswered is none of them: it was never
// declined, and made no try. Its columns are named with their table, as
// customers has an autopay and a status of its own to join with.
func declinedTries(q *gorm.DB) *gorm.DB {
	return q.Where("payment_tries.autopay = ? AND payment_tries.status = ? AND payment_tries.failure_code <> ?",
		true, models.TryFailed, codeUnanswered)
}

// FailedPage is a page of autopay's failed tries, and how many there are.
type FailedPage struct {
	Items []FailedTry
	Total int64
}

// FailedTries lists autopay's tries the bank declined, the latest first, a
// page at a time. A try given up unanswered is none of them: it was never
// declined, and made no try.
func (s *Service) FailedTries(ctx context.Context, limit, offset int) (*FailedPage, error) {
	return s.failedTries(ctx, nil, limit, offset)
}

// TriedHits are autopay's tries the bank declined that admin's search box
// finds: the latest few, and how many there are in all.
type TriedHits struct {
	Tries []FailedTry
	Total int64
}

// SearchTries finds autopay's tries the bank declined at the invoices whose
// numbers text is found in, the latest first, limit of them: typing an
// invoice's number finds the tries against it beside its payments, as the
// drawing's search box does. A try is found by its invoice alone, as its
// number, ATT-1 or ATT-2, is the same at every invoice.
func (s *Service) SearchTries(ctx context.Context, text string, limit int) (TriedHits, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return TriedHits{Tries: []FailedTry{}}, nil
	}
	at := db.Search(s.db.Session(&gorm.Session{NewDB: true}).Model(&models.PaymentTryInvoice{}).
		Select("payment_try_invoices.try_id").
		Joins("JOIN invoices ON invoices.id = payment_try_invoices.invoice_id"), text, "invoices.number")
	page, err := s.failedTries(ctx, at, limit, 0)
	if err != nil {
		return TriedHits{}, err
	}
	return TriedHits{Tries: page.Items, Total: page.Total}, nil
}

// NextTries are the days autopay tries the invoices of invs it is retrying
// next, by the invoice's id, as the retry days Settings › Autopay & retries
// sets now count them, invs having been read as autopay stands with them now
// (AutopayStands). One autopay is not retrying, or has no try left at, has
// none.
func (s *Service) NextTries(invs []models.Invoice) map[uint64]string {
	retries := s.settings.Current().Autopay.Retries()
	out := map[uint64]string{}
	for _, inv := range invs {
		if next, ok := inv.NextAutopayTry(retries); ok && inv.AutopayState == models.AutopayRetrying {
			out[inv.ID] = next
		}
	}
	return out
}

// failedTries lists autopay's tries the bank declined, the latest first, a
// page at a time: those whose ids among is a query for, or all of them when
// it is nil.
func (s *Service) failedTries(ctx context.Context, among *gorm.DB, limit, offset int) (*FailedPage, error) {
	failed := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&models.PaymentTry{}).Scopes(declinedTries)
		if among != nil {
			q = q.Where("payment_tries.id IN (?)", among)
		}
		return q
	}
	out := &FailedPage{Items: []FailedTry{}}
	if err := failed().Count(&out.Total).Error; err != nil {
		return nil, fmt.Errorf("count autopay's failed tries: %w", err)
	}
	var tries []models.PaymentTry
	if err := failed().Order("created_at DESC").Order("id DESC").Limit(limit).Offset(offset).Find(&tries).
		Error; err != nil {
		return nil, fmt.Errorf("list autopay's failed tries: %w", err)
	}
	if len(tries) == 0 {
		return out, nil
	}
	ids := make([]uint64, len(tries))
	for i, t := range tries {
		ids[i] = t.ID
	}
	var rows []models.PaymentTryInvoice
	if err := s.db.WithContext(ctx).Where("try_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay tried: %w", err)
	}
	invoiceOf := make(map[uint64]uint64, len(rows))
	invoiceIDs := []uint64{}
	for _, r := range rows {
		invoiceOf[r.TryID] = r.InvoiceID
		invoiceIDs = append(invoiceIDs, r.InvoiceID)
	}
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Where("id IN ?", invoiceIDs).Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("read the invoices autopay tried: %w", err)
	}
	if err := s.AutopayStands(ctx, s.db, utils.Pointers(invs)...); err != nil {
		return nil, err
	}
	invoices := make(map[uint64]models.Invoice, len(invs))
	customerIDs := []uint64{}
	for _, inv := range invs {
		invoices[inv.ID] = inv
		customerIDs = append(customerIDs, inv.CustomerID)
	}
	var cs []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", customerIDs).Find(&cs).Error; err != nil {
		return nil, fmt.Errorf("find whose invoices autopay tried: %w", err)
	}
	customers := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		customers[c.ID] = c
	}
	retries := s.settings.Current().Autopay.Retries()
	for _, t := range tries {
		inv := invoices[invoiceOf[t.ID]]
		f := FailedTry{
			AutopayTry: autopayTryOf(t, nil), Invoice: numberOf(inv), Customer: customers[inv.CustomerID],
			Of: max(len(retries)+1, inv.AutopayTries),
		}
		if next, ok := inv.NextAutopayTry(retries); ok && inv.AutopayState == models.AutopayRetrying &&
			t.Attempt == inv.AutopayTries {
			f.Next = next
		}
		out.Items = append(out.Items, f)
	}
	return out, nil
}

// FailingInvoice is an invoice autopay could not charge, as Home lists it
// for somebody to see to: its number, whose it is, by the slug their page is
// at, what is still owed of it, how many tries the bank declined, and where
// autopay is with it (models.Invoice.AutopayState): retrying, with the day
// of its next try, "" when the retry days set now leave none, or given up on
// after the last try, the invoice kept due or marked uncollectible, or after
// one whose bank wanted the customer to approve it, kept due. Paused is
// whether autopay is paused for the customer now, as the last try leaves it
// until they choose another card or bank account, and as it is while Settings
// keeps autopay from the one they chose.
type FailingInvoice struct {
	Number   string
	Slug     string
	Customer string
	Currency string
	Amount   int64
	State    string
	Tries    int
	Next     string
	Paused   bool
}

// FailingInvoices lists the invoices still owed that autopay could not
// charge: those it is retrying, the soonest next try first, then those it
// gave up on after the last try, the latest given up first. One given up on
// is left out while its subscription, which its customer cancelled, runs to
// its end: Home lists the cancellation, and what it still owes, by itself.
// One autopay is still retrying is listed whatever its subscription, as
// there are tries still to make at it, which may be seen to before they are;
// but not once autopay will not charge it (AutopayStands), as no try is made
// at it any more, and it waits to be paid by hand.
func (s *Service) FailingInvoices(ctx context.Context) ([]FailingInvoice, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Joins("LEFT JOIN subscriptions ON subscriptions.id = invoices.subscription_id").
		Where("invoices.status = ? AND invoices.autopay_state IN ?", models.InvoiceDue,
			[]string{models.AutopayRetrying, models.AutopayKeptDue, models.AutopayUncollectible}).
		Where("invoices.autopay_state = ? OR subscriptions.cancelled_at IS NULL OR subscriptions.status = ?",
			models.AutopayRetrying, models.SubscriptionEnded).
		Order("invoices.id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay is failing to charge: %w", err)
	}
	out := []FailingInvoice{}
	if len(invs) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(invs))
	for _, inv := range invs {
		ids = append(ids, inv.CustomerID)
	}
	var cs []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&cs).Error; err != nil {
		return nil, fmt.Errorf("find whose invoices autopay is failing to charge: %w", err)
	}
	customers := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		customers[c.ID] = c
	}
	charged, err := s.AutopayMethodsIn(ctx, s.db, cs...)
	if err != nil {
		return nil, err
	}
	if err := s.AutopayStands(ctx, s.db, utils.Pointers(invs)...); err != nil {
		return nil, err
	}
	invs = slices.DeleteFunc(invs, func(inv models.Invoice) bool { return inv.AutopayState == models.AutopayStopped })
	retries := s.settings.Current().Autopay.Retries()
	next := make(map[uint64]string, len(invs))
	for _, inv := range invs {
		if day, ok := inv.NextAutopayTry(retries); ok {
			next[inv.ID] = day
		}
	}
	// A try with no day left comes after those with one, as the day after
	// every other is no day at all.
	slices.SortStableFunc(invs, func(a, b models.Invoice) int {
		ra, rb := a.AutopayState == models.AutopayRetrying, b.AutopayState == models.AutopayRetrying
		switch {
		case ra != rb && ra:
			return -1
		case ra != rb:
			return 1
		case ra:
			return cmp.Compare(cmp.Or(next[a.ID], "9999-12-31"), cmp.Or(next[b.ID], "9999-12-31"))
		}
		return cmp.Compare(b.AutopayLastOn, a.AutopayLastOn)
	})
	for _, inv := range invs {
		c := customers[inv.CustomerID]
		_, on := charged[c.ID]
		out = append(out, FailingInvoice{
			Number: numberOf(inv), Slug: c.Slug, Customer: c.Name, Currency: inv.Currency, Amount: inv.Balance(),
			State: inv.AutopayState, Tries: inv.AutopayTries, Next: next[inv.ID],
			Paused: c.AutopayStatus(on) == models.AutopayPaused,
		})
	}
	return out, nil
}
