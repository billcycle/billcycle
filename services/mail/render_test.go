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
	"encoding/json"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"html"
	"io/fs"
	"log/slog"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// fjordWorks is the settings of Fjord Works's server after first start.
func fjordWorks() settings.Values {
	v := settings.FromConfig(config.Config{App: config.AppConfig{LogLevel: slog.LevelInfo}})
	g := &v.General
	g.BusinessName, g.BillingEmail, g.TimeZone = "Fjord Works", "billing@fjord.example", "America/New_York"
	g.Address = "200 Main Street, Suite 4\nSpringfield, VT 05156"
	return v
}

// samples are parameters each template can be written with.
var samples = map[string]map[string]any{
	TemplateAutopayBefore: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "method": "Visa ••4242", "number": "INV-2026-0434",
		"title": "", "month": "", "amount": "$1,287.80", "invoice_amount": "$1,250.00", "fee": "$37.80",
		"fee_terms": "3% + $0.30", "on": "Friday, December 11", "on_short": "Dec 11",
		"methods": "https://billing.fjord.example/payment-methods",
		"link":    "https://billing.fjord.example/i/2f-eFwvFDqmxCAEIC3tpGYF4g",
	},
	TemplateAutopayFailed: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "method": "Visa ••4242", "bank": false,
		"number": "INV-2026-0434", "tried_on": "December 11, 2026", "reason": "Your card has insufficient funds.",
		"amount": "$1,287.80", "invoice_amount": "$1,250.00", "fee": "$37.80", "fee_terms": "3% + $0.30",
		"tried": []string{"Dec 8", "Dec 11"}, "due": "Jan 7, 2027", "of": 4, "last": false,
		"next": "Tuesday, December 15", "next_short": "Dec 15", "last_of": false, "last_on": "Tuesday, December 22",
		"methods": "https://billing.fjord.example/payment-methods",
		"link":    "https://billing.fjord.example/i/2f-eFwvFDqmxCAEIC3tpGYF4g",
	},
	TemplateAutopayNewCard: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "method": "Visa ••4242", "bank": false,
		"number": "INV-2026-0434", "amount": "$1,250.00", "reason": "Your card has insufficient funds.",
		"next": "Tuesday, December 15", "by": "Sam Ortiz", "methods": "https://billing.fjord.example/payment-methods",
	},
	TemplateMethodRequest: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "card": true, "bank": true, "paypal": true,
		"by": "Sam Ortiz", "methods": "https://billing.fjord.example/payment-methods",
	},
	TemplateAutopayRemoved: {
		"customer": "Blue Heron Inn", "first": "Martha", "email": "stay@blueheroninn.example",
		"invoices": []map[string]any{
			{"number": "INV-2027-0002", "amount": "$269.10", "due": "Jan 31, 2027"},
			{"number": "INV-2027-0007", "amount": "$40.00", "due": "Feb 6, 2027"},
		},
		"methods": "https://billing.fjord.example/payment-methods",
	},
	TemplateAutopayPaused: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "why": "bank_account", "method": "Chase ••6789",
		"currency": "USD", "invoices": []map[string]any{
			{"number": "INV-2027-0002", "amount": "$269.10", "due": "Jan 31, 2027"},
			{"number": "INV-2027-0007", "amount": "$40.00", "due": "Feb 6, 2027"},
		},
		"methods": "https://billing.fjord.example/payment-methods",
	},
	TemplateAutopayStopped: {
		"customer": "Harbor & Pine Dental", "number": "INV-2026-0434", "amount": "$1,250.00",
		"reason": "Your card has insufficient funds.", "tried": []string{"Dec 8", "Dec 11", "Dec 15", "Dec 22"},
		"method": "Visa ••4242", "uncollectible": true, "subscription": "Managed IT & website care",
		"contact": "Dana Whitlock", "link": "https://billing.fjord.example/admin/invoices/INV-2026-0434",
	},
	TemplateTest: {"by": "Sam Ortiz", "server": "mail.fjord.example:587", "log": false, "from": "Fjord Works <billing@fjord.example>"},
	TemplatePasswordReset: {"name": "Lee Chen", "username": "lchen", "minutes": 15, "by": "",
		"link": "https://billing.fjord.example/admin/reset#bG9uZy1yYW5kb20tdG9rZW4"},
	TemplateInvoice:  invoiceSample(),
	TemplateReminder: reminderSample(),
	TemplateOverdue:  overdueSample(),
	TemplateLateFee:  lateFeeSample(),
	TemplateSignInLink: {"customer": "Harbor & Pine Dental", "first": "Dana", "minutes": 15,
		"link": "https://billing.fjord.example/sign-in/link#bG9uZy1yYW5kb20tdG9rZW4"},
	TemplatePortalInvite: {"customer": "Harbor & Pine Dental", "first": "Dana", "days": 7, "by": "Sam Ortiz",
		"added": false, "passwords": true, "link": "https://billing.fjord.example/sign-in/link#bG9uZy1yYW5kb20tdG9rZW4"},
	TemplateReceipt: receiptSample(),
	TemplateBankStarted: {
		"customer": "Bluebird Bakery", "first": "Rosa", "payment": "PAY-2026-0416", "amount": "$1,250.00",
		"started": "Dec 4, 2026", "clears": "Dec 10, 2026", "clears_long": "Thursday, December 10",
		"method": "Ledyard Bank ••3307", "numbers": []string{"INV-2026-0441"}, "several": false,
		"invoice": "INV-2026-0441 · Bread and pastry, December",
	},
	TemplateBankReturned: {
		"customer": "Bluebird Bakery", "first": "Rosa", "payment": "PAY-2026-0416", "amount": "$1,250.00",
		"started": "Dec 4, 2026", "method": "Ledyard Bank ••3307", "numbers": []string{"INV-2026-0441"},
		"several": false, "invoice": "INV-2026-0441 · Bread and pastry, December",
		"reason": "The account had too little money in it to cover the payment.", "paying": true,
		"link": "https://billing.fjord.example/i/2f-eFwvFDqmxCAEIC3tpGYF4g",
	},
	TemplateSubscriptionSkipped: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "name": "Managed IT & website care", "month": "January",
		"skipped": "Jan 1, 2027", "next": "Feb 1, 2027",
	},
	TemplateSubscriptionEnded: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "name": "Managed IT & website care", "last": "Jan 1, 2027",
	},
	TemplateCreditNote: {
		"customer": "Summit Peak HOA", "first": "Gerald", "number": "CN-2026-0007", "issued": "Dec 2, 2026",
		"reason": "Community website down Nov 12–14", "amount": "$150.00", "applied": []string{}, "owes": "",
		"paid": false, "kept": "$150.00", "next": "January 1, 2027", "refunded": "", "refunded_all": false,
		"refunded_to": "",
	},
	TemplateStatement: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "from": "Nov 1, 2026", "until": "Dec 8, 2026",
		"until_long": "December 8, 2026", "amount": "$1,388.69", "credit": false, "open": 2, "overdue": "$350.00",
		"link":    "https://billing.fjord.example/invoices",
		"subject": "Your statement, December 8, 2026",
		"message": "Hi Dana,\n\nHere is your statement of account.",
	},
	TemplateQuote: {
		"customer": "Juniper Ridge Veterinary", "first": "Elena", "number": "QUO-2026-0092",
		"title": "New website and booking", "amount": "$8,400.00", "monthly": "$95.00", "deposit": "50%, $4,200.00",
		"approving": "deposit", "valid": "Dec 31, 2026", "valid_long": "December 31, 2026",
		"link":    "https://billing.fjord.example/q/2k-Rk8m",
		"subject": "Quote: New website and booking",
		"message": "Hi Elena,\n\nHere is our quote QUO-2026-0092, for New website and booking.",
	},
	TemplateQuoteReminder: {
		"customer": "Cedar & Stone Architects", "first": "", "number": "QUO-2026-0089", "title": "",
		"amount": "$3,640.00", "monthly": "", "deposit": "", "valid": "Dec 24, 2026", "valid_long": "December 24, 2026",
		"valid_short": "Dec 24", "approving": "", "link": "https://billing.fjord.example/q/2j-Lk4d",
	},
	TemplateQuoteApproved: {
		"customer": "Maple Street Yoga", "first": "Hannah", "number": "QUO-2026-0091",
		"title": "Website care and setup", "amount": "$600.00", "monthly": "$79.00", "deposit": "",
		"approving": "invoice", "valid": "Dec 31, 2026", "valid_long": "December 31, 2026",
		"by": "Hannah Lee", "through": "link", "when": "December 3, 2026 at 10:04 AM", "typed": "Hannah Lee",
	},
	TemplateQuoteDecided: {
		"customer": "Maple Street Yoga", "number": "QUO-2026-0091", "title": "Website care and setup",
		"approved": true, "by": "Hannah Lee", "through": "link", "when": "Thursday, December 3 at 10:04 AM",
		"typed": "Hannah Lee", "reason": "", "amount": "$1,850.00", "monthly": "$120.00", "deposit": "$925.00",
		"invoiced": "", "subscription": "Website care", "subscription_made": true,
		"link": "https://billing.fjord.example/admin/quotes/QUO-2026-0091",
	},
	TemplateSubscriptionAmount: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "name": "Website care", "amount": "$85.00 a month",
		"before": "$79.00 a month", "next": "Jan 1, 2027",
	},
	TemplateAutopayOn: {
		"customer": "Harbor & Pine Dental", "first": "Dana", "method": "Visa ••4242", "when": "issued", "change": "on",
		"words": []string{
			"You let Fjord Works charge Visa ••4242 for each of your subscription invoices on the day it is issued. " +
				"You can turn this off at any time in the portal.",
			"A 3% card fee is added to each card payment. A bank account has none.",
		},
	},
	TemplateSupportCode: {
		"customer": "Juniper Ridge Veterinary", "first": "Elena", "code": "481 207", "minutes": 30,
		"until": "11:08 AM", "until_day": "11:08 AM, Dec 5", "asked_by": "Sam Ortiz",
	},
	TemplateAutopayLink: {
		"customer": "Copperline Logistics", "first": "Marcus", "subscription": "Fleet dashboard hosting",
		"minutes": 15, "by": "Sam Ortiz", "link": "https://billing.fjord.example/sign-in/link#YXV0b3BheS1saW5r",
	},
	TemplateCardExpiring: {
		"customer": "Granite Peak Plumbing", "first": "Luis", "method": "Visa ••1881", "ends": "December 2026",
		"autopay": true, "pays": "Website & lead forms", "link": "https://billing.fjord.example/payment-methods",
	},
	TemplateSubscriptionCancelled: cancelledSample(map[string]any{
		"first": "Ivy", "cancelled": "Dec 4, 2026", "link": "https://billing.fjord.example/subscriptions/28",
	}),
	TemplateSubscriptionCancelledStaff: cancelledSample(map[string]any{
		"when": "Friday, December 4 at 7:12 PM", "link": "https://billing.fjord.example/admin/subscriptions/28",
	}),
	TemplateSubscriptionChange: {
		"customer": "Harbor & Pine Dental", "name": "Managed IT & website care", "amount": "$950.00 a month",
		"by": "Dana Whitlock", "email": "office@harborpine.example", "what": "Add seats or services",
		"more": "Two more seats for the hygienists who start in January.\n\nThe front desk stays as it is.",
		"from": "January 1, 2027", "link": "https://billing.fjord.example/admin/subscriptions/1",
	},
	TemplateProjectBudget: {
		"name": "Office move, network and phones", "customer": "Kestrel Law", "logged": "19.5 hours",
		"budget": "24 hours", "percent": "81%", "left": "4.5 hours", "over": "",
		"link": "https://billing.fjord.example/admin/projects/4",
	},
}

// cancelledSample is what the emails about Wildflower Florist's cancelled
// subscription both have, with the customer's or staff's own parameters,
// own: Ivy cancelled it on Dec 4, and December's invoice is still to pay.
func cancelledSample(own map[string]any) map[string]any {
	out := map[string]any{
		"customer": "Wildflower Florist", "name": "Online store hosting", "amount": "$125.00 a month",
		"by": "Ivy Carter", "reason": "Closing the online shop after the holidays", "ends": "Dec 31, 2026",
		"ends_short": "Dec 31", "ends_long": "Thursday, December 31", "ends_full": "December 31, 2026",
		"last_month": "December", "next_month": "January", "owed": true, "owed_number": "INV-2026-0421",
		"owed_amount": "$125.00", "owed_due": "Dec 16", "owed_due_long": "Wednesday, December 16",
	}
	maps.Copy(out, own)
	return out
}

// receiptSample is a receipt email's parameters: Harbor & Pine's check for
// one invoice, which it paid in full.
func receiptSample() map[string]any {
	return map[string]any{
		"customer": "Harbor & Pine Dental", "first": "Dana", "receipt": "RCT-2026-0415", "amount": "$1,038.69",
		"paid": "Dec 6, 2026", "method": "Check 10482", "numbers": []string{"INV-2026-0042"}, "several": false,
		"invoice": "INV-2026-0042 · Front desk refresh", "left": "$0.00",
		"link": "https://billing.fjord.example/r/2f-eFwvFDqmxCAEIC3tpGYF4g",
	}
}

// reminderSample is a reminder's parameters: Harbor & Pine's invoice, three
// days before it is due.
func reminderSample() map[string]any {
	return map[string]any{
		"customer": "Harbor & Pine Dental", "first": "Dana", "number": "INV-2026-0042", "title": "Front desk refresh",
		"issued": "Dec 8, 2026", "due": "Dec 23, 2026", "due_long": "Wednesday, December 23", "amount": "$1,038.69",
		"link": "https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g", "days": "3", "tomorrow": false,
	}
}

// overdueSample is an overdue email's parameters: Harbor & Pine's invoice,
// fourteen days after it was due.
func overdueSample() map[string]any {
	return map[string]any{
		"customer": "Harbor & Pine Dental", "first": "Dana", "number": "INV-2026-0042", "title": "Front desk refresh",
		"issued": "Nov 9, 2026", "due": "Nov 24, 2026", "due_long": "Tuesday, November 24", "due_full": "November 24, 2026",
		"due_short": "Nov 24", "amount": "$1,038.69", "link": "https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
		"days": "14", "yesterday": false,
	}
}

