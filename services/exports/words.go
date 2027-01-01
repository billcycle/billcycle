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

package exports

import (
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// english are the words the CSV files are written in, by the keys the
// interface keeps the same words under (frontend/src/content/locales/en),
// so that a file the server makes says what the list's own Export says of
// the same records; a test holds each to the interface's words. Those under
// "exports." are the CSV files' own, for the columns no list exports. An
// export is written in the language of whoever asks for it (wording), and in
// these words where that language has none.
var english = map[string]string{ //nolint:gosec // words, a credit note's among them, not credentials
	"customers.csv.name":             "Customer",
	"customers.csv.contact":          "Contact",
	"customers.csv.email":            "Email",
	"customers.csv.phone":            "Phone",
	"customers.csv.address1":         "Address",
	"customers.csv.address2":         "Address line 2",
	"customers.csv.city":             "City",
	"customers.csv.region":           "State or region",
	"customers.csv.postcode":         "Postcode",
	"customers.csv.country":          "Country",
	"customers.csv.currency":         "Currency",
	"customers.csv.terms":            "Terms (days)",
	"customers.csv.since":            "Customer since",
	"customers.csv.subscription":     "Subscription",
	"customers.csv.autopay":          "Autopay",
	"customers.csv.portal":           "Portal",
	"customers.csv.balance":          "Balance",
	"customers.csv.overdue":          "Overdue",
	"customers.csv.credit":           "Credit",
	"customers.csv.subscriptionLine": "{amount} {per} · {state}",
	"customers.csv.visited":          "Visited {day}",
	"customers.csv.invited":          "Invited {day}",
	"customers.subCancelled":         "Cancelled, ends {day}",
	"customers.subStarts":            "Starts {day}",
	"customers.subPausedUntil":       "Paused until {day}",
	"customers.subPaused":            "Paused",
	"customers.subEnded":             "Ended {day}",
	"customers.subEndedNoDay":        "Ended",
	"customers.subMore":              "{what} · {n} more",
	"customers.autopayNone":          "Off",
	"customers.autopayPaused":        "Paused",
	"customers.portal.never":         "Never signed in",

	"subscriptions.per.days":            "every {n} days | a day | every {n} days",
	"subscriptions.per.weeks":           "every {n} weeks | a week | every {n} weeks",
	"subscriptions.per.months":          "every {n} months | a month | every {n} months",
	"subscriptions.per.quarter":         "a quarter",
	"subscriptions.per.years":           "every {n} years | a year | every {n} years",
	"subscriptions.statuses.active":     "Active",
	"subscriptions.statuses.scheduled":  "Scheduled",
	"subscriptions.statuses.paused":     "Paused",
	"subscriptions.statuses.cancelled":  "Cancelled",
	"subscriptions.statuses.ended":      "Ended",
	"subscriptions.customer":            "Customer",
	"subscriptions.amount":              "Amount",
	"subscriptions.nextRunColumn":       "Next run",
	"subscriptions.autopay":             "Autopay",
	"subscriptions.status":              "Status",
	"subscriptions.autopayings.charged": "Charged by autopay",
	"subscriptions.autopayings.emailed": "Emailed to pay",
	"exports.csv.subscriptions.name":    "Subscription",
	"exports.csv.subscriptions.every":   "How often",
	"exports.csv.subscriptions.starts":  "Starts",
	"exports.csv.subscriptions.ends":    "Ends",

	"invoices.csv.number":           "Invoice",
	"invoices.csv.title":            "Title",
	"invoices.csv.customer":         "Customer",
	"invoices.csv.issued":           "Issued",
	"invoices.csv.due":              "Due",
	"invoices.csv.currency":         "Currency",
	"invoices.csv.total":            "Total",
	"invoices.csv.balance":          "Balance",
	"invoices.csv.status":           "Status",
	"invoices.statuses.draft":       "Draft",
	"invoices.statuses.due":         "Due",
	"invoices.statuses.overdue":     "Overdue",
	"invoices.statuses.paid":        "Paid",
	"invoices.statuses.void":        "Void",
	"invoices.statuses.scheduled":   "Scheduled",
	"invoices.statuses.partial":     "Part paid",
	"exports.csv.invoices.subtotal": "Subtotal",
	"exports.csv.invoices.tax":      "Tax",
	"exports.csv.lateFees.added":    "Added",
	"exports.csv.lateFees.fee":      "Late fee",
	"exports.csv.lateFees.charged":  "Charged",
	"exports.csv.lateFees.removed":  "Removed {day}",

	"payments.csv.payment":                      "Payment",
	"payments.csv.receipt":                      "Receipt",
	"payments.csv.customer":                     "Customer",
	"payments.csv.date":                         "Date",
	"payments.csv.came":                         "How it came",
	"payments.csv.method":                       "Method",
	"payments.csv.currency":                     "Currency",
	"payments.csv.amount":                       "Amount",
	"payments.csv.fee":                          "Fee",
	"payments.csv.status":                       "Status",
	"payments.csv.clears":                       "Clears about",
	"payments.csv.failure":                      "Why it failed",
	"payments.csv.why":                          "Why",
	"payments.csv.refundOf":                     "Refund of",
	"payments.csv.to":                           "To",
	"payments.csv.by":                           "By",
	"exports.csv.payments.providerFee":          "Provider's fee",
	"exports.csv.payments.providerFeeCurrency":  "Provider's fee currency",
	"exports.csv.payments.disputeFee":           "Dispute fee",
	"exports.csv.payments.disputeFeeCurrency":   "Dispute fee currency",
	"payments.recordedBy":                       "Recorded by {who}",
	"payments.paidOnline":                       "Paid online",
	"payments.chargedBy":                        "Charged by {who}",
	"payments.byAutopay":                        "Autopay",
	"payments.refundList.byHand":                "By hand",
	"payments.statuses.pending":                 "Pending",
	"payments.statuses.succeeded":               "Succeeded",
	"payments.statuses.failed":                  "Failed",
	"payments.statuses.refunded":                "Refunded",
	"payments.statuses.part_refunded":           "Part refunded",
	"payments.statuses.disputed":                "Disputed",
	"payments.methods.check":                    "Check",
	"payments.methods.transfer":                 "Bank transfer",
	"payments.methods.cash":                     "Cash",
	"payments.methods.other":                    "Other",
	"payments.methods.card":                     "Card",
	"payments.methods.paypal":                   "PayPal",
	"payments.methods.bank_account":             "Bank account",
	"payments.checkNumbered":                    "Check {reference}",
	"payments.cards.visa":                       "Visa",
	"payments.cards.mastercard":                 "Mastercard",
	"payments.cards.amex":                       "American Express",
	"payments.cards.discover":                   "Discover",
	"payments.cards.diners":                     "Diners Club",
	"payments.cards.jcb":                        "JCB",
	"payments.cards.unionpay":                   "UnionPay",
	"payments.cardEnding":                       "{name} ••{last4}",
	"payments.bankEnding":                       "{name} ••{last4}",
	"payments.refund.reasons.billed_by_mistake": "Billed by mistake",
	"payments.refund.reasons.not_delivered":     "Service not delivered",
	"payments.refund.reasons.customer_asked":    "Customer asked",
	"payments.refund.reasons.other":             "Other",
	"payments.refund.reasons.at_provider":       "Given back at the payment provider",
	"payments.refund.reasons.dispute_lost":      "Dispute lost",
	"exports.csv.refunds.reversed":              "Lost dispute reversed: the money came back",
	"payments.refund.reasons.credit_note":       "A credit note's credit given back",

	"quotes.quote":             "Quote",
	"quotes.customer":          "Customer",
	"quotes.quoteDate":         "Quote date",
	"quotes.sent":              "Sent",
	"quotes.validUntil":        "Valid until",
	"quotes.once":              "One-time",
	"quotes.monthly":           "Monthly",
	"quotes.status":            "Status",
	"quotes.statuses.draft":    "Draft",
	"quotes.statuses.pending":  "Pending",
	"quotes.statuses.approved": "Approved",
	"quotes.statuses.declined": "Declined",
	"quotes.statuses.expired":  "Expired",
	"exports.csv.title":        "Title",
	"exports.csv.currency":     "Currency",

	"creditNotes.number":               "Credit note",
	"creditNotes.customer":             "Customer",
	"creditNotes.issuedOn":             "Issued",
	"creditNotes.status":               "Status",
	"creditNotes.statuses.open":        "Open",
	"creditNotes.statuses.applied":     "Applied",
	"creditNotes.statuses.refunded":    "Refunded",
	"creditNotes.statuses.void":        "Void",
	"exports.csv.creditNotes.invoice":  "Invoice",
	"exports.csv.creditNotes.subtotal": "Subtotal",
	"exports.csv.creditNotes.tax":      "Tax",
	"exports.csv.creditNotes.total":    "Total",
	"exports.csv.creditNotes.unused":   "Unused",
	"exports.csv.creditNotes.reason":   "Reason",

	"products.product":         "Product",
	"products.sku":             "SKU",
	"products.kind":            "Kind",
	"products.kinds.product":   "Product",
	"products.kinds.service":   "Service",
	"products.kinds.time":      "Time",
	"products.kinds.recurring": "Recurring",
	"products.unit":            "Unit",
	"products.taxable":         "Taxable",
	"products.price":           "Price",
	"products.description":     "Description",
	"exports.csv.archived":     "Archived",
	// The import file's own: the deposit an invoice takes off, which it
	// writes as a line.
	"exports.file.deposit":   "Deposit",
	"exports.file.depositOn": "Deposit, {number}",
	"exports.csv.yes":        "Yes",
	"exports.csv.no":         "No",

	"projects.project":                  "Project",
	"projects.customer":                 "Customer",
	"projects.billing":                  "Billing",
	"projects.window.billings.hourly":   "By the hour",
	"projects.window.billings.fixed":    "Fixed price, in milestones",
	"projects.window.billings.internal": "Internal, not billed",
	"projects.due":                      "Due",
	"projects.status":                   "Status",
	"projects.statuses.active":          "Active",
	"projects.statuses.done":            "Done",
	"exports.csv.projects.rate":         "Rate",
	"exports.csv.projects.budget":       "Budget (hours)",
	"exports.csv.projects.started":      "Started",
	"exports.csv.projects.lead":         "Lead",
	"exports.csv.projects.logged":       "Hours logged",

	"time.who":                 "Who",
	"time.hours":               "Hours",
	"time.billableKey":         "Billable",
	"exports.csv.time.date":    "Date",
	"exports.csv.time.task":    "Task",
	"exports.csv.time.invoice": "Invoice",
	"exports.csv.time.note":    "Note",
}

// wordFiles are the same words in every other language, a file each, kept by
// the keys above.
//
//go:embed words/*.json
var wordFiles embed.FS

// translated are the words of wordFiles, by language.
var translated = mustLoad(wordFiles)

// mustLoad reads every language's words in files. They are embedded, so one
// that does not read is a broken build, which every test here stops at.
func mustLoad(files fs.FS) map[string]map[string]string {
	// Glob fails only on a malformed pattern, which this is not.
	names, _ := fs.Glob(files, "words/*.json")
	out := make(map[string]map[string]string, len(names))
	for _, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			panic(fmt.Sprintf("read %s: %v", name, err))
		}
		var said map[string]string
		if err := json.Unmarshal(b, &said); err != nil {
			panic(fmt.Sprintf("read %s: %v", name, err))
		}
		out[strings.TrimSuffix(path.Base(name), ".json")] = said
	}
	return out
}

