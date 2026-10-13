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
	"fmt"

	"github.com/billcycle/billcycle/models"
)

// waitingTry is a try autopay will make at an invoice it waits to charge or
// is retrying: the invoice, its customer, the saved method it charges, and
// the day of the try (models.Invoice.NextAutopayTry).
type waitingTry struct {
	inv models.Invoice
	c   models.Customer
	m   models.PaymentMethod
	on  string
}

// waitingTries are the tries autopay will make at the invoices it waits to
// charge or is retrying, as claimCharge readies them on their days: none at
// an invoice with no try left, nor at one it would stop charging
// (autopayMethod), hold for a bank payment clearing for all it owes, or hold
// while the provider of the method it charges takes no payments.
func (s *Service) waitingTries(ctx context.Context) ([]waitingTry, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Where("status = ? AND autopay_state IN ?", models.InvoiceDue,
		[]string{models.AutopayWaiting, models.AutopayRetrying}).Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay charges: %w", err)
	}
	if len(invs) == 0 {
		return nil, nil
	}
	ids := make([]uint64, 0, len(invs))
	for _, inv := range invs {
		ids = append(ids, inv.CustomerID)
	}
	var cs []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&cs).Error; err != nil {
		return nil, fmt.Errorf("find the customers autopay charges: %w", err)
	}
	customers := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		customers[c.ID] = c
	}
	retries := s.settings.Current().Autopay.Retries()
	out := []waitingTry{}
	for _, inv := range invs {
		on, ok := inv.NextAutopayTry(retries)
		if !ok || inv.Payable() == 0 {
			continue
		}
		c := customers[inv.CustomerID]
		m, why, err := s.autopayMethod(ctx, s.db, c, inv)
		if err != nil {
			return nil, err
		}
		if why == "" && ready(s.through(m.Kind)) {
			out = append(out, waitingTry{inv: inv, c: c, m: m, on: on})
		}
	}
	return out, nil
}

// NextTry is the day autopay next tries a charge, as 2006-01-02, which
// Settings › Server says beside its last run: the soonest of the days of the
// tries it will make at the invoices it waits to charge or is retrying
// (waitingTries), and of the day it charges the invoice of a run to come
// (ComingCharges.AutopayFirst). A day gone by is today's, as autopay makes
// such a try at its next pass. "" when none is to come.
func (s *Service) NextTry(ctx context.Context) (string, error) {
	tries, err := s.waitingTries(ctx)
	if err != nil {
		return "", err
	}
	next := ""
	soonest := func(on string) {
		if on != "" && (next == "" || on < next) {
			next = on
		}
	}
	for _, w := range tries {
		soonest(w.on)
	}
	if s.charging.Coming != nil {
		first, err := s.charging.Coming.AutopayFirst(ctx)
		if err != nil {
			return "", err
		}
		soonest(first)
	}
	if today := s.Today(); next != "" && next < today {
		next = today
	}
	return next, nil
}
