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

// invoiceFills read the params of an invoice's emails, of a credit note's,
// and of a statement's.
var invoiceFills = map[string]fillFunc{
	TemplateInvoice:    fillInvoice,
	TemplateReminder:   fillReminder,
	TemplateOverdue:    fillOverdue,
	TemplateLateFee:    fillLateFee,
	TemplateCreditNote: fillCreditNote,
	TemplateStatement:  fillStatement,
}

func fillInvoice(f *fill) {
	f.copyText("invoice.number", "number", "invoice.title", "title", "invoice.issued", "issued",
		"invoice.due_date", "due", "invoice.due_long", "due_long", "invoice.amount", "amount", "invoice.pay_url", "link")
	byCredit := f.is("by_credit")
	f.set("invoice.by_credit", byCredit)
	used := ""
	if !byCredit {
		used = f.text("credit")
	}
	f.set("invoice.credit_used", used)
	f.set("invoice.paying", f.paying())
	f.set("email.message", paragraphsHTML(f.p["message"], "\n"))
	f.why("why.invoice")
}

func fillReminder(f *fill) {
	f.copyText("invoice.number", "number", "invoice.title", "title", "invoice.due_date", "due",
		"invoice.due_long", "due_long", "invoice.balance", "amount", "invoice.pay_url", "link")
	days, due := f.text("days"), f.text("due_long")
	switch {
	case days == "0":
		f.set("reminder.when", f.c.t("reminder.today"))
		f.set("reminder.due", f.c.t("reminder.due_today", "due", due))
	case f.is("tomorrow"):
		f.set("reminder.when", f.c.t("reminder.tomorrow"))
		f.set("reminder.due", f.c.t("reminder.due_on", "due", due))
	default:
		f.set("reminder.when", f.counted("days", "reminder.in_days", "days", days))
		f.set("reminder.due", f.c.t("reminder.due_on", "due", due))
	}
	next := ""
	if f.is("next_long") {
		next = f.c.t("reminder.next_fee", "on", f.text("next_long"), "fee", f.text("next_fee"))
	}
	f.set("late_fee.next", next)
	// A customer on autopay is told it pays their subscription, and this
	// invoice is paid by the ways it can be paid online, as the drawing's
	// reminder says it.
	if f.is("autopay") && f.is("paying") {
		f.set("invoice.paying", f.c.t("ways.autopay", "method", f.text("autopay"), "ways", f.waysHere()))
	} else {
		f.set("invoice.paying", f.paying())
	}
	f.why("why.billing_contact")
}

func fillOverdue(f *fill) {
	f.copyText("invoice.number", "number", "invoice.title", "title", "invoice.due_date", "due",
		"invoice.due_full", "due_full", "invoice.due_short", "due_short", "invoice.balance", "amount",
		"invoice.pay_url", "link")
	if f.is("yesterday") {
		f.set("overdue.since", f.c.t("overdue.since_yesterday", "due", f.text("due_full")))
	} else {
		f.set("overdue.since", f.counted("days", "overdue.since", "due", f.text("due_full"), "days", f.text("days")))
	}
	charged, many := f.is("fee_total"), f.is("fees_many")
	total := f.text("fee_total")
	notice, added := "", ""
	switch {
	case charged && many:
		notice = f.counted("fees_n", "overdue.fees", "n", f.text("fees_n"), "total", total, "on", f.text("fee_on_full"))
		added = f.c.t("overdue.fees_added", "total", total, "on", f.text("fee_on_short"))
	case charged:
		notice = f.c.t("overdue.fee", "total", total, "on", f.text("fee_on_full"))
		added = f.c.t("overdue.fee_added", "total", total, "on", f.text("fee_on_short"))
	}
	f.set("late_fee.notice", notice)
	f.set("late_fee.added", added)
	f.set("late_fee.many", charged && many)
	next := ""
	if f.is("next_full") {
		key := "overdue.next_fee"
		if charged {
			key = "overdue.another_fee"
		}
		next = f.c.t(key, "fee", f.text("next_fee"), "on", f.text("next_full"))
	}
	f.set("late_fee.next", next)
	f.set("invoice.paying", f.paying())
	f.why("why.billing_contact")
}

func fillLateFee(f *fill) {
	f.copyText("invoice.number", "number", "invoice.title", "title", "invoice.due_full", "due_full",
		"invoice.balance", "amount", "invoice.pay_url", "link", "late_fee.amount", "fee")
	next := ""
	if f.is("next_full") {
		next = f.c.t("late_fee.next_fee", "on", f.text("next_full"), "fee", f.text("next_fee"))
	}
	f.set("late_fee.next", next)
	f.set("invoice.paying", f.paying())
	f.why("why.billing_contact")
}