// invoiceSample is an invoice email's parameters: Harbor & Pine's invoice, as
// the person sending it left the message.
func invoiceSample() map[string]any {
	return map[string]any{
		"subject": "New invoice: Front desk refresh", "customer": "Harbor & Pine Dental", "first": "Dana",
		"number": "INV-2026-0042", "title": "Front desk refresh", "issued": "Dec 8, 2026", "due": "Dec 23, 2026",
		"due_long": "Wednesday, December 23", "amount": "$1,038.69",
		"link":    "https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
		"message": "Hi Dana,\n\nHere is invoice INV-2026-0042, for Front desk refresh.\nThe second workstation follows in January.",
	}
}

func newRenderer(t *testing.T, v settings.Values) *Renderer {
	t.Helper()
	r, err := NewRenderer("https://billing.fjord.example", func() settings.Values { return v }, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// templatesWith is the embedded templates and words with each file named in
// change put in place of its own, or taken away when its text is "".
func templatesWith(t *testing.T, change map[string]string) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	err := fs.WalkDir(templateFiles, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(templateFiles, path)
		fsys[path] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range change {
		if text == "" {
			delete(fsys, path)
			continue
		}
		fsys[path] = &fstest.MapFile{Data: []byte(text)}
	}
	return fsys
}

// rendererFrom is a renderer over fsys, or why there is none.
func rendererFrom(fsys fs.FS) (*Renderer, error) {
	return rendererOf(func() (*builtIn, error) { return readBuiltIn(fsys) }, "https://billing.fjord.example", fjordWorks, nil)
}

// rendererOver is a renderer over fsys, which must parse.
func rendererOver(t *testing.T, fsys fs.FS) *Renderer {
	t.Helper()
	r, err := rendererFrom(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// unwritable has r write template with HTML that cannot be written with what
// the kind's fill gives it, which takes the business's name for a list: as
// no template BillCycle has, or staff can save, would.
func unwritable(t *testing.T, r *Renderer, template string) {
	t.Helper()
	vocab := Vocabulary{"business.name": {Fields: map[string]Shape{"name": {}}}}
	broken, err := ParseTemplate(template, "<p>{{#business.name}}{{name}}{{/business.name}}</p>", vocab)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range settings.Languages {
		own, _ := r.own(lang, template)
		r.use(lang, template, &compiled{subject: own.subject, html: broken})
	}
}

// ownFeet are the footers of the emails whose footer is not the business's
// with its address, in English: the one that tells staff of a cancellation
// is BillCycle's, for the business.
var ownFeet = map[string]string{TemplateSubscriptionCancelledStaff: "BillCycle for Fjord Works · "}

// Every email is written in every language, with a subject on one line, and
// the business in its footer.
func TestEveryTemplateRenders(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, lang := range settings.Languages {
		for _, name := range templates {
			t.Run(lang+"/"+name, func(t *testing.T) {
				params, ok := samples[name]
				if !ok {
					t.Fatalf("no sample parameters for %s", name)
				}
				got, err := r.Render(t.Context(), lang, name, params)
				if err != nil {
					t.Fatal(err)
				}
				if got.Subject == "" || strings.ContainsAny(got.Subject, "\r\n") {
					t.Fatalf("subject %q", got.Subject)
				}
				foot := "Fjord Works · 200 Main Street, Suite 4, Springfield, VT 05156 · "
				if own, ok := ownFeet[name]; ok {
					if foot = own; lang != "en" {
						// Each language joins the two names in its own way.
						foot = "BillCycle"
					}
				}
				for _, part := range []string{got.Text, got.HTML} {
					if !strings.Contains(part, foot) || !strings.Contains(part, "billing.fjord.example") {
						t.Fatalf("no footer in %q", part)
					}
				}
				// The title is the subject as HTML writes it: a customer's name
				// may hold an ampersand.
				title := "<title>" + html.EscapeString(got.Subject) + "</title>"
				if !strings.HasPrefix(got.HTML, "<!DOCTYPE html>") || !strings.Contains(got.HTML, title) {
					t.Fatalf("html %q", got.HTML)
				}
			})
		}
	}
}

func TestTheTestEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := map[string]any{"by": "<b>Sam</b>", "server": "mail.fjord.example:587", "log": false, "from": "Fjord Works <billing@fjord.example>"}
	got, err := r.Render(t.Context(), "en", TemplateTest, params)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "A test from BillCycle" {
		t.Fatalf("subject %q", got.Subject)
	}
	// What came from outside is escaped in the HTML, and kept as it is in
	// the text.
	if !strings.Contains(got.HTML, "&lt;b&gt;Sam&lt;/b&gt; sent this test") || strings.Contains(got.HTML, "<b>Sam") {
		t.Fatalf("html %q", got.HTML)
	}
	if !strings.Contains(got.Text, "<b>Sam</b> sent this test") || !strings.Contains(got.Text, "\nServer: mail.fjord.example:587\n") {
		t.Fatalf("text %q", got.Text)
	}

	// A language BillCycle does not write in is English.
	if other, err := r.Render(t.Context(), "sv", TemplateTest, params); err != nil || other.Text != got.Text {
		t.Fatalf("in Swedish: %+v, %v", other, err)
	}

	// Written to the server's log, it says so where the server would be.
	logged := maps.Clone(params)
	logged["server"], logged["log"] = "", true
	if got, err := r.Render(t.Context(), "en", TemplateTest, logged); err != nil || !strings.Contains(got.Text, "through the server's log.") ||
		!strings.Contains(html.UnescapeString(got.HTML), "the server's log (MAIL_SENDER=log)") {
		t.Fatalf("to the log: %+v, %v", got, err)
	}

	// A parameter left out is written as nothing, never as "<no value>".
	if got, err := r.Render(t.Context(), "en", TemplateTest, map[string]any{"by": "Sam Ortiz"}); err != nil ||
		strings.Contains(got.HTML+got.Text, "no value") || !strings.Contains(got.Text, "can send email through . It can.") {
		t.Fatalf("written without the server: %v\n%s", err, got.Text)
	}
	if _, err := r.Render(t.Context(), "en", "no_such_email", params); err == nil {
		t.Fatal("written from no template")
	}

	// Before first start there is no business to name: the email is from
	// BillCycle, as its footer says.
	early := newRenderer(t, settings.FromConfig(config.Config{}))
	got, err = early.Render(t.Context(), "en", TemplateTest, samples[TemplateTest])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, `alt="BillCycle"`) || !strings.Contains(got.Text, "\n\nBillCycle · Sent because a test was asked for") {
		t.Fatalf("before first start: %q", got.Text)
	}
}

func TestThePasswordResetEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/admin/reset#bG9uZy1yYW5kb20tdG9rZW4"
	asked, err := r.Render(t.Context(), "en", TemplatePasswordReset, samples[TemplatePasswordReset])
	if err != nil {
		t.Fatal(err)
	}
	if asked.Subject != "Choose a new password for BillCycle" {
		t.Fatalf("subject %q", asked.Subject)
	}
	// The link, whole, in both parts: in the text after the button's words,
	// and behind the button in the HTML.
	if !strings.Contains(asked.Text, ": "+link+"\n") || !strings.Contains(asked.HTML, `href="`+link+`"`) {
		t.Fatalf("no link in %q", asked.Text)
	}
	for _, part := range []string{asked.Text, asked.HTML} {
		for _, want := range []string{"Somebody asked on the sign-in page", "Fjord Works billing", "lchen", "within 15 minutes",
			"your password stays as it is"} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}

	// Sent by an Admin, it says who, and who to ask.
	params := maps.Clone(samples[TemplatePasswordReset])
	params["by"] = "Sam Ortiz"
	sent, err := r.Render(t.Context(), "en", TemplatePasswordReset, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent.Text, "Sam Ortiz sent you this link") || !strings.Contains(sent.Text, "Ask Sam Ortiz why") ||
		strings.Contains(sent.Text, "Somebody asked") {
		t.Fatalf("sent by an Admin: %q", sent.Text)
	}

	// A link that works for an hour says so as the pages do, from the
	// minutes as the outbox gives them back.
	params["minutes"] = 60.0
	hour, err := r.Render(t.Context(), "en", TemplatePasswordReset, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{hour.Text, hour.HTML} {
		if !strings.Contains(part, "within an hour.") {
			t.Fatalf("an hour: %q", part)
		}
	}
}

// The sign-in link says it was asked for, works once within its minutes, and
// may be ignored; and its foot says where it was asked for.
func TestTheSignInLinkEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/sign-in/link#bG9uZy1yYW5kb20tdG9rZW4"
	got, err := r.Render(t.Context(), "en", TemplateSignInLink, samples[TemplateSignInLink])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Sign-in link" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, ": "+link+"\n") || !strings.Contains(got.HTML, `href="`+link+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Your sign-in link", "Hi Dana,", "Here is the link you asked for",
			"your Fjord Works billing account", "It works once, within 15 minutes, on any device.",
			"nobody can sign in without the link", "Sent because a sign-in link was asked for at billing.fjord.example."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}
	// A contact with no name is greeted all the same.
	params := maps.Clone(samples[TemplateSignInLink])
	params["first"] = ""
	nameless, err := r.Render(t.Context(), "en", TemplateSignInLink, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nameless.Text, "Hello,") || strings.Contains(nameless.Text, "Hi ,") {
		t.Fatalf("with no name: %q", nameless.Text)
	}
}

// The link to turn autopay on names the subscription and who sent it, says
// it signs the contact in and opens the subscription, that it works once
// within its minutes, and that nothing is charged until autopay is on; its
// button is the link.
func TestTheAutopayLinkEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/sign-in/link#YXV0b3BheS1saW5r"
	got, err := r.Render(t.Context(), "en", TemplateAutopayLink, samples[TemplateAutopayLink])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Turn on autopay for Fleet dashboard hosting" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, ": "+link+"\n") || !strings.Contains(got.HTML, `href="`+link+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Turn on autopay", "Hi Marcus,",
			"Sam Ortiz sent you this link, to turn on autopay for Fleet dashboard hosting.",
			"It signs you in to your Fjord Works billing account and opens the subscription, where you choose how " +
				"autopay pays it.",
			"It works once, within 15 minutes, on any device. Nothing is charged until you turn autopay on, and you " +
				"can turn it off at any time.",
			"Sent because Sam Ortiz at Fjord Works sent you a link to turn on autopay."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}
	// A contact with no name is greeted all the same.
	params := maps.Clone(samples[TemplateAutopayLink])
	params["first"] = ""
	nameless, err := r.Render(t.Context(), "en", TemplateAutopayLink, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nameless.Text, "Hello,") || strings.Contains(nameless.Text, "Hi ,") {
		t.Fatalf("with no name: %q", nameless.Text)
	}
	// The link is not kept with the email.
	if k := kept(TemplateAutopayLink, samples[TemplateAutopayLink]); k["link"] != nil || k["subscription"] == nil {
		t.Fatalf("kept %v", k)
	}
}

// The card expiring email names the card and the month it runs out, asks
// for the new card with a button to Payment methods, and says what autopay
// pays with it while autopay charges it. A card autopay does not charge is
// asked to be replaced for paying with, and with no page to link to, the
// email has no button.
func TestTheCardExpiringEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	page := "https://billing.fjord.example/payment-methods"
	got, err := r.Render(t.Context(), "en", TemplateCardExpiring, samples[TemplateCardExpiring])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Your Visa ••1881 expires soon" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, "Replace card: "+page+"\n") || !strings.Contains(got.HTML, `href="`+page+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Your card expires soon", "Hi Luis,",
			"The Visa ••1881 saved in your Fjord Works billing account expires at the end of December 2026. " +
				"Autopay charges it for Website &", "so replace it with your new card before then, and autopay " +
				"charges the new one instead.",
			"Fjord Works never sees a full card number.",
			"You get this because you are the account owner for Granite Peak"} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}

	params := maps.Clone(samples[TemplateCardExpiring])
	params["autopay"], params["pays"], params["link"] = false, "", ""
	plain, err := r.Render(t.Context(), "en", TemplateCardExpiring, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{plain.Text, plain.HTML} {
		if !strings.Contains(part, "If you have a new card, replace it there, so it is ready when you next pay.") ||
			strings.Contains(part, "Autopay") || strings.Contains(part, "Replace card") {
			t.Fatalf("not on autopay, with no page: %q", part)
		}
	}
	// What autopay pays may be nothing just now: it charges the card all the
	// same.
	params = maps.Clone(samples[TemplateCardExpiring])
	params["pays"] = ""
	idle, err := r.Render(t.Context(), "en", TemplateCardExpiring, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(idle.Text, "Autopay charges it, so replace it") {
		t.Fatalf("autopay paying nothing: %q", idle.Text)
	}
	if k := kept(TemplateCardExpiring, samples[TemplateCardExpiring]); k["link"] != page {
		t.Fatalf("kept %v", k)
	}
}

// A sign-in link staff sent says who sent it, and nothing of ignoring what
// was not asked for; its foot says who sent it, not where it was asked for.
func TestTheSignInLinkEmailStaffSent(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := maps.Clone(samples[TemplateSignInLink])
	params["by"] = "Sam Ortiz"
	got, err := r.Render(t.Context(), "en", TemplateSignInLink, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Sam Ortiz sent you this link, to sign in to your Fjord Works billing account.",
			"It works once, within 15 minutes, on any device.",
			"Sent because Sam Ortiz at Fjord Works sent you a sign-in link."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
		for _, unwanted := range []string{"the link you asked for", "If you did not ask for it", "was asked for at"} {
			if strings.Contains(part, unwanted) {
				t.Fatalf("%q is in %q", unwanted, part)
			}
		}
	}
}

// The receipt thanks the customer for the payment, names the invoices it
// paid, what it came to and the facts of it, and opens the receipt; a
// payment shared between invoices names each.
func TestTheReceipt(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/r/2f-eFwvFDqmxCAEIC3tpGYF4g"
	got, err := r.Render(t.Context(), "en", TemplateReceipt, samples[TemplateReceipt])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Receipt for your payment" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, "View receipt: "+link+"\n") || !strings.Contains(got.HTML, `href="`+link+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, want := range []string{"Payment received. Thank you.", "Hi Dana,",
		"Your payment for invoice INV-2026-0042 has been received.", "$1,038.69", "Receipt: RCT-2026-0415",
		"Paid: Dec 6, 2026", "Method: Check 10482", "Invoice: INV-2026-0042 · Front desk refresh", "Left to pay: $0.00",
		"You get this because you are a billing contact for Harbor & Pine Dental."} {
		if !strings.Contains(got.Text, want) {
			t.Fatalf("%q is not in %q", want, got.Text)
		}
	}
	if !strings.Contains(got.HTML, ">Invoice</td>") || !strings.Contains(got.HTML, ">View receipt</a>") {
		t.Fatalf("the HTML is %q", got.HTML)
	}
	params := maps.Clone(samples[TemplateReceipt])
	params["first"], params["several"] = "", true
	params["numbers"], params["invoice"] = []any{"INV-2026-0042", "INV-2026-0043"}, "INV-2026-0042, INV-2026-0043"
	several, err := r.Render(t.Context(), "en", TemplateReceipt, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Hello,", "Your payment for invoices INV-2026-0042, INV-2026-0043 has been received.",
		"Invoices: INV-2026-0042, INV-2026-0043"} {
		if !strings.Contains(several.Text, want) {
			t.Fatalf("%q is not in %q", want, several.Text)
		}
	}
	if !strings.Contains(several.HTML, ">Invoices</td>") {
		t.Fatalf("the HTML of several is %q", several.HTML)
	}
}

