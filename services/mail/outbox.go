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

// Package mail sends BillCycle's email: to staff, and to customers as their
// pages come.
//
// An email is queued in the same transaction as the change it is about, so
// a change that is rolled back sends nothing and one that is committed
// cannot lose its email. A worker hands the outbox to the mail server, and
// tries again while the server will not take it, for as long as Settings ›
// Sending mail says. What a queued email needs is sealed while it waits, and
// cleared once it is done with.
//
// Each email is one template, a whole HTML document in a small language of
// BillCycle's own, for each language BillCycle writes in
// (templates/<language>/), with its subject beside it; its plain text is
// made from its HTML. An email is written when it is queued, and kept as
// written: sealed as it goes, and as Emails shows it, but for what opens
// anything, so that a failed one can be dealt with.
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/utils"
)

// The templates, each a file in every language's folder. Their names are
// kept with each email sent, and Emails has words for them: add freely,
// never repurpose.
const (
	// TemplateTest is the test Settings › Sending mail sends through the
	// server as typed, at once, and never through the outbox.
	TemplateTest = "test"
	// TemplatePasswordReset is the link a member of staff chooses a new
	// password with: params name, username, link (not kept), minutes (how
	// long it works) and by (the Admin who sent it, or "" when they asked).
	TemplatePasswordReset = "password_reset"
	// TemplateInvoice is an invoice sent to a customer: params customer (who
	// it is to), first (their contact's first name, or empty), number,
	// title, issued and due (as the business writes a day), due_long (as a
	// letter writes it), amount, link (the address that opens it, not kept),
	// and message (what the person sending it wrote, or the default_message
	// block). Its subject is params subject; default_subject is the one it
	// offers.
	TemplateInvoice = "invoice"
	// TemplateReminder asks for an invoice to be paid before it is due:
	// params customer, first, number, title, due (as the business writes a
	// day), due_long (as a letter writes it), days (how many until it is
	// due, as text), tomorrow (whether that is one), amount and link (not
	// kept).
	TemplateReminder = "reminder"
	// TemplateOverdue asks for an invoice to be paid after it was due:
	// params customer, first, number, title, due, due_full (with its year,
	// as a letter writes a day past), due_short (as a subject writes it),
	// days (how many since, as text), yesterday (whether that is one),
	// amount and link (not kept).
	TemplateOverdue = "overdue"
	// TemplateSignInLink is the link a customer's contact signs in to the
	// portal with, which they asked for, or staff sent: params customer (who
	// it is for), first (the contact's first name, or empty), minutes (how
	// long it works), by (the member of staff who sent it, or "" when the
	// contact asked) and link (not kept).
	TemplateSignInLink = "signin_link"
	// TemplatePortalInvite welcomes a new customer's contact to the portal
	// with a link to sign in, which they did not ask for: params customer,
	// first, days (how long the link works), by (the member of staff who
	// added the customer or the person, or the person at the customer who
	// added them, when added is true) and link (not kept).
	TemplatePortalInvite = "portal_invite"
	// TemplateReceipt is a payment's receipt, sent to the customer when it
	// is recorded, or when a bank payment clears: params customer, first,
	// receipt (its number), amount (what was paid in all), paid (the day it
	// came in, or a bank payment started, as the business writes a day),
	// cleared (the day a bank payment cleared, as "Dec 14"; absent for any
	// other), method (how it came, as the receipt names it), numbers (the
	// invoices it paid, by number), several (whether there are more than
	// one), invoice (the one it paid, with what it was for, or the numbers
	// of those it paid), left (what was left to pay of them once it had) and
	// link (not kept).
	TemplateReceipt = "receipt"
	// TemplateBankStarted says a bank payment has started, which pays
	// nothing until the bank confirms it, sent to the customer when it
	// starts; its receipt follows once it clears. Params customer, first,
	// payment (its number), amount (what it brings in all), started (the day
	// it started) and clears (the day it should clear by), each as the
	// business writes a day, clears_long (as a letter writes it), method
	// (the bank account it comes from, as the receipt names it), and
	// numbers, several and invoice, as the receipt's.
	TemplateBankStarted = "bank_started"
	// TemplateBankReturned says a bank payment came back, which paid
	// nothing, sent to the customer when the bank returns it: params
	// customer, first, payment, amount, started, method, numbers, several
	// and invoice, as the bank payment's start's, reason (why, in the bank's
	// words, or empty), link (what opens the invoice it was for, not kept;
	// absent for several), and paying (true when that invoice can be paid
	// online, which its button then offers).
	TemplateBankReturned = "bank_returned"
	// TemplateSubscriptionSkipped tells a customer a subscription's run is
	// skipped, staff having skipped it and asked for them to be told: the
	// month it would have billed, and when the next run is.
	TemplateSubscriptionSkipped = "subscription_skipped"
	// TemplateSubscriptionEnded tells a customer a subscription has ended,
	// or ends after its last run, staff having ended it and asked for them to
	// be told.
	TemplateSubscriptionEnded = "subscription_ended"
	// TemplateSubscriptionCancelled tells a customer the subscription they
	// cancelled in the portal is cancelled: params customer, first, name,
	// amount (what it bills, and how often), by and cancelled (who, and the
	// day), reason (theirs, or empty), ends, ends_short, ends_long and
	// ends_full (the last day it runs to, as a letter writes it), last_month
	// (the month its last invoice bills, or empty), next_month (the month
	// of the invoice it no longer makes), owed (whether that invoice is
	// still to pay) with owed_number, owed_amount, owed_due and
	// owed_due_long, and link (its page in the portal, which asks who is
	// there, so it is kept).
	TemplateSubscriptionCancelled = "subscription_cancelled"
	// TemplateSubscriptionCancelledStaff tells staff a customer cancelled a
	// subscription in the portal, at the one address Settings › Customer
	// portal names, or each Admin and member of Billing while there is none:
	// params as the customer's, but cancelled and first, with when (the day
	// and time), link (its page in admin) and told_at (the address it went
	// to, when it went to that one address).
	TemplateSubscriptionCancelledStaff = "subscription_cancelled_staff"
	// TemplateSubscriptionChange tells each Admin and member of Billing a
	// customer asked for a change to a subscription in the portal: params
	// customer, name, amount, by and email (who asked, and where to answer
	// them), what (the change, as Ask for a change names it), more (their
	// words), from (the day it would start from, or empty) and link (its
	// page in admin).
	TemplateSubscriptionChange = "subscription_change"
	// TemplateSubscriptionAmount tells a customer what a subscription bills
	// changes, staff having changed it: params customer, first, name, amount
	// and before (what each invoice bills from now on, and what it billed
	// until now, each before tax and with how often: "$85.00 a month"), and
	// next (the day of the run the new amount starts with).
	TemplateSubscriptionAmount = "subscription_amount"
	// TemplateAutopayOn tells a customer's contact autopay is on, or now
	// charges another method or on another day, with the words they agreed
	// to: their copy of the agreement. Params customer, first, method (as
	// shown, "Visa ••4242"), when (issued or due), change (on, moved or
	// day) and words (the agreement's paragraphs).
	TemplateAutopayOn = "autopay_on"
	// TemplateSupportCode carries a customer's account owner the support
	// code staff asked for, to read back to them for autopay to be turned
	// on. Params customer, first, code (its digits, as "481 207"), minutes
	// (how long it works), until ("11:08 AM", where the business is),
	// until_day ("11:08 AM, Dec 5") and asked_by (who asked for it). The
	// code is sealed while the email waits, and never kept.
	TemplateSupportCode = "support_code"
	// TemplateAutopayLink carries a customer's contact a link staff sent
	// them to turn autopay on themselves: it signs them in to the portal and
	// opens the subscription it was sent from. Params customer, first,
	// subscription (its name), minutes (how long the link works), by (the
	// member of staff who sent it) and link (not kept).
	TemplateAutopayLink = "autopay_link"
	// TemplateCardExpiring asks a customer's contact for the new card
	// before a saved one runs out. Params customer, first, method (as shown,
	// "Visa ••1881"), ends (the month it runs out, "December 2026"), autopay
	// (true while autopay charges it), pays (the subscriptions autopay pays
	// with it, "Website care and Hosting", or empty) and link (the portal's
	// Payment methods, or empty). The link opens nothing by itself: the
	// page asks who is there, so it is kept.
	TemplateCardExpiring = "card_expiring"
)

