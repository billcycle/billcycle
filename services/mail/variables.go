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

package mail

import (
	"slices"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// Each kind of email declares the variables its template can write: the
// facts it is queued with, by dotted names, as whoever edits the template
// reads them, with words that say what each holds. Every email has the
// business's, its look's and its own (email.*); one to a customer has the
// customer's and the contact's it goes to; and each kind adds its own. A
// kind requires what the email is no use without: the link it carries, or
// support_code's code, and, in every email to a customer, Powered by
// BillCycle (brand.powered_by), which is nothing until the business has a
// logo of its own.

// Variable is one variable a kind of email knows.
type Variable struct {
	Name string
	// About is what it holds, as the template editor says it, in the
	// reader's language (apierr.Retold).
	About apierr.Phrase
	Shape Shape
}

// Topic is what an email to a customer is about: the pages of the portal
// that show the same, named as the capability a role opens them by
// (services/portal's Capability), so that a person reads of the customer's
// emails there what they read on its other pages.
type Topic string

// The topics.
const (
	TopicInvoices      Topic = "invoices"
	TopicPayments      Topic = "payments"
	TopicSubscriptions Topic = "subscriptions"
	TopicQuotes        Topic = "quotes"
	// TopicWayIn is a way in to the portal, or a code that stands for the
	// customer's word. It is for whoever it was sent to alone, so it is
	// named as no capability is, and no role reads it.
	TopicWayIn Topic = "way in"
)

// Topics are the topics a role may read, in the order of the portal's table
// of what each role allows.
var Topics = []Topic{TopicInvoices, TopicPayments, TopicSubscriptions, TopicQuotes}

// Kind is one kind of email, as its template sees it.
type Kind struct {
	Name string
	// Customer is whether it goes to a customer's contact, rather than to
	// staff.
	Customer bool
	// Topic is what one to a customer is about, which says who reads it in
	// the portal; one to staff has none, as nobody does.
	Topic Topic
	// Records are the records whose custom fields, those with In emails
	// ticked, it has as variables too ({{invoice.po_number}}): its
	// customer's, and the document's it is about.
	Records []string
	// Variables are its own, beyond those every email of its audience has.
	Variables []Variable
	// Required are the variables its template must write.
	Required []string
}

// Vocabulary is every variable the kind knows, by name, for its template to
// be read with.
func (k Kind) Vocabulary() Vocabulary {
	out := Vocabulary{}
	for _, v := range k.All() {
		out[v.Name] = v.Shape
	}
	return out
}

// All are every variable the kind knows, in the order the editor lists
// them: the contact's and the customer's, as an email starts with whom it
// is to, then its own, the business's, its look's and the email's.
func (k Kind) All() []Variable {
	var out []Variable
	if k.Customer {
		out = append(out, contactVariables...)
		out = append(out, customerVariables...)
	} else if slices.Contains(k.Records, models.FieldOnCustomer) {
		out = append(out, customerVariables...)
	}
	out = append(out, k.Variables...)
	out = append(out, businessVariables...)
	out = append(out, brandVariables...)
	out = append(out, emailVariables...)
	if k.Customer && !slices.Contains(oneOffKinds, k.Name) {
		out = append(out, Variable{"email.settings_url", "The address of the portal's Emails page, where a " +
			"customer chooses the emails they get, which the foot links to as Email settings.", Shape{}})
	}
	if slices.Contains(messageKinds, k.Name) {
		out = append(out, Variable{"email.message", "The message, as it was typed in the window it was sent from.", Shape{HTML: true}})
	}
	if slices.Contains(attachingKinds, k.Name) {
		out = append(out, Variable{"email.attached", "Where See the message names the PDF the email carried. " +
			"The email itself carries the file, and says nothing here.", Shape{HTML: true}})
	}
	return out
}

// LetsStaffIn reports whether the kind's email lets whoever has it in to the
// account of the member of staff it is to: the password reset's, whose link
// chooses a new password. Whoever writes its template decides what they are
// asked to press.
func (k Kind) LetsStaffIn() bool {
	return !k.Customer && slices.ContainsFunc(k.Variables, func(v Variable) bool { return v.Shape.Opens })
}

// KindNamed is the kind of email named name, and whether there is one.
func KindNamed(name string) (Kind, bool) {
	i := slices.IndexFunc(Kinds, func(k Kind) bool { return k.Name == name })
	if i < 0 {
		return Kind{}, false
	}
	return Kinds[i], true
}

// The variables every email to a customer has, of the customer and of the
// contact it goes to.
var (
	customerVariables = []Variable{
		{"customer.name", "The customer's name: Harbor & Pine Dental.", Shape{}},
		{"customer.language", "The language the email is written in, as a code: en.", Shape{}},
	}
	contactVariables = []Variable{
		{"contact.name", "The name of the person it goes to: Dana Whitfield.", Shape{}},
		{"contact.first_name", "Their first name, or nothing when it is not known: Dana.", Shape{}},
	}
)

// The variables every email has: the business's, as Settings › General
// says it, its look's, as Settings › Branding has it, and the email's own.
var (
	businessVariables = []Variable{
		{"business.name", "The business's name: Fjord Works.", Shape{}},
		{"business.address", "Its address, on one line.", Shape{}},
		{"business.email", "Its billing email address.", Shape{}},
		{"business.phone", "Its phone number.", Shape{}},
		{"business.website", "Its website.", Shape{}},
		{"business.logo_url", "The address of its logo, or of BillCycle's until it uploads one.", Shape{}},
		{"business.logo_width", "The logo's width in pixels, 28 pixels tall: 100.", Shape{}},
		{"business.logo_height", "The logo's height in pixels: 28.", Shape{}},
	}
	brandVariables = []Variable{
		{"brand.accent", "The accent colour, for buttons and links: #2f5bff.", Shape{}},
		{"brand.on_accent", "The colour of words on the accent: #ffffff.", Shape{}},
		{"brand.powered_by", "Powered by BillCycle, as a picture that links to its page on GitHub: nothing until the business has " +
			"a logo of its own.",
			Shape{HTML: true}},
	}
	emailVariables = []Variable{
		{"email.subject", "The email's subject.", Shape{}},
		{"email.why", "Why the email came, for its foot: “You get this because you are a billing contact for " +
			"Harbor & Pine Dental.”", Shape{}},
	}
)

// oneOffKinds are the kinds to a customer sent once, for something asked
// for there and then, which no choice of the portal's Emails page reaches:
// their foot has no Email settings, as the drawing's sign-in link and
// support code have none.
var oneOffKinds = []string{TemplateSignInLink, TemplateSupportCode, TemplatePortalInvite, TemplateAutopayLink}

// messageKinds are the kinds sent with a message somebody typed:
// email.message.
var messageKinds = []string{TemplateInvoice, TemplateQuote, TemplateStatement, TemplateSubscriptionChange}

// attachingKinds are the kinds that can carry a PDF, which See the message
// names: email.attached.
var attachingKinds = []string{TemplateInvoice, TemplateOverdue, TemplateLateFee, TemplateReceipt, TemplateCreditNote,
	TemplateStatement, TemplateQuote, TemplateQuoteApproved}

// v is a variable holding words, or yes or no for a section.
func v(name string, about apierr.Phrase) Variable { return Variable{Name: name, About: about} }

// opens is a variable that opens something for whoever has it: what
// secretParams says is not kept with the email.
func opens(name string, about apierr.Phrase) Variable {
	return Variable{Name: name, About: about, Shape: Shape{Opens: true}}
}

// list is a variable holding a list, whose items have fields.
func list(name string, about apierr.Phrase, fields ...string) Variable {
	shape := Shape{Fields: map[string]Shape{}}
	for _, f := range fields {
		shape.Fields[f] = Shape{}
	}
	return Variable{Name: name, About: about, Shape: shape}
}

// The variables of an invoice, as its emails write them.
var (
	invoiceNumber  = v("invoice.number", "The invoice's number: INV-2026-0042.")
	invoiceTitle   = v("invoice.title", "What it is for, or nothing: Front desk refresh.")
	invoiceDueDate = v("invoice.due_date", "The day it is due, as the business writes a day: Dec 23, 2026.")
	invoiceDueLong = v("invoice.due_long", "The day it is due, as a letter writes it: Wednesday, December 23.")
	invoiceDueFull = v("invoice.due_full", "The day it was due, with its year: November 24, 2026.")
	invoiceBalance = v("invoice.balance", "What is still owed on it: $1,038.69.")
	invoicePayURL  = opens("invoice.pay_url", "The link that opens the invoice, to see and pay it.")
	invoicePaying  = v("invoice.paying", "How it can be paid online, or nothing when it cannot: “Pay by card (a $31.16 "+
		"fee is added) or from a bank account (no fee).”")
	// A reminder says it of a customer on autopay as the drawing's does.
	reminderPaying = v("invoice.paying", "How it can be paid online, or nothing when it cannot: “Pay by card (a 3% fee "+
		"is added) or from a bank account (no fee).” To a customer whose autopay pays their subscription: “Your "+
		"subscription is paid by autopay with Visa ••4242. This invoice is not, so it is paid here: by card (a 3% fee "+
		"is added) or bank account (no fee).”")
	lateFeeNext = v("late_fee.next", "The late fee still to come, or nothing: “If it is still unpaid on Thursday, "+
		"December 24, a late fee of $25.00 is added.”")
)

// The variables of a payment, as its emails write them.
var (
	paymentNumber  = v("payment.number", "The payment's number: PAY-2026-0017.")
	paymentAmount  = v("payment.amount", "What it brings in all: $1,038.69.")
	paymentMethod  = v("payment.method", "How it came: Visa ••4242.")
	paymentInvoice = v("payment.invoice", "The invoice it pays, with what it was for, or the numbers of those it pays.")
	paymentNumbers = v("payment.numbers", "The numbers of the invoices it pays: INV-2026-0042, INV-2026-0043.")
	paymentSeveral = v("payment.several", "Yes when it pays more than one invoice.")
	paymentStarted = v("payment.started", "The day a bank payment started: Dec 8, 2026.")
)

// The variables of autopay, as its emails write them.
var (
	autopayMethod = v("autopay.method", "What autopay charges: Visa ••4242.")
	autopayAmount = v("autopay.amount", "What it charges in all, a fee with it: $1,287.80.")
	autopayFee    = v("autopay.fee", "The card's or PayPal's fee, or nothing when there is none: $37.80.")
	autopayTerms  = v("autopay.fee_terms", "The fee's terms, or nothing: 3% + $0.30.")
	autopayPayPal = v("autopay.paypal", "Yes when it charges a PayPal account.")
	autopayReason = v("autopay.reason", "Why it was declined, in the bank's words, or BillCycle's when the bank "+
		"wants the customer to approve the payment; or nothing.")
	autopayWhat   = v("autopay.what", "What it charges, in a word: card, bank account or PayPal account.")
	autopayNext   = v("autopay.next", "The day of the next try: Tuesday, December 15.")
	autopayTried  = v("autopay.tried", "The days it tried: Dec 8 and Dec 11.")
	invoiceAmount = v("invoice.amount", "The invoice's amount: $1,250.00.")
	methodsURL    = v("customer.methods_url", "The link to Payment methods in the portal.")
	staffName     = v("staff.name", "The member of staff who sent it: Sam Ortiz.")
)

// The variables of a subscription, as its emails write them.
var (
	subscriptionName   = v("subscription.name", "The subscription's name: Website care.")
	subscriptionAmount = v("subscription.amount", "What it bills, and how often: $85.00 a month.")
)

// The variables of a quote, as its emails write them.
var (
	quoteNumber   = v("quote.number", "The quote's number: Q-2026-0012.")
	quoteTitle    = v("quote.title", "What it is for, or nothing: Clinic network refresh.")
	quoteAmount   = v("quote.amount", "What it comes to once, with tax: $4,210.00.")
	quoteMonthly  = v("quote.monthly", "What it bills every month, or nothing: $85.00.")
	quoteDeposit  = v("quote.deposit", "The deposit approving it asks for, or nothing: $1,000.00.")
	quoteValid    = v("quote.valid", "The last day it can be approved: Dec 31, 2026.")
	quoteDeposits = v("quote.sends_deposit", "Yes when approving it sends the deposit invoice.")
	quoteInvoices = v("quote.sends_invoice", "Yes when approving it sends one invoice for all it bills once.")
	quoteReview   = opens("quote.review_url", "The link that opens the quote, to approve or decline it.")
	quoteByLink   = v("quote.by_link", "Yes when the link approves or declines it, with no sign-in.")
	quoteCopied   = v("quote.staff_link", "Yes when it was answered from the link staff copied, not the emailed one.")
)

// Kinds are every kind of email BillCycle sends to a customer or to staff
// and that a template writes, in the order Settings › Email templates lists
// them: the customers', as the drawing has them, each kind it does not draw
// beside the one it follows from, then the staff's. The test Settings ›
// Sending mail sends is not one: it says only that email works.
var Kinds = []Kind{
	{
		Name: TemplateInvoice, Customer: true, Topic: TopicInvoices,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			invoiceNumber, invoiceTitle,
			v("invoice.issued", "The day it is dated: Dec 8, 2026."),
			invoiceDueDate, invoiceDueLong,
			v("invoice.amount", "What it comes to: $1,038.69."),
			invoicePayURL, invoicePaying,
			v("invoice.by_credit", "Yes when account credit paid it all."),
			v("invoice.credit_used", "What account credit paid of it, or nothing: $50.00."),
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateReminder, Customer: true, Topic: TopicInvoices,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			invoiceNumber, invoiceTitle, invoiceDueDate, invoiceDueLong, invoiceBalance, invoicePayURL, reminderPaying,
			v("reminder.when", "When it is due, from today: due today, due tomorrow, due in 3 days."),
			v("reminder.due", "When it is due, as a sentence goes on: “is due on Wednesday, December 23”."),
			lateFeeNext,
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateOverdue, Customer: true, Topic: TopicInvoices,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			invoiceNumber, invoiceTitle, invoiceDueDate, invoiceDueFull,
			v("invoice.due_short", "The day it was due, as a subject writes it: Nov 24."),
			invoiceBalance, invoicePayURL, invoicePaying,
			v("overdue.since", "How long ago it was due, as a sentence goes on: “was due on November 24, 2026, "+
				"14 days ago”."),
			v("late_fee.notice", "The late fees added to it, or nothing: “This includes a late fee of $25.00, added "+
				"on November 28, 2026.”"),
			v("late_fee.added", "The late fees added to it, for a list of facts: $25.00, added Nov 28."),
			v("late_fee.many", "Yes when more than one late fee was added."),
			lateFeeNext,
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateLateFee, Customer: true, Topic: TopicInvoices,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			invoiceNumber, invoiceTitle, invoiceDueFull, invoiceBalance, invoicePayURL, invoicePaying,
			v("late_fee.amount", "The late fee, its tax with it: $25.00."),
			lateFeeNext,
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateReceipt, Customer: true, Topic: TopicPayments,
		Records: []string{models.FieldOnCustomer, models.FieldOnPayment},
		Variables: []Variable{
			v("payment.receipt", "The receipt's number: RCT-2026-0017."),
			paymentAmount, paymentMethod, paymentInvoice, paymentNumbers, paymentSeveral,
			v("payment.paid_on", "The day it came in: Dec 8, 2026."),
			v("payment.cleared_on", "The day a bank payment cleared, or nothing: Dec 14."),
			v("payment.left", "What was left to pay of the invoices it paid: $0.00."),
			v("payment.credit", "What of it is kept as account credit, or nothing: $50.00."),
			v("payment.give_back", "What of it is to be given back, or nothing: $50.00."),
			v("payment.kept", "What of it was more than was owed, kept or to be given back, or nothing."),
			v("payment.no_fee", "Yes for a bank payment that cleared, which carries no fee."),
			v("payment.autopay", "Yes for a payment autopay made."),
			v("payment.autopay_next", "The day autopay next charges an invoice the same way, or nothing: "+
				"January 1, 2027."),
			opens("payment.receipt_url", "The link that opens the receipt."),
		},
		Required: []string{"payment.receipt_url"},
	},
	{
		Name: TemplateBankStarted, Customer: true, Topic: TopicPayments,
		Records: []string{models.FieldOnCustomer, models.FieldOnPayment},
		Variables: []Variable{
			paymentNumber, paymentAmount, paymentMethod, paymentInvoice, paymentNumbers, paymentSeveral, paymentStarted,
			v("payment.clears", "The day it should clear by: Dec 14, 2026."),
			v("payment.clears_long", "The day it should clear by, as a letter writes it: Monday, December 14."),
		},
	},
	{
		Name: TemplateBankReturned, Customer: true, Topic: TopicPayments,
		Records: []string{models.FieldOnCustomer, models.FieldOnPayment},
		Variables: []Variable{
			paymentNumber, paymentAmount, paymentMethod, paymentInvoice, paymentNumbers, paymentSeveral, paymentStarted,
			v("payment.reason", "Why the bank returned it, in its words, or nothing."),
			opens("invoice.pay_url", "The link that opens the invoice it was for, or nothing when it was for several."),
			v("invoice.payable", "Yes when that invoice can be paid online."),
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateAutopayBefore, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			autopayMethod, autopayAmount, autopayFee, autopayTerms, autopayPayPal,
			v("autopay.on", "The day it charges, as a letter writes it: Friday, December 11."),
			v("autopay.on_short", "The day it charges, as a subject writes it: Dec 11."),
			v("invoice.number", "The invoice's number, or nothing for a subscription's invoice yet to be made."),
			v("invoice.title", "What the subscription's invoice yet to be made bills: Website care."),
			v("invoice.month", "The month it bills for: December."),
			invoiceAmount,
			opens("invoice.pay_url", "The link that opens the invoice, or nothing for one yet to be made."),
			methodsURL,
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateAutopayFailed, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			autopayMethod, autopayAmount, autopayFee, autopayTerms, autopayPayPal, autopayReason, autopayWhat,
			autopayNext, autopayTried,
			v("autopay.tried_on", "The day of the try: December 11, 2026."),
			v("autopay.next_short", "The day of the next try, as a subject writes it: Dec 15."),
			v("autopay.tries", "How many tries it makes in all: 4."),
			v("autopay.last", "Yes when that was the last try, and autopay is paused."),
			v("autopay.approve", "Yes when the bank, or PayPal, wants the customer to approve the payment, which "+
				"autopay can't: it tries no more, and they pay the invoice themselves."),
			v("autopay.last_of", "Yes when the next try is the last."),
			v("autopay.last_on", "The day of the last try: Tuesday, December 22."),
			invoiceNumber, invoiceAmount,
			v("invoice.due_date", "The day the invoice is due: Jan 7, 2027."),
			invoicePayURL, methodsURL,
		},
		Required: []string{"invoice.pay_url"},
	},
	{
		Name: TemplateAutopayNewCard, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			autopayMethod, autopayReason, autopayWhat, autopayPayPal,
			v("autopay.next", "The day of the next try, or nothing: Tuesday, December 15."),
			v("autopay.approve", "Yes when the bank, or PayPal, wanted the customer to approve the payment: the "+
				"card is fine, autopay tries the invoice no more, and they are asked to pay it themselves."),
			invoiceNumber, v("invoice.amount", "What autopay was to charge: $1,250.00."),
			opens("invoice.pay_url", "The link that opens the invoice, to pay it, when they are asked to; or nothing."),
			methodsURL, staffName,
		},
	},
	{
		Name: TemplateCardExpiring, Customer: true, Topic: TopicPayments,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			v("card.method", "The card: Visa ••1881."),
			v("card.ends", "The month it runs out: December 2026."),
			v("card.autopay", "Yes while autopay charges it."),
			v("card.pays", "The subscriptions autopay pays with it, or nothing: Website care and Hosting."),
			v("customer.methods_url", "The link to Payment methods in the portal, or nothing."),
		},
	},
	{
		Name: TemplateAutopayOn, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			autopayMethod,
			v("autopay.on_due", "Yes when it charges on each invoice's due date, rather than the day it is issued."),
			v("autopay.turned_on", "Yes when autopay was just turned on."),
			v("autopay.moved", "Yes when it now charges another method."),
			v("autopay.day_changed", "Yes when it now charges on another day."),
			v("autopay.by_code", "Yes when staff turned it on with a support code the customer read them."),
			v("autopay.staff", "Who turned it on with the support code: Sam Ortiz."),
			list("autopay.agreement", "The words agreed to, each paragraph as {{paragraph}}.", "paragraph"),
		},
	},
	{
		Name: TemplateSupportCode, Customer: true, Topic: TopicWayIn,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			opens("support.code", "The code: 481 207."),
			v("support.minutes", "How many minutes it works for: 10."),
			v("support.until", "When it stops working, where the business is: 11:08 AM."),
			v("support.until_day", "When it stops working, with the day: 11:08 AM, Dec 5."),
			v("support.asked_by", "Who asked for it: Sam Ortiz."),
		},
		Required: []string{"support.code"},
	},
	{
		Name: TemplateAutopayLink, Customer: true, Topic: TopicWayIn,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			staffName, subscriptionName,
			opens("autopay.url", "The link that signs them in and opens the subscription, to turn autopay on."),
			v("autopay.minutes", "How many minutes the link works for: 60."),
		},
		Required: []string{"autopay.url"},
	},
	{
		Name: TemplateMethodRequest, Customer: true, Topic: TopicPayments,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			v("methods.which", "What can be added: a card, bank account or PayPal account."),
			v("methods.card", "Yes when a card can be added."),
			methodsURL, staffName,
		},
	},
	{
		Name: TemplateAutopayRemoved, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			v("autopay.paypal_email", "The address of the PayPal account that was removed, or nothing."),
			v("autopay.waiting", "What waits to be paid now, or nothing: “Until then, this invoice waits for you "+
				"to pay it:”."),
			list("autopay.invoices", "The invoices that wait, each with its {{number}}, {{amount}} and {{due}} day, "+
				"and {{first}} yes for the first.", "number", "amount", "due", "first"),
			methodsURL,
		},
	},
	{
		Name: TemplateAutopayPaused, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			v("autopay.paused_why", "Why autopay is paused: “Fjord Works no longer charges bank accounts by autopay, "+
				"so it won't charge Chase ••6789.”"),
			v("autopay.method", "What autopay charged, which stays saved: Chase ••6789."),
			v("autopay.waiting", "What waits to be paid now, or nothing: “Until then, this invoice waits for you "+
				"to pay it:”."),
			list("autopay.invoices", "The invoices that wait, each with its {{number}}, {{amount}} and {{due}} day, "+
				"and {{first}} yes for the first.", "number", "amount", "due", "first"),
			methodsURL,
		},
	},
	{
		Name: TemplateSubscriptionCancelled, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			subscriptionName, subscriptionAmount,
			v("subscription.cancelled", "The day it was cancelled: Dec 8, 2026."),
			v("subscription.cancelled_by", "Who cancelled it: Dana Whitfield."),
			v("subscription.reason", "Their reason, or nothing."),
			v("subscription.ends", "The last day it runs to: Dec 31, 2026."),
			v("subscription.ends_short", "That day, as a subject writes it: Dec 31."),
			v("subscription.ends_long", "That day, as a letter writes it: Thursday, December 31."),
			v("subscription.last_month", "The month its last invoice bills, or nothing: December."),
			v("subscription.owed", "Yes when that invoice is still to pay."),
			v("subscription.owed_number", "That invoice's number."),
			v("subscription.owed_amount", "What it owes."),
			v("subscription.owed_due", "The day it is due."),
			v("subscription.owed_due_long", "The day it is due, as a letter writes it."),
			v("subscription.keep_url", "The link to the subscription in the portal, to keep it, or nothing."),
		},
	},
	{
		Name: TemplateSubscriptionSkipped, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			subscriptionName,
			v("subscription.month", "The month whose invoice is skipped: December."),
			v("subscription.skipped", "The day that invoice would have been made: Dec 1, 2026."),
			v("subscription.next", "The day of the next invoice: Jan 1, 2027."),
		},
	},
	{
		Name: TemplateSubscriptionEnded, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			subscriptionName,
			v("subscription.last_invoice", "The day of its last invoice, when it ends after one, or nothing: Jan 1, 2027."),
			v("subscription.ended", "The day it ended: Dec 8, 2026."),
		},
	},
	{
		Name: TemplateSubscriptionAmount, Customer: true, Topic: TopicSubscriptions,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			subscriptionName,
			v("subscription.amount", "What each invoice bills from now on, before tax: $95.00 a month."),
			v("subscription.before", "What it billed until now: $85.00 a month."),
			v("subscription.next", "The day of the invoice the new amount starts with: Jan 1, 2027."),
		},
	},
	{
		Name: TemplateQuote, Customer: true, Topic: TopicQuotes,
		Records: []string{models.FieldOnCustomer, models.FieldOnQuote},
		Variables: []Variable{
			quoteNumber, quoteTitle, quoteAmount, quoteMonthly, quoteDeposit, quoteValid, quoteDeposits, quoteInvoices,
			quoteReview, quoteByLink,
		},
		Required: []string{"quote.review_url"},
	},
	{
		Name: TemplateQuoteReminder, Customer: true, Topic: TopicQuotes,
		Records: []string{models.FieldOnCustomer, models.FieldOnQuote},
		Variables: []Variable{
			quoteNumber, quoteTitle, quoteAmount, quoteMonthly, quoteDeposit, quoteValid, quoteDeposits, quoteInvoices,
			quoteReview, quoteByLink,
			v("quote.valid_long", "Its last day, as a letter writes it: Thursday, December 31."),
			v("quote.valid_short", "Its last day, as a subject writes it: Dec 31."),
		},
		Required: []string{"quote.review_url"},
	},
	{
		Name: TemplateQuoteApproved, Customer: true, Topic: TopicQuotes,
		Records: []string{models.FieldOnCustomer, models.FieldOnQuote},
		Variables: []Variable{
			quoteNumber, quoteTitle, quoteAmount, quoteMonthly, quoteDeposit, quoteDeposits, quoteInvoices,
			v("quote.approved_by", "Who approved it: Dana Whitfield."),
			v("quote.signed_as", "The name it was signed with: Dana Whitfield."),
			v("quote.when", "When, where the business is: Dec 8, 2026, 10:42 AM."),
			v("quote.in_portal", "Yes when it was approved in the portal, rather than from the emailed link."),
			quoteCopied,
		},
	},
	{
		Name: TemplateCreditNote, Customer: true, Topic: TopicInvoices,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			v("credit_note.number", "The credit note's number: CN-2026-0003."),
			v("credit_note.issued", "The day it is dated: Dec 8, 2026."),
			v("credit_note.reason", "Why it was issued."),
			v("credit_note.amount", "What it credits: $120.00."),
			v("credit_note.where", "Where the credit went, in a sentence: “It stays on your account and comes off "+
				"your next invoice on its own.”"),
		},
	},
	{
		Name: TemplateStatement, Customer: true, Topic: TopicInvoices,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			v("statement.from", "The first day it covers: Nov 1, 2026."),
			v("statement.until", "The last day it covers, the day it was sent: Dec 8, 2026."),
			v("statement.until_long", "That day, as a letter writes it: December 8, 2026."),
			v("statement.balance", "What was owed that day, or the account credit there was: $1,038.69."),
			v("statement.in_credit", "Yes when that is account credit, rather than owed."),
			v("statement.open", "How many invoices were open: 2."),
			v("statement.overdue", "What of them was overdue, or nothing: $350.00."),
			v("customer.invoices_url", "The link to Invoices in the portal, or nothing for somebody who cannot sign "+
				"in to it."),
		},
	},
	{
		Name: TemplatePortalInvite, Customer: true, Topic: TopicWayIn,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			opens("portal.signin_url", "The link that signs them in."),
			v("portal.days", "How many days it works for: 7."),
			v("portal.added", "Yes when somebody at the customer added them."),
			v("portal.by", "Who added them, or the member of staff who invited them, or nothing."),
			v("portal.passwords", "Yes when they can add a password."),
		},
		Required: []string{"portal.signin_url"},
	},
	{
		Name: TemplateSignInLink, Customer: true, Topic: TopicWayIn,
		Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			opens("portal.signin_url", "The link that signs them in."),
			v("portal.minutes", "How many minutes it works for: 15."),
			v("staff.name", "The member of staff who sent it, or nothing when they asked for it."),
		},
		Required: []string{"portal.signin_url"},
	},
	{
		Name: TemplateQuoteDecided, Records: []string{models.FieldOnCustomer, models.FieldOnQuote},
		Variables: []Variable{
			quoteNumber, quoteTitle,
			v("quote.approved", "Yes when they approved it, rather than declined it."),
			v("quote.by", "Who answered: Dana Whitfield."),
			v("quote.in_portal", "Yes when they answered in the portal, rather than from the emailed link."),
			quoteCopied,
			v("quote.when", "When, where the business is: Dec 8, 2026, 10:42 AM."),
			v("quote.signed_as", "The name an approval was signed with, or nothing."),
			v("quote.reason", "Why a decline was given, or nothing."),
			v("quote.amount", "What it comes to once, with tax, or nothing."),
			quoteMonthly,
			v("quote.deposit_invoice", "The deposit invoice approving it made, or nothing."),
			v("quote.invoice", "The invoice for all of it approving it made, or nothing."),
			v("quote.subscription", "The subscription its monthly part went to, or nothing."),
			v("quote.subscription_made", "Yes when approving it made that subscription."),
			v("quote.admin_url", "The link to the quote in admin."),
		},
	},
	{
		Name: TemplateAutopayStopped, Records: []string{models.FieldOnCustomer, models.FieldOnInvoice},
		Variables: []Variable{
			invoiceNumber,
			v("invoice.amount", "What autopay was to charge: $1,250.00."),
			v("invoice.uncollectible", "Yes when the invoice was marked uncollectible, rather than kept due."),
			v("invoice.admin_url", "The link to the invoice in admin."),
			autopayMethod, autopayPayPal, autopayReason, autopayTried,
			v("subscription.name", "The subscription paused with it, or nothing."),
			v("autopay.contact", "Who was emailed that autopay is paused, or nothing."),
		},
	},
	{
		Name: TemplateSubscriptionCancelledStaff, Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			subscriptionName, subscriptionAmount,
			v("subscription.cancelled_by", "Who cancelled it: Dana Whitfield."),
			v("subscription.when", "When, where the business is: Dec 8, 2026, 10:42 AM."),
			v("subscription.reason", "Their reason, or nothing."),
			v("subscription.ends", "The last day it runs to: Dec 31, 2026."),
			v("subscription.ends_short", "That day, as a subject writes it: Dec 31."),
			v("subscription.ends_full", "That day, with its year: December 31, 2026."),
			v("subscription.next_month", "The month of the invoice it no longer makes: January."),
			v("subscription.owed", "Yes when its last invoice is still open."),
			v("subscription.owed_number", "That invoice's number."),
			v("subscription.owed_amount", "What it owes."),
			v("subscription.owed_due", "The day it is due."),
			v("subscription.admin_url", "The link to the subscription in admin."),
		},
	},
	{
		Name: TemplateSubscriptionChange, Records: []string{models.FieldOnCustomer},
		Variables: []Variable{
			subscriptionName, subscriptionAmount,
			v("change.by", "Who asked: Dana Whitfield."),
			v("change.email", "Their address, to answer them at."),
			v("change.what", "The change, as they chose it, or nothing."),
			v("change.from", "The day it would start from, or nothing."),
			v("subscription.admin_url", "The link to the subscription in admin."),
		},
	},
	{
		Name: TemplateProjectBudget,
		Variables: []Variable{
			v("project.name", "The project: Office move, network and phones."),
			v("project.customer", "Who it is for, or nothing for an internal project."),
			v("project.logged", "The hours logged on it: 19.5 hours."),
			v("project.budget", "Its budget: 24 hours."),
			v("project.percent", "What of the budget is logged: 81%."),
			v("project.left", "The hours left, or nothing once there are none: 4.5 hours."),
			v("project.over", "How far over the budget it is, or nothing."),
			v("project.admin_url", "The link to the project in admin."),
		},
	},
	{
		Name: TemplatePasswordReset,
		Variables: []Variable{
			v("staff.name", "Their name: Sam Ortiz."),
			v("staff.username", "The username they sign in with: sam."),
			v("reset.by", "The Admin who sent it, or nothing when they asked for it."),
			v("reset.length", "How long the link works for, in words: an hour."),
			v("reset.minutes", "How many minutes the link works for: 60."),
			opens("reset.url", "The link to choose a new password with."),
		},
		Required: []string{"reset.url"},
	},
}

// testKind is the test Settings › Sending mail sends: written from a
// template like every other email, but not one Settings › Email templates
// offers to change.
var testKind = Kind{
	Name: TemplateTest,
	Variables: []Variable{
		v("test.by", "Who sent the test."),
		v("test.server", "The mail server it went through, or nothing when it went to the log."),
		v("test.log", "Yes when it went to the server's log."),
		v("test.from", "The address it is from."),
	},
}

// kindOf is the kind of email name, the test's included.
func kindOf(name string) (Kind, bool) {
	if name == TemplateTest {
		return testKind, true
	}
	return KindNamed(name)
}

// RequiredAll are the variables k's template must write: its own, and in
// an email to a customer, Powered by BillCycle.
func (k Kind) RequiredAll() []string {
	out := slices.Clone(k.Required)
	if k.Customer {
		out = append(out, "brand.powered_by")
	}
	return out
}
