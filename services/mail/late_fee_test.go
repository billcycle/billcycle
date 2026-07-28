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
	"strings"
	"testing"
)

// lateFeeSample is a late fee email's parameters: Copperline's invoice, two
// weeks overdue, with its first fee and another to come.
func lateFeeSample() map[string]any {
	return map[string]any{
		"customer": "Copperline Logistics", "first": "Marcus", "number": "INV-2026-0358", "title": "Fleet dashboard hosting",
		"issued": "Oct 15, 2026", "due": "Nov 14, 2026", "due_long": "Saturday, November 14", "due_full": "November 14, 2026",
		"amount": "$1,475.00", "fee": "$25.00", "next_full": "December 28, 2026", "next_fee": "$25.00",
		"link": "https://billing.fjord.example/i/16-eFwvFDqmxCAEIC3tpGYF4g",
	}
}

// The late fee email says what was added and why, what is owed now, and when
// the next comes while one does; the last fee's says none comes. Its subject
// is the one the drawing's Emails list gives it.
func TestTheLateFeeEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	got, err := r.Render(t.Context(), "en", TemplateLateFee, lateFeeSample())
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Late fee added to your invoice" {
		t.Errorf("subject %q", got.Subject)
	}
	for _, want := range []string{
		">A late fee was added to your invoice</h1>", `<p style="margin:0 0 16px 0;">Hi Marcus,</p>`,
		"Invoice INV-2026-0358, for Fleet dashboard hosting, was due on November 14, 2026 and is still unpaid, so a " +
			"late fee of $25.00 was added to it, as its terms say.",
		"$1,475.00</div>", ">View invoice</a>", "Late fee",
		"If it is still unpaid on December 28, 2026, another late fee of $25.00 is added.",
		"Thank you,<br>Fjord Works", "You get this because you are a billing contact for Copperline Logistics.",
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
		}
	}
	for _, want := range []string{
		"A late fee was added to your invoice\n\nHi Marcus,\n\nInvoice INV-2026-0358, for Fleet dashboard hosting, was due",
		"Invoice: INV-2026-0358\nLate fee: $25.00\nBalance: $1,475.00\n\nIf it is still unpaid on December 28, 2026, " +
			"another late fee of $25.00 is added.\n\nIf something",
	} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text has no %q:\n%s", want, got.Text)
		}
	}

	last := lateFeeSample()
	delete(last, "next_full")
	delete(last, "next_fee")
	last["title"], last["first"] = "", ""
	last["paying"] = map[string]any{"ways": "card"}
	// As See the message shows it, naming its PDF.
	b, err := r.Brand(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got, err = r.write(Shared{Business: r.business(), Brand: b, Language: "en",
		Attached: attachedLine(r.catalog("en"), b.Accent, "INV-2026-0358 Copperline Logistics.pdf", 1)}, TemplateLateFee, last)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Text, "another late fee") || strings.Contains(got.HTML, "another late fee") {
		t.Errorf("the last fee says another comes:\n%s", got.Text)
	}
	for _, want := range []string{"Hello,\n\nInvoice INV-2026-0358 was due on", "Balance: $1,475.00\n\nIf something"} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the last fee's text has no %q:\n%s", want, got.Text)
		}
	}
	if !strings.Contains(got.HTML, ">View and pay invoice</a>") ||
		!strings.Contains(got.HTML, ">INV-2026-0358 Copperline Logistics.pdf</a> · PDF, 1 page</p>") {
		t.Errorf("payable, with its PDF:\n%s", got.HTML)
	}
}

