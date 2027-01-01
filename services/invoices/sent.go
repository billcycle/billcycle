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
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// maxVoidReason is the longest why an invoice was voided may be, in bytes.
const maxVoidReason = 1000

// Sent is a sent invoice as its page shows it: the invoice, with what it said
// when it was sent, its lines and taxes; the customer it is to as they are
// now, for the page to lead to; the address staff copy to open it without
// signing in, from their newest link, which is "" when there is none that
// still opens it; the payments that paid it, the first first; what has
// happened to it, the latest first, the payments recorded among it; the
// ways Settings › Payments offers to record a payment towards it by hand,
// and the business's own fields such a payment must hold, from this
// customer (customfields.Asked), which recording it asks for, where its
// receipt goes (models.Customer.ReceiptsTo) and where its reminders go
// (models.Invoice.RemindersTo); the late fees standing on it, the first
// added first; and the number of the deposit invoice whose deposit it takes
// off, as it bills the rest of a quote, "" when it takes none.
type Sent struct {
	Invoice   models.Invoice
	Lines     []models.InvoiceLine
	Taxes     []models.InvoiceTax
	Customer  models.Customer
	StaffLink string
	// Linked says whether a link to it was ever made. None was for an
	// invoice imported, which was sent before BillCycle had it, so the
	// page does not say its links ran out.
	Linked        bool
	Payments      []PaidBy
	History       []models.Activity
	HandMethods   []string
	PaymentFields []models.CustomField
	ReceiptsTo    []string
	RemindersTo   []string
	Fees          []models.LateFee
	Deposit       string
}

// PaidBy is a payment towards an invoice, and how much of it went there: as
// it came in, or, from the account credit it left (Credit), on the day
// AppliedOn, as AppliedBy, by name, applied it. A credit note's credit
// applied to the invoice is one too, with CreditNote in place of Payment,
// which is then empty, and Credit set.
type PaidBy struct {
	Payment    models.Payment
	CreditNote *models.CreditNote
	Amount     int64
	Credit     bool
	AppliedOn  string
	AppliedBy  string
	// at is the moment it paid the invoice, which places it among the
	// others: when its credit was applied, or when a payment's money came
	// in, a bank payment's when it cleared.
	at time.Time
}

// At is the moment p paid the invoice: when its credit was applied, or when
// the payment's money came in, a bank payment's when it cleared. A
// subscription's history tells of the payment that paid a run's invoice at
// that moment, among what else happened to it.
func (p PaidBy) At() time.Time { return p.at }

// Number is the number of the payment or the credit note p is.
func (p PaidBy) Number() string {
	if p.CreditNote != nil {
		return p.CreditNote.Number
	}
	return p.Payment.Number
}

// paymentActions are what an invoice's page lists of the entries about the
// payments that paid it: each recorded by staff or made online by the
// customer, a bank payment's start and the bank's answer, clearing it or
// returning it, each refund of one, which may have come off another invoice
// the payment paid, as the entry says, a lost dispute's among them, and such
// a dispute reversed, which paid the invoices again. Account credit applied
// to it is an entry about the invoice itself, as autopay's are.
var paymentActions = []string{
	"payments.recorded", "payments.paid_online", "payments.bank_started", "payments.cleared", "payments.returned",
	"payments.refunded", "payments.dispute_reversed",
}

// historyActions are what an invoice's page lists of the entries about it:
// what changed where it stands, rather than each save of the draft. Account
// credit applied to it and autopay's work at it are entries about the
// invoice too: each try the bank declined, autopay giving up after the last,
// and staff asking the customer for a new card.
var historyActions = []string{
	ActionDraftMade, ActionSent, ActionSentAgain, ActionReminded, ActionViewed, ActionLinkRenewed, ActionVoided,
	"payments.credit_applied", "payments.autopay_declined", "payments.autopay_gave_up", "payments.autopay_asked",
	// Each late fee BillCycle added, and each staff removed.
	ActionLateFeeAdded, ActionLateFeeRemoved,
}