// A bank payment's receipt, once it clears, says so, as the drawing's does:
// its bank payment has cleared, the day it was paid with the day it cleared,
// and that bank payments carry no fee.
func TestTheReceiptOfABankPayment(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := maps.Clone(samples[TemplateReceipt])
	params["paid"], params["cleared"], params["method"] = "Dec 8, 2026", "Dec 14", "Ledyard Bank ••3307"
	got, err := r.Render(t.Context(), "en", TemplateReceipt, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Your bank payment for invoice INV-2026-0042 has cleared.",
		"Paid: Dec 8, 2026, cleared Dec 14\n", "Method: Ledyard Bank ••3307",
		"View receipt: " + params["link"].(string) + "\n\nBank payments carry no fee.\n\nThank you,"} {
		if !strings.Contains(got.Text, want) {
			t.Fatalf("%q is not in %q", want, got.Text)
		}
	}
	for _, want := range []string{"Dec 8, 2026, cleared Dec 14</td>", ">Bank payments carry no fee.</p>"} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("%q is not in the HTML %q", want, got.HTML)
		}
	}
	plain, err := r.Render(t.Context(), "en", TemplateReceipt, samples[TemplateReceipt])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.Text, "cleared") || strings.Contains(plain.HTML, "carry no fee") {
		t.Errorf("a check's receipt says %q", plain.Text)
	}
	// A customer whose fees are waived is told nothing of fees.
	params["fees_off"] = true
	waived, err := r.Render(t.Context(), "en", TemplateReceipt, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(waived.Text, "Paid: Dec 8, 2026, cleared Dec 14\n") || strings.Contains(waived.Text, "fee") ||
		strings.Contains(waived.HTML, "fee") {
		t.Errorf("the receipt of a customer whose fees are waived says %q", waived.Text)
	}
}

// A reminder to a customer whose autopay pays their subscription says so,
// naming the method, and that the invoice is not, so it is paid by the ways
// it can be paid online, with the fees Settings sets, as the drawing's
// reminder does; without the ways, it says nothing of autopay.
func TestTheReminderOfACustomerOnAutopay(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	const pays = "Your subscription is paid by autopay with Visa ••4242. This invoice is not, so it is paid here: by "
	tests := []struct {
		name   string
		paying map[string]any
		said   string
	}{
		{"every way, with fees", map[string]any{
			"card": true, "paypal": true, "bank": true, "fee": "3%", "paypal_fee": "3.5%",
		}, pays + "card (a 3% fee is added), PayPal (a 3.5% fee) or bank account (no fee)."},
		{"a card with no fee, or a bank account", map[string]any{
			"card": true, "paypal": false, "bank": true, "fee": "", "paypal_fee": "",
		}, pays + "card or bank account."},
		{"PayPal alone, with no fee", map[string]any{
			"card": false, "paypal": true, "bank": false, "fee": "", "paypal_fee": "",
		}, pays + "PayPal."},
		{"PayPal with a fee, or a bank account", map[string]any{
			"card": false, "paypal": true, "bank": true, "fee": "", "paypal_fee": "2.9% + $0.30",
		}, pays + "PayPal (a 2.9% + $0.30 fee) or bank account (no fee)."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := reminderSample()
			params["paying"], params["autopay"] = tt.paying, "Visa ••4242"
			got, err := r.Render(t.Context(), "en", TemplateReminder, params)
			if err != nil {
				t.Fatal(err)
			}
			if want := "Balance: $1,038.69\n\n" + tt.said + "\n\nPaid already?"; !strings.Contains(got.Text, want) {
				t.Errorf("the text has no %q:\n%s", want, got.Text)
			}
			if want := `<p style="margin:16px 0 0 0;">` + escapeHTML(tt.said) + "</p>"; !strings.Contains(got.HTML, want) {
				t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
			}
		})
	}
	params := reminderSample()
	params["autopay"] = "Visa ••4242"
	got, err := r.Render(t.Context(), "en", TemplateReminder, params)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Text, "autopay") {
		t.Errorf("a reminder of an invoice that cannot be paid online says %q", got.Text)
	}
}

// An email to a customer that the portal's Emails page reaches links to it
// from its foot, as Email settings, as the drawing's emails do; one sent
// once for something asked for there and then, as a sign-in link or a
// support code, has no such link, as drawn, nor has an email to staff.
func TestEmailSettingsInTheFoot(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := `<a href="https://billing.fjord.example/emails" style="color:#596074;text-decoration:underline;">` +
		`Email settings</a>`
	for _, name := range templates {
		t.Run(name, func(t *testing.T) {
			got, err := r.Render(t.Context(), "en", name, samples[name])
			if err != nil {
				t.Fatal(err)
			}
			k, _ := KindNamed(name)
			want := k.Customer && !slices.Contains(oneOffKinds, name)
			if has := strings.Contains(got.HTML, link); has != want {
				t.Errorf("links to Email settings: %v, want %v, in %q", has, want, got.HTML)
			}
			if has := strings.Contains(got.Text, "Email settings: https://billing.fjord.example/emails"); has != want {
				t.Errorf("the text links to Email settings: %v, want %v, in %q", has, want, got.Text)
			}
		})
	}
}

// The receipt of a payment autopay made says so beside how it was paid, and
// the day autopay next charges an invoice the same way, as the drawing's
// does: in one paragraph with a bank payment's carrying no fee, or in its
// own. With nothing to come it says only that autopay made it.
func TestTheReceiptOfAPaymentAutopayMade(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := receiptSample()["link"].(string)
	next := "Autopay pays your next invoice the same way, on January 1, 2027."
	tests := []struct {
		name   string
		params map[string]any
		text   []string
		html   string
	}{
		{"by card", map[string]any{"method": "Visa ••4242", "autopay": true, "autopay_next": "January 1, 2027"},
			[]string{"Method: Visa ••4242 · autopay\n", "View receipt: " + link + "\n\n" + next + "\n\nThank you,"},
			">" + next + "</p>"},
		{"from a bank account", map[string]any{
			"method": "Ledyard Bank ••3307", "cleared": "Dec 14", "autopay": true, "autopay_next": "January 1, 2027",
		}, []string{"Method: Ledyard Bank ••3307 · autopay\n", "View receipt: " + link +
			"\n\nBank payments carry no fee. " + next + "\n\nThank you,"}, ">Bank payments carry no fee. " + next + "</p>"},
		{"from a bank account, fees waived", map[string]any{
			"method": "Ledyard Bank ••3307", "cleared": "Dec 14", "fees_off": true, "autopay": true,
			"autopay_next": "January 1, 2027",
		}, []string{"View receipt: " + link + "\n\n" + next + "\n\nThank you,"}, ">" + next + "</p>"},
		{"with nothing to come", map[string]any{"method": "Visa ••4242", "autopay": true},
			[]string{"Method: Visa ••4242 · autopay\n", "View receipt: " + link + "\n\nThank you,"},
			"Visa ••4242 · autopay</td>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := maps.Clone(samples[TemplateReceipt])
			maps.Copy(params, tt.params)
			got, err := r.Render(t.Context(), "en", TemplateReceipt, params)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.text {
				if !strings.Contains(got.Text, want) {
					t.Errorf("%q is not in %q", want, got.Text)
				}
			}
			if !strings.Contains(got.HTML, tt.html) {
				t.Errorf("%q is not in the HTML %q", tt.html, got.HTML)
			}
			if _, ok := tt.params["fees_off"]; ok && strings.Contains(got.Text, "fee") {
				t.Errorf("the receipt of a customer whose fees are waived says %q", got.Text)
			}
		})
	}
	plain, err := r.Render(t.Context(), "en", TemplateReceipt, samples[TemplateReceipt])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.Text, "autopay") || strings.Contains(plain.Text, "Autopay") {
		t.Errorf("a check's receipt says %q", plain.Text)
	}
}

// A receipt for a payment that came to more than its invoices owed says what
// of it was kept as account credit, among its facts and in a sentence of its
// own; one for a payment that went to no invoice at all names none, and says
// all of it was.
func TestTheReceiptOfAccountCredit(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := maps.Clone(samples[TemplateReceipt])
	params["amount"], params["credit"] = "$1,113.69", "$75.00"
	got, err := r.Render(t.Context(), "en", TemplateReceipt, params)
	if err != nil {
		t.Fatal(err)
	}
	said := "of it is kept as credit on your account, and comes off your next invoice on its own."
	if want := "Left to pay: $0.00\nAccount credit: $75.00\n\n$75.00 " + said + "\n\nView receipt:"; !strings.Contains(got.Text, want) {
		t.Fatalf("%q is not in %q", want, got.Text)
	}
	for _, want := range []string{">Left to pay</td>", ">Account credit</td>", ">$75.00 " + said + "</p>"} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("%q is not in the HTML %q", want, got.HTML)
		}
	}

	all := maps.Clone(samples[TemplateReceipt])
	delete(all, "invoice")
	delete(all, "left")
	all["numbers"], all["amount"], all["credit"] = []any{}, "$500.00", "$500.00"
	got, err = r.Render(t.Context(), "en", TemplateReceipt, all)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Your payment has been received.",
		"Method: Check 10482\nAccount credit: $500.00\n\nIt is kept as credit on your account, and comes off your " +
			"next invoice on its own.\n\nView receipt:"} {
		if !strings.Contains(got.Text, want) {
			t.Fatalf("%q is not in %q", want, got.Text)
		}
	}
	if strings.Contains(got.Text, "Invoice:") || strings.Contains(got.Text, "Left to pay") ||
		strings.Contains(got.HTML, ">Invoice</td>") || strings.Contains(got.HTML, "Left to pay") ||
		!strings.Contains(got.HTML, ">Account credit</td>") ||
		!strings.Contains(got.HTML, ">It is kept as credit on your account, and comes off your next invoice on its own.</p>") {
		t.Errorf("the receipt of a payment for no invoice says %q", got.Text)
	}
}

// A receipt for a payment whose left over staff marked to give back says
// that, among its facts and in a sentence of its own, in place of account
// credit; one for a payment that went to no invoice at all says all of it is.
func TestTheReceiptOfMoneyToGiveBack(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := maps.Clone(samples[TemplateReceipt])
	params["amount"], params["give_back"] = "$1,113.69", "$75.00"
	got, err := r.Render(t.Context(), "en", TemplateReceipt, params)
	if err != nil {
		t.Fatal(err)
	}
	said := "of it is more than was owed, and is to be given back to you."
	if want := "Left to pay: $0.00\nTo be given back: $75.00\n\n$75.00 " + said + "\n\nView receipt:"; !strings.Contains(got.Text, want) {
		t.Fatalf("%q is not in %q", want, got.Text)
	}
	for _, want := range []string{">Left to pay</td>", ">To be given back</td>", ">$75.00 " + said + "</p>"} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("%q is not in the HTML %q", want, got.HTML)
		}
	}
	if strings.Contains(got.Text, "credit") || strings.Contains(got.HTML, "credit") {
		t.Errorf("the receipt of money to give back speaks of credit: %q", got.Text)
	}

	all := maps.Clone(samples[TemplateReceipt])
	delete(all, "invoice")
	delete(all, "left")
	all["numbers"], all["amount"], all["give_back"] = []any{}, "$500.00", "$500.00"
	got, err = r.Render(t.Context(), "en", TemplateReceipt, all)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Method: Check 10482\nTo be given back: $500.00\n\nIt is to be given back to you.\n\nView receipt:"; !strings.Contains(got.Text, want) {
		t.Fatalf("%q is not in %q", want, got.Text)
	}
	if !strings.Contains(got.HTML, ">To be given back</td>") || !strings.Contains(got.HTML, ">It is to be given back to you.</p>") ||
		strings.Contains(got.HTML, "Left to pay") {
		t.Errorf("the receipt of a payment for no invoice says %q", got.HTML)
	}
}

