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

package settings

import (
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/utils"
)

// The sections, by the names admin and the settings table have for them.
const (
	SectionGeneral   = "general"
	SectionBranding  = "branding"
	SectionInvoicing = "invoicing"
	SectionTaxes     = "taxes"
	SectionPayments  = "payments"
	SectionStripe    = "stripe"
	SectionPayPal    = "paypal"
	SectionAutopay   = "autopay"
	SectionLateFees  = "late_fees"
	SectionPortal    = "portal"
	SectionMail      = "mail"
	SectionSignIn    = "signin"
	SectionServer    = "server"
)

// Sections is every section, in the order admin shows them.
var Sections = []string{
	SectionGeneral, SectionBranding, SectionInvoicing, SectionTaxes, SectionPayments, SectionStripe, SectionPayPal,
	SectionAutopay, SectionLateFees, SectionPortal, SectionMail, SectionSignIn, SectionServer,
}

// Values is every setting, as the server goes by it now.
//
// Each field of a section is one setting, named by its setting tag, and the
// section tags are the sections' names. A setting's whole name, as the table
// and config.SettingVariables have it, is the two joined by a dot. After the
// name, a tag may give options:
//
//	required  it can be changed but never emptied, and it has no default to
//	          go back to: what the business is called is typed in at first
//	          start, and is never "nothing" again.
//	secret    it is sealed in the table with SECRET_KEY, and never leaves
//	          the server: admin is told only whether there is one. Sent as
//	          null, or left out, it stays as it is; sent as "", it is
//	          removed. One bound to an address goes only there (addresses).
//	recent    it is changed only with the password typed in the last
//	          fifteen minutes (Edit.Recent): one that decides where mail
//	          goes, and so where a password reset link would go, or a
//	          password that would follow it there, and those that decide
//	          how staff sign in.
//
// Values is copied whole by assignment, which is how Current and the hooks
// each get a copy of their own. listFields allows settings of a few plain
// kinds only, none of which a copy shares with what it was copied from: a
// list is kept as text, its items separated by commas.
type Values struct {
	General   General   `section:"general"`
	Branding  Branding  `section:"branding"`
	Invoicing Invoicing `section:"invoicing"`
	Taxes     Taxes     `section:"taxes"`
	Payments  Payments  `section:"payments"`
	Stripe    Stripe    `section:"stripe"`
	PayPal    PayPal    `section:"paypal"`
	Autopay   Autopay   `section:"autopay"`
	LateFees  LateFees  `section:"late_fees"`
	Portal    Portal    `section:"portal"`
	Mail      Mail      `section:"mail"`
	SignIn    SignIn    `section:"signin"`
	Server    Server    `section:"server"`
}

// General is the business itself, as its documents, its emails and the
// portal show it: what it is called and where it is, how customers reach it,
// the time it keeps, and the currency and language its customers are billed
// and written to in.
type General struct {
	BusinessName string `setting:"business_name,required"`
	// LegalName is printed on documents above the address.
	LegalName string `setting:"legal_name"`
	Address   string `setting:"address"`
	// TaxNumber is the sales tax account number or EIN printed under the
	// address, when there is one.
	TaxNumber string `setting:"tax_number"`

	// BillingEmail is where replies to BillCycle's emails go, unless Sending
	// mail says otherwise.
	BillingEmail string `setting:"billing_email,required"`
	Phone        string `setting:"phone"`
	// Website is the address without its scheme ("fjord.example"), which
	// admin draws after https://.
	Website string `setting:"website"`

	// TimeZone is the zone every time of day follows, by its IANA name: a
	// due date ends at its midnight, the day's work runs at its hours,
	// and every time BillCycle shows is in it, but to staff who chose to see
	// them in another (models.Staff.TimeZone).
	TimeZone string `setting:"time_zone,required"`
	// DateFormat is how dates are written in English, one of DateFormats.
	// Each other language writes them its own way.
	DateFormat string `setting:"date_format"`
	// WeekStart is the first day of a week on timesheets and reports, one of
	// WeekStarts.
	WeekStart string `setting:"week_start"`

	// CustomersChoose lets each customer choose their currency, from those
	// offered, until their first invoice. Off, every customer is billed in
	// Currency, and staff cannot choose another for one.
	CustomersChoose bool `setting:"customers_choose_currency"`
	// Currency is the one every customer is billed in, or, when customers
	// choose, the one a new customer starts in.
	Currency string `setting:"currency,required"`
	// CurrenciesOffered are what customers choose from, in admin's order,
	// with Currency always among them. It is kept while customers do not
	// choose, so that letting them again offers what was offered before.
	CurrenciesOffered string `setting:"currencies_offered"`
	// Language is a new customer's, for their documents, emails and portal.
	Language string `setting:"language"`
	// LanguagesOffered are what customers choose from in the portal, and
	// staff on the customer, in the order BillCycle lists its languages, with
	// Language always among them. Admin is in each staff member's own
	// language, which this has no say in.
	LanguagesOffered string `setting:"languages_offered"`
}

// Offered is CurrenciesOffered as a list.
func (g General) Offered() []string { return splitList(g.CurrenciesOffered) }

// Written is LanguagesOffered as a list: the languages customers are written
// to in.
func (g General) Written() []string { return splitList(g.LanguagesOffered) }

// Sent is the business as a document from it prints it, today: who it is,
// as Settings › General says, and the logo it heads with, Settings ›
// Branding's. It is what an invoice or a quote keeps of the business when it
// is sent (models.SentAs), and what a statement, a receipt or a credit note,
// drawn from the business as it is, prints.
func (v Values) Sent() models.SentBusiness {
	g := v.General
	return models.SentBusiness{
		Name: g.BusinessName, LegalName: g.LegalName, Address: g.Address, TaxNumber: g.TaxNumber,
		Email: g.BillingEmail, Phone: g.Phone, Website: g.Website, DateFormat: g.DateFormat,
		Logo: v.Branding.Chosen().Logo,
	}
}

// Branding is how the business looks to its customers: its logo, a light
// version of it for dark grounds and its icon, each the ID of the file kept
// for it (services/files), 0 for BillCycle's own, or for none; and the
// accent colour of buttons and links in the portal and in emails, which
// must stand far enough from a light page for everyone to read it.
type Branding struct {
	Logo     int    `setting:"logo"`
	LogoDark int    `setting:"logo_dark"`
	Icon     int    `setting:"icon"`
	Accent   string `setting:"accent"`
}

// Chosen is the branding as services/brand goes by it.
func (b Branding) Chosen() brand.Chosen {
	return brand.Chosen{
		Logo: uint64(max(b.Logo, 0)), LogoDark: uint64(max(b.LogoDark, 0)), Icon: uint64(max(b.Icon, 0)),
		Accent: b.Accent,
	}
}

// Brand is the branding saved now, as services/brand goes by it. The brand
// service asks for it each time it draws the business's look, so a save
// shows in the next page, email and document.
func (s *Service) Brand() brand.Chosen { return s.Current().Branding.Chosen() }

// pictures are the settings that name a file, by whole name, with what the
// file must have been uploaded for. Saving one keeps its file (Keeper).
var pictures = map[string]string{
	"branding.logo":      models.FileLogo,
	"branding.logo_dark": models.FileLogoDark,
	"branding.icon":      models.FileIcon,
}

// Invoicing is how invoices are numbered, the terms a new customer starts
// with, what every invoice says, and the PDF. The counts themselves are
// kept by services/counters, as rows of their own rather than settings.
type Invoicing struct {
	// InvoiceFormat is the form an invoice's number takes: {number} is its
	// place in the count, and {year} the year it is sent in, in the
	// business's time. A number is given when an invoice is sent, and kept:
	// a new form starts with the next one.
	InvoiceFormat string `setting:"invoice_format"`
	// InvoiceDigits is the fewest digits {number} is written with, zeros in
	// front: at 4, the seventh invoice is 0007. A count that outgrows them
	// takes as many as it needs.
	InvoiceDigits int `setting:"invoice_digits"`
	// RestartEachYear starts each count again at 1 on January 1, in the
	// business's time, which a form needs {year} in to keep numbers apart.
	RestartEachYear bool `setting:"restart_each_year"`
	// PaymentFormat and PaymentDigits are a payment's number, as
	// InvoiceFormat and InvoiceDigits are an invoice's: given when a payment
	// is recorded, from a count of its own, and shared by its receipt.
	PaymentFormat string `setting:"payment_format"`
	PaymentDigits int    `setting:"payment_digits"`
	// CreditNoteFormat and CreditNoteDigits are a credit note's number, as
	// InvoiceFormat and InvoiceDigits are an invoice's: given when a credit
	// note is issued, from a count of its own.
	CreditNoteFormat string `setting:"credit_note_format"`
	CreditNoteDigits int    `setting:"credit_note_digits"`
	// QuoteFormat and QuoteDigits are a quote's number, as InvoiceFormat and
	// InvoiceDigits are an invoice's, but given when a quote is first saved,
	// from a count of its own: a draft quote has its number, and one thrown
	// away leaves a gap, as nothing promises quotes will not have.
	QuoteFormat string `setting:"quote_format"`
	QuoteDigits int    `setting:"quote_digits"`

	// PaymentTerms is how many days a new customer is given to pay, one of
	// PaymentTermsDays: where their own terms start, which then win.
	PaymentTerms int `setting:"payment_terms"`
	// QuoteDays is how many days a quote is good for, from 1 to a year: a
	// new quote's Valid until is that many days after the day it is dated.
	QuoteDays int `setting:"quote_days"`
	// QuoteDeposit is the deposit a new quote asks for, as a percent of what
	// it comes to once, from 0, for none, to 99: where the editor starts, as
	// each quote then asks for its own. A deposit of all of it would be the
	// whole invoice, which approving sends in its own right.
	QuoteDeposit int `setting:"quote_deposit"`
	// QuoteTerms are what a customer agrees to as they approve a quote,
	// shown above Approve and kept, word for word, with the name they type.
	// Empty, they are BillCycle's own words, in the customer's language.
	QuoteTerms string `setting:"quote_terms"`

	// InvoiceNote is printed at the foot of every invoice; empty, nothing is.
	InvoiceNote string `setting:"invoice_note"`

	// PaperSize is the paper a PDF is drawn on, one of PaperSizes.
	PaperSize string `setting:"paper_size"`
	// AttachPDF attaches an invoice's PDF to the email that sends it, which
	// links to the invoice either way.
	AttachPDF bool `setting:"attach_pdf"`
	// PDFName is a PDF's file name: {number} is the document's number, and
	// {customer} the name of the customer it is for.
	PDFName string `setting:"pdf_name"`
	// Stamps presses a document's state beside who it is to, Overdue or
	// Void, as the screen shows it.
	Stamps bool `setting:"stamps"`
}

// Taxes is how sales tax is charged and worked out. The states and their
// rates, and the named rates of the one-rate way, are kept by
// services/taxes, as rows of their own rather than settings.
type Taxes struct {
	// By is how a customer's rate is found, one of TaxBys: by where their
	// billing address is, or one rate for everyone.
	By string `setting:"tax_by"`
	// Prices is whether a price is before tax, which is added to the total,
	// or includes it, one of TaxPrices.
	Prices string `setting:"tax_prices"`
	// Rounding is where tax is rounded to the cent, one of TaxRoundings:
	// once on the taxable total, which comes to the cent the customer
	// expects, or on each line.
	Rounding string `setting:"tax_rounding"`
	// ShowRates prints each tax line's rate on documents: "Vermont sales
	// tax 6%".
	ShowRates bool `setting:"tax_show_rates"`
	// Heading heads an invoice that charges tax "Tax invoice" in place of
	// "Invoice", which some countries ask for. An invoice keeps the heading
	// it was sent with.
	Heading bool `setting:"tax_invoice_heading"`
	// Counts is when Reports › Tax collected counts an invoice's tax, one of
	// TaxCounts: the day it is paid in full, as a business does that reports
	// tax by the cash it takes in, or the day it is issued, paid or not.
	Counts string `setting:"tax_counts"`
	// AskCertificate asks for the certificate's number, and when it runs
	// out, for a customer marked exempt.
	AskCertificate bool `setting:"tax_ask_certificate"`
	// LateFees taxes a late fee at the customer's rates on the day it is
	// added, as Settings says then. Off, a fee is not taxed, which is what
	// most states ask of a charge for paying late.
	LateFees bool `setting:"tax_late_fees"`
	// EUVAT charges VAT to customers in the European Union, at the standard
	// rates BillCycle keeps of its countries or those set in their place
	// (services/taxes), when tax is by location.
	EUVAT bool `setting:"tax_eu_vat"`
	// EUNumber is the VAT number it is charged under, as utils.VATNumber has
	// it, printed on every invoice that charges it. Its letters are the
	// business's own country, where it has one in the Union.
	EUNumber string `setting:"tax_eu_number"`
	// EUConsumers is whose rate a customer in another of its countries pays,
	// one of TaxEUConsumers: the rate of their country, or the business's.
	EUConsumers string `setting:"tax_eu_consumers"`
	// EUReverse is the reverse charge: a customer in another of its
	// countries whose Tax ID is a VAT number of that country is charged no
	// VAT, as they account for it themselves, and the invoice says so.
	EUReverse bool `setting:"tax_eu_reverse_charge"`
}

// TaxCountsIssued is Counts when an invoice's tax counts as it is issued.
const TaxCountsIssued = "issued"

// EUOurRate is EUConsumers when customers in the European Union's other
// countries pay the rate of the business's own.
const EUOurRate = "our_rate"

// ByLocation reports whether each customer pays the rates where they are.
func (t Taxes) ByLocation() bool { return t.By == "location" }

// ChargesEUVAT reports whether customers in the European Union are charged
// VAT.
func (t Taxes) ChargesEUVAT() bool { return t.ByLocation() && t.EUVAT }

