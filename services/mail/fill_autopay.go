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

import "strings"

// autopayFills read the params of autopay's emails, to customers and to
// staff, and of the emails that ask for a payment method.
var autopayFills = map[string]fillFunc{
	TemplateAutopayOn:      fillAutopayOn,
	TemplateSupportCode:    fillSupportCode,
	TemplateAutopayLink:    fillAutopayLink,
	TemplateCardExpiring:   fillCardExpiring,
	TemplateAutopayBefore:  fillAutopayBefore,
	TemplateAutopayFailed:  fillAutopayFailed,
	TemplateAutopayNewCard: fillAutopayNewCard,
	TemplateMethodRequest:  fillMethodRequest,
	TemplateAutopayRemoved: fillAutopayRemoved,
	TemplateAutopayPaused:  fillAutopayPaused,
	TemplateAutopayStopped: fillAutopayStopped,
}

func fillAutopayOn(f *fill) {
	f.copyText("autopay.method", "method", "autopay.staff", "staff")
	change := f.text("change")
	f.set("autopay.on_due", f.text("when") == "due")
	f.set("autopay.moved", change == "moved")
	f.set("autopay.day_changed", change == "day")
	f.set("autopay.turned_on", change != "moved" && change != "day")
	byCode := f.text("how") == "support_code"
	f.set("autopay.by_code", byCode)
	words := f.list("words")
	agreement := make([]map[string]any, len(words))
	for i, w := range words {
		agreement[i] = map[string]any{"paragraph": w}
	}
	f.set("autopay.agreement", agreement)
	if byCode {
		f.why("why.autopay_code", "staff", f.text("staff"))
	} else {
		f.why("why.autopay_portal")
	}
}

func fillSupportCode(f *fill) {
	f.copyText("support.code", "code", "support.minutes", "minutes", "support.until", "until",
		"support.until_day", "until_day", "support.asked_by", "asked_by")
	f.why("why.support_code")
}

func fillAutopayLink(f *fill) {
	f.copyText("staff.name", "by", "subscription.name", "subscription", "autopay.url", "link",
		"autopay.minutes", "minutes")
	f.why("why.autopay_link", "by", f.text("by"))
}

func fillCardExpiring(f *fill) {
	f.copyText("card.method", "method", "card.ends", "ends", "customer.methods_url", "link")
	pays := f.text("pays")
	if names := f.list("pays"); names != nil {
		pays = f.c.and(names)
	}
	f.set("card.pays", pays)
	f.copyIs("card.autopay", "autopay")
	f.why("why.card_expiring")
}

// fillCharge reads what autopay's emails say of a charge: what it charges,
// and the fee that comes with it.
func fillCharge(f *fill) {
	f.copyText("autopay.method", "method", "autopay.amount", "amount", "autopay.fee", "fee",
		"autopay.fee_terms", "fee_terms", "invoice.amount", "invoice_amount", "customer.methods_url", "methods",
		"invoice.pay_url", "link")
	f.copyIs("autopay.paypal", "paypal")
}

func fillAutopayBefore(f *fill) {
	fillCharge(f)
	f.copyText("autopay.on", "on", "autopay.on_short", "on_short", "invoice.number", "number",
		"invoice.title", "title", "invoice.month", "month")
	f.why("why.autopay")
}

func fillAutopayFailed(f *fill) {
	fillCharge(f)
	f.copyText("invoice.number", "number", "autopay.tried_on", "tried_on", "autopay.reason", "reason",
		"autopay.next", "next", "autopay.next_short", "next_short", "invoice.due_date", "due",
		"autopay.tries", "of", "autopay.last_on", "last_on")
	f.copyIs("autopay.last", "last", "autopay.last_of", "last_of", "autopay.approve", "approve")
	f.approval()
	f.set("autopay.tried", strings.Join(f.list("tried"), f.c.t("list.and")))
	f.set("autopay.what", f.charged())
	f.why("why.autopay")
}

