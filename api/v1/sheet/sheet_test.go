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

package sheet_test

import (
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
)

// What an invoice was sent as is sent as it was kept, how it could be paid
// online too, its card fee's percent to two places; an invoice kept with
// nothing, which only a draft is, says nothing rather than failing.
func TestNewSentAs(t *testing.T) {
	kept := &models.SentAs{
		Business:  models.SentBusiness{Name: "Fjord Works", LegalName: "Fjord Works LLC", DateFormat: "iso"},
		Customer:  models.SentCustomer{Name: "Kestrel Law", Contact: "Dr. Nora Fields", City: "Burlington", Country: "US"},
		ShowRates: true, FootNote: "Thank you.", Language: "en",
	}
	want := sheet.SentAs{
		Business:  sheet.Business{Name: "Fjord Works", LegalName: "Fjord Works LLC", DateFormat: "iso"},
		Customer:  sheet.Billed{Name: "Kestrel Law", Contact: "Dr. Nora Fields", City: "Burlington", Country: "US"},
		ShowRates: true, FootNote: "Thank you.", Language: "en",
	}
	tests := []struct {
		name   string
		paying *models.SentPaying
		want   *sheet.Paying
	}{
		{"not payable online", nil, nil},
		{
			"payable online",
			&models.SentPaying{Site: "billing.example.com", Methods: []string{"card", "bank_account"}, FeeRate: 2900, FeeFixed: 30},
			&sheet.Paying{Site: "billing.example.com", Methods: []string{"card", "bank_account"}, FeePercent: 2.9, FeeFixed: 30},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := *kept
			k.Paying = tt.paying
			w := want
			w.Paying = tt.want
			if got := sheet.NewSentAs(&k); !reflect.DeepEqual(got, w) {
				t.Errorf("got  %+v\nwant %+v", got, w)
			}
		})
	}
	if got := sheet.NewSentAs(nil); !reflect.DeepEqual(got, sheet.SentAs{}) {
		t.Errorf("of nothing: %+v", got)
	}
}

// The deposit an invoice for the rest of a quote takes off is sent with the
// deposit invoice's number; an invoice that takes none sends none.
func TestNewDeposit(t *testing.T) {
	if got := sheet.NewDeposit(models.Invoice{Total: 50000}, ""); got != nil {
		t.Errorf("NewDeposit = %+v, want none", got)
	}
	got := sheet.NewDeposit(models.Invoice{Total: 40000, Deposit: 10000}, "INV-2026-0042")
	if got == nil || *got != (sheet.Deposit{Amount: 10000, Number: "INV-2026-0042"}) {
		t.Errorf("NewDeposit = %+v, want $100.00 from INV-2026-0042", got)
	}
}