// EUHome is the country of the European Union the business charges VAT in as
// its own, by its VAT number, or "" for a business outside it.
func (t Taxes) EUHome() string { return utils.VATCountry(t.EUNumber) }

// EUCountryFor is the country whose VAT a customer in the country given, one
// of the European Union's, pays: their own, or the business's own while
// EUConsumers says so.
func (t Taxes) EUCountryFor(country string) string {
	if home := t.EUHome(); home != "" && t.EUConsumers == EUOurRate {
		return home
	}
	return country
}

// Payments is how customers pay, whoever takes the money: what they may pay
// with online and what a card or a PayPal account costs them more, whether
// they may pay part of an invoice there, and the ways staff record a payment
// that came some other way.
type Payments struct {
	// OfferCards and OfferBankAccounts are what customers may pay with
	// online: cards, and US bank accounts, which cost less and take days to
	// clear.
	OfferCards        bool `setting:"offer_cards"`
	OfferBankAccounts bool `setting:"offer_bank_accounts"`
	// CardFee adds a processing fee to a payment by card: CardFeePercent of
	// what is paid, and CardFeeFixed more, in the currency's smallest unit.
	// Off, paying by card costs the customer nothing more.
	CardFee        bool    `setting:"card_fee"`
	CardFeePercent float64 `setting:"card_fee_percent"`
	CardFeeFixed   int     `setting:"card_fee_fixed"`
	// CardFeeWording is what the customer reads beside the fee before they
	// pay. Empty, it is BillCycle's own words, which follow the fee.
	CardFeeWording string `setting:"card_fee_wording"`
	// OfferPayPal lets customers pay from a PayPal account once PayPal is
	// connected. Off, PayPal is offered to nobody, while a payment already
	// made through it can still be refunded.
	OfferPayPal bool `setting:"offer_paypal"`
	// PayPalSaving lets a customer save a PayPal account, for autopay to
	// charge and to pay any invoice with, where PayPal lets the business
	// save accounts at all (PayPal.Vault). Off, no account is saved, and
	// autopay charges none of those saved, which stay listed.
	PayPalSaving bool `setting:"paypal_saving"`
	// PayPalFee adds a processing fee to a payment from a PayPal account, as
	// CardFee does to a card's, with words of its own beside it.
	PayPalFee        bool    `setting:"paypal_fee"`
	PayPalFeePercent float64 `setting:"paypal_fee_percent"`
	PayPalFeeFixed   int     `setting:"paypal_fee_fixed"`
	PayPalFeeWording string  `setting:"paypal_fee_wording"`
	// PartPayments lets a customer pay less than an invoice's balance
	// online, PartPaymentLeast at the least, in the currency's smallest unit.
	PartPayments     bool `setting:"part_payments"`
	PartPaymentLeast int  `setting:"part_payment_least"`
	// HandMethods are the ways Record a payment offers, separated by commas:
	// some of models.MethodsByHand.
	HandMethods string `setting:"hand_methods"`
}

// Stripe is the connection to Stripe, which takes payments online: the keys
// of the account the money goes to, the secret Stripe signs its payment
// events with, and that account, as Stripe named it when the keys were last
// tried. The keys move money, so each is changed only with the password typed
// lately; they are saved once Stripe has taken them, and the account is
// written from Stripe's answer, never typed.
type Stripe struct {
	// PublishableKey opens Stripe's card field in the customer's browser,
	// which is where it goes: it is no secret.
	PublishableKey string `setting:"stripe_publishable_key,recent"`
	// SecretKey is what BillCycle calls Stripe with: a secret key, or better
	// a restricted one that may do only what BillCycle does.
	SecretKey string `setting:"stripe_secret_key,secret,recent"`
	// WebhookSecret is what Stripe signs its payment events with, which is
	// how an event is known to be Stripe's.
	WebhookSecret string `setting:"stripe_webhook_secret,secret,recent"`
	// Account is the account's ID, acct_…, and AccountName what it goes by;
	// both are empty for a restricted key, which may not read the account.
	Account     string `setting:"stripe_account"`
	AccountName string `setting:"stripe_account_name"`
}

// Connected reports whether Stripe has what it needs to take payments and
// their events.
func (s Stripe) Connected() bool { return s.SecretKey != "" && s.WebhookSecret != "" }

// PayPal is the connection to PayPal, which takes payments from PayPal
// accounts: the keys of the REST app the money goes through, and what PayPal
// said of them when they were last saved. The keys move money, so each is
// changed only with the password typed lately; they are saved once PayPal
// has taken them. The rest is written from PayPal's answer to the same save,
// never typed: which of PayPal's APIs the keys are for, the webhook PayPal
// sends this server its events from, the business's account as far as PayPal
// names it, and whether PayPal lets the business save its customers'
// accounts.
type PayPal struct {
	// ClientID names the app to PayPal, and Secret proves it is the app's:
	// together they buy the token every request to PayPal is made with.
	ClientID string `setting:"paypal_client_id,recent"`
	Secret   string `setting:"paypal_secret,secret,recent"`
	// Live is whether the keys are for PayPal's live API rather than its
	// sandbox.
	Live bool `setting:"paypal_live"`
	// WebhookID is the ID PayPal gave the app's webhook at this server's
	// address, which PayPal checks each event's signature against; empty
	// until the webhook is added in PayPal and the keys saved again.
	WebhookID string `setting:"paypal_webhook_id"`
	// AccountName and AccountEmail are the business's, as PayPal named it to
	// the app; either is empty when PayPal did not say.
	AccountName  string `setting:"paypal_account_name"`
	AccountEmail string `setting:"paypal_account_email"`
	// Vault is whether PayPal lets the business save its customers'
	// accounts, which a customer saving a PayPal account needs.
	Vault bool `setting:"paypal_vault"`
}

// Connected reports whether PayPal has what it needs to take payments and
// their events: the keys, and the webhook whose events are PayPal's.
func (p PayPal) Connected() bool { return p.ClientID != "" && p.Secret != "" && p.WebhookID != "" }

// Hand is the ways Record a payment offers, in the order it offers them,
// which is the order they are kept in.
func (p Payments) Hand() []string { return splitList(p.HandMethods) }

// Least is the smallest part of what is owed a customer may pay online, in
// minor units: one at the least, as a part of no least may be any amount;
// and 0 while part payments are off, when they pay all of it.
func (p Payments) Least() int64 {
	if !p.PartPayments {
		return 0
	}
	return max(1, int64(p.PartPaymentLeast))
}

// Autopay is how a customer's saved card or bank account pays their
// subscriptions' invoices with nobody at the keyboard: whom it may charge and
// on what terms, when, what happens when a charge is declined, and the
// reminder that a saved card is about to run out.
type Autopay struct {
	// SupportCode lets staff turn autopay on for a customer who reads back a
	// code BillCycle emailed them, which is the customer's approval given by
	// phone or in person. Off, only the customer turns it on, in the portal.
	SupportCode bool `setting:"support_code"`
	// Agreement is what the customer agrees to when autopay is turned on,
	// kept with the day, the method and who agreed. Empty, it is BillCycle's
	// own words, which follow these settings and the card fee.
	Agreement string `setting:"agreement"`
	// BankAccounts lets autopay charge a saved bank account as well as a
	// card. A bank charge takes days to clear.
	BankAccounts bool `setting:"bank_accounts"`

	// ChargeOn is the day an invoice is charged, one of ChargeOns: the day
	// each customer chooses, which starts as the day it is issued, or the
	// same day for every customer.
	ChargeOn string `setting:"charge_on"`
	// EmailBefore emails the customer EmailBeforeDays before each charge,
	// with the amount and the method, one of EmailBeforeDaysOffered.
	EmailBefore     bool `setting:"email_before"`
	EmailBeforeDays int  `setting:"email_before_days"`

	// RetryDays are the days after the first try that a declined charge is
	// tried again, rising and separated by commas: "3,7,14" is four tries
	// in all. Empty, a charge is tried once.
	RetryDays string `setting:"retry_days"`
	// EmailFailed emails the customer when a try is declined, asking them to
	// check the card or choose another.
	EmailFailed bool `setting:"email_failed"`
	// AfterLast is what becomes of the invoice when the last try is
	// declined, one of AfterLasts: it stays due, or is marked uncollectible.
	// Either way autopay pauses until the customer gives another method, and
	// PauseSubscription pauses the invoice's subscription as well.
	AfterLast         string `setting:"after_last"`
	PauseSubscription bool   `setting:"pause_subscription"`
	// TellStaff emails Admins and Billing when the last try is declined.
	TellStaff bool `setting:"tell_staff"`

	// ExpiryReminder is how many days before a saved card's month ends its
	// customer is asked for the new one, one of ExpiryReminders; 0 asks
	// nobody.
	ExpiryReminder int `setting:"expiry_reminder"`
}

// Retries are the days after the first try that a declined charge is tried
// again, rising, as LateFees.After reads its days.
func (a Autopay) Retries() []int {
	var days []int
	for _, item := range splitList(a.RetryDays) {
		if n, err := strconv.Atoi(item); err == nil && n > 0 {
			days = append(days, n)
		}
	}
	return days
}

// LateFees is what happens to an invoice that is not paid on time: the
// reminders that ask for payment, before its due date and after it, and the
// fee added while it stays unpaid.
type LateFees struct {
	// RemindBefore sends a reminder while an invoice is not due yet,
	// RemindBeforeDays before its due date.
	RemindBefore bool `setting:"remind_before"`
	// RemindBeforeDays is how many days before the due date that reminder
	// goes, one of RemindBeforeDaysOffered.
	RemindBeforeDays int `setting:"remind_before_days"`
	// RemindAfter is the days after the due date that reminders go, rising
	// and separated by commas: "3,7,14". Then they stop, and the invoice
	// waits for a person. Empty, none goes once an invoice is overdue.
	RemindAfter string `setting:"remind_after"`
	// SkipAutopay leaves out of reminders an invoice autopay is collecting,
	// waiting for the day it charges it or with tries left: its customer is
	// asked by autopay's own emails. SkipClearing leaves out one a bank
	// payment towards it is clearing: the customer paid what they meant to,
	// and the bank has yet to say whether it went through. Off, such an
	// invoice is reminded as any other. Neither touches late fees, which
	// are never added to either.
	SkipAutopay  bool `setting:"skip_autopay"`
	SkipClearing bool `setting:"skip_clearing"`

	// AddFees adds a late fee to an invoice sent while it was on that stays
	// unpaid: FeePercent of what it owes, less any fee added before, and
	// never less than FeeLeast, in the currency's smallest unit. The first
	// is added FeeAfter days after the due date, and another every
	// FeeEvery days after the last, FeeMost at most. An invoice keeps the
	// rule as it was when it was sent, which its terms state; one sent while
	// it was off, or left out of it, gets none. Turned off, no fee is added
	// to any invoice, and those added stay.
	AddFees    bool    `setting:"add_fees"`
	FeePercent float64 `setting:"fee_percent"`
	FeeLeast   int     `setting:"fee_least"`
	FeeAfter   int     `setting:"fee_after"`
	FeeEvery   int     `setting:"fee_every"`
	FeeMost    int     `setting:"fee_most"`
	// TellCustomer emails the customer each fee and what the invoice owes
	// with it.
	TellCustomer bool `setting:"tell_customer"`
}

// After is the days after the due date that reminders go, rising. An item
// that is not a day leaves nothing out but itself, though no saved value
// has one: the check refuses it.
func (l LateFees) After() []int {
	var days []int
	for _, item := range splitList(l.RemindAfter) {
		if n, err := strconv.Atoi(item); err == nil && n > 0 {
			days = append(days, n)
		}
	}
	return days
}

// Portal is the customer side's rules: what customers can do for themselves
// in the portal, how they sign in to it, how long the links in their emails
// open what they were sent, and a notice for them.
type Portal struct {
	// What customers can do, signed in, each of which staff can always do
	// for them. Turned off, the portal leaves it out and refuses it, and
	// what was done before keeps working: a method saved stays saved,
	// autopay that is on stays on, and the people added stay.
	//
	// Pay is paying invoices online, as Settings › Payments offers it.
	Pay bool `setting:"pay"`
	// Approve is approving and declining quotes, with a typed name and the
	// terms.
	Approve bool `setting:"approve"`
	// SaveMethods is saving a card, a bank account or a PayPal account.
	SaveMethods bool `setting:"save_methods"`
	// Autopay is turning autopay on and off.
	Autopay bool `setting:"autopay"`
	// CompanyDetails is changing the name, address and tax ID their
	// invoices print, and the addresses invoices go to.
	CompanyDetails bool `setting:"company_details"`
	// People is adding and removing the customer's people, and changing
	// what each can do.
	People bool `setting:"people"`
	// Cancel is cancelling a subscription, which then runs to the end of
	// the period already paid for.
	Cancel bool `setting:"cancel"`
	// TellStaffAt is the address staff are emailed at when a customer
	// cancels a subscription; empty, the billing email (General).
	TellStaffAt string `setting:"tell_staff_at"`

	// Invite is where the new customer form's switch to invite the
	// contact to the portal starts, on or off.
	Invite bool `setting:"invite"`
	// LinkFor is how long a sign-in link works, once, one of LinkFors: the
	// link a person asks for by email, or one staff send them.
	LinkFor time.Duration `setting:"link_for,recent"`
	// Passwords lets a person choose a password to sign in with, beside
	// the link they can always have emailed. Off, no password signs anybody
	// in, and those chosen are kept for when it is on again.
	Passwords bool `setting:"passwords"`
	// StayFor is how long a device a person ticked as their own stays
	// signed in after it was last used, one of StayFors. One they did not
	// tick is signed out when the browser closes, or after a few hours
	// unused (services/portal).
	StayFor time.Duration `setting:"stay_for,recent"`

	// LinksFor is how long the link in a document's email opens it, one of
	// LinksFors: after that, the link offers to email a fresh one.
	LinksFor time.Duration `setting:"links_for,recent"`
	// ApproveFromLink lets a quote's link approve and decline it, as the
	// portal does. Off, the link shows the quote, and approving it needs a
	// sign-in.
	ApproveFromLink bool `setting:"approve_from_link"`
	// PayFromLink lets an invoice's link pay it. Off, the link shows the
	// invoice, and paying it needs a sign-in.
	PayFromLink bool `setting:"pay_from_link"`

	// Notice is a line shown under the portal's bar on every page, and on
	// the pages the links in emails open: for a holiday, or mail running
	// late. Empty, there is none.
	Notice string `setting:"notice"`
	// NoticeFrom and NoticeUntil are the first and last days it is shown,
	// as 2006-01-02, where the business is (General.TimeZone): empty, from
	// now, and until it is taken down.
	NoticeFrom  string `setting:"notice_from"`
	NoticeUntil string `setting:"notice_until"`
}