// The templates of autopay's charges, each to the customer's account owner
// but TemplateAutopayStopped, which goes to staff. Money and days come
// written out, as the customer's language and Settings › General write them.
const (
	// TemplateAutopayBefore tells a customer, a few days before, that
	// autopay will charge them: params customer, first, method (as shown,
	// "Visa ••4242", or "PayPal (stay@blueheroninn.example)"), paypal
	// (whether it is a PayPal account), amount (what is charged in all),
	// invoice_amount, fee (the card fee or PayPal's, or empty when there is
	// none) and fee_terms (its terms, "3%", or empty), on (the day, as a
	// letter writes it), on_short, number
	// (the invoice's, or empty for a run yet to be issued), title and month
	// (what that run bills, and for when), methods (the portal's Payment
	// methods) and link (what opens the invoice, not kept; absent for a
	// run).
	TemplateAutopayBefore = "autopay_before"
	// TemplateAutopayFailed tells a customer autopay's try at an invoice was
	// declined: params customer, first, method, bank and paypal (whether it
	// charged a bank account or a PayPal account rather than a card),
	// number, tried_on (the day, as a
	// letter writes it), reason (the bank's words, or empty), amount,
	// invoice_amount, fee and fee_terms as before a charge, tried (the days
	// tried, a list), next and next_short (the next try's day), due (the
	// invoice's due day), of (the tries in all), last_of (whether the next
	// is the last), last_on (the last's day), last (whether this was the
	// last, and autopay is paused), methods, and link (what opens the
	// invoice, not kept).
	TemplateAutopayFailed = "autopay_failed"
	// TemplateAutopayNewCard asks a customer, as staff asked, for another
	// card or bank account for autopay: params customer, first, method,
	// bank, paypal, number, amount, reason, approve (whether the bank, or
	// PayPal, wanted them to approve the payment, so that they are asked to
	// pay the invoice themselves), next (the next try's day, or empty), by
	// (who asked), methods and link (what opens the invoice, not kept;
	// absent unless approve).
	TemplateAutopayNewCard = "autopay_new_card"
	// TemplateMethodRequest asks a customer's account owner, as staff
	// asked, to add a payment method in the portal, for no invoice in
	// particular: params customer, first, card, bank and paypal (whether
	// each can be added now), by (who asked) and methods.
	TemplateMethodRequest = "method_request"
	// TemplateAutopayRemoved tells a customer autopay is paused, as the
	// PayPal account it charged was removed in PayPal's own settings: params
	// customer, first, email (the account's address), invoices (those
	// autopay would have charged, which now wait to be paid: each a number,
	// amount and due day, as the business writes one) and methods.
	TemplateAutopayRemoved = "autopay_removed"
	// TemplateAutopayPaused tells a customer autopay is paused, as it is kept
	// from the method they chose, which stays saved: params customer, first,
	// why (bank_account or paypal, the kind Settings no longer lets autopay
	// charge, or currency, which the method can't pay), method, currency (the
	// one they are billed in), invoices (those autopay would have charged,
	// as TemplateAutopayRemoved's) and methods.
	TemplateAutopayPaused = "autopay_paused"
	// TemplateAutopayStopped tells Admins and Billing autopay stopped after
	// its last try at an invoice was declined: params customer, number,
	// amount, reason, tried, method, paypal, uncollectible (whether it was
	// marked so, rather than kept due), subscription (its subscription's
	// name when that was paused too, or empty), contact (who was emailed, or
	// empty) and link (the invoice's page in admin).
	TemplateAutopayStopped = "autopay_stopped"
	// TemplateLateFee tells a customer a late fee was added to an overdue
	// invoice, as its terms said: params customer, first, number, title,
	// due_full (the day it was due, as a letter writes a day past), fee
	// (the fee, its tax with it), amount (what is owed now), next_full and
	// next_fee (the day the next fee comes if it is still unpaid then, and
	// what it would be, or absent when no more come), and link (not kept).
	TemplateLateFee = "late_fee"
)

