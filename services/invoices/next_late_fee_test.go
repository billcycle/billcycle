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

package invoices_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// remindingFees is a world whose business reminds as remindsAt says and adds
// late fees as feesAt does, with a day's design on its price list.
func remindingFees(t *testing.T) *world {
	t.Helper()
	w := feeing(t)
	l, r := feesAt(), remindsAt()
	l.RemindBefore, l.RemindBeforeDays, l.RemindAfter, l.SkipAutopay, l.SkipClearing =
		r.RemindBefore, r.RemindBeforeDays, r.RemindAfter, r.SkipAutopay, r.SkipClearing
	w.rules.v.LateFees = l
	return w
}

// feeWords are what an email's params say of late fees, as text to compare.
func feeWords(params map[string]any) string {
	out := map[string]any{}
	for _, k := range []string{
		"fee_total", "fee_on_full", "fee_on_short", "fees_many", "fees_n", "next_fee", "next_full", "next_long",
	} {
		if v, ok := params[k]; ok {
			out[k] = v
		}
	}
	return fmt.Sprint(out)
}

// The morning's reminders say the late fees: before the due date, when the
// first would be added and what it would come to; after, the fees the
// balance includes, the one added that morning among them, and when the next
// comes, which for an invoice not yet late enough is the first. Coming up's
// copy of a reminder says the same.
func TestRemindersSayTheLateFeesOfTheirInvoices(t *testing.T) {
	w := remindingFees(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	soon := w.owing(t, c, "Due soon", "2026-12-11", to)
	w.owing(t, c, "A week late", "2026-12-01", to)
	late := w.owing(t, c, "Two weeks late", "2026-11-24", to)
	if _, err := w.svc.MorningPass(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{
		"Due soon": {"next_fee": "$25.00", "next_full": "December 25, 2026", "next_long": "Friday, December 25"},
		"A week late": {
			"next_fee": "$25.00", "next_full": "December 15, 2026", "next_long": "Tuesday, December 15",
		},
		"Two weeks late": {
			"fee_total": "$25.00", "fee_on_full": "December 8, 2026", "fee_on_short": "Dec 8",
			"next_fee": "$25.00", "next_full": "January 7, 2027", "next_long": "Thursday, January 7",
		},
	}
	sent := w.reminders(t)
	if len(sent) != len(want) {
		t.Fatalf("%d reminders, want %d", len(sent), len(want))
	}
	for _, m := range sent {
		title := fmt.Sprint(m.Params["title"])
		if got := feeWords(m.Params); got != fmt.Sprint(want[title]) {
			t.Errorf("%s says %s, want %v", title, got, want[title])
		}
	}
	if got := w.invoice(t, late.Invoice.ID); got.Balance() != 122500 {
		t.Errorf("the invoice late enough owes %d", got.Balance())
	}

	// Coming up shows the next reminder of the invoice due soon, three days
	// after its due date, as it would go.
	coming, err := w.svc.ComingReminder(t.Context(), *soon.Invoice.Number, "2026-12-14", 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if got := feeWords(coming.Message.Params); got != fmt.Sprint(map[string]any{
		"next_fee": "$25.00", "next_full": "December 25, 2026", "next_long": "Friday, December 25",
	}) {
		t.Errorf("Coming up says %s", got)
	}

	// A week on, the overdue email of the invoice a week late says its fee,
	// added that morning, and the next.
	w.on(t, "2026-12-15")
	if _, err := w.svc.MorningPass(t.Context()); err != nil {
		t.Fatal(err)
	}
	sent = w.reminders(t)
	m := sent[len(sent)-1]
	if title, got := m.Params["title"], feeWords(m.Params); title != "A week late" || got != fmt.Sprint(map[string]any{
		"fee_total": "$25.00", "fee_on_full": "December 15, 2026", "fee_on_short": "Dec 15",
		"next_fee": "$25.00", "next_full": "January 14, 2027", "next_long": "Thursday, January 14",
	}) {
		t.Errorf("%s says %s", title, got)
	}

}

// An overdue email of an invoice with fees standing and none to come, its
// customer left out of them since, says the fees it includes, how many, and
// nothing of another.
func TestAnOverdueEmailSaysEachFeeStanding(t *testing.T) {
	w := remindingFees(t)
	w.rules.v.LateFees.FeeEvery, w.rules.v.LateFees.RemindAfter = 1, "3,7,14,16"
	c := w.fields(t)
	s := w.owing(t, c, "Hosting", "2026-11-24", []string{"billing@kestrel.example"})
	w.addFees(t, 1)
	w.on(t, "2026-12-09")
	w.addFees(t, 1)
	w.on(t, "2026-12-10")
	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("late_fees_off", true).Error; err != nil {
		t.Fatal(err)
	}
	w.remindDue(t, 1)
	sent := w.reminders(t)
	want := map[string]any{
		"fee_total": "$50.00", "fee_on_full": "December 9, 2026", "fee_on_short": "Dec 9", "fees_many": true, "fees_n": "2",
	}
	if got := feeWords(sent[len(sent)-1].Params); got != fmt.Sprint(want) {
		t.Errorf("the overdue email says %s", got)
	}
	if got := w.invoice(t, s.Invoice.ID); got.Balance() != 125000 {
		t.Errorf("the invoice owes %d", got.Balance())
	}
}

// What a reminder, Coming up's copy of one and the portal say of the late
// fees fails, saying so, when the fees cannot be read, or the next fee's tax
// cannot be worked out.
func TestWhatIsSaidOfTheLateFeesWhenTheDatabaseFails(t *testing.T) {
	remind := func(t *testing.T, w *world, _ *models.Customer, _ *invoices.Sent) error {
		_, err := w.svc.RemindDue(t.Context())
		return err
	}
	coming := func(t *testing.T, w *world, _ *models.Customer, s *invoices.Sent) error {
		_, err := w.svc.ComingReminder(t.Context(), *s.Invoice.Number, "2026-12-14", 7*24*time.Hour)
		return err
	}
	portal := func(t *testing.T, w *world, c *models.Customer, s *invoices.Sent) error {
		_, err := w.svc.PortalInvoice(t.Context(), *c, *s.Invoice.Number)
		return err
	}
	tests := []struct {
		name  string
		table string
		read  func(t *testing.T, w *world, c *models.Customer, s *invoices.Sent) error
		says  string
	}{
		{"a reminder: the fees", "late_fees", remind, "read the invoices' late fees"},
		{"a reminder: the next fee's tax", "tax_regions", remind, "find the tax rates"},
		{"Coming up: the fees", "late_fees", coming, "read the invoices' late fees"},
		{"the portal: the next fee's tax", "tax_regions", portal, "find the tax rates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := remindingFees(t)
			w.vermont(t)
			w.rules.v.Taxes.LateFees = true
			c := w.fields(t)
			s := w.owing(t, c, "Due soon", "2026-12-11", []string{"billing@kestrel.example"})
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: tt.table})
			if err := tt.read(t, w, c, s); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
