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

package quotes

import (
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// Starts are the days an approved quote's parts are billed from, as the
// notes beside its lines say them: Monthly, the day of the first run that
// bills what it bills every month, and Once, of the run that bills what it
// bills once, for a quote billing that with the subscription. Each is ""
// when the quote has no such part, or when it is not known, as for lines
// taken off the subscription since.
type Starts struct {
	Monthly, Once string
}

// StartsOf are the days q's parts are billed from, by sub, the
// subscription its approval made or grew, nil for none, with lines, those
// of sub's the quote added (any others are passed over), and invoices,
// those made for q, which hold the run that billed its one-time part once
// that run is made.
func StartsOf(q models.Quote, sub *models.Subscription, lines []models.SubscriptionLine,
	invoices []models.Invoice,
) Starts {
	var out Starts
	if q.Status != models.QuoteApproved || sub == nil {
		return out
	}
	// The lines of a subscription of its own start with it; those added to
	// one each keep the day they start.
	if sub.QuoteID != nil && *sub.QuoteID == q.ID {
		out.Monthly = sub.StartsOn
	} else {
		for _, l := range lines {
			if !l.Once && l.QuoteID != nil && *l.QuoteID == q.ID && l.StartsOn != nil {
				out.Monthly = *l.StartsOn
				break
			}
		}
	}
	if q.OneTimeAs != models.QuoteOnceSubscription {
		return out
	}
	if p := subscriptions.PartOf(*sub, lines, q.ID); p != nil {
		out.Once = p.On
		return out
	}
	for _, inv := range invoices {
		if inv.QuotePart == models.QuotePartOneTime && inv.RunOn != nil {
			out.Once = *inv.RunOn
		}
	}
	return out
}