// Sent is the sent invoice numbered number.
func (s *Service) Sent(ctx context.Context, number string) (*Sent, error) {
	var inv models.Invoice
	err := s.db.WithContext(ctx).Where("number = ?", number).Take(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, noInvoice(number)
	}
	if err != nil {
		return nil, fmt.Errorf("find the invoice: %w", err)
	}
	return s.sent(ctx, s.db, &inv)
}

// sent is inv, which was sent, as its page shows it, as autopay stands with
// it now (autopayStands).
func (s *Service) sent(ctx context.Context, tx *gorm.DB, inv *models.Invoice) (*Sent, error) {
	d, err := s.read(ctx, tx, inv)
	if err != nil {
		return nil, err
	}
	out := &Sent{
		Invoice: d.Invoice, Lines: d.Lines, Taxes: d.Taxes, Customer: d.Customer,
		HandMethods: s.settings.Current().Payments.Hand(), Deposit: d.DepositNumber,
	}
	if err := s.autopayStands(ctx, tx, &out.Invoice); err != nil {
		return nil, err
	}
	ls, err := s.sending.Links.Of(ctx, tx, models.LinkInvoice, inv.ID)
	if err != nil {
		return nil, err
	}
	out.Linked = len(ls) > 0
	for _, l := range slices.Backward(ls) {
		if l.IsStaffs() && s.sending.Links.Opens(l) {
			out.StaffLink = s.sending.Links.URL(l)
			break
		}
	}
	if out.Payments, err = paidBy(ctx, tx, inv.ID); err != nil {
		return nil, err
	}
	if out.Fees, err = standingFees(ctx, tx, inv.ID); err != nil {
		return nil, err
	}
	if out.PaymentFields, err = customfields.Asked(ctx, tx, models.FieldOnPayment, d.Customer); err != nil {
		return nil, err
	}
	members, err := people.Of(ctx, tx, d.Customer.ID)
	if err != nil {
		return nil, err
	}
	out.ReceiptsTo, out.RemindersTo = d.Customer.ReceiptsTo(members), out.Invoice.RemindersTo(members)
	ids := make([]uint64, len(out.Payments))
	for i, p := range out.Payments {
		ids[i] = p.Payment.ID
	}
	if err := tx.WithContext(ctx).
		Where("(subject_kind = ? AND subject_id = ? AND action IN ?) OR (subject_kind = ? AND subject_id IN ? AND action IN ?)",
			models.SubjectInvoice, inv.ID, historyActions, models.SubjectPayment, ids, paymentActions).
		Order("id DESC").Find(&out.History).Error; err != nil {
		return nil, fmt.Errorf("read what happened to the invoice: %w", err)
	}
	return out, nil
}

// paidBy is the payments towards the invoice whose key is id, the first
// recorded first, each with how much of it went there and still does: what
// went back of a payment from this invoice no longer pays it, so the shares
// add up to what the invoice says was paid. The credit notes whose credit
// paid some of it are among them, where they were applied.
func paidBy(ctx context.Context, tx *gorm.DB, id uint64) ([]PaidBy, error) {
	each, err := paidByEach(ctx, tx, []uint64{id})
	if err != nil {
		return nil, err
	}
	// Never nil, so that an invoice nothing paid lists no payments rather
	// than nothing.
	return append([]PaidBy{}, each[id]...), nil
}

