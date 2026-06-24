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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// tokenPath is where the app's keys buy a token.
const tokenPath = "/v1/oauth2/token" //nolint:gosec // where a token is bought, not one

// tokenEarly is how long before a token runs out, by what PayPal said when
// it was bought, that another is bought instead: a request sent with a token
// about to run out could reach PayPal after it has.
//
// Verify: the token's lifetime, which PayPal gives as expires_in and its
// documentation puts at nine hours.
const tokenEarly = 5 * time.Minute

// maxAnswer bounds what is read of one answer. PayPal's are a few kilobytes,
// and a list some tens; anything far longer is not an answer to act on.
const maxAnswer = 4 << 20

// ErrKeyRefused is keys PayPal does not take: mistyped, from two apps, or
// those of an app deleted, or whose secret was changed since.
var ErrKeyRefused = errors.New("paypal refused the keys")

// client makes requests of PayPal's API with an app's keys.
type client struct {
	base     string
	live     bool
	clientID string
	secret   string
	http     *http.Client
	retries  int
	// backoff is the wait before a request is first sent again, doubled
	// before each time after.
	backoff time.Duration
	now     func() time.Time
	log     *slog.Logger

	// mu keeps the token, and lets one request at a time buy a new one: the
	// others wait for it, rather than each buying one of their own.
	mu    sync.Mutex
	token token
}

// token is an access token, what PayPal lets the app do with it, and when to
// stop using it.
type token struct {
	value  string
	scopes []string
	until  time.Time
}

// newClient returns a client for the live API or the sandbox. It makes no
// request: the first one buys the token.
func newClient(opts Options, live bool, log *slog.Logger) *client {
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: requestTimeout}
	}
	return &client{
		base: strings.TrimSuffix(opts.base(live), "/"), live: live, clientID: opts.ClientID, secret: opts.Secret,
		http: hc, retries: max(opts.Retries, 0), backoff: 500 * time.Millisecond, now: time.Now,
		log: log.With("component", "paypal"),
	}
}

// accessToken is the token to make a request with: the one kept, until
// shortly before it runs out, or a new one.
func (c *client) accessToken(ctx context.Context) (token, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token.value != "" && c.now().Before(c.token.until) {
		return c.token, nil
	}
	return c.buy(ctx)
}

// renew is a new token in place of refused, one PayPal stopped taking before
// it said it would: revoked, or bought with a secret since changed. A request
// that finds another has renewed it already takes the new one.
func (c *client) renew(ctx context.Context, refused string) (token, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token.value != "" && c.token.value != refused && c.now().Before(c.token.until) {
		return c.token, nil
	}
	return c.buy(ctx)
}

// buy asks PayPal for a token with the app's keys, and keeps it. c.mu is
// held. Asking again is safe, as a token bought twice is two tokens and no
// harm, so it is retried as a read is.
func (c *client) buy(ctx context.Context) (token, error) {
	const op = "buy a PayPal token"
	form := url.Values{"grant_type": {"client_credentials"}}.Encode()
	status, data, err := c.send(ctx, true, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+tokenPath, strings.NewReader(form))
		if err != nil {
			return nil, err
		}
		req.SetBasicAuth(c.clientID, c.secret)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		return req, nil
	})
	if err != nil {
		return token{}, c.unanswered(op, err)
	}
	var body struct {
		AccessToken string `json:"access_token"`
		Scope       string `json:"scope"`
		ExpiresIn   int64  `json:"expires_in"`
		// OAuth's own error, which the token's address answers with.
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(data, &body)
	switch {
	case status == http.StatusUnauthorized || body.Error == "invalid_client":
		return token{}, fmt.Errorf("%s: %w: paypal answered %d %s: %s", op, ErrKeyRefused, status, body.Error,
			c.redact(body.Description))
	case status < 200 || status >= 300:
		return token{}, c.refused(op, status, data)
	case body.AccessToken == "":
		return token{}, fmt.Errorf("%s: paypal answered %d with no token", op, status)
	}
	// Kept until shortly before it runs out, or for half its life, for a
	// token that lives less than twice that.
	life := time.Duration(body.ExpiresIn) * time.Second
	keep := max(life-tokenEarly, life/2)
	c.token = token{value: body.AccessToken, scopes: strings.Fields(body.Scope), until: c.now().Add(keep)}
	return c.token, nil
}

