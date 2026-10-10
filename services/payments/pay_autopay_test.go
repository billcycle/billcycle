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
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// The Pay page is told which of the saved methods it offers autopay charges,
// to say so beside it: the one it charges while it is on, and none while it
// is off, or paused waiting for another, or where nothing saved is offered.
func TestThePayPageKnowsWhatAutopayCharges(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	card := w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 4, 2028)
	w.saved(t, harbor, devpay.Name, models.MethodBankAccount, "", 0, 0)
	for _, tt := range []struct {
		name, state string
		method      *uint64
		saved       bool
		want        uint64
	}{
		{"on, charging the card", models.AutopayOn, &card.ID, true, card.ID},
		{"paused", models.AutopayPaused, nil, true, 0},
		{"off", models.AutopayOff, nil, true, 0},
		{"on, with nothing saved offered", models.AutopayOn, &card.ID, false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := harbor
			c.Autopay, c.AutopayMethodID = tt.state, tt.method
			pay, err := svc.ToPay(t.Context(), c, tt.saved)
			if err != nil {
				t.Fatal(err)
			}
			if pay.AutopayMethod != tt.want {
				t.Errorf("autopay charges %d, want %d", pay.AutopayMethod, tt.want)
			}
		})
	}
}
