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

package payments

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// StaffAutopay is a customer's autopay as staff see it, on the customer's
// page and in the subscription editor: the customer, and their autopay as
// the portal has it, with the agreement in force and how it was given.
//
// While it is not on, it has what turning it on with a support code takes:
// whether Settings lets staff (CodesOn), what a code would turn it on with
// (ByCode, nil while no saved method could be charged), and the code sent
// that still works (Code, nil while none does).
//
// While it is paused, GaveUp says why: the number of the invoice whose last
// try was declined, when that paused it, and "" when the method it charged
// was taken away, as it is while autopay is on or off.
type StaffAutopay struct {
	Customer models.Customer
	*Autopay
	CodesOn bool
	ByCode  *CodeOffer
	Code    *models.SupportCode
	GaveUp  string
}

// AutopayFor is the autopay of the customer whose slug is slug, archived or
// not, as staff see it.
func (s *Service) AutopayFor(ctx context.Context, slug string) (*StaffAutopay, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	a, err := s.AutopayOf(ctx, c)
	if err != nil {
		return nil, err
	}
	out := &StaffAutopay{Customer: c, Autopay: a, CodesOn: s.settings.Current().Autopay.SupportCode}
	if a.Status == models.AutopayOn {
		return out, nil
	}
	if a.Status == models.AutopayPaused {
		if out.GaveUp, err = s.gaveUpAt(ctx, c.ID); err != nil {
			return nil, err
		}
	}
	out.ByCode = s.codeOffer(c, a.Methods)
	if out.Code, err = openCode(ctx, s.db, c.ID, s.now()); err != nil {
		return nil, err
	}
	return out, nil
}

// gaveUpAt is the number of the invoice whose last try was declined, when
// that is what paused the autopay of the customer with id, and "" when its
// method's going did. Nothing but the trail keeps why: a pause clears the
// method either way, and the card that was declined stays saved. The latest
// pause is the one autopay waits in, as it is on again between any two.
func (s *Service) gaveUpAt(ctx context.Context, id uint64) (string, error) {
	var last models.Activity
	if err := s.db.WithContext(ctx).Select("id", "details").
		Where("customer_id = ? AND action = ?", id, ActionAutopayPaused).Order("id DESC").Limit(1).
		Find(&last).Error; err != nil {
		return "", fmt.Errorf("read why customer %d's autopay is paused: %w", id, err)
	}
	if invoice, declined := declinedAt(last.Details); declined {
		return invoice, nil
	}
	return "", nil
}

// declinedAt reads the details a pause was logged with: the number of the
// invoice whose last try was declined, and whether a decline is what paused
// it. Details that are not what pausing writes, or none at all, say nothing
// of a decline, and the page says the method is gone.
func declinedAt(details string) (string, bool) {
	var said struct {
		Declined bool   `json:"declined"`
		Invoice  string `json:"invoice"`
	}
	if json.Unmarshal([]byte(details), &said) != nil || !said.Declined {
		return "", false
	}
	return said.Invoice, true
}

// TurnOffAutopayFor turns off the autopay of the customer whose slug is slug,
// as by, a member of staff, turned it off, with the customer or on their
// word (TurnOffAutopay): it ends their agreement, charges none of their
// subscriptions, and emails nobody. Turning it back on takes the customer,
// as it took their agreement to turn it on.
func (s *Service) TurnOffAutopayFor(ctx context.Context, by audit.Actor, slug string) (*StaffAutopay, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if _, err := s.TurnOffAutopay(ctx, by, c); err != nil {
		return nil, err
	}
	// The customer is read again, as turning autopay off left them.
	return s.AutopayFor(ctx, slug)
}

// AutopayDue is an invoice autopay is to charge: the subscription whose next
// run makes it, the run's day and the day the invoice is due, and what it
// comes to with its tax, in minor units of its currency.
type AutopayDue struct {
	Subscription uint64
	RunOn, DueOn string
	Total        int64
	Currency     string
}

// AutopayCharge is a charge autopay is to make: the invoice it pays
// (AutopayDue), the day it charges it, and the fee its method adds, in minor
// units of the invoice's currency.
type AutopayCharge struct {
	AutopayDue
	On  string
	Fee int64
}

// NextCharge is the soonest of dues that a, customer c's autopay, charges:
// on the day each is issued or on its due date, as a charges, with the fee
// its method adds, a card's or PayPal's, as paying online adds it, and none
// for a bank account, nor for a customer whose fees are waived. It is nil
// while autopay charges nothing, off or paused waiting for another method,
// and while nothing is due. Two on the same day are taken in the order
// given.
func (s *Service) NextCharge(c models.Customer, a *Autopay, dues []AutopayDue) *AutopayCharge {
	if a == nil || a.Status != models.AutopayOn || a.Method == nil {
		return nil
	}
	var next *AutopayCharge
	for _, d := range dues {
		on := d.RunOn
		if a.ChargeOn == models.ChargeOnDue {
			on = d.DueOn
		}
		if next == nil || on < next.On {
			next = &AutopayCharge{AutopayDue: d, On: on}
		}
	}
	if next != nil {
		next.Fee = FeeFor(s.paymentsFor(c), a.Method.Kind, next.Total)
	}
	return next
}
