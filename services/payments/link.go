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
	"slices"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/settings"
)

// ToPayInvoice is what can be paid online of inv alone, as the page its
// emailed link opens offers it: ToPay, with inv the one open invoice while
// anything can be paid of it, and none of its customer's others, which the
// link shows nothing of. Its ways are those inv takes, and it may be paid in
// part only while inv may be. c is its customer, whose fees may be waived.
//
// While Settings › Customer portal does not let a link pay, it offers no way
// to, so that a link forwarded to the wrong person cannot be paid from: the
// page sends whoever holds it to sign in (SignInFirst) while it could be
// paid in the portal, and says how else to pay while it could not.
func (s *Service) ToPayInvoice(inv models.Invoice, c models.Customer) *ToPay {
	out := s.payable(c, inv.Currency)
	out.Methods = slices.DeleteFunc(out.Methods, func(m string) bool { return !inv.Takes(m) })
	if inv.PartsOff {
		out.Least = 0
	}
	if inv.Payable() > 0 {
		out.add(inv)
	}
	if p := s.settings.Current().Portal; !p.Allows(settings.SwitchPayFromLink) {
		out.SignInFirst = p.Allows(settings.SwitchPay) && len(out.Usable()) > 0 && out.Owed > 0
		out.Methods = nil
	}
	return out
}

// InvoiceReceipt is the receipt of customer c's payment numbered number,
// drawn as its PDF, as the page the link to the invoice with id offers it:
// only one whose money came in that paid that invoice as it came in. Any
// other is not found, whoever's it is, so that the link tells nothing of the
// customer's other payments; one whose account credit paid the invoice later
// has a receipt that says nothing of it. Nor does it tell of their other
// invoices: of those the same payment paid, the receipt says what they were
// paid in one sum, and names none.
func (s *Service) InvoiceReceipt(ctx context.Context, c models.Customer, invoice uint64, number string) (*documents.File, error) {
	towards := s.db.WithContext(ctx).Model(&models.PaymentAllocation{}).Select("payment_id").
		Where("invoice_id = ? AND from_credit = ?", invoice, false)
	p, err := theirs(s.db.WithContext(ctx).Where("id IN (?)", towards), c, number)
	if err != nil {
		return nil, err
	}
	return s.drawReceipt(ctx, s.db, p, invoice)
}