// paidByEach is paidBy for each of the invoices whose keys are ids, by key,
// read through tx in as many statements for them all as for one, so that a
// list of invoices reads its payments in as many statements as one invoice
// does.
func paidByEach(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64][]PaidBy, error) {
	out := make(map[uint64][]PaidBy, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if err := paymentsEach(ctx, tx, ids, out); err != nil {
		return nil, err
	}
	if err := creditNotesEach(ctx, tx, ids, out); err != nil {
		return nil, err
	}
	return out, nil
}

// paymentsEach adds to out the payments towards each of the invoices whose
// keys are ids, in the order they paid them, read through tx in three
// statements for them all.
func paymentsEach(ctx context.Context, tx *gorm.DB, ids []uint64, out map[uint64][]PaidBy) error {
	var shares []models.PaymentAllocation
	if err := tx.WithContext(ctx).Where("invoice_id IN ?", ids).Order("id").Find(&shares).Error; err != nil {
		return fmt.Errorf("read the invoices' payments: %w", err)
	}
	if len(shares) == 0 {
		return nil
	}
	pids := make([]uint64, len(shares))
	for i, a := range shares {
		pids[i] = a.PaymentID
	}
	var ps []models.Payment
	if err := tx.WithContext(ctx).Where("id IN ?", pids).Find(&ps).Error; err != nil {
		return fmt.Errorf("find the invoices' payments: %w", err)
	}
	byID := make(map[uint64]models.Payment, len(ps))
	for _, p := range ps {
		byID[p.ID] = p
	}
	var back []struct {
		PaymentID uint64
		InvoiceID uint64
		Amount    int64
	}
	if err := tx.WithContext(ctx).Model(&models.RefundAllocation{}).
		Select("refunds.payment_id, refund_allocations.invoice_id, refund_allocations.amount").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").
		Where("refund_allocations.invoice_id IN ?", ids).Scan(&back).Error; err != nil {
		return fmt.Errorf("read what went back of the invoices' payments: %w", err)
	}
	// What went back is kept by invoice and payment: a payment that paid two
	// of the invoices may have gone back from one and still pay the other.
	type share struct{ invoice, payment uint64 }
	gone := make(map[share]int64, len(back))
	for _, b := range back {
		gone[share{b.InvoiceID, b.PaymentID}] += b.Amount
	}
	for _, a := range shares {
		k := share{a.InvoiceID, a.PaymentID}
		off := min(gone[k], a.Amount)
		gone[k] -= off
		p := byID[a.PaymentID]
		at := p.CreatedAt
		switch {
		case a.AppliedAt != nil:
			at = *a.AppliedAt
		case p.ClearedAt != nil:
			at = *p.ClearedAt
		}
		out[a.InvoiceID] = append(out[a.InvoiceID], PaidBy{
			Payment: p, Amount: a.Amount - off, Credit: a.FromCredit, AppliedOn: a.AppliedOn, AppliedBy: a.AppliedBy,
			at: at,
		})
	}
	return nil
}

// creditNotesEach adds to out the credit notes whose credit paid each of the
// invoices whose keys are ids, read through tx in two statements for them
// all: each where it was applied among the payments, by the moment each paid
// the invoice, a credit note after a payment of the same moment.
func creditNotesEach(ctx context.Context, tx *gorm.DB, ids []uint64, out map[uint64][]PaidBy) error {
	var shares []models.CreditNoteAllocation
	if err := tx.WithContext(ctx).Where("invoice_id IN ?", ids).Order("id").Find(&shares).Error; err != nil {
		return fmt.Errorf("read the credit notes applied to the invoices: %w", err)
	}
	if len(shares) == 0 {
		return nil
	}
	nids := make([]uint64, len(shares))
	for i, a := range shares {
		nids[i] = a.CreditNoteID
	}
	var ns []models.CreditNote
	if err := tx.WithContext(ctx).Where("id IN ?", nids).Find(&ns).Error; err != nil {
		return fmt.Errorf("find the credit notes applied to the invoices: %w", err)
	}
	byID := make(map[uint64]*models.CreditNote, len(ns))
	for i := range ns {
		byID[ns[i].ID] = &ns[i]
	}
	for _, a := range shares {
		paid := PaidBy{
			CreditNote: byID[a.CreditNoteID], Amount: a.Amount, Credit: true, AppliedOn: a.AppliedOn,
			AppliedBy: a.AppliedBy, at: a.AppliedAt,
		}
		list := out[a.InvoiceID]
		i := slices.IndexFunc(list, func(p PaidBy) bool { return p.at.After(a.AppliedAt) })
		if i < 0 {
			i = len(list)
		}
		out[a.InvoiceID] = slices.Insert(list, i, paid)
	}
	return nil
}

// lockedSent is the sent invoice numbered number, its row locked for the rest
// of tx.
func lockedSent(ctx context.Context, tx *gorm.DB, number string) (*models.Invoice, error) {
	var inv models.Invoice
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", number).Take(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, noInvoice(number)
	}
	if err != nil {
		return nil, fmt.Errorf("find the invoice: %w", err)
	}
	return &inv, nil
}