// The reminder says when a late fee would be added, and what it would come
// to; the overdue email, the fees its balance includes, in a fact of their
// own, and when the next is added, which is "another" once one has been. An
// email with no fee to say says none of it.
func TestRemindersSayTheLateFees(t *testing.T) {
	with := func(sample map[string]any, params map[string]any) map[string]any {
		for k, v := range params {
			sample[k] = v
		}
		return sample
	}
	tests := []struct {
		name     string
		template string
		params   map[string]any
		text     []string
		html     []string
		not      []string
	}{
		{"a reminder, the first fee to come", TemplateReminder, with(reminderSample(), map[string]any{
			"next_fee": "$35.06", "next_full": "January 6, 2027", "next_long": "Wednesday, January 6",
		}), []string{
			"Balance: $1,038.69\n\nIf it is still unpaid on Wednesday, January 6, a late fee of $35.06 is added. " +
				"Paid already? Thank you; it can take a moment to show.",
		}, []string{
			`<p style="margin:16px 0 16px 0;">If it is still unpaid on Wednesday, January 6, a late fee of $35.06 is ` +
				`added. Paid already?`,
		}, nil},
		{"a reminder with none to come", TemplateReminder, reminderSample(), []string{
			"Balance: $1,038.69\n\nPaid already?",
		}, []string{`<p style="margin:16px 0 16px 0;">Paid already?`}, []string{"late fee"}},
		{"overdue, with a fee and another to come", TemplateOverdue, with(overdueSample(), map[string]any{
			"amount": "$1,063.69", "fee_total": "$25.00", "fee_on_full": "December 8, 2026", "fee_on_short": "Dec 8",
			"next_fee": "$25.00", "next_full": "January 7, 2027", "next_long": "Thursday, January 7",
		}), []string{
			"$1,063.69\n\nThis includes a late fee of $25.00, added on December 8, 2026.\n\nView invoice: ",
			"Invoice: INV-2026-0042\nWas due: Nov 24, 2026\nLate fee: $25.00, added Dec 8\nBalance: $1,063.69\n\n" +
				"Another late fee of $25.00 is added on January 7, 2027 if it is still unpaid. If something on the " +
				"invoice is wrong",
		}, []string{
			`$1,063.69</div>` + "\n" + `<p style="margin:0;">This includes a late fee of $25.00, added on December 8, 2026.</p>`,
			">Late fee</td>", ">$25.00, added Dec 8</td>",
			`<p style="margin:16px 0 16px 0;">Another late fee of $25.00 is added on January 7, 2027 if it is still ` +
				`unpaid. If something`,
		}, nil},
		{"overdue, with fees and none to come", TemplateOverdue, with(overdueSample(), map[string]any{
			"amount": "$1,088.69", "fee_total": "$50.00", "fee_on_full": "January 7, 2027", "fee_on_short": "Jan 7",
			"fees_many": true, "fees_n": "2",
		}), []string{
			"$1,088.69\n\nThis includes 2 late fees, $50.00 in all, the last added on January 7, 2027.\n\nView invoice: ",
			"Was due: Nov 24, 2026\nLate fees: $50.00, the last added Jan 7\nBalance: $1,088.69\n\nIf something",
		}, []string{
			"This includes 2 late fees, $50.00 in all, the last added on January 7, 2027.</p>",
			">Late fees</td>", ">$50.00, the last added Jan 7</td>", `<p style="margin:16px 0 16px 0;">If something`,
		}, []string{"is added on"}},
		{"overdue, before the first fee", TemplateOverdue, with(overdueSample(), map[string]any{
			"next_fee": "$25.00", "next_full": "December 8, 2026", "next_long": "Tuesday, December 8",
		}), []string{
			"$1,038.69\n\nView invoice:",
			"Balance: $1,038.69\n\nA late fee of $25.00 is added on December 8, 2026 if it is still unpaid. If something",
		}, []string{
			`<p style="margin:16px 0 16px 0;">A late fee of $25.00 is added on December 8, 2026 if it is still unpaid.`,
		}, []string{"This includes", "Another"}},
	}
	r := newRenderer(t, fjordWorks())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Render(t.Context(), "en", tt.template, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.text {
				if !strings.Contains(got.Text, want) {
					t.Errorf("the text has no %q:\n%s", want, got.Text)
				}
			}
			for _, want := range tt.html {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("the HTML has no %q:\n%s", want, got.HTML)
				}
			}
			for _, not := range tt.not {
				if strings.Contains(got.Text, not) || strings.Contains(got.HTML, not) {
					t.Errorf("it says %q:\n%s", not, got.Text)
				}
			}
		})
	}
}
