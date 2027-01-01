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

package payments_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// refunded is the ledger with money given back from three of this year's
// payments today, Copperline's check, Harbor Euro's payment and Kestrel's
// cash, in that order, and from last year's check on the last day of last
// year.
func refunded(t *testing.T) *world {
	t.Helper()
	w := ledger(t)
	for _, r := range []struct {
		number string
		amount int64
		reason string
		note   string
	}{
		{"PAY-2026-0005", 7500, models.RefundCustomerAsked, ""},
		{"PAY-2026-0004", 3300, models.RefundOther, "Sent twice"},
		{"PAY-2026-0002", 5000, models.RefundNotDelivered, ""},
	} {
		in := payments.RefundInput{Amount: r.amount, Reason: r.reason, Note: r.note}
		if _, err := w.svc.Refund(t.Context(), sam, r.number, in); err != nil {
			t.Fatal(err)
		}
	}
	var last models.Payment
	if err := w.db.Where("number = ?", "PAY-2026-0001").Take(&last).Error; err != nil {
		t.Fatal(err)
	}
	older := models.Refund{
		PaymentID: last.ID, Amount: 1000, Reason: models.RefundBilledByMistake, RefundedOn: "2025-12-31",
		RefundedBy: "Lee Chen", CreatedAt: now,
	}
	if err := w.db.Create(&older).Error; err != nil {
		t.Fatal(err)
	}
	var share models.PaymentAllocation
	if err := w.db.Where("payment_id = ?", last.ID).Take(&share).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Create(&models.RefundAllocation{RefundID: older.ID, InvoiceID: share.InvoiceID, Amount: 1000}).
		Error; err != nil {
		t.Fatal(err)
	}
	return w
}

// The refunds are listed the latest given back first, the last recorded first
// on the same day, each with its payment and the payment's customer, a page at
// a time; this year's are added up in each currency, the business's first,
// last year's counting for nothing.
func TestListingRefunds(t *testing.T) {
	w := refunded(t)
	tests := []struct {
		name          string
		limit, offset int
		want          []string
	}{
		{"the first page", 50, 0, []string{
			"PAY-2026-0002 Kestrel Law 5000 2026-12-08", "PAY-2026-0004 Harbor Euro 3300 2026-12-08",
			"PAY-2026-0005 Copperline Logistics 7500 2026-12-08", "PAY-2026-0001 Copperline Logistics 1000 2025-12-31",
		}},
		{"a later page", 2, 2, []string{
			"PAY-2026-0005 Copperline Logistics 7500 2026-12-08", "PAY-2026-0001 Copperline Logistics 1000 2025-12-31",
		}},
		{"past the last", 50, 4, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := w.svc.Refunds(t.Context(), tt.limit, tt.offset)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(page.Items))
			for _, r := range page.Items {
				got = append(got, strings.Join([]string{r.Payment.Number, r.Customer.Name,
					strconv.FormatInt(r.Refund.Amount, 10), r.Refund.RefundedOn}, " "))
			}
			if !slices.Equal(got, tt.want) || page.Total != 4 {
				t.Errorf("refunds = %q of %d, want %q of 4", got, page.Total, tt.want)
			}
			if want := []payments.Sum{{Currency: "USD", Amount: 12500}, {Currency: "EUR", Amount: 3300}}; !slices.Equal(
				page.ThisYear, want) {
				t.Errorf("this year = %+v, want %+v", page.ThisYear, want)
			}
		})
	}

	// A refund keeps why it went back, and who gave it back.
	page, err := w.svc.Refunds(t.Context(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r := page.Items[0].Refund; r.Reason != models.RefundOther || r.Note != "Sent twice" || r.RefundedBy != "Sam Ortiz" {
		t.Errorf("refund = %+v", r)
	}

	// With nothing given back, there is nothing to list, and nothing this
	// year, in the business's currency.
	empty, err := newWorld(t).svc.Refunds(t.Context(), 50, 0)
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.Total != 0 ||
		!slices.Equal(empty.ThisYear, []payments.Sum{{Currency: "USD"}}) {
		t.Errorf("no refunds = %+v, %v", empty, err)
	}
}

// The figures over a list count the refunds of its payments, ever: of
// everybody's, or of one customer's.
func TestFiguresCountRefunds(t *testing.T) {
	w := refunded(t)
	for customer, want := range map[string]int64{
		"": 4, "copperline-logistics": 2, "harbor-euro": 1, "kestrel-law": 1, "nobody-at-all": 0,
	} {
		got, err := w.svc.Figures(t.Context(), customer)
		if err != nil || got.Refunds != want {
			t.Errorf("%q: %d refunds, %v; want %d", customer, got.Refunds, err, want)
		}
	}
}

// Each statement the refunds list sends, failed in turn, is an error that
// says what was being read, never the client's fault.
func TestEveryRefundListStatementThatFails(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"counting", q("refunds", 0), "count the refunds"},
		{"the page", q("refunds", 1), "list the refunds"},
		{"the payments", q("payments", 0), "find the refunds' payments"},
		{"the customers", q("customers", 0), "find the payments' customers"},
		{"this year's", testsupport.Fault{Op: testsupport.Row, Table: "refunds"}, "find this year's refunds"},
		{"the money to give back", q("payments", 1), "find the money to give back"},
		{"whose it is", q("customers", 1), "find the payments' customers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := refunded(t)
			var c models.Customer
			if err := w.db.Where("slug = ?", "copperline-logistics").Take(&c).Error; err != nil {
				t.Fatal(err)
			}
			w.toGiveBack(t, c, 2500, "2026-12-07")
			testsupport.Fail(t, w.db, tt.fault)
			_, err := w.svc.Refunds(t.Context(), 50, 0)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}
}