func fillCreditNote(f *fill) {
	f.copyText("credit_note.number", "number", "credit_note.issued", "issued", "credit_note.reason", "reason",
		"credit_note.amount", "amount")
	f.set("credit_note.where", f.creditWhere())
	f.why("why.credit_note")
}

func fillStatement(f *fill) {
	f.copyText("statement.from", "from", "statement.until", "until", "statement.until_long", "until_long",
		"statement.balance", "amount", "statement.open", "open", "statement.overdue", "overdue",
		"customer.invoices_url", "link")
	f.copyIs("statement.in_credit", "credit")
	f.set("email.message", paragraphsHTML(f.p["message"], "\n"))
	f.why("why.statement")
}

// creditWhere is where a credit note's credit went, in a sentence: back to
// the customer, to their invoices, or onto their account, or some of each.
func (f *fill) creditWhere() string {
	applied := f.c.commas(f.list("applied"))
	to := ""
	if f.is("refunded_to") {
		to = f.c.t("credit_note.to", "to", f.text("refunded_to"))
	}
	next := ""
	if f.is("next") {
		next = f.c.t("credit_note.on", "on", f.text("next"))
	}
	switch {
	case f.is("refunded_all"):
		return f.c.t("credit_note.refunded_all", "to", to)
	case f.is("refunded"):
		what := f.c.t("credit_note.refunded_part", "refunded", f.text("refunded"))
		if f.is("applied") {
			what = f.c.t("credit_note.applied_and", "applied", applied, "refunded", f.text("refunded"))
		}
		kept := ""
		if f.is("kept") {
			kept = f.c.t("credit_note.kept_after", "kept", f.text("kept"))
		}
		return f.c.t("credit_note.refunded", "what", what, "to", to, "kept", kept)
	case f.is("applied") && f.is("kept"):
		return f.c.t("credit_note.applied_kept", "applied", applied, "kept", f.text("kept"), "next", next)
	case f.is("applied"):
		after := ""
		if f.is("paid") {
			after = f.c.t("credit_note.paid")
		} else if f.is("owes") {
			after = f.c.t("credit_note.owes", "owes", f.text("owes"))
		}
		return f.c.t("credit_note.applied", "applied", applied, "after", after)
	}
	return f.c.t("credit_note.kept", "next", next)
}

// waysHere is the ways an invoice can be paid online, the param paying, as
// the sentence of a reminder to a customer on autopay names them after "by":
// "card (a 3% fee is added), PayPal (a 3.5% fee) or bank account (no fee)".
func (f *fill) waysHere() string {
	m, _ := f.p["paying"].(map[string]any)
	is := func(k string) bool { return truth(m[k]) }
	text := func(k string) string { return (&fill{p: m}).text(k) }
	var ways []string
	switch {
	case is("card") && is("fee"):
		ways = append(ways, f.c.t("ways.here.card_fee", "fee", text("fee")))
	case is("card"):
		ways = append(ways, f.c.t("ways.here.card"))
	}
	switch {
	case is("paypal") && is("paypal_fee"):
		ways = append(ways, f.c.t("ways.here.paypal_fee", "fee", text("paypal_fee")))
	case is("paypal"):
		ways = append(ways, f.c.t("ways.here.paypal"))
	}
	switch {
	case is("bank") && (is("fee") || is("paypal_fee")):
		ways = append(ways, f.c.t("ways.here.bank_no_fee"))
	case is("bank"):
		ways = append(ways, f.c.t("ways.here.bank"))
	}
	return f.c.or(ways)
}

// paying is the ways an invoice can be paid online, the param paying, in a
// sentence: "Pay by card (a $31.16 fee is added) or from a bank account (no
// fee)."; nothing when it cannot be.
func (f *fill) paying() string {
	if !f.is("paying") {
		return ""
	}
	m, _ := f.p["paying"].(map[string]any)
	is := func(k string) bool { return truth(m[k]) }
	text := func(k string) string { return (&fill{p: m}).text(k) }
	var ways []string
	if is("card") {
		if is("fee") {
			ways = append(ways, f.c.t("ways.card_fee", "fee", text("fee")))
		} else {
			ways = append(ways, f.c.t("ways.card"))
		}
	}
	if is("paypal") {
		if is("paypal_fee") {
			ways = append(ways, f.c.t("ways.paypal_fee", "fee", text("paypal_fee")))
		} else {
			ways = append(ways, f.c.t("ways.paypal"))
		}
	}
	if is("bank") {
		if is("fee") || is("paypal_fee") {
			ways = append(ways, f.c.t("ways.bank_no_fee"))
		} else {
			ways = append(ways, f.c.t("ways.bank"))
		}
	}
	return f.c.t("ways.pay", "ways", f.c.or(ways))
}
