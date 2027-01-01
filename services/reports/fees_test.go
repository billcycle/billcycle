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

package reports_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// Fees collected adds up the processing fees customers paid on payments
// online and what the providers kept of them, as By method counts them, a
// payment whose provider has yet to say what it kept, or said it in another
// currency, counting for nothing and counted apart, and what the providers
// kept besides for disputes, apart from it; in each month, by the day each
// payment came in; and each way payments came online, the card provider's
// first, cards before bank accounts, then PayPal's, then any other's. With
// them come the fees customers pay now.
func TestFees(t *testing.T) {
	w := paidWorld(t)
	w.rules.v.Payments = settings.Payments{
		CardFee: true, CardFeePercent: 3, OfferPayPal: true, PayPalFee: true, PayPalFeePercent: 3.5, PayPalFeeFixed: 30,
	}
	f, err := w.svc.Fees(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if f.Fees != 1510 || f.Kept != 1498 || f.NotKnown != 3 || f.Disputes != 3500 {
		t.Fatalf("Fees = %d, kept %d, not known %d, for disputes %d", f.Fees, f.Kept, f.NotKnown, f.Disputes)
	}
	var months []string
	for _, m := range f.Months {
		if m.Fees != 0 || m.Kept != 0 {
			months = append(months, fmt.Sprintf("%s %d/%d", m.Month, m.Fees, m.Kept))
		}
	}
	if got, want := strings.Join(months, ", "),
		"2026-01 300/320, 2026-02 600/610, 2026-03 270/0, 2026-05 0/240, 2026-06 280/328, 2026-07 60/0"; got != want {
		t.Fatalf("months = %s, want %s", got, want)
	}
	var ways []string
	for _, w := range f.Ways {
		ways = append(ways, fmt.Sprintf("%s %s %d %d/%d of %d, %d not known, %d for disputes", w.Provider, w.Method,
			w.Payments, w.Fees, w.Kept, w.KeptOf, w.NotKnown, w.Disputes))
	}
	if got, want := strings.Join(ways, "\n"), strings.Join([]string{
		"stripe card 4 1170/930 of 30000, 2 not known, 1500 for disputes",
		"stripe bank_account 1 0/240 of 30000, 0 not known, 0 for disputes",
		"paypal paypal 1 280/328 of 8000, 0 not known, 2000 for disputes",
		"dev card 1 60/0 of 0, 1 not known, 0 for disputes",
	}, "\n"); got != want {
		t.Fatalf("ways =\n%s\nwant\n%s", got, want)
	}
	if want := (reports.Terms{
		CardProvider: "stripe", Card: reports.Fee{On: true, Percent: 3}, PayPalProvider: "paypal", PayPal: true,
		PayPalFee: reports.Fee{On: true, Percent: 3.5, Fixed: 30},
	}); f.Terms != want {
		t.Fatalf("terms = %+v, want %+v", f.Terms, want)
	}

	f, err = w.svc.Fees(t.Context(), "", "EUR")
	if err != nil || f.Fees != 0 || f.Kept != 0 || len(f.Ways) != 0 || f.Ways == nil || len(f.Months) != 12 {
		t.Fatalf("fees in euros = %+v, %v", f, err)
	}
	_, err = w.svc.Fees(t.Context(), "", "euros")
	refused(t, err, "currency")
}

// Each read that fails says what it was reading.
func TestFeesThatCannotBeRead(t *testing.T) {
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the currencies", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find the currencies billed in"},
		{"what came in", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, "find how the money came in"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := paidWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Fees(t.Context(), "", ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