// A bank payment's start says it is on its way: the invoices it is for, what
// it came to and the facts of it, and the day it should clear by, in the
// drawing's words; a payment shared between invoices names each. It opens
// nothing: its receipt follows once it clears.
func TestABankPaymentStarted(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateBankStarted, samples[TemplateBankStarted])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Payment received: pending until your bank clears it" {
		t.Fatalf("subject %q", got.Subject)
	}
	for _, want := range []string{"Payment on its way.", "Hi Rosa,",
		"Your bank payment for invoice INV-2026-0441 has started.", "$1,250.00", "Payment: PAY-2026-0416",
		"Started: Dec 4, 2026", "From: Ledyard Bank ••3307", "Invoice: INV-2026-0441 · Bread and pastry, December",
		"Should clear by: Dec 10, 2026",
		"A bank payment takes about four business days. This one should clear by Thursday, December 10. Until then " +
			"your invoice shows it as clearing, and nothing more is due. The receipt comes when it clears; if the " +
			"bank turns it down, we email you.",
		"You get this because you are a billing contact for Bluebird Bakery, and a bank payment for it was started " +
			"at billing.fjord.example."} {
		if !strings.Contains(got.Text, want) || !strings.Contains(got.HTML, strings.SplitN(want, ": ", 2)[0]) {
			t.Fatalf("%q is not in %q", want, got.Text)
		}
	}
	// It opens nothing: its one link is the foot's, to the portal's Emails
	// page.
	if !strings.Contains(got.HTML, ">Should clear by</td>") || strings.Count(got.HTML, "<a ") != 1 ||
		!strings.Contains(got.HTML, `<a href="https://billing.fjord.example/emails" style="color:#596074;`+
			`text-decoration:underline;">Email settings</a>`) {
		t.Fatalf("the HTML is %q", got.HTML)
	}
	params := maps.Clone(samples[TemplateBankStarted])
	params["first"], params["several"] = "", true
	params["numbers"], params["invoice"] = []any{"INV-2026-0441", "INV-2026-0442"}, "INV-2026-0441, INV-2026-0442"
	several, err := r.Render(t.Context(), "en", TemplateBankStarted, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Hello,", "Your bank payment for invoices INV-2026-0441, INV-2026-0442 has started.",
		"Invoices: INV-2026-0441, INV-2026-0442", "Until then your invoices show it as clearing"} {
		if !strings.Contains(several.Text, want) {
			t.Fatalf("%q is not in %q", want, several.Text)
		}
	}
}

// A bank payment's return says the bank returned it, so that what it was for
// is due again: the invoices, what it came to, the facts of it and the bank's
// reason, and a button that opens the invoice, to pay it when it can be paid
// online. A payment shared between invoices names each, and opens none; one
// the bank gave no reason for says none.
func TestABankPaymentReturned(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/i/2f-eFwvFDqmxCAEIC3tpGYF4g"
	got, err := r.Render(t.Context(), "en", TemplateBankReturned, samples[TemplateBankReturned])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Your bank payment was returned" {
		t.Fatalf("subject %q", got.Subject)
	}
	for _, want := range []string{"Payment returned.", "Hi Rosa,",
		"Your bank returned your payment for invoice INV-2026-0441, so the invoice has not been paid and is due again.",
		"$1,250.00", "View and pay invoice: " + link + "\n", "Payment: PAY-2026-0416", "Started: Dec 4, 2026",
		"From: Ledyard Bank ••3307", "Invoice: INV-2026-0441 · Bread and pastry, December",
		"Reason: The account had too little money in it to cover the payment.",
		"If you think your bank should not have returned it, ask your bank first. If you have a question for us, " +
			"reply to this email.",
		"You get this because you are a billing contact for Bluebird Bakery, and a bank payment for it was started " +
			"at billing.fjord.example."} {
		if !strings.Contains(got.Text, want) {
			t.Fatalf("%q is not in %q", want, got.Text)
		}
	}
	for _, want := range []string{">Reason</td>", ">Invoice</td>", `href="` + link + `"`, ">View and pay invoice</a>"} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("%q is not in the HTML %q", want, got.HTML)
		}
	}

	params := maps.Clone(samples[TemplateBankReturned])
	delete(params, "paying")
	shown, err := r.Render(t.Context(), "en", TemplateBankReturned, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shown.Text, "View invoice: "+link+"\n") || !strings.Contains(shown.HTML, ">View invoice</a>") {
		t.Fatalf("not paying online, it says %q", shown.Text)
	}

	params = maps.Clone(samples[TemplateBankReturned])
	delete(params, "link")
	params["first"], params["several"], params["reason"] = "", true, ""
	params["numbers"], params["invoice"] = []any{"INV-2026-0441", "INV-2026-0442"}, "INV-2026-0441, INV-2026-0442"
	several, err := r.Render(t.Context(), "en", TemplateBankReturned, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Hello,", "Your bank returned your payment for invoices INV-2026-0441, " +
		"INV-2026-0442, so the invoices have not been paid and are due again.", "Invoices: INV-2026-0441, INV-2026-0442\n\n"} {
		if !strings.Contains(several.Text, want) {
			t.Fatalf("%q is not in %q", want, several.Text)
		}
	}
	for _, not := range []string{"Reason", "View"} {
		if strings.Contains(several.Text, not) || strings.Contains(several.HTML, not) {
			t.Fatalf("%q is in %q", not, several.Text)
		}
	}
	if !strings.Contains(several.HTML, ">Invoices</td>") || strings.Count(several.HTML, "<a ") != 1 ||
		!strings.Contains(several.HTML, ">Email settings</a>") {
		t.Fatalf("the HTML of several is %q", several.HTML)
	}
}