// The portal's lengths offered, and the most a notice may say. Their choices
// are written as lengths of time are kept ("15m", "720h").
var (
	// LinkFors are how long a sign-in link may work: ten, fifteen and thirty
	// minutes, and an hour.
	LinkFors = []time.Duration{10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour}
	// StayFors are how long a device may stay signed in unused: a day, a
	// week, thirty days and ninety.
	StayFors = []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour, 90 * 24 * time.Hour}
	// LinksFors are how long a document's link may open it: thirty, sixty
	// and ninety days, and a year.
	LinksFors = []time.Duration{30 * 24 * time.Hour, 60 * 24 * time.Hour, 90 * 24 * time.Hour, 365 * 24 * time.Hour}
)

// maxNotice is the most a notice may say: a line under a bar, not a letter.
const maxNotice = 300

// Shows reports whether the notice is shown at now: there is one, and the
// day it is where the business is falls from its first day to its last,
// both included (Service.Notice).
func (v Values) Shows(now time.Time) bool {
	p := v.Portal
	if p.Notice == "" {
		return false
	}
	zone, err := time.LoadLocation(v.General.TimeZone)
	if err != nil {
		zone = time.UTC
	}
	today := now.In(zone).Format(time.DateOnly)
	return (p.NoticeFrom == "" || p.NoticeFrom <= today) && (p.NoticeUntil == "" || today <= p.NoticeUntil)
}

// Switch names one of the things Settings › Customer portal lets customers
// do for themselves, or not, by its setting's name. Each governs some of the
// portal's routes, or the links', which refuse it while it is off
// (api/v1/routes.go), and the pages leave it out.
type Switch string

// The switches, one for each of Portal's own: what customers do signed in,
// choosing a password among it, and what the link in a document's email
// may do.
const (
	SwitchPay             Switch = "pay"
	SwitchApprove         Switch = "approve"
	SwitchSaveMethods     Switch = "save_methods"
	SwitchAutopay         Switch = "autopay"
	SwitchCompanyDetails  Switch = "company_details"
	SwitchPeople          Switch = "people"
	SwitchCancel          Switch = "cancel"
	SwitchPasswords       Switch = "passwords"
	SwitchApproveFromLink Switch = "approve_from_link"
	SwitchPayFromLink     Switch = "pay_from_link"
)

// Allows reports whether customers may do what sw names in the portal; a
// name that is no switch's allows nothing.
func (p Portal) Allows(sw Switch) bool {
	switch sw {
	case SwitchPay:
		return p.Pay
	case SwitchApprove:
		return p.Approve
	case SwitchSaveMethods:
		return p.SaveMethods
	case SwitchAutopay:
		return p.Autopay
	case SwitchCompanyDetails:
		return p.CompanyDetails
	case SwitchPeople:
		return p.People
	case SwitchCancel:
		return p.Cancel
	case SwitchPasswords:
		return p.Passwords
	case SwitchApproveFromLink:
		return p.ApproveFromLink
	case SwitchPayFromLink:
		return p.PayFromLink
	}
	return false
}

// TurnedOff is nil while customers may do what sw names, and otherwise the
// refusal they are given, which names the business: "Fjord Works has turned
// this off in the portal.", or "for links in emails" for what a link may do;
// before the business has a name, "This is turned off in the portal." The
// page that asked says, in its own words, who can do it instead.
func (v Values) TurnedOff(sw Switch) error {
	if v.Portal.Allows(sw) {
		return nil
	}
	var e *apierr.Error
	name, link := v.General.BusinessName, sw == SwitchApproveFromLink || sw == SwitchPayFromLink
	switch {
	case name == "" && link:
		e = apierr.TurnedOff("This is turned off for links in emails.")
	case name == "":
		e = apierr.TurnedOff("This is turned off in the portal.")
	case link:
		e = apierr.TurnedOff("%s has turned this off for links in emails.", name)
	default:
		e = apierr.TurnedOff("%s has turned this off in the portal.", name)
	}
	return e.WithDetails(map[string]any{"setting": string(sw)})
}

// Mail is how BillCycle sends its email: who it is from and where replies
// go, the server it leaves through, and how long to keep trying when that
// server is down.
type Mail struct {
	// FromName is who email says it is from; empty, the business name.
	FromName string `setting:"from_name"`
	// FromAddress is the address email is sent from; empty, the billing
	// email. Its domain must let the mail server send for it.
	FromAddress string `setting:"from_address"`
	// ReplyTo is where replies go; empty, the from address.
	ReplyTo string `setting:"reply_to"`
	// CopyTo is sent a blind copy of each email to a customer; empty,
	// nobody. An email that is a way in, such as a sign-in link, is never
	// copied: it is the customer's alone.
	CopyTo string `setting:"copy_to"`

	// SMTPHost is the mail server, by name or address. Empty, there is none
	// yet, and every email waits in the outbox until there is.
	SMTPHost string `setting:"smtp_host,recent"`
	SMTPPort int    `setting:"smtp_port"`
	// SMTPSecurity is how the connection is kept private, one of
	// SMTPSecurities: none is for a relay on this server, which takes mail
	// without a username or password.
	SMTPSecurity string `setting:"smtp_security"`
	SMTPUsername string `setting:"smtp_username"`
	// SMTPPassword goes with SMTPUsername, and only to the server it was
	// typed for: changing SMTPHost removes it (addresses).
	SMTPPassword string `setting:"smtp_password,secret,recent"`
	// SMTPTimeout is how long to wait for the server to answer.
	SMTPTimeout time.Duration `setting:"smtp_timeout"`

	// KeepTrying is how long an email the server will not take is tried
	// again before it is marked failed, one of KeepTryingFor.
	KeepTrying time.Duration `setting:"keep_trying"`

	// DKIMSelector is the selector the mail server signs DKIM with, the name
	// before ._domainkey that says where in DNS its key is, which the domain
	// check looks under. Empty, DKIM is not checked: no record names it.
	DKIMSelector string `setting:"dkim_selector"`

	// BounceAddress is where a mail server sends its notice of an email it
	// could not deliver: the address the mail server is told email comes
	// from, which its readers are not shown. Empty, the from address.
	BounceAddress string `setting:"bounce_address"`
	// Bounces is whether those notices are read, from the mailbox they come
	// to, and each marked on the email it is about (services/bounces). The
	// rest say how to reach the mailbox, over IMAP.
	Bounces  bool   `setting:"bounces"`
	IMAPHost string `setting:"imap_host,recent"`
	IMAPPort int    `setting:"imap_port"`
	// IMAPSecurity is how the connection is kept private, one of
	// IMAPSecurities: none is for a mailbox on this server itself, as the
	// password would cross any network in the clear.
	IMAPSecurity string `setting:"imap_security"`
	IMAPUsername string `setting:"imap_username"`
	// IMAPPassword goes only to the server it was typed for: changing
	// IMAPHost removes it (addresses).
	IMAPPassword string `setting:"imap_password,secret,recent"`
	// IMAPFolder is the folder the notices are in: INBOX, unless a rule of
	// the mailbox's moves them to another.
	IMAPFolder string `setting:"imap_folder"`
}

// HasServer reports whether there is a mail server to send through.
func (m Mail) HasServer() bool { return m.SMTPHost != "" }

// From is who BillCycle's email is from: the name and address Sending mail
// gives, or the business's own name and billing email.
func (v Values) From() mail.Address {
	from := mail.Address{Name: v.Mail.FromName, Address: v.Mail.FromAddress}
	if from.Name == "" {
		from.Name = v.General.BusinessName
	}
	if from.Address == "" {
		from.Address = v.General.BillingEmail
	}
	return from
}

// addresses are the secrets bound to a server, each with the setting that
// names the server. A secret kept from before goes only to the server it was
// typed for: whoever may change the server may not know the password, which
// would otherwise follow it anywhere, unread.
var addresses = map[string][]string{ //nolint:gosec // names of settings, not their values
	"mail.smtp_password": {"mail.smtp_host"},
	"mail.imap_password": {"mail.imap_host"},
	// The bind password is the directory's, for the servers, the authority
	// that vouches for them, and the account it was typed for: a change to
	// any of them would send it where it was never meant to go.
	"signin.bind_password": {"signin.directory_servers", "signin.directory_ca", "signin.bind_dn"},
}

// SignIn is how staff sign in to admin: with the directory as well as a
// password kept here, the rules for a password they choose, the lock wrong
// ones put on an account, how long a reset link works, whether a code from
// an app is asked for after the password, and how long a session lasts. Each asks for the password typed lately, as it guards every
// account. Customers' passwords keep rules of their own (password.Standard),
// as Settings › Customer portal draws none.
type SignIn struct {
	// Directory is whether staff may sign in with the directory, Active
	// Directory or another LDAP directory, whose groups give their role.
	// Local accounts sign in whether it is on or off. Turned on, the rest of
	// the directory's settings must make one services/directory takes.
	Directory bool `setting:"directory,recent"`
	// DirectoryServers are the directory's servers, one URL per line, tried
	// in order: ldaps://, or ldap:// upgraded with StartTLS, at most a
	// server and a backup.
	DirectoryServers string `setting:"directory_servers,recent"`
	// DirectoryCA is the authority that signed the directory's
	// certificate when it is the business's own, as PEM, a bundle allowed;
	// none trusts the public authorities alone.
	DirectoryCA string `setting:"directory_ca,recent"`
	// BindDN and BindPassword are the account BillCycle looks people up
	// with. The password goes only to the servers, the certificate and the
	// account it was typed for (addresses).
	BindDN       string `setting:"bind_dn,recent"`
	BindPassword string `setting:"bind_password,secret,recent"`
	// BaseDN is where people are looked for, and UserFilter how a typed
	// username finds them, with {username} where it goes; none is a filter
	// for Active Directory and OpenLDAP alike.
	BaseDN     string `setting:"base_dn,recent"`
	UserFilter string `setting:"user_filter,recent"`
	// DirectoryGroups are the groups that give a role, one per line, each
	// its role, a colon and its DN: "billing: cn=accounts,dc=example,dc=com".
	// The role goes first, so that the first colon ends it whatever the DN
	// holds.
	DirectoryGroups string `setting:"directory_groups,recent"`

	// PasswordLength is the fewest characters a new password may have,
	// from password.MinLength to MaxPasswordLength. A password chosen
	// before it was raised goes on working: it is for the next one chosen.
	PasswordLength int `setting:"password_length,recent"`
	// RefuseCommon refuses a password on the list of common and leaked ones
	// kept on the server.
	RefuseCommon bool `setting:"refuse_common,recent"`
	// LockTries wrong passwords in a row lock an account for LockMinutes,
	// from MinLockTries to MaxLockTries and from 1 to MaxLockMinutes.
	LockTries   int `setting:"lock_tries,recent"`
	LockMinutes int `setting:"lock_minutes,recent"`
	// ResetLinkLasts is how long a reset link works, once, one of
	// ResetLinkLengths. A link already sent keeps the time it was sent
	// with.
	ResetLinkLasts time.Duration `setting:"reset_link_lasts,recent"`
	// TwoStep asks every member of staff, local and directory alike, for a
	// six-digit code from an authenticator app after the password, and
	// each to set it up at their first sign-in after it is turned on.
	// Turned off, what each set up is kept, so that turning it on again
	// asks nobody to set it up afresh.
	TwoStep bool `setting:"two_step,recent"`
	// IdleAfter ends a session left unused this long, one of IdleLengths,
	// and SessionLasts ends one this long after it began, however busy,
	// one of SessionLengths. Both are checked at every request, so a
	// shorter one ends at once the open sessions it would have ended. A
	// session never outlasts the longest it began with, so a longer
	// SessionLasts is for the sessions begun after it.
	IdleAfter    time.Duration `setting:"idle_after,recent"`
	SessionLasts time.Duration `setting:"session_lasts,recent"`
}

// DirectorySettings are the directory's settings as services/directory
// takes them: each server and each group a line of its own, and a group's
// line its role, a colon and its DN. A line without a colon is a group
// with no role, which services/directory refuses, naming the line.
func (s SignIn) DirectorySettings() directory.Settings {
	var groups []directory.Group
	for _, line := range lines(s.DirectoryGroups) {
		role, dn, ok := strings.Cut(line, ":")
		if !ok {
			role, dn = "", line
		}
		groups = append(groups, directory.Group{Role: strings.ToLower(strings.TrimSpace(role)), DN: strings.TrimSpace(dn)})
	}
	return directory.Settings{
		Servers: lines(s.DirectoryServers), Authority: s.DirectoryCA,
		BindDN: s.BindDN, BindPassword: s.BindPassword,
		Base: s.BaseDN, Filter: s.UserFilter, Groups: groups,
	}
}

