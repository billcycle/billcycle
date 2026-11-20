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

package invoices

import (
	"context"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// autopayCharges is the saved method autopay charges c's invoices to now,
// read through tx, or nil while it charges them nothing, as the payments say
// (Paying.AutopayMethodsIn): c's autopay is off, or paused, waiting for another
// method, for whatever reason. Without the payments nothing is charged.
func (s *Service) autopayCharges(ctx context.Context, tx *gorm.DB, c models.Customer) (*models.PaymentMethod, error) {
	if s.paying == nil {
		return nil, nil
	}
	charged, err := s.paying.AutopayMethodsIn(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	m, on := charged[c.ID]
	if !on {
		return nil, nil
	}
	return &m, nil
}

// autopayStands has invs, read through tx to be shown, told of, reminded or
// charged a late fee, say where autopay stands with each now, as the payments
// say (Paying.AutopayStands): one it waits to charge, or tries again, and
// will not now, reads as one to be paid by hand. Each is read with the ids of
// its customer and its subscription, and none of them is to be saved as it
// then reads.
func (s *Service) autopayStands(ctx context.Context, tx *gorm.DB, invs ...*models.Invoice) error {
	if s.paying == nil {
		return nil
	}
	return s.paying.AutopayStands(ctx, tx, invs...)
}
