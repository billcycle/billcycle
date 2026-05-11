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
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// onAutopay has c's autopay on, charging a saved method on the day they
// chose.
func onAutopay(chargeOn string) func(*models.Customer) {
	method := uint64(1)
	return func(c *models.Customer) {
		c.Autopay, c.AutopayMethodID, c.AutopayChargeOn = models.AutopayOn, &method, chargeOn
	}
}

// A draft made by hand that staff ticked to be charged by autopay, as its
// customer agreed, waits for autopay once sent while their autopay is on: on
// the day it is sent, or on its due date for a customer charged then, as a
// subscription's run does. One not ticked, and one sent after their autopay
// was paused, waiting for another method, are paid by hand.
func TestADraftAutopayCharges(t *testing.T) {
	tests := []struct {
		name, chargeOn string
		ticked         bool
		autopay        string
		on, state      string
	}{
		{"charged when sent", models.ChargeOnIssued, true, models.AutopayOn, today, models.AutopayWaiting},
		{"charged when due", models.ChargeOnDue, true, models.AutopayOn, "2026-12-23", models.AutopayWaiting},
		{"not ticked", models.ChargeOnIssued, false, models.AutopayOn, "", ""},
		{"autopay paused", models.ChargeOnIssued, true, models.AutopayPaused, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.customer(t, "Kestrel Law", "Burlington", "VT", onAutopay(tt.chargeOn))
			in := redesign(c)
			in.Autopay = &tt.ticked
			d := w.make(t, in)
			if d.Invoice.AutopayAgreed != tt.ticked {
				t.Fatalf("the draft keeps autopay %t", d.Invoice.AutopayAgreed)
			}
			if tt.autopay != models.AutopayOn {
				if err := w.db.Model(c).Update("autopay", tt.autopay).Error; err != nil {
					t.Fatal(err)
				}
			}
			sent := w.send(t, d, "billing@kestrel.example").Invoice
			if sent.AutopayOn != tt.on || sent.AutopayState != tt.state || sent.AutopayAgreed != tt.ticked {
				t.Errorf("sent on autopay %q from %q, agreed %t", sent.AutopayState, sent.AutopayOn, sent.AutopayAgreed)
			}
		})
	}
}

// The tick is kept with the draft until it is changed: a save that leaves it
// out keeps it, and one that says otherwise changes it. Ticked while the
// customer's autopay is off, it is refused under the field, as only their
// agreement lets autopay charge them; their autopay paused, waiting for
// another method, still charges what it is ticked for once it has one.
func TestTheAutopayTickOnADraft(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.customer(t, "Kestrel Law", "Burlington", "VT", onAutopay(models.ChargeOnIssued))
	yes, no := true, false
	in := redesign(c)
	in.Autopay = &yes
	id := w.make(t, in).Invoice.ID

	// The unticking save changes nothing else, so it is the tick that
	// makes it a change.
	in.Autopay = nil
	in.Title = "Website redesign, first half"
	kept, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil || !kept.Invoice.AutopayAgreed {
		t.Fatalf("left out, the tick is %+v (%v)", kept, err)
	}
	in.Autopay = &no
	unticked, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil || unticked.Invoice.AutopayAgreed {
		t.Fatalf("unticked, it is %+v (%v)", unticked, err)
	}
	// Ticking it again is a change of its own, though nothing else is.
	in.Autopay = &yes
	ticked, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil || !ticked.Invoice.AutopayAgreed {
		t.Fatalf("ticked again, it is %+v (%v)", ticked, err)
	}

	if err := w.db.Model(c).Update("autopay", models.AutopayPaused).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Errorf("ticked while autopay is paused: %v", err)
	}
	if err := w.db.Model(c).Update("autopay", models.AutopayOff).Error; err != nil {
		t.Fatal(err)
	}
	for name, save := range map[string]func() error{
		"made": func() error { _, err := w.svc.Create(t.Context(), sam, in); return err },
		"changed": func() error {
			_, err := w.svc.Change(t.Context(), sam, id, in)
			return err
		},
	} {
		e, field := refusal(t, save())
		if e.Code != apierr.CodeAutopayOff || field != "autopay" ||
			e.Message != "Autopay is off for Kestrel Law: they pay this invoice from the email or the portal." {
			t.Errorf("%s while autopay is off: %s %q under %q", name, e.Code, e.Message, field)
		}
	}
	// Left out, or unticked, it saves.
	for _, tick := range []*bool{nil, &no} {
		in.Autopay = tick
		if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
			t.Errorf("saved with autopay %v while it is off: %v", tick, err)
		}
	}
}
