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
	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// CannotTake says why sub cannot take the lines a quote in currency bills
// every month, as a refusal of the quote's subscription; nil when it can. A
// quote's monthly line is billed on each invoice sub makes, so sub must make
// one every month, and more of them: one ended, cancelled by its customer, or
// with no run to come makes none, and one billed in another currency could
// not bill the line in the quote's.
func (s *Service) CannotTake(sub models.Subscription, currency string) error {
	refuse := func(format string, args ...any) error {
		return apierr.Validation(format, args...).WithDetails(map[string]any{"field": "subscription"})
	}
	switch {
	case sub.Status == models.SubscriptionEnded:
		return refuse("%s has ended.", sub.Name)
	case sub.Cancelled():
		return refuse("%s was cancelled, and ends after %s.", sub.Name, utils.FullDay(*sub.CancelEndsOn))
	case sub.EveryUnit != models.EveryMonths || sub.EveryCount != 1:
		return refuse("%s is not billed every month, so a monthly line cannot join it.", sub.Name)
	case sub.Currency != currency:
		return refuse("%s bills in %s, and the quote is in %s.", sub.Name, sub.Currency, currency)
	case s.billsFrom(sub) == nil:
		return refuse("%s makes no more invoices.", sub.Name)
	}
	return nil
}