// call is one request of PayPal's API.
type call struct {
	// op is what is being done, for an error's text: "list the app's
	// webhooks".
	op     string
	method string
	// path is the request's path and query, under the API's address, with
	// any ID in it checked first (checkID).
	path string
	// body is sent as JSON; nil sends none.
	body any
	// raw is sent as it is, in place of body: JSON that must reach PayPal
	// byte for byte, which encoding it again would not.
	raw []byte
	// key is the request's PayPal-Request-Id, made from BillCycle's own ID
	// for what is written. It makes a write safe to send again: PayPal
	// applies it once, and answers it again as it did at first. A write
	// without one is sent once, but for a delete, which sent again finds
	// nothing left to delete, as its caller takes a delete to.
	key string
	// once sends it once and takes a refusal as PayPal's answer, without a
	// new token to ask again with: for a read the app may well be refused,
	// where the refusal is what is asked.
	once bool
}

// do makes the call, and reads PayPal's answer into out, unless out is nil.
func (c *client) do(ctx context.Context, r call, out any) error {
	tok, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	payload := r.raw
	if payload == nil && r.body != nil {
		if payload, err = json.Marshal(r.body); err != nil {
			return fmt.Errorf("%s: %w", r.op, err)
		}
	}
	safe := !r.once && (r.method == http.MethodGet || r.method == http.MethodDelete || r.key != "")
	for renewed := false; ; renewed = true {
		status, data, err := c.send(ctx, safe, func() (*http.Request, error) {
			return c.request(ctx, r, payload, tok.value)
		})
		switch {
		case err != nil:
			return c.unanswered(r.op, err)
		case status == http.StatusUnauthorized && !renewed && !r.once:
			// PayPal stopped taking the token before it said it would. A
			// request refused for its token was not applied, so it is sent
			// again, once, with a new one.
			if tok, err = c.renew(ctx, tok.value); err != nil {
				return err
			}
			continue
		case status < 200 || status >= 300:
			return c.refused(r.op, status, data)
		}
		if out == nil || len(bytes.TrimSpace(data)) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("%s: read PayPal's answer: %w", r.op, err)
		}
		return nil
	}
}

// request is r as an HTTP request, made with tok.
func (c *client) request(ctx context.Context, r call, payload []byte, tok string) (*http.Request, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, c.base+r.path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		// What was written, whole, rather than its ID and links alone: a
		// capture's answer carries the payer and PayPal's fee. Verify: that
		// orders, captures, refunds and vault tokens each honour it.
		req.Header.Set("Prefer", "return=representation")
	}
	if r.key != "" {
		req.Header.Set("PayPal-Request-Id", r.key)
	}
	return req, nil
}

// send sends what build makes, and when safe sends it again, up to retries
// more times, while the network fails or PayPal fails to answer it: a 5xx,
// or 429 for too many at once. It returns the last answer's status and body,
// or the last network error. Only a read, or a write PayPal applies once
// however often it comes, is safe: any other might be applied twice.
func (c *client) send(ctx context.Context, safe bool, build func() (*http.Request, error)) (int, []byte, error) {
	tries := 1
	if safe {
		tries += c.retries
	}
	wait := c.backoff
	for i := 1; ; i++ {
		req, err := build()
		if err != nil {
			return 0, nil, err
		}
		status, data, err := c.once(req)
		again := err != nil || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
		if !again || i >= tries {
			return status, data, err
		}
		select {
		case <-ctx.Done():
			return status, data, err
		case <-time.After(wait):
		}
		wait *= 2
	}
}

// once sends req, and reads the answer.
func (c *client) once(req *http.Request) (int, []byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, data, nil
}

// apiError is what PayPal answered to a request it refused: the status, its
// name for the error, the issue each of its details names, its message, and
// the debug ID PayPal's support asks for. The issues are what a caller acts
// on: INSTRUMENT_DECLINED is the payer's account being refused, which is an
// answer about the payment, not a fault.
type apiError struct {
	status  int
	name    string
	issues  []string
	message string
	debugID string
	// detail is PayPal's description of the first issue that has one,
	// which says in its own words what was wrong.
	detail string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("paypal answered %d %s %s (debug id %s): %s",
		e.status, e.name, strings.Join(e.issues, ","), e.debugID, e.message)
}

