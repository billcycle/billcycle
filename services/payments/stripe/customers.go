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

package stripe

import (
	"context"
	"fmt"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// SaveCustomer makes the Stripe customer for one of BillCycle's, or brings the
// one it has up to date, and returns its ID. Cards are saved to it, and
// Stripe's dashboard shows it by its email.
//
// Only what is known is sent: an empty name or email is left as Stripe has
// it rather than cleared, since BillCycle is the only one that ever sets them
// and an empty value means it does not know, not that it should be blank.
//
// Making one is idempotent on BillCycle's reference, so a request sent again
// after a timeout, or by a retry, returns the customer the first one made
// rather than a second.
func (p *Provider) SaveCustomer(ctx context.Context, c provider.Customer) (string, error) {
	if c.ID == "" {
		params := &sdk.CustomerCreateParams{}
		if c.Email != "" {
			params.Email = sdk.String(c.Email)
		}
		if c.Name != "" {
			params.Name = sdk.String(c.Name)
		}
		if c.Reference != "" {
			params.Metadata = map[string]string{metaCustomer: c.Reference}
			params.SetIdempotencyKey("customer:" + c.Reference)
		}
		cu, err := p.client.V1Customers.Create(ctx, params)
		if err != nil {
			return "", wrap("make a Stripe customer", err)
		}
		return cu.ID, nil
	}

	if err := checkID("customer", c.ID); err != nil {
		return "", err
	}
	params := &sdk.CustomerUpdateParams{}
	if c.Email != "" {
		params.Email = sdk.String(c.Email)
	}
	if c.Name != "" {
		params.Name = sdk.String(c.Name)
	}
	if c.Reference != "" {
		params.Metadata = map[string]string{metaCustomer: c.Reference}
	}
	cu, err := p.client.V1Customers.Update(ctx, c.ID, params)
	if err != nil {
		return "", wrap("update Stripe customer "+c.ID, err)
	}
	if cu.Deleted {
		// Deleted in the dashboard: there is nobody to save a card to, and a
		// new customer is BillCycle's to make.
		return "", fmt.Errorf("stripe customer %s was deleted: %w", c.ID, provider.ErrNotFound)
	}
	return cu.ID, nil
}
