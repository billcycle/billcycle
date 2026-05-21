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

package creditnotes

import (
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	cnsvc "github.com/billcycle/billcycle/services/creditnotes"
)

// A customer whose invoices go to no address of their own has their credit
// notes emailed to their contact, and one with neither to nobody, which the
// page is sent as an empty list.
func TestCustomerSendTo(t *testing.T) {
	tests := []struct {
		c    models.Customer
		want []string
	}{
		{models.Customer{SendTo: []string{"a@x.example", "b@x.example"}, Email: "c@x.example"}, []string{"a@x.example", "b@x.example"}},
		{models.Customer{Email: "c@x.example"}, []string{"c@x.example"}},
		{models.Customer{}, []string{}},
	}
	for _, tt := range tests {
		if got := newCustomerResponse(tt.c).SendTo; got == nil || !slices.Equal(got, tt.want) {
			t.Errorf("send to %#v, want %q", got, tt.want)
		}
	}
}

// A credit note's page names the customer's next invoice when one is
// coming, and sends an entry whose details cannot be read with none.
func TestCreditNotePage(t *testing.T) {
	o := &cnsvc.One{
		Note: models.CreditNote{Number: "CN-2026-0007"}, Next: &cnsvc.Next{On: "2027-01-01", Amount: 12000},
		History: []cnsvc.Happened{{Action: cnsvc.ActionIssued, Details: "{"}},
	}
	got := newCreditNoteResponse(o)
	if got.Next == nil || *got.Next != (nextResponse{On: "2027-01-01", Amount: 12000}) {
		t.Errorf("next %+v", got.Next)
	}
	if len(got.History) != 1 || string(got.History[0].Details) != "{}" {
		t.Errorf("history %+v", got.History)
	}
	if newNextResponse(nil) != nil || numberOf(nil) != nil || numberOf(&models.Invoice{}) != nil {
		t.Error("nothing named something")
	}
}
