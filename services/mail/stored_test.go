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
	"cmp"
	"os"
	"strings"
	"testing"
)

// drawnSubject is the overdue reminder's subject as Sam Ortiz wrote it, in
// the drawing of Settings › Email templates.
const drawnSubject = "Overdue: invoice was due {{invoice.due_date}}"

// drawnOverdue is the overdue reminder's HTML as Sam Ortiz wrote it, in the
// drawing, with Powered by at its foot, which every email to a customer
// must have.
func drawnOverdue(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/drawn_overdue.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A template staff saved is written in place of BillCycle's own, in its
// language and in any BillCycle does not write in, which is written in
// English; once it is gone, BillCycle's own is written again.
func TestAStoredTemplateIsWrittenInPlaceOfBillCyclesOwn(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	own, err := r.Render(t.Context(), "en", TemplateOverdue, overdueSample())
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.compile(TemplateOverdue, drawnSubject, drawnOverdue(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	r.use("en", TemplateOverdue, &c)

	for _, lang := range []string{"en", "fr", ""} {
		t.Run("in "+cmp.Or(lang, "no language"), func(t *testing.T) {
			got, err := r.Render(t.Context(), lang, TemplateOverdue, overdueSample())
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != "Overdue: invoice was due Nov 24, 2026" {
				t.Errorf("subject %q", got.Subject)
			}
			for _, want := range []string{
				`<html lang="en">`, "<p>Hello Dana,</p>",
				"<p>Invoice INV-2026-0042, for Front desk refresh, was due\n      on Nov 24, 2026. $1,038.69 is still open.</p>",
				`<a href="https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g" style="background:#2f5bff;color:#ffffff;`,
				"<p style=\"font-size:12px\">Fjord Works · 200 Main Street, Suite 4, Springfield, VT 05156</p>",
			} {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
				}
			}
			if !strings.Contains(got.Text, "Hello Dana,\n\nInvoice INV-2026-0042, for Front desk refresh, was due on "+
				"Nov 24, 2026. $1,038.69 is still open.") {
				t.Errorf("the text:\n%s", got.Text)
			}
		})
	}

	// The other kinds are BillCycle's own as they were.
	reminder, err := r.Render(t.Context(), "en", TemplateReminder, samples[TemplateReminder])
	if err != nil {
		t.Fatal(err)
	}
	if fresh, _ := newRenderer(t, fjordWorks()).Render(t.Context(), "en", TemplateReminder,
		samples[TemplateReminder]); reminder != fresh {
		t.Errorf("the reminder changed with the overdue reminder:\n%s", reminder.HTML)
	}

	r.use("en", TemplateOverdue, nil)
	back, err := r.Render(t.Context(), "en", TemplateOverdue, overdueSample())
	if err != nil {
		t.Fatal(err)
	}
	if back != own {
		t.Errorf("reset, it is written\n%s\nnot BillCycle's own\n%s", back.HTML, own.HTML)
	}
}

// A template staff saved may say a custom field with In emails ticked, once
// it is compiled for it: what the email's record holds in it, or nothing.
func TestAStoredTemplateSaysTheCustomFieldsItWasCompiledFor(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	html := `<p>PO {{invoice.po_number}}{{^invoice.po_number}}not given{{/invoice.po_number}}</p>` +
		`<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`
	if _, err := r.compile(TemplateOverdue, "Overdue", html, nil); err == nil ||
		err.Error() != "html, line 1: {{invoice.po_number}} is not a variable this email knows" {
		t.Fatalf("compiled without the field: %v", err)
	}
	c, err := r.compile(TemplateOverdue, "Overdue {{invoice.po_number}}", html, []string{"invoice.po_number"})
	if err != nil {
		t.Fatal(err)
	}
	r.use("en", TemplateOverdue, &c)
	b, err := r.Brand(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name          string
		custom        map[string]string
		subject, html string
	}{
		{"held", map[string]string{"invoice.po_number": "PO-2231"}, "Overdue PO-2231", "<p>PO PO-2231</p>"},
		{"not held", nil, "Overdue", "<p>PO not given</p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.write(Shared{Business: r.business(), Brand: b, Language: "en", Custom: tt.custom},
				TemplateOverdue, overdueSample())
			if err != nil {
				t.Fatal(err)
			}
			if got.Subject != tt.subject || !strings.HasPrefix(got.HTML, tt.html) {
				t.Errorf("wrote %q\n%s", got.Subject, got.HTML)
			}
		})
	}
}

// What a template staff saved cannot be read as is refused as it is
// compiled, in its subject or its HTML, naming the line.
func TestAStoredTemplateThatCannotBeReadIsRefused(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	tests := []struct {
		name, subject, html, want string
	}{
		{"subject", "Overdue {{invoice.nothing}}", `<a href="{{invoice.pay_url}}">Pay</a>`,
			"subject, line 1: {{invoice.nothing}} is not a variable this email knows"},
		{"html", "Overdue", "<p>\n{{#invoice.title}}</p>",
			"html, line 2: {{#invoice.title}} is never closed: end it with {{/invoice.title}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := r.compile(TemplateOverdue, tt.subject, tt.html, nil); err == nil || err.Error() != tt.want {
				t.Errorf("refused with %v, want %s", err, tt.want)
			}
		})
	}
}

// The send window offers the subject of the template staff saved, and an
// email sent from it goes with the subject typed there, as with
// BillCycle's own.
func TestTheSendWindowOffersAStoredSubject(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	c, err := r.compile(TemplateInvoice, "Invoice {{invoice.number}}, with thanks",
		`<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.use("en", TemplateInvoice, &c)
	offered, err := r.Block("en", TemplateInvoice, "default_subject", map[string]any{"number": "INV-2026-0042"})
	if err != nil || offered != "Invoice INV-2026-0042, with thanks" {
		t.Fatalf("offered %q, %v", offered, err)
	}
	if _, err := r.Block("en", "no_such_email", "default_subject", nil); err == nil {
		t.Error("a kind there is none of offered a subject")
	}
	sent, err := r.Render(t.Context(), "en", TemplateInvoice, invoiceSample())
	if err != nil {
		t.Fatal(err)
	}
	if sent.Subject != "New invoice: Front desk refresh" ||
		sent.HTML != `<a href="https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g">Pay</a>` {
		t.Errorf("sent %q\n%s", sent.Subject, sent.HTML)
	}
}

// A custom field named as one of the kind's own variables is the kind's,
// whatever shape that is; the rest are words.
func TestACustomFieldNamedAsTheKindsOwnVariableIsTheKinds(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	vocab := r.vocabulary(TemplateAutopayOn, []string{"autopay.agreement", "customer.account_manager"})
	if !vocab["autopay.agreement"].List() || vocab["customer.account_manager"].List() ||
		len(vocab) != len(r.vocabs[TemplateAutopayOn])+1 {
		t.Errorf("the vocabulary %v", vocab)
	}
	if _, own := r.vocabs[TemplateAutopayOn]["customer.account_manager"]; own {
		t.Error("the kind's own vocabulary was changed")
	}
	if got := r.vocabulary("no_such_email", []string{"customer.account_manager"}); len(got) != 1 {
		t.Errorf("a kind there is none of has %v", got)
	}
}
