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
	"testing"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
)

// What an invoice was sent as is sent as it was kept; an invoice kept with
// nothing, which only a draft is, says nothing rather than failing.
func TestNewSentAs(t *testing.T) {
	kept := &models.SentAs{
		Business:  models.SentBusiness{Name: "Fjord Works", LegalName: "Fjord Works LLC", DateFormat: "iso"},
		Customer:  models.SentCustomer{Name: "Kestrel Law", Contact: "Dr. Nora Fields", City: "Burlington", Country: "US"},
		ShowRates: true, FootNote: "Thank you.", Language: "en",
	}
	got := sheet.NewSentAs(kept)
	want := sheet.SentAs{
		Business:  sheet.Business{Name: "Fjord Works", LegalName: "Fjord Works LLC", DateFormat: "iso"},
		Customer:  sheet.Billed{Name: "Kestrel Law", Contact: "Dr. Nora Fields", City: "Burlington", Country: "US"},
		ShowRates: true, FootNote: "Thank you.", Language: "en",
	}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := sheet.NewSentAs(nil); got != (sheet.SentAs{}) {
		t.Errorf("of nothing: %+v", got)
	}
}
