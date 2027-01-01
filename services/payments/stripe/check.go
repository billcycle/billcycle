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
	"errors"
	"net/http"
	"strings"
	"time"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/apierr"
)

// Check reads the account's webhook endpoints, for Settings › Payments' check
// of Stripe's keys before they are saved: reading them at all says the key
// works, and the endpoint at webhookURL says whether this server hears about
// payments. It returns what is wrong, in words for staff: no endpoint there,
// one that is turned off, or one that does not send every event BillCycle
// needs. A payment whose event never arrives is still found by the hourly
// catch-up, but a customer waits an hour for it.
//
// A restricted key may be refused the endpoints. Listing the events, which
// the catch-up needs anyway, then says whether the key works, and the
// endpoint goes unchecked, which is said.
func (p *Provider) Check(ctx context.Context, webhookURL string) ([]string, error) {
	params := &sdk.WebhookEndpointListParams{}
	params.Limit = sdk.Int64(100)
	var problems []string
	found := false
	for ep, err := range p.client.V1WebhookEndpoints.List(ctx, params).All(ctx) {
		if err != nil {
			if se := (*sdk.Error)(nil); errors.As(err, &se) && se.HTTPStatusCode == http.StatusForbidden {
				now := time.Now()
				if _, err := p.Events(ctx, now.Add(-time.Hour), now); err != nil {
					return nil, err
				}
				return []string{apierr.English("This key may not read webhook endpoints, so whether Stripe sends this " +
					"server its events wasn’t checked.")}, nil
			}
			return nil, wrap("list Stripe's webhook endpoints", err)
		}
		if ep.URL != webhookURL {
			continue
		}
		found = true
		if ep.Status != "enabled" {
			problems = append(problems, apierr.English("The webhook endpoint for this server is turned off in Stripe."))
		}
		if missing := missingEvents(ep.EnabledEvents); len(missing) > 0 {
			problems = append(problems, apierr.English("The webhook endpoint for this server doesn’t send %s.",
				strings.Join(missing, ", ")))
		}
	}
	if !found {
		problems = append(problems, apierr.English("No webhook endpoint in Stripe sends events to %s. Add one with "+
			"these events: %s.", webhookURL, strings.Join(EventTypes(), ", ")))
	}
	return problems, nil
}

// missingEvents is the events BillCycle needs that an endpoint does not send,
// sorted. "*" sends them all.
func missingEvents(enabled []string) []string {
	on := map[string]bool{}
	for _, e := range enabled {
		if e == "*" {
			return nil
		}
		on[e] = true
	}
	var out []string
	for _, e := range EventTypes() {
		if !on[e] {
			out = append(out, e)
		}
	}
	return out
}
