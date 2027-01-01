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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// disputedLately is the ledger with three of its payments disputed, as the
// trail says: Copperline's of Dec 6 an hour ago, with its card fee, and its of
// Nov 20 five days ago; Harbor Euro's a month ago. Kestrel's was disputed
// three days ago and is not any longer, and Copperline's latest was refunded
// in part since its dispute, which the trail says as well. It returns the
// world and the moment Copperline's of Nov 20 was disputed.
func disputedLately(t *testing.T) (*world, time.Time) {
	t.Helper()
	w := ledger(t)
	entry := func(number, action string, at time.Time) {
		var p models.Payment
		if err := w.db.Where("number = ?", number).Take(&p).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Create(&models.Activity{
			OccurredAt: at, ActorKind: models.ActorSystem, ActorName: "Stripe", Action: action, Details: "{}",
			CustomerID: &p.CustomerID, SubjectKind: models.SubjectPayment, SubjectID: &p.ID,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	disputed := func(number string, fee int64) {
		if err := w.db.Model(&models.Payment{}).Where("number = ?", number).
			Updates(map[string]any{"status": models.PaymentDisputed, "fee": fee, "provider": "stripe"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	disputed("PAY-2026-0005", 4425)
	disputed("PAY-2026-0003", 0)
	disputed("PAY-2026-0004", 0)
	fiveDaysAgo := now.AddDate(0, 0, -5)
	entry("PAY-2026-0003", payments.ActionDisputed, fiveDaysAgo)
	entry("PAY-2026-0004", payments.ActionDisputed, now.AddDate(0, -1, 0))
	entry("PAY-2026-0002", payments.ActionDisputed, now.AddDate(0, 0, -3))
	entry("PAY-2026-0005", payments.ActionDisputed, now.Add(-time.Hour))
	entry("PAY-2026-0005", payments.ActionRefunded, now.Add(-time.Minute))
	return w, fiveDaysAgo
}

// The payments disputed lately are found from the trail, the latest dispute
// first, each with its customer, the whole charge and who took it: a dispute
// before the moment asked from, a payment no longer disputed, and the trail's
// other entries are left out. A dispute at the very moment asked from is in.
func TestDisputedLately(t *testing.T) {
	w, fiveDaysAgo := disputedLately(t)
	latest := payments.Disputed{
		Number: "PAY-2026-0005", Slug: "copperline-logistics", Customer: "Copperline Logistics", Currency: "USD",
		Amount: 151925, Provider: "stripe", DisputedAt: now.Add(-time.Hour),
	}
	earlier := payments.Disputed{
		Number: "PAY-2026-0003", Slug: "copperline-logistics", Customer: "Copperline Logistics", Currency: "USD",
		Amount: 145000, Provider: "stripe", DisputedAt: fiveDaysAgo,
	}
	for _, tt := range []struct {
		name  string
		since time.Time
		want  []payments.Disputed
	}{
		{"the last three weeks", now.AddDate(0, 0, -21), []payments.Disputed{latest, earlier}},
		{"from the moment of a dispute", fiveDaysAgo, []payments.Disputed{latest, earlier}},
		{"the last two days", now.AddDate(0, 0, -2), []payments.Disputed{latest}},
		{"from now", now, []payments.Disputed{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.Disputed(t.Context(), tt.since)
			if err != nil || got == nil || !slices.EqualFunc(got, tt.want, sameDispute) {
				t.Errorf("disputed since %s = %+v, %v; want %+v", tt.since, got, err, tt.want)
			}
		})
	}
}

// sameDispute compares two disputes, their moments as moments: an engine may
// keep them to the microsecond, and hand them back in UTC.
func sameDispute(a, b payments.Disputed) bool {
	at := a.DisputedAt.Equal(b.DisputedAt)
	a.DisputedAt, b.DisputedAt = time.Time{}, time.Time{}
	return at && a == b
}

// With the database failing, the disputes are not found, and the error says
// what was being looked for.
func TestDisputedLatelyWhenTheDatabaseFails(t *testing.T) {
	w, _ := disputedLately(t)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "activity"})
	got, err := w.svc.Disputed(t.Context(), now.AddDate(0, 0, -21))
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "disputed lately") || got != nil {
		t.Errorf("disputed = %+v, %v; want the database's error", got, err)
	}
}

// A payment taken online links to its own page at the provider, where staff
// answer a dispute, while this server takes payments through that provider:
// its charge's, where the provider's pages go by that, as PayPal's go by the
// capture, and otherwise its payment's. One recorded by hand links nowhere,
// and so does one another provider took.
func TestAPaymentsPageAtItsProvider(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	byCharge := false
	prov.dashboard = func(kind, id string) string {
		if kind == provider.LinkCharge && !byCharge {
			return ""
		}
		return "https://dashboard.example/" + kind + "/" + id
	}
	svc, harbor, _, online := paidOnline(t, w, prov)
	var later models.Invoice
	if err := w.db.Where("number = ?", "INV-2026-0435").Take(&later).Error; err != nil {
		t.Fatal(err)
	}
	byHand, err := svc.Record(t.Context(), sam, check(harbor, later, 1000))
	if err != nil {
		t.Fatal(err)
	}
	page := func(number string) string {
		t.Helper()
		got, err := svc.Get(t.Context(), number)
		if err != nil {
			t.Fatal(err)
		}
		return got.DashboardURL
	}
	byPayment := "https://dashboard.example/" + provider.LinkPayment + "/" + online.ProviderPayment
	if got := page(online.Number); got != byPayment {
		t.Errorf("the payment taken online links to %q, want %q", got, byPayment)
	}
	byCharge = true
	if got, want := page(online.Number), "https://dashboard.example/"+provider.LinkCharge+"/"+online.ProviderCharge; got != want {
		t.Errorf("the payment taken online links to %q where pages go by the charge, want %q", got, want)
	}
	if got := page(byHand.Payment.Number); got != "" {
		t.Errorf("the payment recorded by hand links to %q", got)
	}
	for _, tt := range []struct {
		name    string
		changes map[string]any
		want    string
	}{
		{"another provider took", map[string]any{"provider": "stripe"}, ""},
		{"of no charge", map[string]any{"provider": devpay.Name, "provider_charge": ""}, byPayment},
		{"of neither", map[string]any{"provider_payment": ""}, ""},
	} {
		if err := w.db.Model(&models.Payment{}).Where("id = ?", online.ID).Updates(tt.changes).Error; err != nil {
			t.Fatal(err)
		}
		if got := page(online.Number); got != tt.want {
			t.Errorf("the payment %s links to %q, want %q", tt.name, got, tt.want)
		}
	}
}
