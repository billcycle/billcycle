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

// quoteFills read the params of a quote's emails, to its customer and to
// staff.
var quoteFills = map[string]fillFunc{
	TemplateQuote:         fillQuote,
	TemplateQuoteReminder: fillQuoteReminder,
	TemplateQuoteApproved: fillQuoteApproved,
	TemplateQuoteDecided:  fillQuoteDecided,
}

// fillOffer reads what every quote's email to its customer says of it:
// what it comes to, and what approving it sends.
func fillOffer(f *fill) {
	f.copyText("quote.number", "number", "quote.title", "title", "quote.amount", "amount",
		"quote.monthly", "monthly", "quote.deposit", "deposit")
	f.set("quote.sends_deposit", f.text("approving") == "deposit")
	f.set("quote.sends_invoice", f.text("approving") == "invoice")
}

// fillLink reads how a quote is answered by the link its email carries: by
// whoever holds it, unless the email says its link does not answer.
func fillLink(f *fill) {
	answers, said := f.p["answers"].(bool)
	f.set("quote.by_link", answers || !said)
}

func fillQuote(f *fill) {
	fillOffer(f)
	fillLink(f)
	f.copyText("quote.valid", "valid", "quote.review_url", "link")
	f.set("email.message", paragraphsHTML(f.p["message"], "\n"))
	f.why("why.quote")
}

func fillQuoteReminder(f *fill) {
	fillOffer(f)
	fillLink(f)
	f.copyText("quote.valid", "valid", "quote.valid_long", "valid_long", "quote.valid_short", "valid_short",
		"quote.review_url", "link")
	f.why("why.quote")
}

func fillQuoteApproved(f *fill) {
	fillOffer(f)
	f.copyText("quote.approved_by", "by", "quote.signed_as", "typed", "quote.when", "when")
	f.set("quote.in_portal", f.text("through") == "portal")
	f.copyIs("quote.staff_link", "staff_link")
	f.why("why.quote_approved")
}

func fillQuoteDecided(f *fill) {
	f.copyText("quote.number", "number", "quote.title", "title", "quote.by", "by", "quote.when", "when",
		"quote.signed_as", "typed", "quote.reason", "reason", "quote.amount", "amount", "quote.monthly", "monthly",
		"quote.deposit_invoice", "deposit", "quote.invoice", "invoiced", "quote.subscription", "subscription",
		"quote.admin_url", "link")
	f.copyIs("quote.approved", "approved", "quote.subscription_made", "subscription_made", "quote.staff_link",
		"staff_link")
	f.set("quote.in_portal", f.text("through") == "portal")
	f.why("why.quote_decided")
}
