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
	"slices"
	"strings"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/apierr"
)

// Wallets sees that Stripe offers Apple Pay and Google Pay at domain, the
// host customers reach this server at. Stripe's card field leaves both out at
// a host the account has not registered, so one it has not is registered
// here, which is all there is to do: Stripe answers what Apple asks of a site
// itself. A host that either is off at is checked again, as Stripe turns one
// on only when it is asked to look once more.
//
// It returns what stands in the way, in words for staff, and nothing once
// both are on. A host turned off in Stripe stays off, as somebody chose that.
func (p *Provider) Wallets(ctx context.Context, domain string) (string, error) {
	d, err := p.walletDomain(ctx, domain)
	if err == nil && d.Enabled && walletsOff(d) != "" {
		d, err = p.client.V1PaymentMethodDomains.Validate(ctx, d.ID, &sdk.PaymentMethodDomainValidateParams{})
	}
	var se *sdk.Error
	switch {
	case errors.As(err, &se) && se.HTTPStatusCode == http.StatusForbidden:
		return apierr.English("This key may not see to payment method domains, so whether Apple Pay and Google Pay are "+
			"on for %s wasn’t checked. Give it Payment Method Domains, Write, or add the address in Stripe yourself.", domain), nil
	case err != nil:
		return "", wrap("register the site's address for Apple Pay and Google Pay", err)
	case !d.Enabled:
		return apierr.English("Apple Pay and Google Pay are off: %s is turned off in Stripe, under Payment method "+
			"domains.", domain), nil
	}
	return walletsOff(d), nil
}

// walletDomain is domain as the account has it registered, which it is now if
// it was not. Two servers that start together may both find it missing: the
// key they share has Stripe register it once.
func (p *Provider) walletDomain(ctx context.Context, domain string) (*sdk.PaymentMethodDomain, error) {
	list := &sdk.PaymentMethodDomainListParams{DomainName: sdk.String(domain)}
	for d, err := range p.client.V1PaymentMethodDomains.List(ctx, list).All(ctx) {
		if err != nil || d.DomainName == domain {
			return d, err
		}
	}
	create := &sdk.PaymentMethodDomainCreateParams{DomainName: sdk.String(domain)}
	create.SetIdempotencyKey("domain:" + domain)
	d, err := p.client.V1PaymentMethodDomains.Create(ctx, create)
	if err == nil {
		p.log.Info("registered the site's address with Stripe, for Apple Pay and Google Pay", "domain", domain)
	}
	return d, err
}

// walletsOff says which of the two Stripe has not turned on at d, with the
// reason it gives; nothing when both are on.
func walletsOff(d *sdk.PaymentMethodDomain) string {
	var off, said []string
	see := func(wallet, why string) {
		off = append(off, wallet)
		if why = redact(why); why != "" && !slices.Contains(said, why) {
			said = append(said, why)
		}
	}
	if a := d.ApplePay; a == nil || a.Status != sdk.PaymentMethodDomainApplePayStatusActive {
		var why string
		if a != nil && a.StatusDetails != nil {
			why = a.StatusDetails.ErrorMessage
		}
		see("Apple Pay", why)
	}
	if g := d.GooglePay; g == nil || g.Status != sdk.PaymentMethodDomainGooglePayStatusActive {
		var why string
		if g != nil && g.StatusDetails != nil {
			why = g.StatusDetails.ErrorMessage
		}
		see("Google Pay", why)
	}
	if len(off) == 0 {
		return ""
	}
	wallets := off[0]
	if len(off) > 1 {
		wallets = apierr.English("Apple Pay and Google Pay")
	}
	if len(said) == 0 {
		return apierr.English("Stripe hasn’t turned on %s for %s.", wallets, d.DomainName)
	}
	return apierr.English("Stripe hasn’t turned on %s for %s. It says: “%s”", wallets, d.DomainName,
		strings.Join(said, " "))
}
