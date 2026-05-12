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
	got, err := r.Render("en", TemplateLateFee, lateFeeSample())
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
	last["attached"] = map[string]any{"name": "INV-2026-0358 Copperline Logistics.pdf", "pages": 1}
	got, err = r.Render("en", TemplateLateFee, last)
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