// TemplateCreditNote carries a credit note to its customer, its PDF attached:
// params customer, first, number, issued (the day it is dated), reason,
// amount (what it credits), applied (the numbers of the invoices its credit
// went to, each once, which may be none), owes (what the invoice it was
// applied to as it was issued owes now, "" otherwise) and paid (whether that
// leaves the invoice paid), kept (what of it is left on the customer's
// account, "" when none), next (the day their next invoice is to be made,
// which what is left comes off, "" when none is coming), refunded (what of it
// went back to the customer, "" when none), refunded_all (whether that was
// all of it) and refunded_to (the card or bank account it went back to, as
// "Visa ••4242", "" for money given back by hand). Every one is given, empty
// when it says nothing.
const TemplateCreditNote = "credit_note"

// TemplateStatement carries a statement of a customer's account to them, its
// PDF attached, as staff send it from the customer's page: params customer,
// first, from and until (its first day and its last, as the business writes
// a day), until_long (the last with its year, as a letter writes it), amount
// (what they owed that day, or the account credit they had), credit (true
// when it is that credit), open (how many invoices were open), overdue (what
// of them was overdue, "" when nothing was), link (Invoices in the portal,
// "" for somebody who cannot sign in to it), and message (what the person
// sending it wrote, or the default_message block). Its subject is params
// subject; default_subject is the one it offers. The link opens nothing by
// itself, as the page asks who is there, so it is kept.
const TemplateStatement = "statement"

