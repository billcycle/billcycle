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
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"unicode/utf8"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// Stripe's messages can quote what a request carried. Keys never belong in a
// log; a client secret is what approves a customer's payment and belongs in
// their browser alone; and an address is a customer's. All three are taken
// out before a message goes anywhere.
var (
	secretPattern       = regexp.MustCompile(`\b(sk|rk|whsec)_[A-Za-z0-9_]+`)
	clientSecretPattern = regexp.MustCompile(`\b(pi|seti)_[A-Za-z0-9]+_secret_[A-Za-z0-9]+`)
	addressPattern      = regexp.MustCompile(`[^\s'"<>@]+@[^\s'"<>@]+`)
)

func redact(s string) string {
	s = clientSecretPattern.ReplaceAllString(s, "[client secret]")
	s = secretPattern.ReplaceAllString(s, "[key]")
	return addressPattern.ReplaceAllString(s, "[address]")
}

// wrap describes a failed call in terms BillCycle acts on: it wraps one of the
// provider package's sentinels when one fits, and keeps what Stripe said,
// redacted, for the log. op says what was being done.
//
// A declined card is not an error and never gets here: Pay and SaveMethod
// answer it as a result (declined), since a customer's card being refused is
// an answer about the card, not a failure of anything.
func wrap(op string, err error) error {
	var se *sdk.Error
	if !errors.As(err, &se) {
		// No answer from Stripe: the network, a timeout, or the request
		// being given up on. The same request may well work later.
		return fmt.Errorf("%s: %w: %s", op, provider.ErrUnavailable, redact(err.Error()))
	}
	detail := describe(se)
	var kind error
	switch {
	case se.Code == sdk.ErrorCodeResourceMissing || se.HTTPStatusCode == http.StatusNotFound:
		kind = provider.ErrNotFound
	case se.HTTPStatusCode == http.StatusTooManyRequests || se.HTTPStatusCode >= 500 || se.Type == sdk.ErrorTypeAPI:
		kind = provider.ErrUnavailable
	case se.HTTPStatusCode == http.StatusConflict:
		// Another request with the same idempotency key is still being
		// worked: the same write sent again a moment ago, by a retry or by
		// another server. Trying again later gets its answer.
		kind = provider.ErrUnavailable
	}
	if kind == nil {
		// A request Stripe refused as wrong is this service's mistake (or
		// the account's set-up), not the customer's: it stays a 500, with
		// what Stripe said in the log.
		return fmt.Errorf("%s: %s", op, detail)
	}
	return fmt.Errorf("%s: %w: %s", op, kind, detail)
}

// describe is what Stripe answered, redacted, for an error's text.
func describe(se *sdk.Error) string {
	return fmt.Sprintf("stripe answered %d %s %s (request %s): %s",
		se.HTTPStatusCode, se.Type, se.Code, se.RequestID, redact(se.Msg))
}

// cardDetailsUnusable returns Stripe's answer when it refused a confirmation
// token itself: unknown, expired, or used already by another payment. Nothing
// is wrong with the card, and nothing was charged; the browser asks for the
// card again, which makes a new token.
func cardDetailsUnusable(err error) (*sdk.Error, bool) {
	var se *sdk.Error
	if !errors.As(err, &se) || se.Type != sdk.ErrorTypeInvalidRequest {
		return nil, false
	}
	return se, se.Param == "confirmation_token" ||
		se.Code == sdk.ErrorCodeTokenAlreadyUsed || se.Code == sdk.ErrorCodeTokenInUse
}

// cardError returns Stripe's answer when it is a card being refused: a
// decline, a failed approval with the bank, or an approval the bank wants
// from somebody who is not there to give it.
func cardError(err error) (*sdk.Error, bool) {
	var se *sdk.Error
	if !errors.As(err, &se) {
		return nil, false
	}
	return se, se.Type == sdk.ErrorTypeCard || se.HTTPStatusCode == http.StatusPaymentRequired
}

// failure is why Stripe refused a card, as BillCycle stores it: the decline's
// own code when the bank gave one (insufficient_funds), else Stripe's
// (card_declined, authentication_required), and the message as Stripe gave
// it. Stripe writes most for customers to read, but not
// authentication_required's, which tells the developer to bring the customer
// back to approve the payment: BillCycle's pages and emails say that one in
// their own words, by its code.
func failure(e *sdk.Error) (code, message string) {
	if e == nil {
		return "", ""
	}
	code = string(e.Code)
	if e.DeclineCode != "" && e.Code != sdk.ErrorCodeAuthenticationRequired {
		code = string(e.DeclineCode)
	}
	return truncate(code, 64), truncate(redact(e.Msg), 255)
}

// errBadRequest is a request this adapter was asked to make that cannot be
// right: the caller's mistake, which no retry mends.
var errBadRequest = errors.New("bad request to the payment provider")

// checkID refuses an ID that is not one of Stripe's before it goes into a
// request's path.
func checkID(kind, id string) error {
	if !objectID.MatchString(id) {
		return fmt.Errorf("%s ID %q: %w", kind, truncate(id, 40), provider.ErrNotFound)
	}
	return nil
}

// truncate cuts s to at most n bytes, on a character's boundary, so what is
// stored is still text.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