// noInvoice is the refusal of a number no invoice has.
func noInvoice(number string) error {
	return apierr.NotFound("There is no invoice %s.", number)
}

// MakeLink gives staff a fresh link to copy for the invoice numbered number,
// in place of one that has run out.
func (s *Service) MakeLink(ctx context.Context, by audit.Actor, number string) (*Sent, error) {
	var out *Sent
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedSent(ctx, tx, number)
		if err != nil {
			return err
		}
		if _, err := s.sending.Links.Make(ctx, tx, models.LinkInvoice, inv.ID, "", ""); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("invoice link made", "invoice", out.Invoice.ID, "number", number, "by", by.Name)
	return out, nil
}

// Void voids the invoice numbered number, for the reason given, once typed
// is its number, as the page asks to be sure. A void invoice is owed nothing
// and keeps its number, so the year's numbers have no gap; its links show it
// as void. It cannot be undone: to bill again, a new invoice is made. One
// that payments have paid any of, with their money or with the credit they
// left, is not voided: that is refunded first. What credit notes paid of it
// goes back to them (giveBackNotes).
func (s *Service) Void(ctx context.Context, by audit.Actor, number, reason, typed string) (*Sent, error) {
	why, err := paragraphsOf("reason", reason, maxVoidReason)
	if err != nil {
		return nil, err
	}
	if why == "" {
		return nil, invalid("reason", "Say why it is voided.")
	}
	if strings.TrimSpace(typed) != number {
		return nil, invalid("confirm", "Type %s to confirm.", number)
	}
	var out *Sent
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedSent(ctx, tx, number)
		if err != nil {
			return err
		}
		if inv.Status == models.InvoiceVoid {
			return apierr.Conflict("%s was voided already.", number)
		}
		// A payment's money went to it, or its credit, and voiding would
		// leave that money paying nothing: it is refunded first. A credit
		// note's credit goes back to the credit note instead.
		shares, err := notesOn(ctx, tx, inv)
		if err != nil {
			return err
		}
		var fromNotes int64
		for _, a := range shares {
			fromNotes += a.Amount
		}
		if paid := inv.AmountPaid - fromNotes; paid > 0 {
			return apierr.Conflict("%s has been paid %s, so it cannot be voided: refund the payment first.",
				number, utils.Amount(paid, inv.Currency))
		}
		// Nor is one a bank payment is still clearing towards: if the bank
		// confirms it, the money pays it, and if the bank returns it, the
		// invoice is due again, and can be voided then.
		if inv.AmountClearing > 0 {
			return apierr.Conflict("A bank payment of %s towards %s is still clearing, so it cannot be voided until "+
				"the bank answers.", utils.Amount(inv.AmountClearing, inv.Currency), number)
		}
		now := s.now()
		if err := giveBackNotes(ctx, tx, by, inv, shares, now); err != nil {
			return err
		}
		inv.AmountPaid, inv.AmountCredit, inv.PaidOn = 0, inv.AmountCredit-fromNotes, ""
		inv.Status, inv.VoidedAt, inv.VoidedBy, inv.VoidReason, inv.UpdatedAt = models.InvoiceVoid, &now, by.Name, why, now
		if err := tx.WithContext(ctx).Save(inv).Error; err != nil {
			return fmt.Errorf("void the invoice: %w", err)
		}
		// What it billed of projects is free to be invoiced again, on the
		// invoice made in its place.
		if err := freeWork(ctx, tx, inv.ID); err != nil {
			return err
		}
		ds := details(*inv)
		ds["number"], ds["reason"] = number, why
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionVoided, Details: ds, About: audit.Invoice(inv.ID, inv.CustomerID),
		}); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("invoice voided", "invoice", out.Invoice.ID, "number", number, "by", by.Name)
	return out, nil
}