// The quote's emails, each with a link that opens the quote alone. Their
// params are customer (who it is to), first (their contact's first name, or
// empty), number, title, amount (what it comes to once, with tax), monthly
// (what it bills every month, before tax, or empty for nothing), valid (the
// last day it can be approved, as the business writes a day), valid_long (as
// a letter writes it), approving (what approving it sends: "deposit", the
// deposit invoice, "invoice", one for all it bills once, or empty for
// neither) and link (not kept).
const (
	// TemplateQuote carries a quote to its customer, its PDF attached when
	// the send window says, with message (what the person sending it wrote,
	// or the default_message block) and subject, whose default_subject is
	// the one it offers.
	TemplateQuote = "quote"
	// TemplateQuoteReminder reminds a customer of a quote waiting for them
	// in the week before it runs out, with valid_short (its last day as a
	// subject writes it).
	TemplateQuoteReminder = "quote_reminder"
)

// TemplateQuoteApproved carries the signed copy of a quote its customer
// approved online to each address it was sent to, the quote's PDF attached
// as it stands when the email goes: approved, with how it was signed. Its
// params are the quote emails', but for link, which it has none of, with by
// (who approved it), through ("link" or "portal"), when (the day and time,
// where the business is) and typed (the name it was signed with).
const TemplateQuoteApproved = "quote_approved"

// TemplateQuoteDecided tells Admins and Billing a customer answered a quote
// online: params customer, number, title, approved (whether they approved
// it, rather than declined it), by (who answered), through ("link" or
// "portal"), when (the day and time, where the business is), typed (the
// name an approval was signed with), reason (why a decline was given, or
// empty), amount (what it comes to once, with tax, or empty for nothing),
// monthly (what it bills every month, or empty), deposit and invoiced (the
// invoice approving it made: a deposit, or all of it, or empty),
// subscription (the subscription its monthly part went to, or empty),
// subscription_made (whether the approval made that subscription) and link
// (the quote's page in admin).
const TemplateQuoteDecided = "quote_decided"