// has reports whether PayPal named issue among the error's details.
func (e *apiError) has(issue string) bool { return slices.Contains(e.issues, issue) }

// first is the first issue PayPal named, or its name for the error when it
// named none.
func (e *apiError) first() string {
	if len(e.issues) > 0 {
		return e.issues[0]
	}
	return e.name
}

// refused is PayPal refusing what op asked, as an error that wraps one of the
// provider package's sentinels where one fits, and PayPal's answer
// (apiError), redacted, for the caller to look into and the log to keep.
//
// A refusal no sentinel fits is this service's mistake, or the app's set-up,
// not the customer's: it stays a 500, with what PayPal said in the log.
func (c *client) refused(op string, status int, data []byte) error {
	var body struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		DebugID string `json:"debug_id"`
		Details []struct {
			Issue       string `json:"issue"`
			Description string `json:"description"`
		} `json:"details"`
		// OAuth's own error, which the token's address answers with.
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	// An answer that is not JSON is said by its status alone.
	_ = json.Unmarshal(data, &body)
	e := &apiError{status: status, name: body.Name, message: c.redact(body.Message), debugID: body.DebugID}
	if e.name == "" {
		e.name, e.message = body.Error, c.redact(body.Description)
	}
	for _, d := range body.Details {
		if d.Issue != "" {
			e.issues = append(e.issues, d.Issue)
		}
		if e.detail == "" {
			e.detail = c.redact(d.Description)
		}
	}
	var kind error
	switch {
	case status == http.StatusNotFound:
		kind = provider.ErrNotFound
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		kind = provider.ErrUnavailable
	case status == http.StatusConflict:
		// Another request with the same PayPal-Request-Id is still being
		// worked: the same write sent again a moment ago, by a retry or by
		// another server. Asking again later gets its answer. Verify: that
		// PayPal answers 409 for it.
		kind = provider.ErrUnavailable
	}
	if kind == nil {
		return fmt.Errorf("%s: %w", op, e)
	}
	return fmt.Errorf("%s: %w: %w", op, kind, e)
}

// unanswered is a request PayPal never answered: the network, a timeout, or
// the request given up on. The same request may well work later.
func (c *client) unanswered(op string, err error) error {
	return fmt.Errorf("%s: %w: %s", op, provider.ErrUnavailable, c.redact(err.Error()))
}

// PayPal's messages can quote what a request carried, and an error's text
// goes to the log, where neither the app's keys, nor a token, nor a
// customer's address belongs. The keys are known, and taken out as they are;
// a token, or a key from elsewhere, is a long run of letters and digits,
// which no ID worth keeping in a log is.
var (
	longPattern    = regexp.MustCompile(`[A-Za-z0-9_-]{40,}`)
	addressPattern = regexp.MustCompile(`[^\s'"<>@]+@[^\s'"<>@]+`)
)

// redact is s with the keys, anything like a key, and any address taken out.
func (c *client) redact(s string) string {
	for _, key := range []string{c.secret, c.clientID} {
		if key != "" {
			s = strings.ReplaceAll(s, key, "[key]")
		}
	}
	s = longPattern.ReplaceAllString(s, "[key]")
	return addressPattern.ReplaceAllString(s, "[address]")
}

// checkID refuses an ID that is not one of PayPal's before it goes into a
// request's path.
func checkID(kind, id string) error {
	if !objectID.MatchString(id) {
		return fmt.Errorf("%s ID %q: %w", kind, truncate(id, 40), provider.ErrNotFound)
	}
	return nil
}

// Amount is an amount in a currency's minor units as PayPal writes it: a
// decimal with as many places as the currency has, "260.00" for $260, and
// "260" for ¥260, which has none. PayPal refuses an amount written with more
// places, or fewer, than its currency has.
func Amount(minor int64, currency string) string {
	places := utils.CurrencyPlaces(currency)
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	digits := strconv.FormatInt(minor, 10)
	if places == 0 {
		return sign + digits
	}
	if len(digits) <= places {
		digits = strings.Repeat("0", places-len(digits)+1) + digits
	}
	return sign + digits[:len(digits)-places] + "." + digits[len(digits)-places:]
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