// wording is the language an export is written in, that of whoever asked for
// it. The zero wording is English.
type wording struct{ l utils.Locale }

// locale is the wording's language.
func (w wording) locale() utils.Locale { return cmp.Or(w.l, utils.English) }

// words are those under key in the wording's language, or in English when
// the language has none, and whether there are any.
func (w wording) words(key string) (string, bool) {
	if said, ok := translated[w.locale().Language()][key]; ok {
		return said, true
	}
	said, ok := english[key]
	return said, ok
}

// say is the words under key with each {name} in them put in by args,
// given in pairs: w.say("payments.recordedBy", "who", "Sam Ortiz") is
// "Recorded by Sam Ortiz". A key without words is said as itself, as the
// interface says one.
func (w wording) say(key string, args ...string) string {
	words, ok := w.words(key)
	if !ok {
		return key
	}
	return fill(words, args)
}

// choose is the words under key for n, those of a key with a choice in
// them ("every {n} days | a day | every {n} days") chosen as the interface
// chooses them (utils.Locale.Form), with {n} put in as n.
func (w wording) choose(key string, n int) string {
	words, ok := w.words(key)
	if !ok {
		return key
	}
	return fill(w.locale().Form(int64(n), words), []string{"n", strconv.Itoa(n)})
}

// fill is words with each {name} in them put in by args, in pairs.
func fill(words string, args []string) string {
	for i := 0; i+1 < len(args); i += 2 {
		words = strings.ReplaceAll(words, "{"+args[i]+"}", args[i+1])
	}
	return words
}

