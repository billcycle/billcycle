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
	"fmt"
	"log/slog"
	"net/http"

	sdk "github.com/stripe/stripe-go/v87"
)

// ErrKeyRefused is a secret key Stripe does not take: mistyped, rolled, or
// deleted in Stripe's dashboard.
var ErrKeyRefused = errors.New("stripe refused the key")

// Account is the Stripe account a key belongs to, as Settings › Payments
// names it: its ID, the name it goes by, and whether the key moves real
// money. A restricted key that may not read the account leaves its ID and
// name unknown.
type Account struct {
	ID   string
	Name string
	Live bool
}

// Account reads the account the key belongs to. Its name is the business's
// as Stripe has it, or else the dashboard's name for it.
func (p *Provider) Account(ctx context.Context) (Account, error) {
	out := Account{Live: p.live}
	a, err := p.client.V1Accounts.Retrieve(ctx, &sdk.AccountRetrieveParams{})
	if err != nil {
		var se *sdk.Error
		switch {
		case errors.As(err, &se) && se.HTTPStatusCode == http.StatusUnauthorized:
			return Account{}, fmt.Errorf("read the Stripe account: %w: %s", ErrKeyRefused, describe(se))
		case errors.As(err, &se) && se.HTTPStatusCode == http.StatusForbidden:
			// A restricted key needs only what BillCycle does, which the
			// account is not.
			return out, nil
		}
		return Account{}, wrap("read the Stripe account", err)
	}
	out.ID = a.ID
	switch {
	case a.BusinessProfile != nil && a.BusinessProfile.Name != "":
		out.Name = a.BusinessProfile.Name
	case a.Settings != nil && a.Settings.Dashboard != nil:
		out.Name = a.Settings.Dashboard.DisplayName
	}
	return out, nil
}

// Connection is what trying keys found: the account they belong to, and
// what stands in the way of Stripe telling this server about payments, in
// words for staff.
type Connection struct {
	Account  Account
	Problems []string
}

// Try tries keys before they are saved, as Settings › Payments' check and
// every save of the keys do: the secret key must read its account and the
// webhook endpoints (Check), and the publishable key, when there is one, be
// for the same mode. The signing secret is not needed: it only verifies the
// events Stripe sends. A key Stripe refuses is ErrKeyRefused.
func Try(ctx context.Context, opts Options, webhookURL string, log *slog.Logger) (Connection, error) {
	p, err := build(opts, log)
	if err != nil {
		return Connection{}, err
	}
	account, err := p.Account(ctx)
	if err != nil {
		return Connection{}, err
	}
	problems, err := p.Check(ctx, webhookURL)
	if err != nil {
		return Connection{}, err
	}
	return Connection{Account: account, Problems: problems}, nil
}