// The invitation welcomes the contact to the business's billing, says what
// the account is for and how long the link works, and how to sign in after;
// its foot says who invited them, or the business when nobody is named. One
// that somebody at the customer added in the portal says that they did, at
// the customer, rather than at the business. It says a password can be
// added only while the portal takes them.
func TestThePortalInvitation(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/sign-in/link#bG9uZy1yYW5kb20tdG9rZW4"
	got, err := r.Render(t.Context(), "en", TemplatePortalInvite, samples[TemplatePortalInvite])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Welcome to Fjord Works billing" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, ": "+link+"\n") || !strings.Contains(got.HTML, `href="`+link+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Welcome to Fjord Works billing", "Hi Dana,",
			"Fjord Works has set up a billing account for Harbor &", "The link works once, within 7 days.",
			"ask for a new one on the sign-in page", "No password is needed, though you can add one.",
			"Sent because Sam Ortiz at Fjord Works invited you to its billing portal, at billing.fjord.example."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}
	params := maps.Clone(samples[TemplatePortalInvite])
	params["passwords"] = false
	noPasswords, err := r.Render(t.Context(), "en", TemplatePortalInvite, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{noPasswords.Text, noPasswords.HTML} {
		if !strings.Contains(part, "No password is needed.") || strings.Contains(part, "add one") {
			t.Fatalf("with passwords off: %q", part)
		}
	}
	params = maps.Clone(samples[TemplatePortalInvite])
	params["by"], params["first"] = "", ""
	nobody, err := r.Render(t.Context(), "en", TemplatePortalInvite, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(nobody.Text, "Hello,") || !strings.Contains(nobody.Text, "Sent because Fjord Works invited you") {
		t.Fatalf("with nobody named: %q", nobody.Text)
	}

	params = maps.Clone(samples[TemplatePortalInvite])
	params["by"], params["first"], params["added"] = "Dana Whitlock", "Jamie", true
	added, err := r.Render(t.Context(), "en", TemplatePortalInvite, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{added.Text, added.HTML} {
		for _, want := range []string{"Hi Jamie,", "Dana Whitlock added you to the billing account Fjord Works keeps for Harbor &",
			"Sent because Dana Whitlock at Harbor &", "Pine Dental added you to its billing account with Fjord Works, at billing.fjord.example."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
		if strings.Contains(part, "has set up a billing account") || strings.Contains(part, "invited you") {
			t.Fatalf("added by the customer, it still says the business invited them: %q", part)
		}
	}
}

// The invoice email says what is owed and when, leads to the invoice by its
// link, and prints the message as it was typed: its paragraphs apart, and
// the lines of one kept, escaped in the HTML.
func TestTheInvoiceEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := invoiceSample()
	params["message"] = "Hi Dana,\r\n\r\n  Here is <b>invoice</b> INV-2026-0042.\r\nThe second one follows.\n\n\n\nSam  "
	got, err := r.Render(t.Context(), "en", TemplateInvoice, params)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "New invoice: Front desk refresh" {
		t.Errorf("subject %q", got.Subject)
	}
	for _, want := range []string{
		"New invoice from Fjord Works",
		`<p style="margin:0 0 16px 0;">Hi Dana,</p>`,
		`<p style="margin:0 0 16px 0;">Here is &lt;b&gt;invoice&lt;/b&gt; INV-2026-0042.<br>The second one follows.</p>`,
		`<p style="margin:0 0 16px 0;">Sam</p>`,
		"$1,038.69</div>", "Due Wednesday, December 23",
		`href="https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g"`, ">View invoice</a>",
		"INV-2026-0042", "Dec 8, 2026", "Dec 23, 2026",
		"The link opens this invoice only, so it is safe to pass on to whoever pays.",
		"Thank you,<br>Fjord Works",
		"Sent because Fjord Works sent Harbor &amp; Pine Dental an invoice.",
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
		}
	}
	for _, want := range []string{
		"Hi Dana,\n\nHere is <b>invoice</b> INV-2026-0042.\nThe second one follows.\n\nSam\n",
		"$1,038.69\n\nDue Wednesday, December 23",
		"View invoice: https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
		"Invoice: INV-2026-0042\nIssued: Dec 8, 2026\nDue: Dec 23, 2026\nAmount: $1,038.69",
		"Sent because Fjord Works sent Harbor & Pine Dental an invoice.",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text has no %q:\n%s", want, got.Text)
		}
	}
}

// An invoice that account credit paid some of as it was sent says what is
// left to pay, when it is due, and what the credit paid under that; one the
// credit paid all of says so in place of when it is due, with what it came
// to, and offers only to view it.
func TestTheInvoiceEmailAfterAccountCredit(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, c := range []struct {
		name       string
		params     map[string]any
		html, text []string
		neither    []string
	}{
		{
			name:   "some of it",
			params: map[string]any{"amount": "$738.69", "credit": "$300.00"},
			html: []string{
				"$738.69</div>", `<p style="margin:0;">Due Wednesday, December 23</p>`,
				`<p style="margin:4px 0 0 0;">$300.00 of your account credit came off it.</p>`,
			},
			text:    []string{"$738.69\n\nDue Wednesday, December 23\n\n$300.00 of your account credit came off it.\n\nView invoice:"},
			neither: []string{"Paid from your account credit"},
		},
		{
			name:   "all of it",
			params: map[string]any{"amount": "$1,038.69", "credit": "$1,038.69", "by_credit": true},
			html: []string{
				"$1,038.69</div>", `<p style="margin:0;">Paid from your account credit</p>`, ">View invoice</a>",
			},
			text:    []string{"$1,038.69\n\nPaid from your account credit\n\nView invoice:", "Amount: $1,038.69"},
			neither: []string{"Due Wednesday", "came off it"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			params := invoiceSample()
			maps.Copy(params, c.params)
			got, err := r.Render(t.Context(), "en", TemplateInvoice, params)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range c.html {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
				}
			}
			for _, want := range c.text {
				if !strings.Contains(got.Text, want) {
					t.Errorf("the text has no %q:\n%s", want, got.Text)
				}
			}
			for _, not := range c.neither {
				if strings.Contains(got.HTML, not) || strings.Contains(got.Text, not) {
					t.Errorf("it says %q:\n%s\n%s", not, got.HTML, got.Text)
				}
			}
		})
	}
}

// The reminder before the due date says how long is left, the day it is due
// and what it comes to, with the button that opens it and the reassurance
// for whoever has paid; tomorrow and today, which only a reminder sent by
// hand falls on, are said as a person would, and a contact with no name, or
// an invoice with no title, leaves them out.
func TestTheReminderEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateReminder, reminderSample())
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Payment reminder: due in 3 days" {
		t.Errorf("subject %q", got.Subject)
	}
	for _, want := range []string{
		">A reminder: due in 3 days</h1>", `<p style="margin:0 0 16px 0;">Hi Dana,</p>`,
		"Invoice INV-2026-0042, for Front desk refresh, is due on Wednesday, December 23.", "$1,038.69</div>",
		`href="https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g"`, ">View invoice</a>",
		"Paid already? Thank you; it can take a moment to show.", "Thank you,<br>Fjord Works",
		"You get this because you are a billing contact for Harbor &amp; Pine Dental.",
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
		}
	}
	for _, want := range []string{
		"A reminder: due in 3 days\n\nHi Dana,\n\nInvoice INV-2026-0042, for Front desk refresh, is due on Wednesday, December 23.",
		"View invoice: https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
		"Invoice: INV-2026-0042\nDue: Dec 23, 2026\nBalance: $1,038.69",
		"You get this because you are a billing contact for Harbor & Pine Dental.",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text has no %q:\n%s", want, got.Text)
		}
	}

	tomorrow := reminderSample()
	tomorrow["tomorrow"], tomorrow["days"], tomorrow["first"], tomorrow["title"] = true, "1", "", ""
	got, err = r.Render(t.Context(), "en", TemplateReminder, tomorrow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Payment reminder: due tomorrow" || !strings.Contains(got.Text, "A reminder: due tomorrow\n\nHello,\n\n"+
		"Invoice INV-2026-0042 is due on Wednesday, December 23.") {
		t.Errorf("due tomorrow: %q\n%s", got.Subject, got.Text)
	}

	today := reminderSample()
	today["days"] = "0"
	got, err = r.Render(t.Context(), "en", TemplateReminder, today)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Payment reminder: due today" ||
		!strings.Contains(got.Text, "A reminder: due today\n\nHi Dana,\n\n"+
			"Invoice INV-2026-0042, for Front desk refresh, is due today, Wednesday, December 23.") ||
		!strings.Contains(got.HTML, ">A reminder: due today</h1>") ||
		!strings.Contains(got.HTML, "is due today, Wednesday, December 23.</p>") {
		t.Errorf("due today: %q\n%s\n%s", got.Subject, got.Text, got.HTML)
	}
}

// The overdue email says how long ago the invoice was due, yesterday as a
// person would say it, with what to do if something on it is wrong; and,
// shown again, the PDF it carried.
func TestTheOverdueEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateOverdue, overdueSample())
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Overdue: invoice was due Nov 24" {
		t.Errorf("subject %q", got.Subject)
	}
	for _, want := range []string{
		">Your invoice is overdue</h1>", `<p style="margin:0 0 16px 0;">Hi Dana,</p>`,
		"Invoice INV-2026-0042, for Front desk refresh, was due on November 24, 2026, 14 days ago.", "$1,038.69</div>",
		">View invoice</a>", "Was due", "If something on the invoice is wrong, reply to this email and we will put it right.",
		"Thank you,<br>Fjord Works", "You get this because you are a billing contact for Harbor &amp; Pine Dental.",
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
		}
	}
	if strings.Contains(got.HTML, "data-attachment") {
		t.Errorf("an attachment named in an email that carries none:\n%s", got.HTML)
	}
	for _, want := range []string{
		"Your invoice is overdue\n\nHi Dana,\n\nInvoice INV-2026-0042, for Front desk refresh, was due on November 24, 2026, 14 days ago.",
		"Invoice: INV-2026-0042\nWas due: Nov 24, 2026\nBalance: $1,038.69",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text has no %q:\n%s", want, got.Text)
		}
	}

	yesterday := overdueSample()
	yesterday["yesterday"], yesterday["days"], yesterday["title"] = true, "1", ""
	// As See the message shows it, naming its PDF.
	b, err := r.Brand(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got, err = r.write(Shared{Business: r.business(), Brand: b, Language: "en",
		Attached: attachedLine(r.catalog("en"), b.Accent, "INV-2026-0042 Harbor & Pine Dental.pdf", 1)}, TemplateOverdue, yesterday)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Text, "Invoice INV-2026-0042 was due yesterday, November 24, 2026.") ||
		!strings.Contains(got.HTML, ">INV-2026-0042 Harbor &amp; Pine Dental.pdf</a> · PDF, 1 page</p>") {
		t.Errorf("due yesterday, with its PDF:\n%s\n%s", got.Text, got.HTML)
	}
}

// While an invoice can be paid online, its emails' button offers to pay it,
// and the invoice email and the reminder name the ways, a card's fee and
// PayPal's said and a bank account then said to cost nothing; the overdue
// email names none. An email queued before then, with no paying, only shows
// the invoice, and one queued before PayPal was named, with no paypal and no
// paypal_fee, names the ways it did.
func TestTheWaysToPayOnline(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	ways := []struct {
		name   string
		paying map[string]any
		said   string
	}{
		{"by card or from a bank account, with a fee", map[string]any{"card": true, "bank": true, "fee": "3%"},
			"Pay by card (a 3% fee is added) or from a bank account (no fee)."},
		{"with a fee of a percent and an amount", map[string]any{"card": true, "bank": true, "fee": "2.9% + $0.30"},
			"Pay by card (a 2.9% + $0.30 fee is added) or from a bank account (no fee)."},
		{"with no fee", map[string]any{"card": true, "bank": true, "fee": ""}, "Pay by card or from a bank account."},
		{"by card alone, with a fee", map[string]any{"card": true, "bank": false, "fee": "3%"},
			"Pay by card (a 3% fee is added)."},
		{"by card alone", map[string]any{"card": true, "bank": false, "fee": ""}, "Pay by card."},
		{"from a bank account alone", map[string]any{"card": false, "bank": true, "fee": ""}, "Pay from a bank account."},
		{"from a bank account alone, a card's fee set", map[string]any{"card": false, "bank": true, "fee": "3%"},
			"Pay from a bank account (no fee)."},
		{"by card, with PayPal or from a bank account, each fee said", map[string]any{
			"card": true, "paypal": true, "bank": true, "fee": "3%", "paypal_fee": "3.49% + $0.49",
		}, "Pay by card (a 3% fee is added), with PayPal (a 3.49% + $0.49 fee) or from a bank account (no fee)."},
		{"by card, with PayPal or from a bank account, no fee", map[string]any{
			"card": true, "paypal": true, "bank": true, "fee": "", "paypal_fee": "",
		}, "Pay by card, with PayPal or from a bank account."},
		{"by card or with PayPal, PayPal's fee alone", map[string]any{
			"card": true, "paypal": true, "bank": false, "fee": "", "paypal_fee": "3.5%",
		}, "Pay by card or with PayPal (a 3.5% fee)."},
		{"with PayPal or from a bank account, PayPal's fee alone", map[string]any{
			"card": false, "paypal": true, "bank": true, "fee": "", "paypal_fee": "3.5%",
		}, "Pay with PayPal (a 3.5% fee) or from a bank account (no fee)."},
		{"with PayPal alone", map[string]any{
			"card": false, "paypal": true, "bank": false, "fee": "3%", "paypal_fee": "",
		}, "Pay with PayPal."},
	}
	for _, w := range ways {
		t.Run("the invoice email "+w.name, func(t *testing.T) {
			params := invoiceSample()
			params["paying"] = w.paying
			got, err := r.Render(t.Context(), "en", TemplateInvoice, params)
			if err != nil {
				t.Fatal(err)
			}
			link := "The link opens this invoice only, so it is safe to pass on to whoever pays."
			if want := ">View and pay invoice</a>"; !strings.Contains(got.HTML, want) {
				t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
			}
			if want := `<p style="margin:16px 0 16px 0;">` + escapeHTML(w.said) + " " + link + "</p>"; !strings.Contains(got.HTML, want) {
				t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
			}
			for _, want := range []string{
				"View and pay invoice: https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
				"Amount: $1,038.69\n\n" + w.said + " " + link + "\n\nThank you,",
			} {
				if !strings.Contains(got.Text, want) {
					t.Errorf("the text has no %q:\n%s", want, got.Text)
				}
			}
		})
		t.Run("the reminder "+w.name, func(t *testing.T) {
			params := reminderSample()
			params["paying"] = w.paying
			got, err := r.Render(t.Context(), "en", TemplateReminder, params)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				">View and pay invoice</a>",
				`<p style="margin:16px 0 0 0;">` + escapeHTML(w.said) + "</p>\n" +
					`<p style="margin:16px 0 16px 0;">Paid already? Thank you; it can take a moment to show.</p>`,
			} {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
				}
			}
			for _, want := range []string{
				"View and pay invoice: https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
				"Balance: $1,038.69\n\n" + w.said + "\n\nPaid already? Thank you; it can take a moment to show.",
			} {
				if !strings.Contains(got.Text, want) {
					t.Errorf("the text has no %q:\n%s", want, got.Text)
				}
			}
		})
	}

	t.Run("the overdue email", func(t *testing.T) {
		params := overdueSample()
		params["paying"] = ways[0].paying
		got, err := r.Render(t.Context(), "en", TemplateOverdue, params)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.HTML, ">View and pay invoice</a>") ||
			!strings.Contains(got.Text, "View and pay invoice: https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g") {
			t.Errorf("no View and pay invoice:\n%s\n%s", got.Text, got.HTML)
		}
		if strings.Contains(got.HTML, "Pay by") || strings.Contains(got.Text, "Pay by") {
			t.Errorf("the overdue email names the ways:\n%s\n%s", got.Text, got.HTML)
		}
	})

	for _, name := range []string{TemplateInvoice, TemplateReminder, TemplateOverdue} {
		t.Run("the "+name+" email with no paying", func(t *testing.T) {
			got, err := r.Render(t.Context(), "en", name, samples[name])
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got.HTML, ">View invoice</a>") || !strings.Contains(got.Text, "View invoice: ") {
				t.Errorf("no View invoice:\n%s\n%s", got.Text, got.HTML)
			}
			for _, part := range []string{got.Text, got.HTML} {
				if strings.Contains(part, "pay invoice") || strings.Contains(part, "Pay by") || strings.Contains(part, "Pay from") {
					t.Errorf("an email that cannot be paid online offers it:\n%s", part)
				}
			}
		})
	}
}

// escapeHTML is words as an email's HTML writes them.
func escapeHTML(words string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "+", "&#43;").Replace(words)
}

// What the invoice email offers to be changed is written by its template:
// the subject, by the title or else by the number and the business; and the
// message, to the contact by their first name, or to nobody in particular.
func TestTheInvoiceEmailsDefaults(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	tests := []struct {
		name, title, first, subject, message string
	}{
		{"with a title and a contact", "Front desk refresh", "Dana", "New invoice: Front desk refresh",
			"Hi Dana,\n\nHere is invoice INV-2026-0042, for Front desk refresh."},
		{"with neither", "", "", "New invoice INV-2026-0042 from Fjord Works", "Hello,\n\nHere is invoice INV-2026-0042."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := map[string]any{"title": tt.title, "first": tt.first, "number": "INV-2026-0042"}
			if got, err := r.Block("en", TemplateInvoice, "default_subject", params); err != nil || got != tt.subject {
				t.Errorf("default_subject = %q, %v; want %q", got, err, tt.subject)
			}
			if got, err := r.Block("en", TemplateInvoice, "default_message", params); err != nil || got != tt.message {
				t.Errorf("default_message = %q, %v; want %q", got, err, tt.message)
			}
		})
	}
	if _, err := r.Block("en", "no_such_email", "default_subject", nil); err == nil || !strings.Contains(err.Error(), "no email template") {
		t.Errorf("a block of no template = %v, want it refused", err)
	}
	if _, err := r.Block("en", TemplateInvoice, "no_such_block", nil); err == nil || !strings.Contains(err.Error(), "has no no_such_block") {
		t.Errorf("a block the template has not = %v, want it refused", err)
	}
	if got, err := r.Block("en", TemplateInvoice, "run_subject", map[string]any{"month": "December"}); err != nil ||
		got != "Your December invoice" {
		t.Errorf("run_subject = %q, %v", got, err)
	}
	if _, err := r.Block("en", TemplateReceipt, "run_subject", nil); err == nil {
		t.Errorf("the run subject of a receipt = %v, want it refused", err)
	}
}

// subjectsWith is the embedded subjects in English, with change made to
// them: a subject that is "" is taken out.
func subjectsWith(t *testing.T, change map[string]string) string {
	t.Helper()
	b, err := fs.ReadFile(templateFiles, "templates/en/subjects.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects map[string]string
	if err := json.Unmarshal(b, &subjects); err != nil {
		t.Fatal(err)
	}
	for name, subject := range change {
		if subject == "" {
			delete(subjects, name)
			continue
		}
		subjects[name] = subject
	}
	b, err = json.Marshal(subjects)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A template, a subject or a catalog of words that is missing, cannot be
// read, or does not pass the checks stops the server at startup, saying
// which: not the first time somebody needs that email.
func TestABrokenTemplateStopsTheServer(t *testing.T) {
	// The embedded templates are what the others are made from, so they must
	// pass as they are.
	rendererOver(t, templatesWith(t, nil))

	tests := []struct {
		name   string
		change map[string]string
		says   string
	}{
		{"a catalog that is not JSON", map[string]string{"words/en.json": "{"}, "read words/en.json: "},
		{"no catalog in English", map[string]string{"words/en.json": "", "words/fr.json": "{}"},
			"no catalog of the emails' words in English"},
		{"no subjects", map[string]string{"templates/en/subjects.json": ""}, "read the emails' subjects in en: "},
		{"subjects that are not JSON", map[string]string{"templates/en/subjects.json": "["},
			"read the emails' subjects in en: "},
		{"an email missing", map[string]string{"templates/en/password_reset.html": ""},
			"read the password_reset email in en: "},
		{"an email that does not pass", map[string]string{"templates/en/test.html": "<p>{{test.nothing}}</p>"},
			"the test email in en: "},
		{"an email with no subject", map[string]string{"templates/en/subjects.json": subjectsWith(t, map[string]string{"test": ""})},
			"the test email in en has no subject"},
		{"a subject that does not pass", map[string]string{
			"templates/en/subjects.json": subjectsWith(t, map[string]string{"test": "A test {{test.nothing}}"})},
			"the test email's subject in en: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := rendererFrom(templatesWith(t, tt.change))
			if err == nil || !strings.HasPrefix(err.Error(), tt.says) || r != nil {
				t.Fatalf("got %v, %v; want it refused, saying %q", r, err, tt.says)
			}
		})
	}

	// A catalog that is there but cannot be read: here, a folder by its
	// name.
	fsys := templatesWith(t, nil)
	fsys["words/fr.json"] = &fstest.MapFile{Mode: fs.ModeDir}
	if _, err := rendererFrom(fsys); err == nil ||
		!strings.HasPrefix(err.Error(), "read words/fr.json: ") {
		t.Fatalf("a catalog that cannot be read: %v", err)
	}
}

// A sentence the catalog lacks is said as its key, so that it shows rather
// than vanishes; a language with no catalog is written in English's words.
func TestTheCatalog(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	c := r.catalog("en")
	if got := c.t("no.such.sentence", "name", "x"); got != "no.such.sentence" {
		t.Errorf("a sentence the catalog lacks = %q", got)
	}
	if got := c.t("invoice.run_subject", "month", "{month}"); got != "Your {month} invoice" {
		t.Errorf("a value with a {name} of its own = %q", got)
	}
	if got := r.catalog("sv").words["invoice.run_subject"]; got != c.words["invoice.run_subject"] {
		t.Errorf("a language with no catalog = %q", got)
	}
	for _, tt := range []struct {
		items []string
		want  string
	}{
		{nil, ""},
		{[]string{"a card"}, "a card"},
		{[]string{"card", "bank account"}, "card or bank account"},
		{[]string{"card", "bank account", "PayPal account"}, "card, bank account or PayPal account"},
	} {
		if got := c.or(tt.items); got != tt.want {
			t.Errorf("or(%q) = %q, want %q", tt.items, got, tt.want)
		}
	}
}

// Every language BillCycle writes in has the emails' sentences, subjects and
// templates, which say what English's say, with the same variables in them:
// one a language leaves out, as its grammar may, is listed, and one the
// English does not have is refused, since nothing would fill it in.
func TestEveryLanguagesEmails(t *testing.T) {
	sentences := func(t *testing.T, lang string) map[string]string {
		b, err := templateFiles.ReadFile("words/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var tree map[string]any
		if err := json.Unmarshal(b, &tree); err != nil {
			t.Fatal(err)
		}
		c := catalog{words: map[string]string{}}
		c.flatten("", tree)
		return c.words
	}
	subjects := func(t *testing.T, lang string) map[string]string {
		b, err := templateFiles.ReadFile("templates/" + lang + "/subjects.json")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	template := func(t *testing.T, lang, name string) string {
		b, err := templateFiles.ReadFile("templates/" + lang + "/" + name + ".html")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	variable := regexp.MustCompile(`\{\{[^}]+\}\}`)
	for _, lang := range utils.Languages()[1:] {
		t.Run(lang, func(t *testing.T) {
			testsupport.Translated(t, lang, sentences(t, "en"), sentences(t, lang))
			theirs, english := subjects(t, lang), subjects(t, "en")
			for _, name := range templates {
				texts := map[string][2]string{"subject": {theirs[name], english[name]},
					"template": {template(t, lang, name), template(t, "en", name)}}
				for part, text := range texts {
					got, want := variable.FindAllString(text[0], -1), variable.FindAllString(text[1], -1)
					for _, v := range got {
						if !slices.Contains(want, v) {
							t.Errorf("the %s of %s has %s, which the English has not", part, name, v)
						}
					}
					for _, v := range want {
						if !slices.Contains(got, v) {
							t.Logf("the %s of %s leaves out %s", part, name, v)
						}
					}
					if text[0] == "" {
						t.Errorf("the %s of %s is empty", part, name)
					}
				}
			}
		})
	}
}

// Every sentence the code asks the catalog for by its key is in English's,
// so that none is ever said as its key: each key written out in a call of
// the catalog's t or count, or of a fill's why or counted.
func TestEverySentenceIsInTheCatalog(t *testing.T) {
	c := newRenderer(t, fjordWorks()).catalog("en")
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	asked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := goparser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || !slices.Contains([]string{"t", "why", "count", "counted"}, sel.Sel.Name) {
				return true
			}
			// What counts names how many first, and a fill's counted the
			// param that holds them.
			arg := call.Args[0]
			if sel := call.Fun.(*ast.SelectorExpr); strings.HasPrefix(sel.Sel.Name, "count") && len(call.Args) > 1 {
				arg = call.Args[1]
			}
			lit, ok := arg.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			asked++
			if _, ok := c.words[key]; !ok {
				t.Errorf("%s: %q is not in the catalog", fset.Position(lit.Pos()), key)
			}
			return true
		})
	}
	if asked == 0 {
		t.Fatal("no sentence asked for: the test reads no code")
	}
}

// A param is set as a template's section takes it: there, true, not empty,
// not zero, and a list or set with something in it.
func TestTruth(t *testing.T) {
	tests := []struct {
		name string
		v    any
		want bool
	}{
		{"nothing", nil, false},
		{"false", false, false},
		{"true", true, true},
		{"no words", "", false},
		{"words", "Visa", true},
		{"zero, from JSON", 0.0, false},
		{"a number, from JSON", 2.5, true},
		{"zero", 0, false},
		{"a number", 3, true},
		{"an empty list, from JSON", []any{}, false},
		{"a list, from JSON", []any{"INV-1"}, true},
		{"an empty list", []string{}, false},
		{"a list", []string{"INV-1"}, true},
		{"an empty set", map[string]any{}, false},
		{"a set", map[string]any{"a": 1}, true},
		{"no rows", []map[string]any{}, false},
		{"rows", []map[string]any{{}}, true},
		{"anything else", struct{}{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truth(tt.v); got != tt.want {
				t.Errorf("truth(%#v) = %v, want %v", tt.v, got, tt.want)
			}
		})
	}
}

// A length in minutes is written as a sentence says it: whole hours in
// hours, one of them as "an hour", and a param that is no number of minutes
// as it is.
func TestALengthInWords(t *testing.T) {
	c := newRenderer(t, fjordWorks()).catalog("en")
	tests := []struct {
		name    string
		minutes any
		want    string
	}{
		{"fifteen", 15, "15 minutes"},
		{"thirty, from JSON", 30.0, "30 minutes"},
		{"one", 1, "1 minute"},
		{"ninety", 90, "90 minutes"},
		{"sixty", 60, "an hour"},
		{"sixty, from JSON", 60.0, "an hour"},
		{"four hours", 240, "4 hours"},
		{"nothing", nil, ""},
		{"no number", "soon", "soon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fill{p: map[string]any{"minutes": tt.minutes}, c: c, v: Values{}}
			if got := f.length("minutes"); got != tt.want {
				t.Errorf("length(%#v) = %q, want %q", tt.minutes, got, tt.want)
			}
		})
	}
}

// A customer told of a run skipped hears which month, and when the next is;
// one told of an end, whether it has ended or ends with an invoice to come;
// and one told of a new amount, what it was and from when.
func TestASubscriptionSkippedOrEnded(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	ended := maps.Clone(samples[TemplateSubscriptionEnded])
	delete(ended, "last")
	ended["ended"] = "Dec 8, 2026"
	tests := []struct {
		name     string
		template string
		params   map[string]any
		subject  string
		says     []string
	}{
		{"skipped", TemplateSubscriptionSkipped, samples[TemplateSubscriptionSkipped], "Your January invoice is skipped",
			[]string{"No invoice for January.", "Hi Dana,", "We are skipping the January invoice for Managed IT & " +
				"website care: none is made on Jan 1, 2027, so there is nothing to pay for it.",
				"Next invoice Feb 1, 2027"}},
		{"ending", TemplateSubscriptionEnded, samples[TemplateSubscriptionEnded], "Your subscription is ending",
			[]string{"Managed IT & website care ends with its invoice on Jan 1, 2027, the last we make for it.",
				"Last invoice Jan 1, 2027", "which has a subscription"}},
		{"ended", TemplateSubscriptionEnded, ended, "Your subscription has ended",
			[]string{"Managed IT & website care has ended, and we make no more invoices for it.",
				"Ended Dec 8, 2026", "Invoices already sent stay as they are", "which had a subscription"}},
		{"a new amount", TemplateSubscriptionAmount, samples[TemplateSubscriptionAmount],
			"Website care changes to $85.00 a month",
			[]string{"Your subscription is changing.", "Hi Dana,", "From its invoice on Jan 1, 2027, Website care is " +
				"$85.00 a month, where it was $79.00 a month. Invoices already sent stay as they are.",
				"Each amount is before any tax.", "which has a subscription"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Render(t.Context(), "en", tt.template, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != tt.subject {
				t.Errorf("subject %q, want %q", got.Subject, tt.subject)
			}
			for _, want := range tt.says {
				if !strings.Contains(got.Text, want) || !strings.Contains(got.HTML, html.EscapeString(want)) {
					t.Errorf("it does not say %q:\n%s", want, got.Text)
				}
			}
		})
	}
}

// A customer's contact told autopay is on hears what it charges and when,
// and keeps the words they agreed to; one who moved it or changed its day
// hears that.
func TestAutopayIsOn(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	moved := maps.Clone(samples[TemplateAutopayOn])
	moved["change"], moved["method"] = "moved", "Ledyard Bank ••3307"
	day := maps.Clone(samples[TemplateAutopayOn])
	day["change"], day["when"] = "day", "due"
	issued := maps.Clone(day)
	issued["when"] = "issued"
	byCode := maps.Clone(samples[TemplateAutopayOn])
	byCode["how"], byCode["staff"] = "support_code", "Sam Ortiz"
	tests := []struct {
		name    string
		params  map[string]any
		subject string
		says    []string
	}{
		{"turned on", samples[TemplateAutopayOn], "Autopay is on for your subscription",
			[]string{"Autopay is on.", "Hi Dana,", "Visa ••4242 now pays each of your subscription invoices by " +
				"itself, on the day it is issued. Nothing was charged when you turned it on.",
				"What you agreed to", "You let Fjord Works charge Visa ••4242 for each of your subscription invoices " +
					"on the day it is issued.", "A 3% card fee is added to each card payment.",
				"the account owner for Harbor & Pine Dental"}},
		{"moved", moved, "Autopay now charges Ledyard Bank ••3307",
			[]string{"Autopay now charges Ledyard Bank ••3307.", "Nothing was charged when you moved it."}},
		{"to the due date", day, "Autopay now charges on each invoice's due date",
			[]string{"Autopay's charge day has changed.", "by itself, on its due date.",
				"Nothing was charged when you changed it.", "Each invoice's due date"}},
		{"to the issue date", issued, "Autopay now charges on the day each invoice is issued",
			[]string{"The day each invoice is issued"}},
		{"with a support code", byCode, "Autopay is on for your subscription",
			[]string{"Sam Ortiz turned it on with the support code you read them. Nothing was charged.",
				"and you read a support code to Sam Ortiz to turn autopay on."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Render(t.Context(), "en", TemplateAutopayOn, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != tt.subject {
				t.Errorf("subject %q, want %q", got.Subject, tt.subject)
			}
			for _, want := range tt.says {
				// The template's own words are written as they are, and what
				// it is given escaped, so the HTML may have either.
				inHTML := strings.Contains(got.HTML, want) || strings.Contains(got.HTML, html.EscapeString(want))
				if !strings.Contains(got.Text, want) || !inHTML {
					t.Errorf("it does not say %q:\n%s", want, got.Text)
				}
			}
		})
	}
}

// The account owner asked for a support code reads it, with how long it
// works and who asked for it, and is told to read it only to staff they
// asked. The code is never kept with the email, and the email shown again
// says dots in its place.
func TestTheSupportCodeEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateSupportCode, samples[TemplateSupportCode])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Your support code" {
		t.Errorf("subject %q", got.Subject)
	}
	for _, want := range []string{
		"Hi Elena,", "Fjord Works staff asked to turn on autopay for Juniper Ridge Veterinary. If you asked them to, " +
			"read them this code:", "481 207", "It works once, for 30 minutes, until 11:08 AM.", "Turning on autopay",
		"Sam Ortiz", "11:08 AM, Dec 5", "Read it only to Fjord Works staff, and only if you asked them to turn on " +
			"autopay. If you did not ask, ignore this email: nothing changes without the code.",
		"Sent because Fjord Works staff asked for a support code for this account, at billing.fjord.example.",
	} {
		if !strings.Contains(got.Text, want) || !strings.Contains(got.HTML, want) {
			t.Errorf("it does not say %q:\n%s", want, got.Text)
		}
	}
	if k := kept(TemplateSupportCode, samples[TemplateSupportCode]); k["code"] != nil || k["customer"] == nil {
		t.Errorf("kept %v, want everything but the code", k)
	}
	if standIn("code") != "••• •••" || standIn("link") != "#" {
		t.Errorf("stand-ins %q and %q", standIn("code"), standIn("link"))
	}
}

func TestParagraphs(t *testing.T) {
	tests := []struct {
		text string
		want [][]string
	}{
		{"", nil},
		{"  \n \n", nil},
		{"One line", [][]string{{"One line"}}},
		{"Hi,\n\nTwo\nlines\n\n\nThree", [][]string{{"Hi,"}, {"Two", "lines"}, {"Three"}}},
		{"\r\nKept\r\napart\r\n", [][]string{{"Kept", "apart"}}},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got := paragraphs(tt.text)
			if len(got) != len(tt.want) {
				t.Fatalf("paragraphs(%q) = %q, want %q", tt.text, got, tt.want)
			}
			for i := range got {
				if strings.Join(got[i], "|") != strings.Join(tt.want[i], "|") {
					t.Fatalf("paragraphs(%q) = %q, want %q", tt.text, got, tt.want)
				}
			}
		})
	}
}

// The email that tells a customer the subscription they cancelled is: when
// it ends, what it leaves owed, their reason, and Keep my subscription, which
// opens it in the portal; with nothing owed and no reason, the facts leave
// them out.
func TestTheSubscriptionCancelledEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	page := "https://billing.fjord.example/subscriptions/28"
	got, err := r.Render(t.Context(), "en", TemplateSubscriptionCancelled, samples[TemplateSubscriptionCancelled])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Your subscription is cancelled: it ends Dec 31" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, "Keep my subscription: "+page+"\n") || !strings.Contains(got.HTML, `href="`+page+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Your subscription is cancelled", "Hi Ivy,",
			"As you asked, Online store hosting is cancelled. It runs to the end of the time you have been billed " +
				"for, then ends.", "Ends Dec 31",
			"which is still to pay by Wednesday, December 16.", "Online store hosting, $125.00 a month",
			"Dec 4, 2026, by Ivy Carter", "Closing the online shop after the holidays",
			"INV-2026-0421, $125.00, due Dec 16",
			"Changed your mind? You can keep it, as it was, any time until Thursday, December 31.",
			"You will be asked to sign in.",
			"You get this because you are a billing contact for Wildflower Florist, whose subscription with " +
				"Fjord Works"} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}
	if !strings.Contains(got.Text, "No more invoices or charges after December’s, which") ||
		!strings.Contains(got.HTML, "No more invoices or charges after December’s, which") {
		t.Fatalf("the last invoice is not named: %q", got.Text)
	}

	params := maps.Clone(samples[TemplateSubscriptionCancelled])
	params["owed"], params["reason"], params["last_month"], params["link"] = false, "", "", ""
	paid, err := r.Render(t.Context(), "en", TemplateSubscriptionCancelled, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{paid.Text, paid.HTML} {
		if !strings.Contains(part, "No more invoices or charges after that.") || strings.Contains(part, "Still to pay") ||
			strings.Contains(part, "reason") || strings.Contains(part, "Keep my subscription") {
			t.Fatalf("nothing owed, no reason and no page: %q", part)
		}
	}
	// All paid, it ends with the day it ends, whichever month it last
	// billed; and owed for an invoice of no month, it names none.
	for _, c := range []struct {
		name  string
		owed  bool
		month string
	}{
		{"all paid", false, "December"},
		{"owed, of no month", true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			params["owed"], params["last_month"] = c.owed, c.month
			got, err := r.Render(t.Context(), "en", TemplateSubscriptionCancelled, params)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got.Text, "\nNo more invoices or charges after that.\n") {
				t.Errorf("it says %q", got.Text)
			}
		})
	}
}