// TemplateProjectBudget tells a project's lead its hours have passed 80% of
// its budget, once, and again only after the budget is raised: params name
// (the project's), customer (who it is for, or empty for an internal
// project), logged and budget (the hours logged on it and its budget, as
// "19.5 hours"), percent (what of the budget is logged, "81%"), left (the
// hours left, or empty once there are none), over (how far over the budget
// it is, or empty) and link (its page in admin).
const TemplateProjectBudget = "project_budget"

// templates are every template, for the renderer to parse at startup.
var templates = []string{
	TemplateAutopayBefore, TemplateAutopayFailed, TemplateAutopayNewCard, TemplateMethodRequest, TemplateAutopayStopped,
	TemplateAutopayRemoved, TemplateAutopayPaused, TemplateTest, TemplatePasswordReset, TemplateInvoice, TemplateReminder, TemplateOverdue, TemplateSignInLink,
	TemplatePortalInvite, TemplateReceipt, TemplateBankStarted, TemplateBankReturned, TemplateSubscriptionSkipped,
	TemplateSubscriptionEnded, TemplateAutopayOn, TemplateSupportCode, TemplateAutopayLink, TemplateCardExpiring,
	TemplateSubscriptionCancelled, TemplateSubscriptionCancelledStaff, TemplateSubscriptionChange,
	TemplateSubscriptionAmount,
	TemplateLateFee, TemplateCreditNote, TemplateStatement, TemplateQuote, TemplateQuoteReminder,
	TemplateQuoteApproved, TemplateQuoteDecided, TemplateProjectBudget,
}

// secretParams are each template's params that open something, which are
// not kept with the email: only the outbox holds them, sealed, while the
// email waits. When the email is shown again, each stands in as standIn.
var secretParams = map[string][]string{
	TemplateAutopayBefore:  {"link"},
	TemplateAutopayFailed:  {"link"},
	TemplateAutopayNewCard: {"link"},
	TemplatePasswordReset:  {"link"},
	TemplateInvoice:        {"link"},
	TemplateReminder:       {"link"},
	TemplateOverdue:        {"link"},
	TemplateSignInLink:     {"link"},
	TemplatePortalInvite:   {"link"},
	TemplateReceipt:        {"link"},
	TemplateBankReturned:   {"link"},
	TemplateSupportCode:    {"code"},
	TemplateAutopayLink:    {"link"},
	TemplateLateFee:        {"link"},
	TemplateQuote:          {"link"},
	TemplateQuoteReminder:  {"link"},
}

// fromNames are the names an email of a template goes from in place of the
// one Sending mail gives, from the same address: the email that tells staff
// a customer cancelled is BillCycle's, to the business, as the drawing has
// it, where every other email is the business's, to whoever it is to.
var fromNames = map[string]string{TemplateSubscriptionCancelledStaff: "BillCycle"}

// fromFor is who an email of template goes from, when email goes from from:
// the name fromNames gives it, if any, at from's address.
func fromFor(from mail.Address, template string) mail.Address {
	if name, ok := fromNames[template]; ok && from.Address != "" {
		from.Name = name
	}
	return from
}

// standIns are what a param that opened something says in an email shown
// again: a link leads nowhere, and a code is dots in its place.
var standIns = map[string]string{"code": "••• •••"}

// standIn is what the param name says in an email shown again: its own
// stand-in, or a link to nowhere.
func standIn(name string) string {
	if s, ok := standIns[name]; ok {
		return s
	}
	return "#"
}

// Document is what an email is about of its customer's: a kind of document
// (models.LinkInvoice, or models.LinkReceipt, whose row is the payment's)
// and its row; and whether the email carries the document's PDF, which the
// worker draws when it sends it (Documents).
type Document struct {
	Kind      string
	ID        uint64
	AttachPDF bool
}