func fillAutopayNewCard(f *fill) {
	f.copyText("autopay.method", "method", "invoice.number", "number", "invoice.amount", "amount",
		"autopay.reason", "reason", "autopay.next", "next", "customer.methods_url", "methods", "staff.name", "by",
		"invoice.pay_url", "link")
	f.copyIs("autopay.approve", "approve", "autopay.paypal", "paypal")
	f.approval()
	f.set("autopay.what", f.charged())
	f.why("why.autopay")
}

// approval says why a try was declined in BillCycle's own words, rather than
// the provider's, when the bank, or PayPal, wanted the customer to approve
// the payment: Stripe words that one for its developers, telling them to
// bring the customer back, and PayPal gives none.
func (f *fill) approval() {
	if !f.is("approve") {
		return
	}
	if f.is("paypal") {
		f.set("autopay.reason", f.c.t("autopay.approve_paypal"))
		return
	}
	f.set("autopay.reason", f.c.t("autopay.approve"))
}

// charged is what autopay charges, in a word: a bank account, a PayPal
// account, or a card.
func (f *fill) charged() string {
	switch {
	case f.is("bank"):
		return f.c.t("methods.bank")
	case f.is("paypal"):
		return f.c.t("methods.paypal")
	}
	return f.c.t("methods.card")
}

func fillMethodRequest(f *fill) {
	f.copyText("customer.methods_url", "methods", "staff.name", "by")
	f.copyIs("methods.card", "card")
	var which []string
	for _, m := range []string{"card", "bank", "paypal"} {
		if f.is(m) {
			which = append(which, f.c.t("methods.a_"+m))
		}
	}
	if len(which) == 0 {
		// Asked for while nothing can be added but through PayPal, which
		// the asking itself turned on.
		which = []string{f.c.t("methods.a_paypal")}
	}
	f.set("methods.which", f.c.t("methods.a", "methods", f.c.or(which)))
	f.why("why.account_owner")
}

func fillAutopayRemoved(f *fill) {
	f.copyText("autopay.paypal_email", "email", "customer.methods_url", "methods")
	f.leftToPay()
	f.why("why.autopay_removed")
}

func fillAutopayPaused(f *fill) {
	f.copyText("autopay.method", "method", "customer.methods_url", "methods")
	business, _ := f.v["business.name"].(string)
	f.set("autopay.paused_why", f.c.t("autopay_paused."+f.text("why"), "business", business, "method", f.text("method"),
		"currency", f.text("currency")))
	f.leftToPay()
	f.why("why.autopay_paused")
}

// leftToPay lists the invoices autopay would have charged, which wait for the
// customer to pay now that it is paused, with the words over them; both are
// nothing when none waits.
func (f *fill) leftToPay() {
	var invoices []map[string]any
	switch l := f.p["invoices"].(type) {
	case []map[string]any:
		invoices = l
	case []any:
		for _, item := range l {
			if m, ok := item.(map[string]any); ok {
				invoices = append(invoices, m)
			}
		}
	}
	waiting := make([]map[string]any, len(invoices))
	for i, inv := range invoices {
		g := &fill{p: inv}
		waiting[i] = map[string]any{"number": g.text("number"), "amount": g.text("amount"), "due": g.text("due"),
			"first": i == 0}
	}
	f.set("autopay.invoices", waiting)
	switch len(waiting) {
	case 0:
		f.set("autopay.waiting", "")
	case 1:
		f.set("autopay.waiting", f.c.t("left_to_pay.one"))
	default:
		f.set("autopay.waiting", f.c.t("left_to_pay.several"))
	}
}

func fillAutopayStopped(f *fill) {
	f.copyText("invoice.number", "number", "invoice.amount", "amount", "invoice.admin_url", "link",
		"autopay.method", "method", "autopay.reason", "reason", "subscription.name", "subscription",
		"autopay.contact", "contact")
	f.copyIs("invoice.uncollectible", "uncollectible", "autopay.paypal", "paypal")
	f.set("autopay.tried", strings.Join(f.list("tried"), f.c.t("list.and")))
	f.why("why.autopay_stopped")
}
