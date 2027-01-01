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

package paypal

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"slices"
	"strings"

	"github.com/billcycle/billcycle/apierr"
)

// vaultScope is the scope a token carries when PayPal lets the business save
// its customers' accounts, for BillCycle to charge later with nobody there,
// as autopay does. PayPal turns that on for a business account, not for an
// app, so an app's keys may work and still save nothing.
//
// Verify: the scope's name, and that a token lists it only once PayPal has
// turned saving on for the account.
const vaultScope = "https://uri.paypal.com/services/vault/payment-tokens/readwrite"

// accountPath is where PayPal names the business whose app the keys are.
//
// Verify: that an app's own token may read it at all. PayPal may keep the
// business's name and address from its apps, and the account then goes
// unnamed, which Settings › Payments allows for.
const accountPath = "/v1/identity/oauth2/userinfo?schema=paypalv1.1"

// webhooksPath lists the app's webhooks, each with its address and the
// events it sends. An app has a few at most, and PayPal lists them whole.
//
// Verify: that the list is never paged.
const webhooksPath = "/v1/notifications/webhooks"

// maxName is the longest name kept for the account, which Settings ›
// Payments shows on one line.
const maxName = 200

// Account is the PayPal business account an app's keys belong to, as
// Settings › Payments names it: what PayPal calls the business and its
// address, either empty when PayPal keeps them from the app; whether the keys
// move real money; and whether PayPal lets the business save its customers'
// accounts for autopay (Vault).
type Account struct {
	Name  string
	Email string
	Live  bool
	Vault bool
}

// Connection is what trying keys found: the account they belong to; the ID
// PayPal gave the app's webhook at this server's address, which PayPal is
// asked to check each event's signature with, "" when there is none; and
// what stands in the way of PayPal telling this server about payments, in
// words for staff.
type Connection struct {
	Account   Account
	WebhookID string
	Problems  []string
}

// Try tries an app's keys before they are saved, as Settings › Payments'
// check and every save of the keys do: they must buy a token from PayPal's
// live API, or else its sandbox's, which says which they are for; then the
// account is read, as far as PayPal names it, and the app's webhooks are
// looked through for this server's. Keys neither takes are ErrKeyRefused. A
// live API that does not answer is ErrUnavailable, and the sandbox is not
// asked: keys that might be live are never taken for the sandbox's.
func Try(ctx context.Context, opts Options, webhookURL string, log *slog.Logger) (Connection, error) {
	if opts.ClientID == "" || opts.Secret == "" {
		return Connection{}, errors.New("paypal: the client ID and the secret are needed")
	}
	var (
		c   *client
		tok token
		err error
	)
	for _, live := range []bool{true, false} {
		c = newClient(opts, live, log)
		if tok, err = c.accessToken(ctx); !errors.Is(err, ErrKeyRefused) {
			break
		}
	}
	if err != nil {
		return Connection{}, err
	}
	out := Connection{Account: c.account(ctx)}
	out.Account.Live, out.Account.Vault = c.live, slices.Contains(tok.scopes, vaultScope)
	if out.WebhookID, out.Problems, err = c.webhook(ctx, webhookURL); err != nil {
		return Connection{}, err
	}
	return out, nil
}

// account is the business the app belongs to, as far as PayPal names it to
// the app: its name, on one line, and its main address. Neither is needed to
// take payments, so PayPal keeping them back, or failing to say, leaves the
// account unnamed rather than the keys refused.
func (c *client) account(ctx context.Context) Account {
	var body struct {
		Name   string `json:"name"`
		Emails []struct {
			Value   string `json:"value"`
			Primary bool   `json:"primary"`
		} `json:"emails"`
	}
	err := c.do(ctx, call{op: "read the PayPal account", method: http.MethodGet, path: accountPath, once: true}, &body)
	if err != nil {
		c.log.Debug("PayPal did not name the account its app belongs to", "error", err)
		return Account{}
	}
	out := Account{Name: truncate(strings.Join(strings.Fields(body.Name), " "), maxName)}
	for _, e := range body.Emails {
		if a, err := mail.ParseAddress(e.Value); err == nil && a.Name == "" && a.Address == e.Value &&
			(e.Primary || out.Email == "") {
			out.Email = e.Value
		}
	}
	return out
}

// webhook finds the app's webhook at webhookURL among those PayPal has for
// it, and says what is wrong, in words for staff: no webhook there, or one
// that does not send every event BillCycle needs. A payment whose event never
// arrives is still found by the hourly catch-up, but a customer waits an
// hour for it.
func (c *client) webhook(ctx context.Context, webhookURL string) (string, []string, error) {
	var body struct {
		Webhooks []struct {
			ID         string `json:"id"`
			URL        string `json:"url"`
			EventTypes []struct {
				Name string `json:"name"`
			} `json:"event_types"`
		} `json:"webhooks"`
	}
	if err := c.do(ctx, call{op: "list the app's webhooks", method: http.MethodGet, path: webhooksPath}, &body); err != nil {
		return "", nil, err
	}
	for _, hook := range body.Webhooks {
		if hook.URL != webhookURL || !objectID.MatchString(hook.ID) {
			continue
		}
		var sent []string
		for _, e := range hook.EventTypes {
			sent = append(sent, e.Name)
		}
		var problems []string
		if missing := missingEvents(sent); len(missing) > 0 {
			problems = append(problems, apierr.English("The app’s webhook for this server doesn’t send %s.",
				strings.Join(missing, ", ")))
		}
		return hook.ID, problems, nil
	}
	return "", []string{apierr.English("No webhook of the app sends events to %s. Add one in PayPal’s developer dashboard, "+
		"with these events: %s.", webhookURL, strings.Join(EventTypes(), ", "))}, nil
}