// status is a record's status in a word, under the family its kind keeps
// its statuses in ("invoices.statuses"); a status without words is said by
// its name, as the interface says one.
func (w wording) status(family, s string) string {
	if words, ok := w.words(family + "." + s); ok {
		return words
	}
	return s
}

// methodName is a way a payment came, by its name: "Bank transfer".
func (w wording) methodName(method string) string { return w.status("payments.methods", method) }

// method is how a payment came as a list names it: a check by its number,
// "Check 3134" (its reference alone when that says check already); a bank
// transfer or cash by the way's name; and some other way by what staff
// wrote with it, or "Other" when they wrote nothing.
func (w wording) method(m, reference string) string {
	name := w.methodName(m)
	if m == models.MethodCheck && reference != "" {
		if strings.HasPrefix(strings.ToLower(reference), strings.ToLower(name)) {
			return reference
		}
		return w.say("payments.checkNumbered", "reference", reference)
	}
	if m == models.MethodOther && reference != "" {
		return reference
	}
	return name
}

// how is how a payment came, as a list names it: a card it was paid online
// with by the card ("Visa ••4242"), a bank account by its bank ("Ledyard
// Bank ••3307"), and any other way as method says it. card is the card's
// brand in the payment provider's word, and bank the name of the bank.
func (w wording) how(m, reference, card, bank, last4 string) string {
	switch {
	case m == models.MethodCard && (card != "" || last4 != ""):
		name, ok := w.words("payments.cards." + card)
		if !ok {
			name = card
		}
		if name == "" {
			name = w.methodName(models.MethodCard)
		}
		if last4 == "" {
			return name
		}
		return w.say("payments.cardEnding", "name", name, "last4", last4)
	case m == models.MethodBankAccount && (bank != "" || last4 != ""):
		name := bank
		if name == "" {
			name = w.methodName(models.MethodBankAccount)
		}
		if last4 == "" {
			return name
		}
		return w.say("payments.bankEnding", "name", name, "last4", last4)
	}
	return w.method(m, reference)
}

// yes is a yes or a no in words.
func (w wording) yes(b bool) string {
	if b {
		return w.say("exports.csv.yes")
	}
	return w.say("exports.csv.no")
}