// lines are the lines of a list kept a line for each item, without the
// spaces around them and the blank ones.
func lines(s string) []string {
	if s = tidyLines(s); s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// The bounds of Staff sign-in's numbers, and its lengths offered. Their
// choices are written as lengths of time are kept ("15m", "12h").
const (
	// MaxPasswordLength is the most a least length may be: room for any
	// passphrase, short of a password nobody can type.
	MaxPasswordLength = 64
	// A lock takes MinLockTries wrong passwords at the fewest, so that a
	// typo or two never locks anybody, and MaxLockTries at the most; and it
	// lasts a day at the longest.
	MinLockTries   = 3
	MaxLockTries   = 20
	MaxLockMinutes = 24 * 60
)

var (
	// ResetLinkLengths are how long a reset link may work: fifteen and
	// thirty minutes, and an hour.
	ResetLinkLengths = []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour}
	// IdleLengths are how long a session may go unused: half an hour, an
	// hour, and four.
	IdleLengths = []time.Duration{30 * time.Minute, time.Hour, 4 * time.Hour}
	// SessionLengths are how long a session may last: eight hours, twelve,
	// and a day.
	SessionLengths = []time.Duration{8 * time.Hour, 12 * time.Hour, 24 * time.Hour}
)

// Server is about the server itself: how much it logs, and when the workers
// that run once a day do.
type Server struct {
	// LogLevel is how much the server logs: debug, info, warn or error.
	LogLevel string `setting:"log_level"`
	// DebugFor is how long debug logging lasts once it is chosen, one of
	// DebugFors: after it, the level goes back to its default on its own.
	// Debug logging is for looking into a problem, and writes far more than
	// the server needs day to day: it should not fill the log for weeks
	// because somebody forgot to turn it off.
	DebugFor string `setting:"debug_for"`
	// SubscriptionsAt and the five after it are the time of day each worker
	// that runs once a day runs at, where the business is, one of RunTimes
	// (daily.go): "00:00" makes the day's invoices as the day begins.
	SubscriptionsAt string `setting:"subscriptions_at"`
	MilestonesAt    string `setting:"milestones_at"`
	AutopayAt       string `setting:"autopay_at"`
	RemindersAt     string `setting:"reminders_at"`
	DomainCheckAt   string `setting:"domain_check_at"`
	CardExpiryAt    string `setting:"card_expiry_at"`
}

// DebugLasts is how long debug logging lasts, and false when it lasts until
// it is changed.
func (s Server) DebugLasts() (time.Duration, bool) {
	switch s.DebugFor {
	case "1h":
		return time.Hour, true
	case "24h":
		return 24 * time.Hour, true
	}
	return 0, false
}

// Level is LogLevel as the logger takes it. The setting passed its checks to
// be here, so anything else is not met.
func (s Server) Level() slog.Level {
	switch s.LogLevel {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

// The choices of the settings that have a fixed few. Their names are API
// contract, which admin has words for: add freely, never repurpose.
var (
	// DateFormats are Dec 7, 2026; 7 Dec 2026; 12/07/2026; and 2026-12-07.
	DateFormats = []string{"month_day_year", "day_month_year", "numeric", "iso"}
	// WeekStarts are the days a week may start on.
	WeekStarts = []string{"monday", "sunday"}
	// Languages are those BillCycle writes in, English first.
	Languages = utils.Languages()
	// LogLevels are how much the server may log, from the most.
	LogLevels = []string{"debug", "info", "warn", "error"}
	// DebugFors are how long debug logging may last: an hour, a day, or
	// until the level is changed.
	DebugFors = []string{"1h", "24h", "until_changed"}
	// SMTPSecurities are STARTTLS, TLS from the start, and none.
	SMTPSecurities = []string{"starttls", "tls", "none"}
	// IMAPSecurities are the same, for the mailbox notices come to, TLS from
	// the start first, as nearly every mailbox's server has it.
	IMAPSecurities = []string{"tls", "starttls", "none"}
	// KeepTryingFor are how long an email may be tried again: an hour, a day
	// and three days.
	KeepTryingFor = []string{"1h", "24h", "72h"}
	// TaxBys are by where each customer is, and one rate for everyone.
	TaxBys = []string{"location", "one_rate"}
	// TaxPrices are prices before tax and prices including it.
	TaxPrices = []string{"before_tax", "including_tax"}
	// TaxRoundings are once on the taxable total, and on each line.
	TaxRoundings = []string{"total", "line"}
	// TaxCounts are the day an invoice is paid, and the day it is issued.
	TaxCounts = []string{"paid", TaxCountsIssued}
	// TaxEUConsumers are the rate of the customer's country, and of the
	// business's own.
	TaxEUConsumers = []string{"their_rate", EUOurRate}
	// PaymentTermsDays are the payment terms offered, in days: due on
	// receipt, then net 7 to net 60. A customer brought in with other terms
	// keeps them.
	PaymentTermsDays = []int{0, 7, 15, 30, 45, 60}
	// NumberDigits are how many digits a document's number may be written
	// with, at the fewest. One puts no zeros in front, so that a business
	// whose numbers have always read INV-2026-80 can carry its count on
	// unchanged, and an import can match the numbers it brings to the form.
	NumberDigits = []int{1, 2, 3, 4, 5, 6}
	// PaperSizes are US Letter and A4.
	PaperSizes = []string{"letter", "a4"}
	// RemindBeforeDaysOffered are how long before the due date a reminder
	// may go: a day, three days or a week.
	RemindBeforeDaysOffered = []int{1, 3, 7}
	// ChargeOns are when autopay charges an invoice: on the day its customer
	// chooses, on the day it is issued, or on its due date.
	ChargeOns = []string{"customer", "issued", "due"}
	// EmailBeforeDaysOffered are how long before a charge its email may go.
	EmailBeforeDaysOffered = []int{1, 3, 7}
	// AfterLasts are what becomes of an invoice whose last try is declined:
	// kept due, or marked uncollectible.
	AfterLasts = []string{"keep_due", "uncollectible"}
	// ExpiryReminders are how many days before a saved card runs out its
	// customer may be reminded, 0 being never.
	ExpiryReminders = []int{0, 14, 30, 60}
)

// choices are the settings that take one of a fixed few, by whole name, for
// admin to offer and for the checks to hold to. A setting whose choices are
// the currencies offers every one BillCycle bills in.
var choices = map[string][]string{
	"general.date_format":          DateFormats,
	"general.week_start":           WeekStarts,
	"general.currency":             utils.Currencies(),
	"general.language":             Languages,
	"invoicing.invoice_digits":     numbers(NumberDigits),
	"invoicing.payment_digits":     numbers(NumberDigits),
	"invoicing.credit_note_digits": numbers(NumberDigits),
	"invoicing.quote_digits":       numbers(NumberDigits),
	"invoicing.payment_terms":      numbers(PaymentTermsDays),
	"invoicing.paper_size":         PaperSizes,
	"taxes.tax_by":                 TaxBys,
	"taxes.tax_prices":             TaxPrices,
	"taxes.tax_rounding":           TaxRoundings,
	"taxes.tax_counts":             TaxCounts,
	"taxes.tax_eu_consumers":       TaxEUConsumers,
	"autopay.charge_on":            ChargeOns,
	"autopay.email_before_days":    numbers(EmailBeforeDaysOffered),
	"autopay.after_last":           AfterLasts,
	"autopay.expiry_reminder":      numbers(ExpiryReminders),
	"late_fees.remind_before_days": numbers(RemindBeforeDaysOffered),
	"portal.link_for":              lengths(LinkFors),
	"portal.stay_for":              lengths(StayFors),
	"portal.links_for":             lengths(LinksFors),
	"mail.smtp_security":           SMTPSecurities,
	"mail.imap_security":           IMAPSecurities,
	"mail.keep_trying":             KeepTryingFor,
	"signin.reset_link_lasts":      lengths(ResetLinkLengths),
	"signin.idle_after":            lengths(IdleLengths),
	"signin.session_lasts":         lengths(SessionLengths),
	"server.log_level":             LogLevels,
	"server.debug_for":             DebugFors,
	"server.subscriptions_at":      RunTimes,
	"server.milestones_at":         RunTimes,
	"server.autopay_at":            RunTimes,
	"server.reminders_at":          RunTimes,
	"server.domain_check_at":       RunTimes,
	"server.card_expiry_at":        RunTimes,
}

// numbers are whole numbers as the choices of a setting are given: as text,
// as the table keeps every value.
func numbers(list []int) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = strconv.Itoa(n)
	}
	return out
}

// lengths are lengths of time as the choices of a setting are given: as
// text, as the table keeps every value ("15m", "720h").
func lengths(list []time.Duration) []string {
	out := make([]string, len(list))
	for i, d := range list {
		out[i] = formatDuration(d)
	}
	return out
}

// FromConfig is the settings with nothing saved: what each variable says, or
// its default.
//
// What the business is called and how it is reached are left empty: first
// start asks for them. The time zone is UTC until then, the clock a server
// keeps when nobody has said otherwise, and the currency US dollars.
//
// An invoice is numbered INV-2026-0001, each year starting again at 1, and a
// new customer is given Net 30. A PDF is drawn on US Letter, attached to the
// email that sends it, named by its number and customer, and stamped.
//
// Reminders go 3 days before an invoice is due, and 3, 7 and 14 days after
// its due date, as the businesses BillCycle was made for send them, though
// not while autopay is collecting an invoice or a bank payment towards it is
// clearing. Late fees are off until a business turns them on, as some states
// allow them only when the terms say so; then 1.5% of what is overdue, at
// least 25.00, from 14 days after the due date, every 30 days, 3 at most, and
// the customer is told of each. A fee is not taxed until that is turned on.
//
// Customers may pay online by card or from a bank account, with no fee
// until one is turned on (3% when it is, the most the card networks allow on
// Visa and Mastercard), and pay each invoice in full: part payments are
// turned on by whoever wants them, a dollar at the least then. Staff record
// checks, transfers and others; cash is off until a business takes it.
//
// Autopay may be turned on by staff with a support code as well as by the
// customer, charges bank accounts as well as cards, on the day each customer
// chooses, and emails nobody before a charge. A declined charge is tried
// again 3, 7 and 14 days after the first try, each declined try emailed to
// the customer; after the last, the invoice is marked uncollectible, autopay
// waits for another method, and Admins and Billing are told. A customer is
// reminded 30 days before a saved card runs out.
//
// Tax is one rate for everyone, and there is none until one is added: a new
// business charges no tax until it says where it collects it. Prices are
// before tax and tax is rounded on the total, as an American customer
// expects, each rate's percentage is printed, and an exempt customer's
// certificate is asked for. VAT in the European Union is off; turned on, each
// customer pays their own country's, but for a business there with a VAT
// number, which accounts for it itself.
//
// In the portal customers may do everything staff may do for them, from
// paying to cancelling a subscription, and are invited when they are added;
// staff are told of a cancellation at the billing email. A sign-in link works
// for 15 minutes, a device a person ticked as their own stays signed in for
// 30 days unused, and passwords may be chosen. The link in a document's email
// opens it for 90 days, and may pay an invoice or approve a quote. There is no
// notice.
//
// There is no mail server until one is set, as nothing here can know it. The
// port and security are the submission port with STARTTLS, which is what
// mail services give out.
//
// Staff choose passwords of at least 12 characters, none of them common, as
// customers always do; 5 wrong ones in a row lock an account for 15 minutes,
// a reset link works for 15 minutes, and a session ends after an hour unused
// and after 12 hours at most.
func FromConfig(cfg config.Config) Values {
	return Values{
		General: General{
			TimeZone:   "UTC",
			DateFormat: "month_day_year",
			WeekStart:  "monday",
			Currency:   "USD",
			Language:   "en",
			// Every one, so that a language added to BillCycle is offered
			// wherever nobody has chosen among them.
			LanguagesOffered: strings.Join(Languages, ","),
		},
		Branding: Branding{Accent: brand.SignalBlue},
		Invoicing: Invoicing{ //nolint:gosec // a credit note number's form, not a credential
			InvoiceFormat:    "INV-{year}-{number}",
			InvoiceDigits:    4,
			RestartEachYear:  true,
			PaymentFormat:    "PAY-{year}-{number}",
			PaymentDigits:    4,
			CreditNoteFormat: "CN-{year}-{number}",
			CreditNoteDigits: 4,
			QuoteFormat:      "QUO-{year}-{number}",
			QuoteDigits:      4,
			QuoteDays:        30,
			PaymentTerms:     30,
			PaperSize:        "letter",
			AttachPDF:        true,
			PDFName:          "{number} {customer}.pdf",
			Stamps:           true,
		},
		Taxes: Taxes{
			By:             "one_rate",
			Prices:         "before_tax",
			Rounding:       "total",
			ShowRates:      true,
			Counts:         "paid",
			AskCertificate: true,
			EUConsumers:    "their_rate",
			EUReverse:      true,
		},
		Payments: Payments{
			OfferCards:        true,
			OfferBankAccounts: true,
			CardFeePercent:    3,
			OfferPayPal:       true,
			PayPalSaving:      true,
			PayPalFeePercent:  3.5,
			PartPaymentLeast:  100,
			HandMethods:       strings.Join([]string{models.MethodCheck, models.MethodTransfer, models.MethodOther}, ","),
		},
		Autopay: Autopay{
			SupportCode:     true,
			BankAccounts:    true,
			ChargeOn:        "customer",
			EmailBeforeDays: 3,
			RetryDays:       "3,7,14",
			EmailFailed:     true,
			AfterLast:       "uncollectible",
			TellStaff:       true,
			ExpiryReminder:  30,
		},
		Portal: Portal{
			Pay: true, Approve: true, SaveMethods: true, Autopay: true, CompanyDetails: true, People: true,
			Cancel: true, Invite: true, LinkFor: 15 * time.Minute, Passwords: true, StayFor: 30 * 24 * time.Hour,
			LinksFor: 90 * 24 * time.Hour, ApproveFromLink: true, PayFromLink: true,
		},
		LateFees: LateFees{
			RemindBefore:     true,
			RemindBeforeDays: 3,
			RemindAfter:      "3,7,14",
			SkipAutopay:      true,
			SkipClearing:     true,
			FeePercent:       1.5,
			FeeLeast:         2500,
			FeeAfter:         14,
			FeeEvery:         30,
			FeeMost:          3,
			TellCustomer:     true,
		},
		Mail: Mail{
			SMTPPort:     587,
			SMTPSecurity: "starttls",
			SMTPTimeout:  15 * time.Second,
			KeepTrying:   24 * time.Hour,
			IMAPPort:     993,
			IMAPSecurity: "tls",
			IMAPFolder:   inbox,
		},
		SignIn: SignIn{
			PasswordLength: password.Standard.MinLength,
			RefuseCommon:   password.Standard.RefuseCommon,
			LockTries:      password.StandardLock.Tries,
			LockMinutes:    int(password.StandardLock.For / time.Minute),
			ResetLinkLasts: 15 * time.Minute,
			IdleAfter:      time.Hour,
			SessionLasts:   12 * time.Hour,
		},
		Server: Server{
			LogLevel: levelName(cfg.App.LogLevel), DebugFor: "1h",
			SubscriptionsAt: dailyTimes[jobs.Subscriptions], MilestonesAt: dailyTimes[jobs.Milestones],
			AutopayAt: dailyTimes[jobs.Autopay], RemindersAt: dailyTimes[jobs.Reminders],
			DomainCheckAt: dailyTimes[jobs.DomainCheck], CardExpiryAt: dailyTimes[jobs.CardExpiry],
		},
	}
}