// Message is an email to queue.
type Message struct {
	Template string
	// Language is the one it is written in; empty, or one BillCycle does not
	// write in, is English.
	Language string
	To       mail.Address
	// StaffID is the member of staff it goes to, when it is one.
	StaffID *uint64
	// CustomerID is the customer the email is about, and Document what of
	// theirs, when it is: what Emails names it by, and what Resend sends
	// again.
	CustomerID *uint64
	Document   *Document
	// Params are what the template needs. They are sealed until the email
	// is sent, then cleared.
	Params map[string]any
	// DedupeKey, when set, makes the email go once however many times the
	// change behind it is made.
	DedupeKey string
	// Expires, when set, is when what the email carries stops working: it is
	// not sent after then.
	Expires *time.Time
}

// Outbox queues email.
type Outbox struct {
	secrets  *secrets.Secrets
	renderer *Renderer
	now      func() time.Time
	notify   func()
}

// NewOutbox returns an outbox that seals what it queues with s and writes
// subjects with r. now is the clock; nil means db.Now.
func NewOutbox(s *secrets.Secrets, r *Renderer, now func() time.Time) *Outbox {
	if now == nil {
		now = db.Now
	}
	return &Outbox{secrets: s, renderer: r, now: now}
}

// OnQueue sets what to call once an email is queued: the worker's Nudge, so
// that a reset link goes at once rather than at the next look.
func (o *Outbox) OnQueue(f func()) { o.notify = f }

// Queue adds m to the outbox through tx, the transaction of the change it is
// about. A message whose dedupe key was queued before is dropped.
//
// The email is written now, with the templates, the business and the look
// of this moment, and kept as written: sealed as it goes, and as See the
// message shows it, each link that opens anything standing in. Its
// parameters are sealed beside it while it waits, as they were before
// emails were written when queued, and cleared with it.
func (o *Outbox) Queue(ctx context.Context, tx *gorm.DB, m Message) error {
	lang := language(m.Language)
	params, err := json.Marshal(m.Params)
	if err != nil {
		return fmt.Errorf("queue the %s email: encode its parameters: %w", m.Template, err)
	}
	sealed, err := o.secrets.SealParams(params)
	if err != nil {
		return fmt.Errorf("queue the %s email: %w", m.Template, err)
	}
	// An address too long to be delivered to is never cut, which would send
	// it to somebody else; whoever took it should not have.
	if len(m.To.Address) > models.MaxToAddress {
		return fmt.Errorf("queue the %s email: %d bytes is too long for an address to be delivered to", m.Template, len(m.To.Address))
	}
	goes, written, shown, err := o.write(ctx, tx, m, lang)
	if err != nil {
		return fmt.Errorf("queue the %s email: %w", m.Template, err)
	}
	now := o.now().UTC()
	row := models.Email{
		Template:      m.Template,
		Language:      lang,
		ToName:        utils.Truncate(m.To.Name, models.MaxToName),
		ToAddress:     m.To.Address,
		StaffID:       m.StaffID,
		Subject:       utils.Truncate(goes.Subject, models.MaxSubject),
		ParamsSealed:  sealed,
		Status:        models.EmailQueued,
		NextAttemptAt: &now,
		CreatedAt:     now,
		UpdatedAt:     now,
		Written:       &written,
		Shown:         &shown,
	}
	if m.DedupeKey != "" {
		key := m.DedupeKey
		row.DedupeKey = &key
	}
	row.CustomerID, row.Kept = m.CustomerID, kept(m.Template, m.Params)
	if m.Document != nil {
		id := m.Document.ID
		row.DocumentKind, row.DocumentID, row.AttachPDF = m.Document.Kind, &id, m.Document.AttachPDF
	}
	if m.Expires != nil {
		at := m.Expires.UTC()
		row.ExpiresAt = &at
	}
	// ON CONFLICT DO NOTHING rather than catching the duplicate: on
	// PostgreSQL a failed statement aborts the whole transaction, and this
	// runs inside the one making the change.
	if err := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return fmt.Errorf("queue the %s email: %w", m.Template, err)
	}
	if o.notify != nil {
		o.notify()
	}
	return nil
}

