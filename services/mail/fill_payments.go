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

// paymentFills read the params of a payment's emails.
var paymentFills = map[string]fillFunc{
	TemplateReceipt:      fillReceipt,
	TemplateBankStarted:  fillBankStarted,
	TemplateBankReturned: fillBankReturned,
}

// fillPayment reads what every payment's email says of it: the invoices it
// is for, and how it came.
func fillPayment(f *fill) {
	f.copyText("payment.amount", "amount", "payment.method", "method", "payment.invoice", "invoice")
	f.set("payment.numbers", strings.Join(f.list("numbers"), ", "))
	f.copyIs("payment.several", "several")
}

func fillReceipt(f *fill) {
	fillPayment(f)
	f.copyText("payment.receipt", "receipt", "payment.paid_on", "paid", "payment.cleared_on", "cleared",
		"payment.left", "left", "payment.credit", "credit", "payment.give_back", "give_back",
		"payment.receipt_url", "link")
	// What was more than was owed: to be given back, or else kept as credit.
	kept := f.text("credit")
	if f.is("give_back") {
		kept = f.text("give_back")
	}
	f.set("payment.kept", kept)
	f.set("payment.no_fee", f.is("cleared") && !f.is("fees_off"))
	// A payment autopay made says so beside how it was paid, and the day
	// autopay next charges an invoice the same way, when one is to come.
	f.copyIs("payment.autopay", "autopay")
	f.copyText("payment.autopay_next", "autopay_next")
	f.why("why.billing_contact")
}

func fillBankStarted(f *fill) {
	fillPayment(f)
	f.copyText("payment.number", "payment", "payment.started", "started", "payment.clears", "clears",
		"payment.clears_long", "clears_long")
	f.why("why.bank")
}

func fillBankReturned(f *fill) {
	fillPayment(f)
	f.copyText("payment.number", "payment", "payment.started", "started", "payment.reason", "reason",
		"invoice.pay_url", "link")
	f.copyIs("invoice.payable", "paying")
	f.why("why.bank")
}