// levelName is the setting's word for a level config has read.
func levelName(l slog.Level) string {
	switch l {
	case slog.LevelDebug:
		return "debug"
	case slog.LevelWarn:
		return "warn"
	case slog.LevelError:
		return "error"
	}
	return "info"
}

// tidy is the settings as they are kept: spaces trimmed, and a word with more
// than one spelling given one.
func tidy(v Values) Values {
	g := &v.General
	for _, s := range []*string{&g.BusinessName, &g.LegalName, &g.TaxNumber, &g.BillingEmail, &g.Phone, &g.TimeZone} {
		*s = strings.TrimSpace(*s)
	}
	g.Address = tidyLines(g.Address)
	g.Website = tidyWebsite(g.Website)
	for _, s := range []*string{&g.DateFormat, &g.WeekStart} {
		*s = strings.ToLower(strings.TrimSpace(*s))
	}
	g.Language = tidyLanguage(g.Language)
	g.LanguagesOffered = tidyLanguages(g.LanguagesOffered, g.Language)
	g.Currency = utils.NormalizeCurrency(g.Currency)
	g.CurrenciesOffered = tidyOffered(g.CurrenciesOffered, g.Currency, g.CustomersChoose)

	// A colour is the same in any case, and is kept as the brand kit
	// writes one.
	v.Branding.Accent = strings.ToUpper(strings.TrimSpace(v.Branding.Accent))

	in := &v.Invoicing
	in.InvoiceFormat, in.PaymentFormat = strings.TrimSpace(in.InvoiceFormat), strings.TrimSpace(in.PaymentFormat)
	in.CreditNoteFormat = strings.TrimSpace(in.CreditNoteFormat)
	in.QuoteFormat = strings.TrimSpace(in.QuoteFormat)
	in.InvoiceNote = tidyText(in.InvoiceNote)
	in.QuoteTerms = tidyText(in.QuoteTerms)
	in.PaperSize = strings.ToLower(strings.TrimSpace(in.PaperSize))
	in.PDFName = strings.TrimSpace(in.PDFName)

	tx := &v.Taxes
	for _, s := range []*string{&tx.By, &tx.Prices, &tx.Rounding, &tx.Counts, &tx.EUConsumers} {
		*s = strings.ToLower(strings.TrimSpace(*s))
	}
	tx.EUNumber = utils.VATNumber(tx.EUNumber)

	pay := &v.Payments
	pay.CardFeeWording = tidyText(pay.CardFeeWording)
	pay.PayPalFeeWording = tidyText(pay.PayPalFeeWording)
	pay.HandMethods = tidyMethods(pay.HandMethods)

	// Stripe's keys have no spaces in them, so those copied with one are
	// trimmed of it.
	st := &v.Stripe
	for _, s := range []*string{&st.PublishableKey, &st.SecretKey, &st.WebhookSecret, &st.Account, &st.AccountName} {
		*s = strings.TrimSpace(*s)
	}
	// So have PayPal's, and an address the same in any case.
	pp := &v.PayPal
	for _, s := range []*string{&pp.ClientID, &pp.Secret, &pp.WebhookID, &pp.AccountName, &pp.AccountEmail} {
		*s = strings.TrimSpace(*s)
	}
	pp.AccountEmail = strings.ToLower(pp.AccountEmail)

	ap := &v.Autopay
	ap.Agreement = tidyText(ap.Agreement)
	ap.ChargeOn = strings.ToLower(strings.TrimSpace(ap.ChargeOn))
	ap.RetryDays = tidyDays(ap.RetryDays)
	ap.AfterLast = strings.ToLower(strings.TrimSpace(ap.AfterLast))

	v.LateFees.RemindAfter = tidyDays(v.LateFees.RemindAfter)

	// The notice is one line under a bar, whatever Returns were typed in
	// it, and an address the same in any case.
	po := &v.Portal
	po.TellStaffAt = strings.ToLower(strings.TrimSpace(po.TellStaffAt))
	po.Notice = strings.Join(strings.Fields(po.Notice), " ")
	po.NoticeFrom, po.NoticeUntil = strings.TrimSpace(po.NoticeFrom), strings.TrimSpace(po.NoticeUntil)

	// The directory's names are kept as typed but for the spaces around
	// them, a DN's case included, which some directories keep; a list is a
	// line for each, and the bind password is kept as typed.
	si := &v.SignIn
	si.DirectoryServers, si.DirectoryGroups = tidyLines(si.DirectoryServers), tidyLines(si.DirectoryGroups)
	for _, s := range []*string{&si.DirectoryCA, &si.BindDN, &si.BaseDN, &si.UserFilter} {
		*s = strings.TrimSpace(*s)
	}

	// The passwords are kept as typed: spaces may be part of them.
	m := &v.Mail
	for _, s := range []*string{&m.FromName, &m.FromAddress, &m.ReplyTo, &m.CopyTo, &m.SMTPUsername, &m.BounceAddress,
		&m.IMAPUsername, &m.IMAPFolder} {
		*s = strings.TrimSpace(*s)
	}
	// A host is the same in any case, and with the dot DNS allows at its end.
	for _, host := range []*string{&m.SMTPHost, &m.IMAPHost} {
		*host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(*host)), ".")
	}
	m.SMTPSecurity = strings.ToLower(strings.TrimSpace(m.SMTPSecurity))
	m.IMAPSecurity = strings.ToLower(strings.TrimSpace(m.IMAPSecurity))
	if m.IMAPFolder == "" {
		m.IMAPFolder = inbox
	}
	// So is a selector, which pasted as the name its key is under is the part
	// before ._domainkey.
	m.DKIMSelector, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(m.DKIMSelector)), "._domainkey")

	level := strings.ToLower(strings.TrimSpace(v.Server.LogLevel))
	if level == "warning" {
		// LOG_LEVEL takes either spelling, so what is saved does too.
		level = "warn"
	}
	v.Server.LogLevel = level
	v.Server.DebugFor = strings.ToLower(strings.TrimSpace(v.Server.DebugFor))
	for _, at := range []*string{
		&v.Server.SubscriptionsAt, &v.Server.MilestonesAt, &v.Server.AutopayAt,
		&v.Server.RemindersAt, &v.Server.DomainCheckAt, &v.Server.CardExpiryAt,
	} {
		*at = strings.TrimSpace(*at)
	}
	return v
}