// The email that tells staff a customer cancelled: who, when, when it ends,
// their reason in quotes and what is still open, with the subscription's page
// in admin, and why it came to the address it did.
func TestTheSubscriptionCancelledEmailToStaff(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	page := "https://billing.fjord.example/admin/subscriptions/28"
	got, err := r.Render(t.Context(), "en", TemplateSubscriptionCancelledStaff,
		samples[TemplateSubscriptionCancelledStaff])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Wildflower Florist cancelled their subscription" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, "Open the subscription: "+page+"\n") || !strings.Contains(got.HTML, `href="`+page+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{
			"Ivy Carter cancelled Online store hosting in the portal on Friday, December 4 at 7:12 PM. It runs to " +
				"December 31, 2026, then ends: no January invoice is made.",
			"“Closing the online shop after the holidays”", "INV-2026-0421, $125.00, due Dec 16",
			"Nothing needs doing. Until Dec 31 the customer can keep it from the portal",
			"BillCycle for Fjord Works · Sent because Fjord Works, at billing.fjord.example, tells staff when a " +
				"customer cancels a subscription; Settings › Customer portal says where."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}

	// Sent to the one address Settings › Customer portal names, it says so
	// at its foot, as the drawing does, without the business's address.
	at := maps.Clone(samples[TemplateSubscriptionCancelledStaff])
	at["told_at"] = "billing@fjord.example"
	named, err := r.Render(t.Context(), "en", TemplateSubscriptionCancelledStaff, at)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{named.Text, named.HTML} {
		if !strings.Contains(part, "BillCycle for Fjord Works · Sent to billing@fjord.example, the address Settings › "+
			"Customer portal names for cancellations.") || strings.Contains(part, "200 Main Street") {
			t.Fatalf("sent to the address named: %q", part)
		}
	}

	params := maps.Clone(samples[TemplateSubscriptionCancelledStaff])
	params["owed"], params["reason"], params["link"] = false, "", ""
	quiet, err := r.Render(t.Context(), "en", TemplateSubscriptionCancelledStaff, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{quiet.Text, quiet.HTML} {
		if strings.Contains(part, "Still open") || strings.Contains(part, "Their reason") ||
			strings.Contains(part, "Open the subscription") {
			t.Fatalf("nothing open, no reason and no page: %q", part)
		}
	}
}

// A quote's emails say it can be answered from the link, and what approving
// it sends first, as the drawing's quote email does.
func TestTheQuoteEmailsSayHowToAnswer(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	tests := []struct {
		approving, says string
	}{
		{"deposit", " Approving sends the deposit invoice. Questions?"},
		{"invoice", " Approving sends the invoice. Questions?"},
		{"", " Questions?"},
	}
	for _, template := range []string{TemplateQuote, TemplateQuoteReminder} {
		for _, tt := range tests {
			t.Run(template+" "+tt.approving, func(t *testing.T) {
				params := maps.Clone(samples[template])
				params["approving"] = tt.approving
				got, err := r.Render(t.Context(), "en", template, params)
				if err != nil {
					t.Fatal(err)
				}
				want := "You can approve or decline it from the link, with no account needed." + tt.says
				for _, part := range []string{got.Text, got.HTML} {
					if !strings.Contains(part, want) {
						t.Errorf("%q is not in %q", want, part)
					}
				}
			})
		}
	}
}

// An email whose link does not answer its quote says how to answer it
// instead, and what approving it sends, as ever; one that says nothing of its
// link is of one that does.
func TestTheQuoteEmailsWhoseLinkOnlyReads(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	const byLink, signIn = "You can approve or decline it from the link, with no account needed.",
		"To approve or decline it, sign in to your account."
	for _, template := range []string{TemplateQuote, TemplateQuoteReminder} {
		for _, tt := range []struct {
			name      string
			answers   any
			says, not string
		}{
			{"answers", true, byLink, signIn},
			{"reads", false, signIn, byLink},
			{"unsaid", nil, byLink, signIn},
		} {
			t.Run(template+" "+tt.name, func(t *testing.T) {
				params := maps.Clone(samples[template])
				params["approving"] = "invoice"
				if tt.answers != nil {
					params["answers"] = tt.answers
				}
				got, err := r.Render(t.Context(), "en", template, params)
				if err != nil {
					t.Fatal(err)
				}
				for _, part := range []string{got.Text, got.HTML} {
					if !strings.Contains(part, tt.says+" Approving sends the invoice. Questions?") ||
						strings.Contains(part, tt.not) {
						t.Errorf("%q does not say %q alone", part, tt.says)
					}
				}
			})
		}
	}
}

// The signed copy's email: the quote approved, where, by whom, signed as
// what and when, and what comes next, with the PDF attached; a quote with
// no title is named by its number, and one approved in the portal says so.
func TestTheQuoteApprovedEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateQuoteApproved, samples[TemplateQuoteApproved])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Quote approved: Website care and setup" {
		t.Fatalf("subject %q", got.Subject)
	}
	for _, want := range []string{
		"Quote approved. Thank you.\n\nHi Hannah,\n\nQuote QUO-2026-0091, for Website care and setup, was approved " +
			"from the emailed link. The signed copy is attached: the quote as approved, with what approving it " +
			"started and the terms agreed to.\n\n$600.00\n\none-time, then $79.00 a month\n\nQuote: QUO-2026-0091\n" +
			"Approved by: Hannah Lee\nSigned as: “Hannah Lee”\nWhen: December 3, 2026 at 10:04 AM\n\n" +
			"The invoice comes in an email of its own. Questions? Reply to this email.",
		"Sent because Maple Street Yoga approved a quote from Fjord Works, at billing.fjord.example.",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text does not say %q:\n%s", want, got.Text)
		}
	}
	for _, want := range []string{"Quote approved. Thank you.", "Signed as", "“Hannah Lee”",
		"The invoice comes in an email of its own. Questions?"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("the HTML does not say %q", want)
		}
	}

	params := maps.Clone(samples[TemplateQuoteApproved])
	params["title"], params["through"], params["approving"], params["deposit"] = "", "portal", "deposit", "50%, $300.00"
	got, err = r.Render(t.Context(), "en", TemplateQuoteApproved, params)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Quote QUO-2026-0091 approved" {
		t.Errorf("subject %q", got.Subject)
	}
	for _, want := range []string{"Quote QUO-2026-0091 was approved in the portal.", "Deposit on approval: 50%, $300.00",
		"The deposit invoice comes in an email of its own. Questions?"} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text does not say %q:\n%s", want, got.Text)
		}
	}
	params["approving"] = ""
	if got, err = r.Render(t.Context(), "en", TemplateQuoteApproved, params); err != nil || !strings.Contains(got.Text,
		"\n\nQuestions? Reply to this email.") {
		t.Errorf("with nothing invoiced: %v\n%s", err, got.Text)
	}
	// By the link staff copied, which was not emailed, it says so.
	params["through"], params["staff_link"] = "link", true
	if got, err = r.Render(t.Context(), "en", TemplateQuoteApproved, params); err != nil || !strings.Contains(got.Text,
		"Quote QUO-2026-0091 was approved from its link. The signed copy") {
		t.Errorf("approved by the link staff copied: %v\n%s", err, got.Text)
	}
}

// The email that tells staff a customer answered a quote online: who, where
// and when, what it comes to and what approving it started, or why it was
// declined, with the quote's page in admin.
func TestTheQuoteDecidedEmailToStaff(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	page := "https://billing.fjord.example/admin/quotes/QUO-2026-0091"
	got, err := r.Render(t.Context(), "en", TemplateQuoteDecided, samples[TemplateQuoteDecided])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Maple Street Yoga approved QUO-2026-0091" {
		t.Fatalf("subject %q", got.Subject)
	}
	if !strings.Contains(got.Text, "Open the quote: "+page+"\n") || !strings.Contains(got.HTML, `href="`+page+`"`) {
		t.Fatalf("no link in %q", got.Text)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{
			"Hannah Lee approved it from the emailed link on Thursday, December 3 at 10:04 AM, signing it as " +
				"“Hannah Lee”.",
			"QUO-2026-0091, Website care and setup", "$1,850.00", "$120.00", "$925.00, on its way to them",
			"Website care, made for it", "the quote", "page shows what approving it started.",
			"staff are told when a customer approves or declines a quote."} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
		if strings.Contains(part, "Their reason") || strings.Contains(part, "Invoice for all of it") {
			t.Fatalf("an approval with a deposit says neither a reason nor a whole invoice: %q", part)
		}
	}

	tests := []struct {
		name   string
		change map[string]any
		want   []string
		not    []string
	}{
		{"declined in the portal, saying why", map[string]any{
			"approved": false, "through": "portal", "typed": "", "reason": "We went with another studio.",
			"deposit": "", "subscription": "", "title": "",
		}, []string{
			"Maple Street Yoga declined QUO-2026-0091", "Hannah Lee declined it in the portal on Thursday, " +
				"December 3 at 10:04 AM.", "“We went with another studio.”", "Copy into a new quote",
		}, []string{"signing it as", "on its way", "Subscription", "QUO-2026-0091, "}},
		{"approved from the link staff copied", map[string]any{"staff_link": true},
			[]string{"Hannah Lee approved it from the link staff copied on Thursday, December 3 at 10:04 AM"},
			[]string{"the emailed link", "in the portal"}},
		{"approved, invoiced in full, joining a subscription", map[string]any{
			"deposit": "", "invoiced": "$1,850.00", "subscription_made": false, "amount": "",
		}, []string{"$1,850.00, on its way to them", "Website care, its monthly lines added"},
			[]string{"Deposit invoice", "One-time"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := maps.Clone(samples[TemplateQuoteDecided])
			maps.Copy(params, tt.change)
			got, err := r.Render(t.Context(), "en", TemplateQuoteDecided, params)
			if err != nil {
				t.Fatal(err)
			}
			for _, part := range []string{got.Subject + "\n" + got.Text, got.Subject + "\n" + got.HTML} {
				for _, want := range tt.want {
					if !strings.Contains(part, want) {
						t.Errorf("%q is not in %q", want, part)
					}
				}
				for _, not := range tt.not {
					if strings.Contains(part, not) {
						t.Errorf("%q is in %q", not, part)
					}
				}
			}
		})
	}
}

// The email that tells staff a customer asked for a change: what, from when,
// their words paragraph by paragraph, and where to answer them.
func TestTheChangeRequestEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateSubscriptionChange, samples[TemplateSubscriptionChange])
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Harbor & Pine Dental asked for a change to Managed IT & website care" {
		t.Fatalf("subject %q", got.Subject)
	}
	for _, part := range []string{got.Text, got.HTML} {
		for _, want := range []string{"Dana Whitlock asked for a change in the portal.",
			"office@harborpine.example", "Add seats or services", "January 1, 2027",
			"Two more seats for the hygienists who start in January.", "The front desk stays as it is.",
			"https://billing.fjord.example/admin/subscriptions/1"} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}
	if !strings.Contains(got.HTML, `href="mailto:office@harborpine.example"`) ||
		strings.Count(got.HTML, `<p style="margin:0 0 16px 0;">`) < 3 {
		t.Fatalf("no address to answer at, or their words in one paragraph: %q", got.HTML)
	}

	params := maps.Clone(samples[TemplateSubscriptionChange])
	params["from"], params["link"] = "", ""
	soon, err := r.Render(t.Context(), "en", TemplateSubscriptionChange, params)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(soon.Text, "From:") || strings.Contains(soon.HTML, ">From<") ||
		strings.Contains(soon.Text, "Open the subscription") {
		t.Fatalf("no day and no page: %q", soon.Text)
	}
}

// with is the sample parameters of template, changed as set says.
func with(template string, set map[string]any) map[string]any {
	out := maps.Clone(samples[template])
	maps.Copy(out, set)
	return out
}

// Autopay's emails say what it charges, or tried to, to which card or bank
// account, and what comes next: before a charge, for an invoice or a run to
// come, which has none to open; after a declined try, with the tries left or
// none; when staff ask for another card, or from the customer's page for a
// payment method of the kinds they can add; and to staff, when it stops.
// offSession is what Stripe says of a payment made with nobody there that
// the bank wants approved: words for the developer, which no email shows.
const offSession = "This payment requires authentication. If the customer is off session, ask them to return to " +
	"your application and complete the payment."

func TestAutopayEmails(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	tests := []struct {
		name, template string
		params         map[string]any
		subject        string
		says           []string
		not            []string
	}{
		{"before an invoice", TemplateAutopayBefore, samples[TemplateAutopayBefore], "Autopay charges $1,287.80 on Dec 11",
			[]string{"Autopay charges you on Friday, December 11.", "Hi Dana,",
				"On Friday, December 11, autopay charges Visa ••4242 for invoice INV-2026-0434.",
				"$1,250.00, plus the 3% + $0.30 card fee of $37.80.", "View invoice", "INV-2026-0434", "Dec 11"},
			nil},
		{"before a run to come", TemplateAutopayBefore, with(TemplateAutopayBefore, map[string]any{
			"number": "", "title": "Managed IT & website care", "month": "January", "fee": "", "link": nil,
			"method": "Ledyard Bank ••3307", "amount": "$950.00",
		}), "Autopay charges $950.00 on Dec 11",
			[]string{"autopay charges Ledyard Bank ••3307 for your Managed IT & website care invoice for January."},
			[]string{"View invoice", "card fee"}},
		{"after a try, with more to come", TemplateAutopayFailed, samples[TemplateAutopayFailed],
			"Autopay failed: we'll try again Dec 15",
			[]string{"Your autopay payment did not go through", "We tried to charge Visa ••4242 for invoice " +
				"INV-2026-0434 on December 11, 2026, and the bank declined it: Your card has insufficient funds.",
				"Dec 8 and Dec 11", "Tuesday, December 15", "Jan 7, 2027",
				"Nothing to do if the card is fine now: we try again on Tuesday, December 15. To pay now, or from " +
					"a bank account with no fee, open the invoice.",
				"We try 4 times in all, the last on Tuesday, December 22: if it is declined too, autopay pauses " +
					"until a new card is added.", "Pay now"},
			[]string{"funds.."}},
		{"before the last try", TemplateAutopayFailed, with(TemplateAutopayFailed, map[string]any{
			"last_of": true, "bank": true, "method": "Ledyard Bank ••3307", "fee": "", "reason": "",
		}), "Autopay failed: we'll try again Dec 15",
			[]string{"and the bank declined it.", "Nothing to do if the bank account is fine now",
				"The try on Tuesday, December 15 is the last of 4: if it is declined too, autopay pauses until a " +
					"new bank account is added."},
			[]string{"card fee", "no fee"}},
		// A card that added no fee, as for a customer whose fees are waived,
		// is not compared with a bank account that adds none.
		{"after a try with no fee", TemplateAutopayFailed, with(TemplateAutopayFailed, map[string]any{
			"amount": "$1,250.00", "invoice_amount": "$1,250.00", "fee": "", "fee_terms": "",
		}), "Autopay failed: we'll try again Dec 15",
			[]string{"$1,250.00", "Nothing to do if the card is fine now: we try again on Tuesday, December 15. To pay " +
				"now, open the invoice."},
			[]string{"fee"}},
		{"after the last try", TemplateAutopayFailed, with(TemplateAutopayFailed, map[string]any{
			"last": true, "next": "", "tried": []any{"Dec 8", "Dec 11", "Dec 15", "Dec 22"},
		}), "Autopay failed: please pay invoice INV-2026-0434",
			[]string{"Dec 8 and Dec 11 and Dec 15 and Dec 22", "That was the last try, so autopay is paused until " +
				"you choose another card or bank account for it. Please pay the invoice now."},
			[]string{"Next try", "We try 4 times"}},
		// A bank that wants the customer to approve the payment is said in
		// BillCycle's words, as Stripe words that one for its developers,
		// and autopay tries no more: the customer pays the invoice.
		{"after a try the bank wants approved", TemplateAutopayFailed, with(TemplateAutopayFailed, map[string]any{
			"approve": true, "next": "", "next_short": "", "reason": offSession, "tried": []any{"Dec 11"},
		}), "Autopay failed: please pay invoice INV-2026-0434",
			[]string{"We tried to charge Visa ••4242 for invoice INV-2026-0434 on December 11, 2026, and the bank " +
				"declined it: Your bank wants you to approve this payment yourself.", "Autopay can't approve it for " +
				"you, so it doesn't try this invoice again. Please pay it now, and approve the payment when your bank " +
				"asks you to.", "Pay now"},
			[]string{"off session", "Next try", "Nothing to do", "We try 4 times", "That was the last try",
				"for autopay", "another card"}},
		{"after PayPal wanted a try approved", TemplateAutopayFailed, with(TemplateAutopayFailed, map[string]any{
			"approve": true, "paypal": true, "method": "PayPal (stay@blueheroninn.example)", "reason": "", "next": "",
			"next_short": "",
		}), "Autopay failed: please pay invoice INV-2026-0434",
			[]string{"and PayPal declined it: PayPal wants you to approve this payment yourself.",
				"approve the payment when PayPal asks you to."},
			[]string{"your bank", "Next try", "have autopay charge a card or bank account"}},
		// Asked after the bank wanted a try approved, the customer is asked
		// to pay the invoice by its link, as the card is fine and autopay
		// tries the invoice no more: not for another card for autopay.
		{"asking to pay after the bank wanted a try approved", TemplateAutopayNewCard,
			with(TemplateAutopayNewCard, map[string]any{
				"approve": true, "reason": offSession, "next": "", "link": "https://billing.fjord.example/i/2f-eFwv",
			}),
			"Please pay invoice INV-2026-0434",
			[]string{"Please pay invoice INV-2026-0434.", "Autopay could not charge Visa ••4242 for invoice " +
				"INV-2026-0434: Your bank wants you to approve this payment yourself. Autopay can't approve it for " +
				"you, so it doesn't try this invoice again. Please pay it now, and approve the payment when your bank " +
				"asks you to.", "Pay now", "https://billing.fjord.example/i/2f-eFwv", "Sam Ortiz asked us to send this."},
			[]string{"off session", "We try again", "Add another", "Choose another for autopay", "Please update", "Charges"}},
		{"asking PayPal's payer to pay after PayPal wanted a try approved", TemplateAutopayNewCard,
			with(TemplateAutopayNewCard, map[string]any{
				"approve": true, "paypal": true, "method": "PayPal (stay@blueheroninn.example)", "reason": "",
				"next": "", "link": "https://billing.fjord.example/i/2f-eFwv",
			}),
			"Please pay invoice INV-2026-0434",
			[]string{"PayPal wants you to approve this payment yourself.", "approve the payment when PayPal asks you to."},
			[]string{"your bank", "Choose another for autopay", "Charges"}},
		{"asking for a new card", TemplateAutopayNewCard, samples[TemplateAutopayNewCard],
			"Please update the card autopay charges",
			[]string{"Please update your card.", "Autopay could not charge Visa ••4242 for invoice INV-2026-0434: " +
				"Your card has insufficient funds. Add another card or bank account in your account, and choose it " +
				"for autopay. We try again on Tuesday, December 15.", "Sam Ortiz asked us to send this."},
			nil},
		{"asking for a new bank account, with no try left", TemplateAutopayNewCard,
			with(TemplateAutopayNewCard, map[string]any{"bank": true, "next": "", "reason": ""}),
			"Please update the bank account autopay charges",
			[]string{"Please update your bank account.", "for invoice INV-2026-0434. Add another"},
			[]string{"We try again"}},
		{"telling staff", TemplateAutopayStopped, samples[TemplateAutopayStopped], "Autopay stopped for Harbor & Pine Dental",
			[]string{"The last try at invoice INV-2026-0434 was declined: Your card has insufficient funds. The " +
				"invoice is marked uncollectible, and autopay is paused for Harbor & Pine Dental until they choose " +
				"another method for it.", "Their subscription Managed IT & website care is paused too",
				"Dec 8 and Dec 11 and Dec 15 and Dec 22", "Dana Whitlock was emailed that autopay is paused.",
				"Open the invoice"},
			nil},
		{"telling staff of an invoice kept due", TemplateAutopayStopped, with(TemplateAutopayStopped, map[string]any{
			"uncollectible": false, "subscription": "", "contact": "", "reason": "",
		}), "Autopay stopped for Harbor & Pine Dental",
			[]string{"was declined. The invoice stays due"},
			[]string{"is paused too", "was emailed", "by PayPal"}},
		{"telling staff of a PayPal account declined", TemplateAutopayStopped, with(TemplateAutopayStopped,
			map[string]any{"paypal": true, "reason": "", "method": "PayPal (stay@blueheroninn.example)"}),
			"Autopay stopped for Harbor & Pine Dental",
			[]string{"The last try at invoice INV-2026-0434 was declined by PayPal. The invoice",
				"PayPal (stay@blueheroninn.example)"},
			nil},
		{"before a PayPal account is charged", TemplateAutopayBefore, with(TemplateAutopayBefore, map[string]any{
			"paypal": true, "method": "PayPal (stay@blueheroninn.example)", "amount": "$1,293.75", "fee": "$43.75",
			"fee_terms": "3.5%",
		}), "Autopay charges $1,293.75 on Dec 11",
			[]string{"autopay charges PayPal (stay@blueheroninn.example) for invoice INV-2026-0434.",
				"$1,250.00, plus the 3.5% PayPal fee of $43.75."},
			[]string{"card fee"}},
		{"after PayPal declined a try", TemplateAutopayFailed, with(TemplateAutopayFailed, map[string]any{
			"paypal": true, "method": "PayPal (stay@blueheroninn.example)", "reason": "", "amount": "$1,293.75",
			"fee": "$43.75", "fee_terms": "3.5%",
		}), "Autopay failed: we'll try again Dec 15",
			[]string{"We tried to charge PayPal (stay@blueheroninn.example) for invoice INV-2026-0434 on December " +
				"11, 2026, and PayPal declined it.", "$1,250.00, plus the 3.5% PayPal fee of $43.75.",
				"Nothing to do if the PayPal account is fine now", "have autopay charge a card or bank account",
				"if it is declined too, autopay pauses until you choose another method for it."},
			[]string{"the bank declined", "card fee", "use another"}},
		{"asking for another PayPal account", TemplateAutopayNewCard, with(TemplateAutopayNewCard, map[string]any{
			"paypal": true, "method": "PayPal (stay@blueheroninn.example)", "reason": "",
		}), "Please update the PayPal account autopay charges",
			[]string{"Please update your PayPal account.", "Autopay could not charge PayPal " +
				"(stay@blueheroninn.example) for invoice INV-2026-0434."},
			nil},
		{"asking for a payment method", TemplateMethodRequest, samples[TemplateMethodRequest],
			"Please add a payment method",
			[]string{"Please add a payment method.", "Hi Dana,", "Please add a card, bank account or PayPal account " +
				"to your Fjord Works billing account, to pay with. Nothing is charged when you add it.",
				"Add a payment method", "https://billing.fjord.example/payment-methods",
				"Card details go straight to the payment provider: Fjord Works never sees a full card number.",
				"Sam Ortiz asked us to send this.",
				"You get this because you are the account owner for Harbor & Pine Dental with Fjord Works, at "},
			[]string{"autopay", "Autopay"}},
		{"asking for a card or bank account", TemplateMethodRequest,
			with(TemplateMethodRequest, map[string]any{"paypal": false}), "Please add a payment method",
			[]string{"Please add a card or bank account to your", "Card details go straight"}, []string{"PayPal"}},
		{"asking for a card or PayPal account", TemplateMethodRequest,
			with(TemplateMethodRequest, map[string]any{"bank": false}), "Please add a payment method",
			[]string{"Please add a card or PayPal account to your"}, []string{"bank account"}},
		{"asking for a bank account or PayPal account", TemplateMethodRequest,
			with(TemplateMethodRequest, map[string]any{"card": false, "first": ""}), "Please add a payment method",
			[]string{"Hello,", "Please add a bank account or PayPal account to your"}, []string{"Card details", "a card"}},
		{"asking for a card alone", TemplateMethodRequest,
			with(TemplateMethodRequest, map[string]any{"bank": false, "paypal": false}), "Please add a payment method",
			[]string{"Please add a card to your", "Card details go straight"}, []string{"bank account", "PayPal"}},
		{"asking for a bank account alone", TemplateMethodRequest,
			with(TemplateMethodRequest, map[string]any{"card": false, "paypal": false}), "Please add a payment method",
			[]string{"Please add a bank account to your"}, []string{"Card details", "PayPal"}},
		{"asking for a PayPal account alone", TemplateMethodRequest,
			with(TemplateMethodRequest, map[string]any{"card": false, "bank": false}), "Please add a payment method",
			[]string{"Please add a PayPal account to your"}, []string{"Card details", "bank account"}},
		{"a PayPal account removed at PayPal", TemplateAutopayRemoved, samples[TemplateAutopayRemoved],
			"Autopay is paused: your PayPal account was removed",
			[]string{"Autopay is paused.", "Hi Martha,", "Your PayPal account stay@blueheroninn.example was removed " +
				"from Fjord Works in PayPal's own settings, so autopay can no longer charge it. Autopay is paused " +
				"until you choose another method for it.", "Until then, these invoices wait for you to pay them:",
				"INV-2027-0002", "$269.10, due Jan 31, 2027", "INV-2027-0007", "$40.00, due Feb 6, 2027",
				"Choose another for autopay", "https://billing.fjord.example/payment-methods",
				"autopay paid its subscription invoices with that PayPal account."},
			nil},
		{"a PayPal account removed, with one invoice waiting", TemplateAutopayRemoved,
			with(TemplateAutopayRemoved, map[string]any{"invoices": []any{
				map[string]any{"number": "INV-2027-0002", "amount": "$269.10", "due": "Jan 31, 2027"},
			}, "email": "", "first": ""}),
			"Autopay is paused: your PayPal account was removed",
			[]string{"Hello,", "Your PayPal account was removed", "Until then, this invoice waits for you to pay it:"},
			[]string{"these invoices"}},
		{"a PayPal account removed, with nothing waiting", TemplateAutopayRemoved,
			with(TemplateAutopayRemoved, map[string]any{"invoices": []any{}}),
			"Autopay is paused: your PayPal account was removed",
			[]string{"Autopay is paused until you choose another method for it."},
			[]string{"Until then"}},
		{"bank accounts autopay charges no more", TemplateAutopayPaused, samples[TemplateAutopayPaused],
			"Autopay is paused: please choose another method",
			[]string{"Autopay is paused.", "Hi Dana,", "Fjord Works no longer charges bank accounts by autopay, so it " +
				"won't charge Chase ••6789. Autopay is paused until you choose another method for it.",
				"Until then, these invoices wait for you to pay them:", "INV-2027-0002", "$269.10, due Jan 31, 2027",
				"INV-2027-0007", "$40.00, due Feb 6, 2027", "Choose another for autopay",
				"https://billing.fjord.example/payment-methods", "autopay paid its subscription invoices."},
			[]string{"removed"}},
		{"PayPal accounts autopay charges no more, with one invoice waiting", TemplateAutopayPaused,
			with(TemplateAutopayPaused, map[string]any{"why": "paypal", "method": "PayPal (dana@harborpine.example)",
				"first": "", "invoices": []any{
					map[string]any{"number": "INV-2027-0002", "amount": "$269.10", "due": "Jan 31, 2027"},
				}}),
			"Autopay is paused: please choose another method",
			[]string{"Hello,", "Fjord Works no longer charges PayPal accounts by autopay, so it won't charge " +
				"PayPal (dana@harborpine.example).", "Until then, this invoice waits for you to pay it:"},
			[]string{"these invoices", "bank accounts"}},
		{"a method that can't pay the currency, with nothing waiting", TemplateAutopayPaused,
			with(TemplateAutopayPaused, map[string]any{"why": "currency", "currency": "CAD", "invoices": []any{}}),
			"Autopay is paused: please choose another method",
			[]string{"Chase ••6789 can't pay invoices in CAD, which Fjord Works bills you in now, so autopay won't charge " +
				"it. Autopay is paused until you choose another method for it."},
			[]string{"Until then", "no longer charges"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Render(t.Context(), "en", tt.template, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != tt.subject {
				t.Errorf("subject %q, want %q", got.Subject, tt.subject)
			}
			for _, want := range tt.says {
				// The template's own words are written as they are, and what
				// it is given escaped, a plus sign too, so the HTML may have
				// either.
				escaped := strings.ReplaceAll(html.EscapeString(want), "+", "&#43;")
				inHTML := strings.Contains(got.HTML, want) || strings.Contains(got.HTML, escaped)
				if !strings.Contains(got.Text, want) || !inHTML {
					t.Errorf("it does not say %q:\n%s", want, got.Text)
				}
			}
			for _, never := range tt.not {
				if strings.Contains(got.Text, never) || strings.Contains(got.HTML, never) {
					t.Errorf("it says %q:\n%s", never, got.Text)
				}
			}
		})
	}
}

// join writes a list out with the word between its items, whether it was
// queued just now or read back from the outbox, and anything else as it is.
