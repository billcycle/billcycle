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

package subscriptions

import (
	"context"
	"fmt"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// Issued is what a subscription's page says of the invoices its runs made:
// the latest, newest first, with the payment that paid each one paid; and
// how many it issued this year where the business is, with what they came
// to, drafts and void ones left out. Each of the latest says where autopay
// stands with it now (autopayStands), and NextTries are the days autopay next
// tries those it is retrying, by id, as the retry days Settings › Autopay &
// retries sets now, as autopay's own are; "" for one the days cut short since
// leave no try for.
type Issued struct {
	Latest    []models.Invoice
	PaidWith  map[uint64]invoices.PaidBy
	Count     int64
	Total     int64
	Currency  string
	NextTries map[uint64]string
}

// Issued are the invoices the subscription sub's runs made: the latest
// limit, a draft kept for staff to send among them, and this year's count
// and total.
func (s *Service) Issued(ctx context.Context, sub models.Subscription, limit int) (Issued, error) {
	out := Issued{Currency: sub.Currency}
	if err := s.db.WithContext(ctx).Where("subscription_id = ?", sub.ID).
		Order("run_on DESC").Order("id DESC").Limit(limit).Find(&out.Latest).Error; err != nil {
		return Issued{}, fmt.Errorf("read the subscription's invoices: %w", err)
	}
	if err := s.autopayStands(ctx, s.db, out.Latest); err != nil {
		return Issued{}, err
	}
	var paid []uint64
	retries := s.settings.Current().Autopay.Retries()
	out.NextTries = map[uint64]string{}
	for _, inv := range out.Latest {
		if inv.Status == models.InvoicePaid {
			paid = append(paid, inv.ID)
		}
		if inv.Status == models.InvoiceDue && inv.AutopayState == models.AutopayRetrying {
			out.NextTries[inv.ID], _ = inv.NextAutopayTry(retries)
		}
	}
	var err error
	if out.PaidWith, err = s.invoices.PaidWith(ctx, paid); err != nil {
		return Issued{}, err
	}
	var sum struct {
		N     int64
		Total int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).
		Select("COUNT(*) AS n, COALESCE(SUM(total), 0) AS total").
		Where("subscription_id = ? AND status IN ? AND issued_on >= ?", sub.ID, sent, s.yearStart()).
		Scan(&sum).Error; err != nil {
		return Issued{}, fmt.Errorf("count the subscription's invoices this year: %w", err)
	}
	out.Count, out.Total = sum.N, sum.Total
	return out, nil
}

// Why a subscription's run waits, which its page says.
const (
	// WaitsArchived is a customer who was archived: nobody bills them until
	// they are brought back.
	WaitsArchived = "archived"
	// WaitsCurrency is a customer who pays in another currency now than its
	// amounts are in.
	WaitsCurrency = "currency"
)

// Waits is why one's next run waits rather than running when its day comes:
// one of the reasons above, or empty when nothing holds it.
func Waits(one *One) string {
	switch {
	case !runs(one.Subscription.Status) || one.Subscription.NextRunOn == nil:
		return ""
	case one.Customer.ArchivedAt != nil:
		return WaitsArchived
	case one.Customer.Currency != one.Subscription.Currency:
		return WaitsCurrency
	default:
		return ""
	}
}