// tidyLines trims each line of an address and drops the empty ones, so that
// what is printed has no gaps a stray Return left.
func tidyLines(s string) string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// tidyText is text of more than one line as it is kept: each line without
// the spaces at its end, and the whole without spaces or blank lines at
// either end. The blank lines between paragraphs are kept, as they are
// printed.
func tidyText(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRightFunc(line, unicode.IsSpace)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// tidyWebsite is a website as it is kept, without the scheme admin draws in
// front of it or a slash at its end, so that https://fjord.example/ and
// fjord.example are the same address.
func tidyWebsite(s string) string {
	s = strings.TrimSpace(s)
	for _, scheme := range []string{"https://", "http://"} {
		if len(s) >= len(scheme) && strings.EqualFold(s[:len(scheme)], scheme) {
			s = s[len(scheme):]
			break
		}
	}
	return strings.TrimRight(s, "/")
}

// tidyOffered is the currencies offered as they are kept: codes as ISO writes
// them, each once, in the order given, with the starting currency first when
// customers choose, as it is always offered.
func tidyOffered(s, currency string, choose bool) string {
	var out []string
	if choose && currency != "" {
		out = append(out, currency)
	}
	for _, code := range splitList(s) {
		if code = utils.NormalizeCurrency(code); code != "" && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return strings.Join(out, ",")
}

// tidyLanguage is a language as it is kept, by the tag BillCycle knows it by:
// pt-BR for "PT-br". What it has no words in is kept as it was typed, for the
// check to refuse.
func tidyLanguage(s string) string {
	s = strings.TrimSpace(s)
	if l := utils.LanguageOf(s); strings.EqualFold(l, s) {
		return l
	}
	return s
}

// tidyLanguages is the languages offered as they are kept: each once, in the
// order BillCycle lists them, with language always among them. What is not
// one is kept at the end, for the check to refuse.
func tidyLanguages(s, language string) string {
	given := []string{language}
	for _, l := range splitList(s) {
		given = append(given, tidyLanguage(l))
	}
	var out []string
	for _, l := range append(slices.Clone(Languages), given...) {
		if l != "" && slices.Contains(given, l) && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, ",")
}

// tidyDays is a list of days as it is kept: each a whole number written
// plainly, 7 rather than 07, and no empty items. What is not a whole number
// is kept as it was typed, for the check to refuse.
func tidyDays(s string) string {
	items := splitList(s)
	for i, item := range items {
		if n, err := strconv.Atoi(item); err == nil {
			items[i] = strconv.Itoa(n)
		}
	}
	return strings.Join(items, ",")
}

// tidyMethods is the methods recorded by hand as they are kept: each once, in
// lower case, in the order Record a payment offers them. What is not one is
// kept at the end, for the check to refuse.
func tidyMethods(s string) string {
	var known, other []string
	items := splitList(strings.ToLower(s))
	for _, m := range models.MethodsByHand {
		if slices.Contains(items, m) {
			known = append(known, m)
		}
	}
	for _, item := range items {
		if !slices.Contains(models.MethodsByHand, item) && !slices.Contains(other, item) {
			other = append(other, item)
		}
	}
	return strings.Join(append(known, other...), ",")
}

// splitList is a list kept as text: its items, separated by commas.
func splitList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// check says what is wrong with one section, in words for admin.
func check(section string, v Values) error {
	switch section {
	case SectionGeneral:
		return checkGeneral(v.General)
	case SectionBranding:
		return checkBranding(v.Branding)
	case SectionInvoicing:
		return checkInvoicing(v.Invoicing)
	case SectionTaxes:
		return checkTaxes(v.Taxes)
	case SectionPayments:
		return checkPayments(v.Payments)
	case SectionStripe:
		return checkStripe(v.Stripe)
	case SectionPayPal:
		return checkPayPal(v.PayPal)
	case SectionAutopay:
		return checkAutopay(v.Autopay)
	case SectionLateFees:
		return checkLateFees(v.LateFees)
	case SectionPortal:
		return checkPortal(v.Portal)
	case SectionMail:
		return checkMail(v.Mail)
	case SectionSignIn:
		return checkSignIn(v.SignIn)
	case SectionServer:
		return checkServer(v.Server)
	}
	return fmt.Errorf("settings: no section %q", section)
}

// The longest each kind of text may be: room for any real one, and a limit
// on what a document has to fit.
const (
	maxLine    = 200
	maxAddress = 500
	maxEmail   = 254
	maxPhone   = 40
	maxTaxID   = 64
	maxSecret  = 1000
	// maxFormat keeps a document's number short enough to print in a column,
	// and maxPDFName a file name within what every system takes.
	maxFormat  = 40
	maxNote    = 1000
	maxPDFName = 100
	// maxCertificates is room for a bundle of an authority's certificates,
	// and maxGroups for a long list of the directory's groups.
	maxCertificates = 64 << 10
	maxGroups       = 10000
	// maxSelector leaves the name a DKIM key is under, the selector's labels
	// before the domain's, room within the 253 bytes DNS allows.
	maxSelector = 100
)

func checkGeneral(g General) error {
	lines := []struct {
		name, value string
		limit       int
	}{
		{"business_name", g.BusinessName, maxLine},
		{"legal_name", g.LegalName, maxLine},
		{"tax_number", g.TaxNumber, maxTaxID},
		{"billing_email", g.BillingEmail, maxEmail},
		{"phone", g.Phone, maxPhone},
		{"website", g.Website, maxLine},
	}
	for _, l := range lines {
		if strings.ContainsAny(l.value, "\r\n") || utf8.RuneCountInString(l.value) > l.limit {
			return invalid(SectionGeneral, l.name, "%s is one line, of at most %d characters.", l.limit)
		}
	}
	if utf8.RuneCountInString(g.Address) > maxAddress {
		return invalid(SectionGeneral, "address", "%s is at most %d characters.", maxAddress)
	}
	if g.BillingEmail != "" && !isAddress(g.BillingEmail) {
		return invalid(SectionGeneral, "billing_email", "%s must be an email address, such as billing@example.com.")
	}
	if g.Website != "" && !isWebsite(g.Website) {
		return invalid(SectionGeneral, "website", "%s must be an address, such as example.com.")
	}
	if !IsZone(g.TimeZone) {
		return invalid(SectionGeneral, "time_zone", "%s must be one by its name, such as America/New_York.")
	}
	// In the order the page shows them, so an edit with two mistakes is
	// always told about the same one first.
	for _, c := range []struct{ name, value string }{
		{"date_format", g.DateFormat}, {"week_start", g.WeekStart}, {"currency", g.Currency}, {"language", g.Language},
	} {
		if err := oneOf(SectionGeneral, c.name, c.value); err != nil {
			return err
		}
	}
	for _, code := range g.Offered() {
		if !utils.IsCurrency(code) {
			return invalid(SectionGeneral, "currencies_offered", "%s include %s, which is not a currency BillCycle bills in.", code)
		}
	}
	if g.CustomersChoose && len(g.Offered()) < 2 {
		return invalid(SectionGeneral, "currencies_offered",
			"%s are fewer than two: offer at least two for customers to choose from, or bill everyone in one.")
	}
	for _, l := range g.Written() {
		if !slices.Contains(Languages, l) {
			return invalid(SectionGeneral, "languages_offered", "%s include %q, which BillCycle does not write in.", l)
		}
	}
	return nil
}

// checkBranding refuses a file that is no file, and an accent that is not a
// colour, or that stands too close to a light page for white on it, or it
// on white, to be read. The dark pages' shade is worked out to pass
// (brand.Partners), so only the light check holds a colour back; the file
// is found to be one uploaded for its setting as the setting is saved.
func checkBranding(b Branding) error {
	for _, f := range []struct {
		name string
		id   int
	}{{"logo", b.Logo}, {"logo_dark", b.LogoDark}, {"icon", b.Icon}} {
		if f.id < 0 {
			return invalid(SectionBranding, f.name, "%s must be a picture uploaded for it, or none.")
		}
	}
	if !brand.Valid(b.Accent) {
		return invalid(SectionBranding, "accent", "%s must be a colour written as # and six hex digits, such as %s.",
			brand.SignalBlue)
	}
	if !brand.Passes(brand.Surface, b.Accent) {
		shade, _ := brand.Passing(b.Accent, brand.Surface, brand.Ink)
		return invalid(SectionBranding, "accent", "%s is too faint on light pages: white on %s is %s. The nearest "+
			"shade that passes is %s, at %s.", b.Accent, brand.RatioText(brand.Ratio(brand.Surface, b.Accent)), shade,
			brand.RatioText(brand.Ratio(brand.Surface, shade)))
	}
	return nil
}

func checkMail(m Mail) error {
	if strings.ContainsAny(m.FromName, "\r\n") || utf8.RuneCountInString(m.FromName) > maxLine {
		return invalid(SectionMail, "from_name", "%s is one line, of at most %d characters.", maxLine)
	}
	for _, a := range []struct{ name, value string }{
		{"from_address", m.FromAddress}, {"reply_to", m.ReplyTo}, {"copy_to", m.CopyTo},
		{"bounce_address", m.BounceAddress},
	} {
		if a.value != "" && (len(a.value) > maxEmail || !isAddress(a.value)) {
			return invalid(SectionMail, a.name, "%s must be an email address, such as billing@example.com.")
		}
	}
	if m.SMTPHost != "" && !isHost(m.SMTPHost) {
		return invalid(SectionMail, "smtp_host", "%s must be a name such as smtp.example.com, or an address, with no port.")
	}
	if m.SMTPPort < 1 || m.SMTPPort > 65535 {
		return invalid(SectionMail, "smtp_port", "%s must be from 1 to 65535.")
	}
	if err := oneOf(SectionMail, "smtp_security", m.SMTPSecurity); err != nil {
		return err
	}
	if strings.ContainsAny(m.SMTPUsername, "\r\n") || utf8.RuneCountInString(m.SMTPUsername) > maxLine {
		return invalid(SectionMail, "smtp_username", "%s is one line, of at most %d characters.", maxLine)
	}
	if utf8.RuneCountInString(m.SMTPPassword) > maxSecret {
		return invalid(SectionMail, "smtp_password", "%s is at most %d characters.", maxSecret)
	}
	// A username and password are for a server, together, and over a
	// connection kept private: with none they would cross the network for
	// anyone on the way to read.
	switch {
	case m.SMTPPassword != "" && m.SMTPHost == "":
		return invalid(SectionMail, "smtp_host", "%s must be set to keep a password, which is typed for one server.")
	case m.SMTPHost == "":
	case m.SMTPSecurity == "none" && (m.SMTPUsername != "" || m.SMTPPassword != ""):
		return invalid(SectionMail, "smtp_security",
			"%s cannot be none with a username or password, which would cross the network in the clear: use STARTTLS or TLS.")
	case m.SMTPUsername != "" && m.SMTPPassword == "":
		return invalid(SectionMail, "smtp_password", "%s goes with the username: type it, or empty the username for a server that needs neither.")
	case m.SMTPPassword != "" && m.SMTPUsername == "":
		return invalid(SectionMail, "smtp_username", "%s goes with the password: type it, or remove the password for a server that needs neither.")
	}
	if m.SMTPTimeout < time.Second || m.SMTPTimeout > 5*time.Minute {
		return invalid(SectionMail, "smtp_timeout", "%s must be from 1 second to 5 minutes.")
	}
	if m.DKIMSelector != "" && (len(m.DKIMSelector) > maxSelector || !isLabels(m.DKIMSelector)) {
		return invalid(SectionMail, "dkim_selector",
			"%s must be the name before ._domainkey in DNS, such as s1 or google, of letters, digits and hyphens.")
	}
	if err := oneOf(SectionMail, "keep_trying", formatDuration(m.KeepTrying)); err != nil {
		return err
	}
	return checkMailbox(m)
}

// inbox is the folder every mailbox has, and email comes to.
const inbox = "INBOX"

// checkMailbox checks the mailbox that notices of bounced email are read
// from: each setting on its own, whether they are read or not, and that it
// can be signed in to when they are.
func checkMailbox(m Mail) error {
	if m.IMAPHost != "" && !isHost(m.IMAPHost) {
		return invalid(SectionMail, "imap_host", "%s must be a name such as imap.example.com, or an address, with no port.")
	}
	if m.IMAPPort < 1 || m.IMAPPort > 65535 {
		return invalid(SectionMail, "imap_port", "%s must be from 1 to 65535.")
	}
	if err := oneOf(SectionMail, "imap_security", m.IMAPSecurity); err != nil {
		return err
	}
	for _, s := range []struct{ name, value string }{{"imap_username", m.IMAPUsername}, {"imap_folder", m.IMAPFolder}} {
		if strings.ContainsAny(s.value, "\r\n") || utf8.RuneCountInString(s.value) > maxLine {
			return invalid(SectionMail, s.name, "%s is one line, of at most %d characters.", maxLine)
		}
	}
	if utf8.RuneCountInString(m.IMAPPassword) > maxSecret {
		return invalid(SectionMail, "imap_password", "%s is at most %d characters.", maxSecret)
	}
	switch {
	case m.IMAPPassword != "" && m.IMAPHost == "":
		return invalid(SectionMail, "imap_host", "%s must be set to keep a password, which is typed for one server.")
	case m.IMAPHost != "" && m.IMAPSecurity == "none" && !isThisServer(m.IMAPHost):
		return invalid(SectionMail, "imap_security",
			"%s can be none only for a mailbox on this server itself, as the password would cross the network in the clear: use TLS or STARTTLS.")
	case !m.Bounces:
	case m.IMAPHost == "":
		return invalid(SectionMail, "imap_host", "%s must be set for bounced email to be read.")
	case m.IMAPUsername == "":
		return invalid(SectionMail, "imap_username", "%s must be set for bounced email to be read.")
	case m.IMAPPassword == "":
		return invalid(SectionMail, "imap_password", "%s must be set for bounced email to be read.")
	}
	return nil
}

// isThisServer reports whether host is the server BillCycle runs on, by a
// name or an address that never leaves it.
func isThisServer(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// maxQuoteDays is the longest a quote is good for: a year, as the longest
// payment terms anybody gives.
const maxQuoteDays = 365

// maxQuoteTerms is the most the terms on quotes say: enough for a few
// paragraphs, which a box that scrolls shows above Approve.
const maxQuoteTerms = 4000

// MaxDeposit is the largest deposit a quote asks for, as a percent of what it
// comes to once: anything more is all of it, which approving invoices in its
// own right.
const MaxDeposit = 99

func checkInvoicing(in Invoicing) error {
	// Each kind of document numbered has a form and digits, held to the same
	// rules: an invoice's, a payment's, a credit note's and a quote's.
	for _, n := range []struct {
		form, digits string
		value        string
		count        int
	}{
		{"invoice_format", "invoice_digits", in.InvoiceFormat, in.InvoiceDigits},
		{"payment_format", "payment_digits", in.PaymentFormat, in.PaymentDigits},
		{"credit_note_format", "credit_note_digits", in.CreditNoteFormat, in.CreditNoteDigits},
		{"quote_format", "quote_digits", in.QuoteFormat, in.QuoteDigits},
	} {
		if err := checkPattern(n.form, n.value, maxFormat, "{year}", "{number}"); err != nil {
			return err
		}
		if in.RestartEachYear && strings.Count(n.value, "{year}") == 0 {
			return invalid(SectionInvoicing, n.form,
				"%s must have {year} in it while each year starts again at 1, or the numbers would repeat.")
		}
		if err := oneOf(SectionInvoicing, n.digits, strconv.Itoa(n.count)); err != nil {
			return err
		}
	}
	if err := oneOf(SectionInvoicing, "payment_terms", strconv.Itoa(in.PaymentTerms)); err != nil {
		return err
	}
	if in.QuoteDays < 1 || in.QuoteDays > maxQuoteDays {
		return invalid(SectionInvoicing, "quote_days", "%s must be a whole number from 1 to %d.", maxQuoteDays)
	}
	if in.QuoteDeposit < 0 || in.QuoteDeposit > MaxDeposit {
		return invalid(SectionInvoicing, "quote_deposit", "%s must be a whole number from 0 to %d.", MaxDeposit)
	}
	if utf8.RuneCountInString(in.InvoiceNote) > maxNote {
		return invalid(SectionInvoicing, "invoice_note", "%s is at most %d characters.", maxNote)
	}
	if utf8.RuneCountInString(in.QuoteTerms) > maxQuoteTerms {
		return invalid(SectionInvoicing, "quote_terms", "%s are at most %d characters.", maxQuoteTerms)
	}
	if err := oneOf(SectionInvoicing, "paper_size", in.PaperSize); err != nil {
		return err
	}
	if err := checkPattern("pdf_name", in.PDFName, maxPDFName, "{customer}", "{number}"); err != nil {
		return err
	}
	if !strings.HasSuffix(strings.ToLower(in.PDFName), ".pdf") {
		return invalid(SectionInvoicing, "pdf_name", "%s must end with .pdf.")
	}
	return nil
}

// unsafeInNames are what a file name cannot hold on one system or another. A
// document's number is part of its PDF's name, so neither may hold them.
const unsafeInNames = `/\:*?"<>|`

// checkPattern checks a pattern of the invoicing section, in which number is
// where something's own number goes, once, and other may go once as well:
// one line, of at most limit characters a file name can hold, with nothing
// else in braces.
func checkPattern(name, value string, limit int, other, number string) error {
	switch {
	case strings.ContainsFunc(value, unicode.IsControl) || utf8.RuneCountInString(value) > limit:
		return invalid(SectionInvoicing, name, "%s is one line, of at most %d characters.", limit)
	case strings.Count(value, number) != 1:
		return invalid(SectionInvoicing, name, "%s must have %s in it, once.", number)
	case strings.Count(value, other) > 1:
		return invalid(SectionInvoicing, name, "%s can have %s in it once at most.", other)
	case strings.ContainsAny(strings.NewReplacer(number, "", other, "").Replace(value), "{}"):
		return invalid(SectionInvoicing, name, "%s can hold %s and %s, and nothing else in braces.", other, number)
	case strings.ContainsAny(value, unsafeInNames):
		return invalid(SectionInvoicing, name, "%s cannot hold any of %s, which a file name cannot.",
			strings.Join(strings.Split(unsafeInNames, ""), " "))
	}
	return nil
}

func checkTaxes(t Taxes) error {
	for _, c := range []struct{ name, value string }{
		{"tax_by", t.By}, {"tax_prices", t.Prices}, {"tax_rounding", t.Rounding}, {"tax_counts", t.Counts},
		{"tax_eu_consumers", t.EUConsumers},
	} {
		if err := oneOf(SectionTaxes, c.name, c.value); err != nil {
			return err
		}
	}
	switch {
	case t.EUNumber == "" && t.EUVAT:
		return invalid(SectionTaxes, "tax_eu_number",
			"%s is needed to charge VAT in the European Union: every invoice that does has to say it.")
	case t.EUNumber != "" && !utils.IsEUVATNumber(t.EUNumber):
		return invalid(SectionTaxes, "tax_eu_number",
			"%s has to be one of the European Union's, with its country's letters in front, such as DE123456789.")
	}
	return nil
}

// maxReminders is how many reminders may go after the due date: the page
// has three boxes for them, and more would ask a customer too often. The
// last may be a year after the due date, which is long past asking.
const (
	maxReminders   = 3
	maxReminderDay = 365
)

// The bounds of a late fee: a percent, to two decimal places, that is a
// charge for paying late rather than a second bill; a smallest fee that is a
// few hundred at most; and days within a year. A dozen fees, a year's at a
// fee a month, is the most one invoice may take before it is a matter for a
// person rather than a rule. An import file's invoice is held to them too:
// the rule it was sent under, and the late fees standing on it.
const (
	MaxLateFeePercent = 25
	MaxLateFeeLeast   = 100_000
	MaxLateFeeDay     = 365
	MaxLateFees       = 12
)

func checkLateFees(l LateFees) error {
	if err := oneOf(SectionLateFees, "remind_before_days", strconv.Itoa(l.RemindBeforeDays)); err != nil {
		return err
	}
	if err := checkRemindAfter(l); err != nil {
		return err
	}
	hundredths := l.FeePercent * 100
	if l.FeePercent < 0 || l.FeePercent > MaxLateFeePercent || math.Abs(hundredths-math.Round(hundredths)) > 1e-6 {
		return invalid(SectionLateFees, "fee_percent", "%s must be from 0 to %d, to two decimal places at most.",
			MaxLateFeePercent)
	}
	if l.FeeLeast < 0 || l.FeeLeast > MaxLateFeeLeast {
		return invalid(SectionLateFees, "fee_least", "%s must be from 0 to %d of the currency's smallest unit.",
			MaxLateFeeLeast)
	}
	// A fee of nothing would be promised on every invoice's terms, and add
	// nothing.
	if l.AddFees && l.FeePercent == 0 && l.FeeLeast == 0 {
		return invalid(SectionLateFees, "fee_percent", "%s or the smallest late fee must be more than nothing, "+
			"or late fees turned off.")
	}
	for _, c := range []struct {
		name       string
		value, max int
	}{
		{"fee_after", l.FeeAfter, MaxLateFeeDay}, {"fee_every", l.FeeEvery, MaxLateFeeDay}, {"fee_most", l.FeeMost, MaxLateFees},
	} {
		if c.value < 1 || c.value > c.max {
			return invalid(SectionLateFees, c.name, "%s must be a whole number from 1 to %d.", c.max)
		}
	}
	return nil
}

// checkRemindAfter refuses days after the due date that are not up to
// maxReminders whole days, rising, within maxReminderDay.
func checkRemindAfter(l LateFees) error {
	items := splitList(l.RemindAfter)
	if len(items) > maxReminders {
		return invalid(SectionLateFees, "remind_after", "%s are %d at most.", maxReminders)
	}
	last := 0
	for _, item := range items {
		n, err := strconv.Atoi(item)
		if err != nil || n < 1 || n > maxReminderDay {
			return invalid(SectionLateFees, "remind_after", "%s are whole numbers of days, from 1 to %d.", maxReminderDay)
		}
		if n <= last {
			return invalid(SectionLateFees, "remind_after", "%s must rise, each later than the one before.")
		}
		last = n
	}
	return nil
}

// The most tries again autopay may make, and the latest after the first try:
// the page has room for six, and card networks frown on a card tried more
// often, or for longer than two months, after it was declined. The agreement
// may be as long as terms a business writes for itself.
const (
	maxRetries   = 6
	maxRetryDay  = 60
	maxAgreement = 2000
)

func checkAutopay(a Autopay) error {
	if utf8.RuneCountInString(a.Agreement) > maxAgreement {
		return invalid(SectionAutopay, "agreement", "%s is at most %d characters.", maxAgreement)
	}
	for _, c := range []struct{ name, value string }{
		{"charge_on", a.ChargeOn}, {"email_before_days", strconv.Itoa(a.EmailBeforeDays)},
	} {
		if err := oneOf(SectionAutopay, c.name, c.value); err != nil {
			return err
		}
	}
	items := splitList(a.RetryDays)
	if len(items) > maxRetries {
		return invalid(SectionAutopay, "retry_days", "%s are %d at most.", maxRetries)
	}
	last := 0
	for _, item := range items {
		n, err := strconv.Atoi(item)
		if err != nil || n < 1 || n > maxRetryDay {
			return invalid(SectionAutopay, "retry_days", "%s are whole numbers of days, from 1 to %d.", maxRetryDay)
		}
		if n <= last {
			return invalid(SectionAutopay, "retry_days", "%s must rise, each later than the one before.")
		}
		last = n
	}
	if err := oneOf(SectionAutopay, "after_last", a.AfterLast); err != nil {
		return err
	}
	return oneOf(SectionAutopay, "expiry_reminder", strconv.Itoa(a.ExpiryReminder))
}

// The most a processing fee may be, and the least part payment: a fee is a
// few percent and a few cents, and far more is a mistake, as is a part
// payment no smaller than an invoice.
const (
	maxFeePercent = 10
	maxFeeFixed   = 10_000
	maxPartLeast  = 10_000_000
)

func checkPayments(p Payments) error {
	if err := checkFee("card_fee", p.CardFee, p.CardFeePercent, p.CardFeeFixed, p.CardFeeWording); err != nil {
		return err
	}
	if err := checkFee("paypal_fee", p.PayPalFee, p.PayPalFeePercent, p.PayPalFeeFixed, p.PayPalFeeWording); err != nil {
		return err
	}
	if p.PartPaymentLeast < 0 || p.PartPaymentLeast > maxPartLeast {
		return invalid(SectionPayments, "part_payment_least", "%s must be from 0 to %d of the currency's smallest unit.",
			maxPartLeast)
	}
	methods := splitList(p.HandMethods)
	for _, m := range methods {
		if !slices.Contains(models.MethodsByHand, m) {
			return invalid(SectionPayments, "hand_methods", "%s must be some of: %s.", strings.Join(models.MethodsByHand, ", "))
		}
	}
	// A payment that came some other way is still recorded as something.
	if len(methods) == 0 {
		return invalid(SectionPayments, "hand_methods", "%s must keep one at least, for a payment that came some other way.")
	}
	return nil
}

// checkFee checks a processing fee, the card's or PayPal's, whose settings
// are named after name: whether there is one, its percent and fixed part,
// and the words the customer reads beside it.
func checkFee(name string, on bool, percent float64, fixed int, wording string) error {
	hundredths := percent * 100
	if percent < 0 || percent > maxFeePercent || math.Abs(hundredths-math.Round(hundredths)) > 1e-6 {
		return invalid(SectionPayments, name+"_percent", "%s must be from 0 to %d, to two decimal places at most.",
			maxFeePercent)
	}
	if fixed < 0 || fixed > maxFeeFixed {
		return invalid(SectionPayments, name+"_fixed", "%s must be from 0 to %d of the currency's smallest unit.",
			maxFeeFixed)
	}
	// A fee of nothing would be said to every customer paying that way, and
	// add nothing.
	if on && percent == 0 && fixed == 0 {
		return invalid(SectionPayments, name+"_percent", "%s or the fixed amount must be more than nothing, "+
			"or the fee turned off.")
	}
	if utf8.RuneCountInString(wording) > maxNote {
		return invalid(SectionPayments, name+"_wording", "%s is at most %d characters.", maxNote)
	}
	return nil
}

// Stripe's keys, signing secrets and accounts as its dashboard shows them.
var (
	publishableKeyPattern = regexp.MustCompile(`^pk_(test|live)_[0-9A-Za-z]+$`)
	secretKeyPattern      = regexp.MustCompile(`^(sk|rk)_(test|live)_[0-9A-Za-z]+$`)
	signingSecretPattern  = regexp.MustCompile(`^whsec_[0-9A-Za-z+/=]+$`)
	accountPattern        = regexp.MustCompile(`^acct_[0-9A-Za-z]+$`)
)

func checkStripe(s Stripe) error {
	if s.PublishableKey != "" && (len(s.PublishableKey) > maxLine || !publishableKeyPattern.MatchString(s.PublishableKey)) {
		return invalid(SectionStripe, "stripe_publishable_key", "%s starts pk_live_ or pk_test_, as Stripe's dashboard shows it.")
	}
	if s.SecretKey != "" && (len(s.SecretKey) > maxSecret || !secretKeyPattern.MatchString(s.SecretKey)) {
		return invalid(SectionStripe, "stripe_secret_key",
			"%s starts sk_ or rk_, then live_ or test_, as Stripe's dashboard shows it.")
	}
	if s.WebhookSecret != "" && (len(s.WebhookSecret) > maxSecret || !signingSecretPattern.MatchString(s.WebhookSecret)) {
		return invalid(SectionStripe, "stripe_webhook_secret", "%s starts whsec_, as Stripe shows it for the endpoint.")
	}
	if s.Account != "" && (len(s.Account) > maxLine || !accountPattern.MatchString(s.Account)) {
		return invalid(SectionStripe, "stripe_account", "%s starts acct_, as Stripe names it.")
	}
	if strings.ContainsAny(s.AccountName, "\r\n") || utf8.RuneCountInString(s.AccountName) > maxLine {
		return invalid(SectionStripe, "stripe_account_name", "%s is one line, of at most %d characters.", maxLine)
	}
	// The keys go together, and the signing secret with them: Stripe takes
	// payments only with both keys, and a signing secret is of no use without
	// them. The keys may be saved before the signing secret, which Stripe
	// shows once its webhook endpoint is added, and are in force once it is
	// (Connected).
	switch {
	case s.SecretKey == "" && s.PublishableKey != "":
		return invalid(SectionStripe, "stripe_secret_key", "%s goes with the publishable key.")
	case s.SecretKey == "" && s.WebhookSecret != "":
		return invalid(SectionStripe, "stripe_secret_key", "%s goes with the signing secret, and the publishable key.")
	case s.SecretKey == "":
	case s.PublishableKey == "":
		return invalid(SectionStripe, "stripe_publishable_key",
			"%s goes with the secret key: customers' browsers need it to take a card.")
	case strings.HasPrefix(s.PublishableKey, "pk_live_") != strings.Contains(s.SecretKey, "_live_"):
		return invalid(SectionStripe, "stripe_secret_key",
			"%s must be for the same mode as the publishable key: both live, or both test.")
	}
	return nil
}

// PayPal's keys and IDs as its developer dashboard and its API write them:
// letters, digits, hyphens and underscores. A REST app's client ID and secret
// are some eighty of them.
var (
	paypalKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	paypalIDPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
)

func checkPayPal(p PayPal) error {
	if p.ClientID != "" && (len(p.ClientID) > maxLine || !paypalKeyPattern.MatchString(p.ClientID)) {
		return invalid(SectionPayPal, "paypal_client_id", "%s is letters and digits, as PayPal's developer dashboard "+
			"shows it for the app.")
	}
	if p.Secret != "" && (len(p.Secret) > maxSecret || !paypalKeyPattern.MatchString(p.Secret)) {
		return invalid(SectionPayPal, "paypal_secret", "%s is letters and digits, as PayPal's developer dashboard "+
			"shows it for the app.")
	}
	if p.WebhookID != "" && (len(p.WebhookID) > maxLine || !paypalIDPattern.MatchString(p.WebhookID)) {
		return invalid(SectionPayPal, "paypal_webhook_id", "%s is letters and digits, as PayPal names it.")
	}
	if strings.ContainsAny(p.AccountName, "\r\n") || utf8.RuneCountInString(p.AccountName) > maxLine {
		return invalid(SectionPayPal, "paypal_account_name", "%s is one line, of at most %d characters.", maxLine)
	}
	if p.AccountEmail != "" && (len(p.AccountEmail) > maxEmail || !isAddress(p.AccountEmail)) {
		return invalid(SectionPayPal, "paypal_account_email", "%s must be an email address.")
	}
	// The keys go together: PayPal takes neither alone. What PayPal said of
	// them goes with them, as it is of nothing once they are removed.
	switch {
	case p.ClientID == "" && p.Secret != "":
		return invalid(SectionPayPal, "paypal_client_id", "%s goes with the secret.")
	case p.ClientID != "" && p.Secret == "":
		return invalid(SectionPayPal, "paypal_secret", "%s goes with the client ID.")
	case p.ClientID == "" && (p.WebhookID != "" || p.Live || p.Vault || p.AccountName != "" || p.AccountEmail != ""):
		return invalid(SectionPayPal, "paypal_client_id", "%s goes with what PayPal said of it.")
	}
	return nil
}

// checkPortal refuses an address to tell staff at that is not one, a length
// that is not offered, a notice longer than a line, and days to show it that
// are not days or end before they start.
func checkPortal(p Portal) error {
	if p.TellStaffAt != "" && (len(p.TellStaffAt) > maxEmail || !isAddress(p.TellStaffAt)) {
		return invalid(SectionPortal, "tell_staff_at", "%s must be an email address, such as billing@example.com.")
	}
	for _, c := range []struct {
		name  string
		value time.Duration
	}{{"link_for", p.LinkFor}, {"stay_for", p.StayFor}, {"links_for", p.LinksFor}} {
		if err := oneOf(SectionPortal, c.name, formatDuration(c.value)); err != nil {
			return err
		}
	}
	if utf8.RuneCountInString(p.Notice) > maxNotice {
		return invalid(SectionPortal, "notice", "%s is at most %d characters.", maxNotice)
	}
	for _, d := range []struct{ name, value string }{{"notice_from", p.NoticeFrom}, {"notice_until", p.NoticeUntil}} {
		if d.value == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d.value); err != nil {
			return invalid(SectionPortal, d.name, "%s must be a day, such as 2026-12-20.")
		}
	}
	if p.NoticeFrom != "" && p.NoticeUntil != "" && p.NoticeUntil < p.NoticeFrom {
		return invalid(SectionPortal, "notice_until", "%s cannot be before the first day it is shown.")
	}
	return nil
}

// checkSignIn refuses a number outside its bounds, a length that is not
// offered, and a directory turned on that services/directory would refuse,
// naming the setting (and the line of a list) at fault. The least length is
// never under password.MinLength: the list of common passwords holds none
// shorter, so it could not refuse them. A directory turned off may be part
// typed: it is checked whole once it is turned on.
func checkSignIn(s SignIn) error {
	// The directory's settings are held to their lengths on or off, as they
	// are kept either way; what they say is checked once it is on.
	for _, l := range []struct {
		name, value string
		limit       int
	}{
		{"directory_servers", s.DirectoryServers, maxNote},
		{"directory_ca", s.DirectoryCA, maxCertificates},
		{"bind_dn", s.BindDN, maxNote},
		{"bind_password", s.BindPassword, maxSecret},
		{"base_dn", s.BaseDN, maxNote},
		{"user_filter", s.UserFilter, maxNote},
		{"directory_groups", s.DirectoryGroups, maxGroups},
	} {
		if utf8.RuneCountInString(l.value) > l.limit {
			return invalid(SectionSignIn, l.name, "%s is at most %d characters.", l.limit)
		}
	}
	if s.Directory {
		if _, err := directory.New(s.DirectorySettings(), slog.New(slog.DiscardHandler)); err != nil {
			return err
		}
	}
	for _, c := range []struct {
		name               string
		value, least, most int
	}{
		{"password_length", s.PasswordLength, password.MinLength, MaxPasswordLength},
		{"lock_tries", s.LockTries, MinLockTries, MaxLockTries},
		{"lock_minutes", s.LockMinutes, 1, MaxLockMinutes},
	} {
		if c.value < c.least || c.value > c.most {
			return invalid(SectionSignIn, c.name, "%s must be a whole number from %d to %d.", c.least, c.most)
		}
	}
	for _, c := range []struct {
		name  string
		value time.Duration
	}{{"reset_link_lasts", s.ResetLinkLasts}, {"idle_after", s.IdleAfter}, {"session_lasts", s.SessionLasts}} {
		if err := oneOf(SectionSignIn, c.name, formatDuration(c.value)); err != nil {
			return err
		}
	}
	return nil
}

func checkServer(s Server) error {
	if err := oneOf(SectionServer, "log_level", s.LogLevel); err != nil {
		return err
	}
	if err := oneOf(SectionServer, "debug_for", s.DebugFor); err != nil {
		return err
	}
	for _, at := range []struct{ name, value string }{
		{"subscriptions_at", s.SubscriptionsAt},
		{"milestones_at", s.MilestonesAt},
		{"autopay_at", s.AutopayAt},
		{"reminders_at", s.RemindersAt},
		{"domain_check_at", s.DomainCheckAt},
		{"card_expiry_at", s.CardExpiryAt},
	} {
		if !slices.Contains(RunTimes, at.value) {
			return invalid(SectionServer, at.name, "%s must be on the hour or half past it, such as 06:00 or 18:30.")
		}
	}
	return nil
}

// oneOf refuses a value that is not one of its setting's choices.
func oneOf(section, name, value string) error {
	allowed := choices[section+"."+name]
	if slices.Contains(allowed, value) {
		return nil
	}
	return invalid(section, name, "%s must be one of: %s.", strings.Join(allowed, ", "))
}

// invalid is a setting that does not pass, named in the details for admin to
// say so beside it. format starts with %s, which is what the setting is
// called (words), and args are what follows.
func invalid(section, setting, format string, args ...any) *apierr.Error {
	return apierr.Validation(format, append([]any{words(section + "." + setting)}, args...)...).
		WithDetails(map[string]any{"setting": setting})
}

// labels are the settings as a sentence starts with them, by whole name.
var labels = map[string]apierr.Phrase{ //nolint:gosec // the settings' names in words, not credentials
	"general.business_name":             "The business name",
	"general.legal_name":                "The legal name",
	"general.address":                   "The address",
	"general.tax_number":                "The tax number",
	"general.billing_email":             "The billing email",
	"general.phone":                     "The phone number",
	"general.website":                   "The website",
	"general.time_zone":                 "The time zone",
	"general.date_format":               "The date format",
	"general.week_start":                "The first day of the week",
	"general.customers_choose_currency": "Whether customers choose their currency",
	"general.currency":                  "The currency",
	"general.currencies_offered":        "The currencies offered",
	"general.language":                  "The language",
	"general.languages_offered":         "The languages offered",
	"branding.logo":                     "The logo",
	"branding.logo_dark":                "The logo for dark grounds",
	"branding.icon":                     "The icon",
	"branding.accent":                   "The accent colour",
	"invoicing.invoice_format":          "The invoice number",
	"invoicing.invoice_digits":          "The invoice number's digits",
	"invoicing.payment_format":          "The payment number",
	"invoicing.payment_digits":          "The payment number's digits",
	"invoicing.credit_note_format":      "The credit note number",
	"invoicing.credit_note_digits":      "The credit note number's digits",
	"invoicing.quote_format":            "The quote number",
	"invoicing.quote_digits":            "The quote number's digits",
	"invoicing.quote_days":              "The days a quote is good for",
	"invoicing.quote_deposit":           "The deposit on a new quote",
	"invoicing.quote_terms":             "The terms on quotes",
	"invoicing.restart_each_year":       "Whether numbers start again each year",
	"invoicing.payment_terms":           "The payment terms",
	"invoicing.invoice_note":            "The note on invoices",
	"invoicing.paper_size":              "The paper",
	"invoicing.attach_pdf":              "Whether the PDF is attached to emails",
	"invoicing.pdf_name":                "The file name",
	"invoicing.stamps":                  "Whether documents are stamped",
	"taxes.tax_by":                      "The way tax is charged",
	"taxes.tax_prices":                  "The way prices are given",
	"taxes.tax_rounding":                "The rounding",
	"taxes.tax_show_rates":              "Whether documents show each rate",
	"taxes.tax_invoice_heading":         "The heading of invoices that charge tax",
	"taxes.tax_counts":                  "The day tax counts",
	"taxes.tax_ask_certificate":         "Whether exempt customers need a certificate number",
	"taxes.tax_late_fees":               "Whether late fees are taxed",
	"taxes.tax_eu_vat":                  "Whether EU customers are charged VAT",
	"taxes.tax_eu_number":               "The VAT number",
	"taxes.tax_eu_consumers":            "The VAT rate EU customers pay",
	"taxes.tax_eu_reverse_charge":       "The reverse charge for a VAT number",
	"payments.offer_cards":              "Whether cards are offered",
	"payments.offer_bank_accounts":      "Whether bank accounts are offered",
	"payments.card_fee":                 "Whether card payments have a fee",
	"payments.card_fee_percent":         "The card fee's percent",
	"payments.card_fee_fixed":           "The card fee's fixed amount",
	"payments.card_fee_wording":         "What the customer reads about the card fee",
	"payments.offer_paypal":             "Whether PayPal is offered",
	"payments.paypal_saving":            "Whether customers may save a PayPal account",
	"payments.paypal_fee":               "Whether PayPal payments have a fee",
	"payments.paypal_fee_percent":       "The PayPal fee's percent",
	"payments.paypal_fee_fixed":         "The PayPal fee's fixed amount",
	"payments.paypal_fee_wording":       "What the customer reads about the PayPal fee",
	"payments.part_payments":            "Whether part payments are allowed",
	"payments.part_payment_least":       "The least part payment",
	"payments.hand_methods":             "The methods recorded by hand",
	"stripe.stripe_publishable_key":     "Stripe's publishable key",
	"stripe.stripe_secret_key":          "Stripe's secret key",
	"stripe.stripe_webhook_secret":      "Stripe's signing secret",
	"stripe.stripe_account":             "The Stripe account",
	"stripe.stripe_account_name":        "The Stripe account's name",
	"paypal.paypal_client_id":           "PayPal's client ID",
	"paypal.paypal_secret":              "PayPal's secret",
	"paypal.paypal_live":                "Whether PayPal's keys are live",
	"paypal.paypal_webhook_id":          "The ID PayPal gave the webhook",
	"paypal.paypal_account_name":        "The PayPal account's name",
	"paypal.paypal_account_email":       "The PayPal account's email",
	"paypal.paypal_vault":               "Whether PayPal lets the business save accounts",
	"autopay.support_code":              "Whether staff turn autopay on with a support code",
	"autopay.agreement":                 "What the customer agrees to",
	"autopay.bank_accounts":             "Whether bank accounts are charged",
	"autopay.charge_on":                 "When to charge",
	"autopay.email_before":              "Whether the customer is emailed before a charge",
	"autopay.email_before_days":         "How long before a charge the email goes",
	"autopay.retry_days":                "The days to try again",
	"autopay.email_failed":              "Whether the customer is emailed after a failed try",
	"autopay.after_last":                "What happens after the last try",
	"autopay.pause_subscription":        "Whether the subscription is paused after the last try",
	"autopay.tell_staff":                "Whether staff are emailed after the last try",
	"autopay.expiry_reminder":           "When a card's customer is reminded",
	"late_fees.remind_before":           "Whether a reminder goes before the due date",
	"late_fees.remind_before_days":      "The days before the due date",
	"late_fees.remind_after":            "The days after the due date",
	"late_fees.skip_autopay":            "Whether invoices on autopay are left out of reminders",
	"late_fees.skip_clearing":           "Whether invoices with a bank payment clearing are left out of reminders",
	"late_fees.add_fees":                "Whether late fees are added",
	"late_fees.fee_percent":             "The late fee's percent",
	"late_fees.fee_least":               "The smallest late fee",
	"late_fees.fee_after":               "The days after the due date before a late fee",
	"late_fees.fee_every":               "The days between late fees",
	"late_fees.fee_most":                "The most late fees on one invoice",
	"late_fees.tell_customer":           "Whether the customer is emailed a late fee",
	"portal.pay":                        "Whether customers pay invoices in the portal",
	"portal.approve":                    "Whether customers approve and decline quotes in the portal",
	"portal.save_methods":               "Whether customers save payment methods",
	"portal.autopay":                    "Whether customers turn autopay on and off",
	"portal.company_details":            "Whether customers change their company details",
	"portal.people":                     "Whether customers add and remove people",
	"portal.cancel":                     "Whether customers cancel their subscriptions",
	"portal.tell_staff_at":              "The address staff are told at",
	"portal.invite":                     "Whether new customers are invited",
	"portal.link_for":                   "How long sign-in links last",
	"portal.passwords":                  "Whether customers may set a password",
	"portal.stay_for":                   "How long a device stays signed in",
	"portal.links_for":                  "How long links in emails last",
	"portal.approve_from_link":          "Whether quotes are approved from the link",
	"portal.pay_from_link":              "Whether invoices are paid from the link",
	"portal.notice":                     "The notice",
	"portal.notice_from":                "The first day the notice is shown",
	"portal.notice_until":               "The last day the notice is shown",
	"mail.from_name":                    "The from name",
	"mail.from_address":                 "The from address",
	"mail.reply_to":                     "The reply-to address",
	"mail.copy_to":                      "The address copies go to",
	"mail.smtp_host":                    "The mail server",
	"mail.smtp_port":                    "The port",
	"mail.smtp_security":                "The security",
	"mail.smtp_username":                "The username",
	"mail.smtp_password":                "The password",
	"mail.smtp_timeout":                 "The wait for the mail server",
	"mail.keep_trying":                  "How long to keep trying",
	"mail.dkim_selector":                "The DKIM selector",
	"mail.bounce_address":               "The address bounced email comes back to",
	"mail.bounces":                      "Reading bounced email",
	"mail.imap_host":                    "The mailbox's server",
	"mail.imap_port":                    "The mailbox's port",
	"mail.imap_security":                "The mailbox's security",
	"mail.imap_username":                "The mailbox's username",
	"mail.imap_password":                "The mailbox's password",
	"mail.imap_folder":                  "The mailbox's folder",
	"signin.directory":                  "Whether staff sign in with the directory",
	"signin.directory_servers":          "The directory's servers",
	"signin.directory_ca":               "The directory's certificate",
	"signin.bind_dn":                    "The bind DN",
	"signin.bind_password":              "The bind password",
	"signin.base_dn":                    "The base DN",
	"signin.user_filter":                "The user filter",
	"signin.directory_groups":           "The directory's groups",
	"signin.password_length":            "The least length",
	"signin.refuse_common":              "Whether common passwords are refused",
	"signin.lock_tries":                 "The wrong tries before a lock",
	"signin.lock_minutes":               "The minutes locked",
	"signin.reset_link_lasts":           "How long reset links last",
	"signin.two_step":                   "Whether staff type a code after the password",
	"signin.idle_after":                 "How long a session may go unused",
	"signin.session_lasts":              "The longest a session lasts",
	"server.log_level":                  "The log level",
	"server.debug_for":                  "How long debug logging lasts",
	"server.subscriptions_at":           "The time subscriptions run",
	"server.milestones_at":              "The time milestones are drafted",
	"server.autopay_at":                 "The time autopay charges",
	"server.reminders_at":               "The time reminders go out",
	"server.domain_check_at":            "The time of the domain check",
	"server.card_expiry_at":             "The time card expiry reminders go out",
}

// words is what a setting is called at the start of a sentence: its label,
// or its name for one without.
func words(whole string) apierr.Phrase {
	if l, ok := labels[whole]; ok {
		return l
	}
	return apierr.Phrase(whole[strings.IndexByte(whole, '.')+1:])
}

// isAddress reports whether s is an email address alone, with no name in
// front of it: what is kept is the address mail goes to.
func isAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s
}

// isWebsite reports whether s, after https://, is an address with a host that
// has a dot in it and nothing that is not part of an address.
func isWebsite(s string) bool {
	u, err := url.Parse("https://" + s)
	return err == nil && u.User == nil && strings.Contains(u.Hostname(), ".") &&
		!strings.ContainsAny(s, " \t") && u.RawQuery == "" && u.Fragment == ""
}

// isHost reports whether s is a host alone: an IP address, or a name of
// letters, digits and hyphens between dots. An underscore is let in as well,
// which DNS refuses but container networks name services with.
func isHost(s string) bool {
	if net.ParseIP(s) != nil {
		return true
	}
	return len(s) <= 253 && isLabels(s)
}

// isLabels reports whether s is labels of DNS's between dots: lower-case
// letters, digits, hyphens and underscores, none empty, longer than 63, or
// starting or ending with a hyphen.
func isLabels(s string) bool {
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
				return false
			}
		}
	}
	return true
}

// IsZone reports whether name is a time zone by its IANA name, as the
// business's must be and as the one somebody on staff chooses for themselves
// must. Go loads an empty name and "Local" as zones of their own, which are
// the server's and nobody's choice.
func IsZone(name string) bool {
	if name == "" || name == "Local" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}