// write writes m now, reading through tx what the change it is part of
// may have just written: its subject, and the two copies of it that are
// kept, as it goes (sealed) and as See the message shows it (shown).
//
// The subject is kept in the open, for Emails to list, so it is the one
// written with what opens anything standing in, and that is the one sent. No
// template may name such a variable in its subject (Check), so it reads the
// same either way.
func (o *Outbox) write(ctx context.Context, tx *gorm.DB, m Message, lang string) (goes Rendered, written, shown string,
	err error,
) {
	b, err := o.renderer.Brand(ctx)
	if err != nil {
		return Rendered{}, "", "", err
	}
	custom, err := o.renderer.custom(ctx, tx, m)
	if err != nil {
		return Rendered{}, "", "", err
	}
	s := Shared{Business: o.renderer.business(), Brand: b, Language: lang, ToName: m.To.Name, Custom: custom}
	goes, err = o.renderer.write(s, m.Template, m.Params)
	var shows Rendered
	if err == nil {
		if m.Document != nil && m.Document.AttachPDF {
			// The file is drawn as the email goes, so the line that names
			// it is written when the email is shown, from what was sent.
			s.Attached = attachedMarkOf(b.Accent)
		}
		shows, err = o.renderer.write(s, m.Template, standingIn(m.Template, kept(m.Template, m.Params)))
	}
	if err == nil {
		goes.Subject = shows.Subject
		written, err = sealWritten(o.secrets, goes)
	}
	if err == nil {
		shown, err = packShown(shows.HTML)
	}
	return goes, written, shown, err
}

// standingIn is params with each that opens anything standing in
// (standIn), for an email shown rather than sent. One that is "" is one the
// email was not given (kept), and nothing stands in for it.
func standingIn(template string, params map[string]any) map[string]any {
	out := map[string]any{}
	maps.Copy(out, params)
	for _, name := range secretParams[template] {
		if !without(out, name) {
			out[name] = standIn(name)
		}
	}
	return out
}

// kept is params without what opens anything, kept with the email for
// showing it again; one the email was not given, as an email about several
// invoices has no link to one, is kept as "", to say so. It is never nil,
// even for an email that needs nothing, so that nil is an email from before
// what emails say was kept.
func kept(template string, params map[string]any) map[string]any {
	out := map[string]any{}
	maps.Copy(out, params)
	for _, name := range secretParams[template] {
		if v, given := out[name].(string); given && v != "" {
			delete(out, name)
		} else {
			out[name] = ""
		}
	}
	return out
}

// without reports whether what was kept of an email says that it was not
// given the param name.
func without(kept map[string]any, name string) bool {
	v, ok := kept[name]
	return ok && v == ""
}

// hides reports whether an email of template, of which kept was kept, was
// given something that opens anything, which stands in when it is shown.
func hides(template string, kept map[string]any) bool {
	return slices.ContainsFunc(secretParams[template], func(name string) bool { return !without(kept, name) })
}

// Unhandled is the failed email with id, locked through tx, for sending it
// again: refused unless it failed and nobody has dealt with it yet.
func (o *Outbox) Unhandled(ctx context.Context, tx *gorm.DB, id uint64) (models.Email, error) {
	return unhandled(ctx, tx, id)
}

// Resent marks the failed email with id dealt with by by, through tx, as
// sent again in the email queued under key, and says which that is.
func (o *Outbox) Resent(ctx context.Context, tx *gorm.DB, id uint64, by audit.Actor, key string) (uint64, error) {
	var again models.Email
	if err := tx.WithContext(ctx).Where("dedupe_key = ?", key).Take(&again).Error; err != nil {
		return 0, fmt.Errorf("find the email that sent email %d again: %w", id, err)
	}
	return again.ID, handled(ctx, tx, id, by, o.now().UTC(), &again.ID)
}
