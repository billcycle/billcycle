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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// Without a client of its own, PayPal is reached through one that gives up
// in time.
func TestTheClientGivesUp(t *testing.T) {
	if c := newClient(Options{}, true, logger()); c.http.Timeout != requestTimeout || c.base != LiveURL {
		t.Fatalf("client %+v", c)
	}
}

// Keys refused at the token fail the request; so does a new token PayPal
// will not sell when it stopped taking the old one.
func TestNoTokenNoRequest(t *testing.T) {
	refused := answer(http.StatusUnauthorized, `{"error":"invalid_client","error_description":"Client Authentication failed"}`)
	f := newFake(t)
	f.on(http.MethodPost, tokenPath, refused)
	wantErr(t, testClient(f, 0, logger()).do(t.Context(), read, nil), ErrKeyRefused)
	if f.count(http.MethodGet, thingsPath) != 0 {
		t.Fatal("asked without a token")
	}
	f.on(http.MethodPost, tokenPath, inTurn(tokens(""), refused))
	f.on(http.MethodGet, thingsPath, answer(http.StatusUnauthorized, `{"error":"invalid_token"}`))
	wantErr(t, testClient(f, 0, logger()).do(t.Context(), read, nil), ErrKeyRefused)
}

const thingsPath = "/v2/checkout/orders/5O190127TN364715T"

// read is a request to read an order, as the adapter makes them.
var read = call{op: "read the order", method: http.MethodGet, path: thingsPath}

// A token is bought once and kept for every request made with it, until
// shortly before PayPal said it would run out, when another is bought.
func TestTheTokenIsKept(t *testing.T) {
	f := newFake(t)
	f.on(http.MethodPost, tokenPath, tokens("openid"))
	f.on(http.MethodGet, thingsPath, answer(http.StatusOK, `{"id":"5O190127TN364715T","status":"APPROVED"}`))
	c := testClient(f, 0, logger())
	clock := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return clock }

	var got struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	for range 2 {
		if err := c.do(t.Context(), read, &got); err != nil {
			t.Fatal(err)
		}
	}
	if got.Status != "APPROVED" || f.count(http.MethodPost, tokenPath) != 1 {
		t.Fatalf("read %+v, with %d tokens", got, f.count(http.MethodPost, tokenPath))
	}
	if r, _ := f.last(http.MethodGet, thingsPath); r.Header.Get("Authorization") != "Bearer A21AAExampleAccessTokenForTheFjordWorksRESTApp0001" ||
		r.Header.Get("PayPal-Request-Id") != "" || r.Header.Get("Content-Type") != "" {
		t.Fatalf("read with %v", r.Header)
	}

	// Nine hours on, less a few minutes, the token is about to run out.
	clock = clock.Add(9*time.Hour - 4*time.Minute)
	if err := c.do(t.Context(), read, nil); err != nil {
		t.Fatal(err)
	}
	if r, _ := f.last(http.MethodGet, thingsPath); f.count(http.MethodPost, tokenPath) != 2 ||
		r.Header.Get("Authorization") != "Bearer A21AAExampleAccessTokenForTheFjordWorksRESTApp0002" {
		t.Fatalf("%d tokens, the last read with %q", f.count(http.MethodPost, tokenPath), r.Header.Get("Authorization"))
	}
}

// A token PayPal stops taking before it said it would is replaced, once, and
// the request sent again with the new one; refused again, the request fails.
// A read sent once takes the refusal as its answer.
func TestARefusedTokenIsReplacedOnce(t *testing.T) {
	expired := answer(http.StatusUnauthorized, `{"error":"invalid_token","error_description":"Token signature verification failed"}`)
	t.Run("taken the second time", func(t *testing.T) {
		f := newFake(t)
		f.on(http.MethodPost, tokenPath, tokens(""))
		f.on(http.MethodGet, thingsPath, inTurn(expired, answer(http.StatusOK, `{}`)))
		if err := testClient(f, 0, logger()).do(t.Context(), read, nil); err != nil {
			t.Fatal(err)
		}
		if f.count(http.MethodPost, tokenPath) != 2 || f.count(http.MethodGet, thingsPath) != 2 {
			t.Fatalf("asked %d tokens and %d reads", f.count(http.MethodPost, tokenPath), f.count(http.MethodGet, thingsPath))
		}
	})
	t.Run("refused again", func(t *testing.T) {
		f := newFake(t)
		f.on(http.MethodPost, tokenPath, tokens(""))
		f.on(http.MethodGet, thingsPath, expired)
		err := testClient(f, 3, logger()).do(t.Context(), read, nil)
		var refused *apiError
		if !errors.As(err, &refused) || refused.status != http.StatusUnauthorized || f.count(http.MethodGet, thingsPath) != 2 {
			t.Fatalf("error %v, after %d reads", err, f.count(http.MethodGet, thingsPath))
		}
	})
	t.Run("a read sent once", func(t *testing.T) {
		f := newFake(t)
		f.on(http.MethodPost, tokenPath, tokens(""))
		f.on(http.MethodGet, thingsPath, expired)
		once := read
		once.once = true
		if err := testClient(f, 3, logger()).do(t.Context(), once, nil); err == nil ||
			f.count(http.MethodPost, tokenPath) != 1 || f.count(http.MethodGet, thingsPath) != 1 {
			t.Fatalf("error %v, after %d tokens and %d reads", err, f.count(http.MethodPost, tokenPath),
				f.count(http.MethodGet, thingsPath))
		}
	})
	t.Run("renewed by another request first", func(t *testing.T) {
		f := newFake(t)
		f.on(http.MethodPost, tokenPath, tokens(""))
		c := testClient(f, 0, logger())
		old, err := c.accessToken(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := c.renew(t.Context(), old.value)
		if err != nil {
			t.Fatal(err)
		}
		// A second request refused the old token too, and takes the new.
		again, err := c.renew(t.Context(), old.value)
		if err != nil || again.value != fresh.value || f.count(http.MethodPost, tokenPath) != 2 {
			t.Fatalf("renewed to %q, %v, after %d tokens", again.value, err, f.count(http.MethodPost, tokenPath))
		}
	})
}

// A request is sent again while the network fails or PayPal fails to answer,
// up to the retries, but only a read, a delete, which finds nothing left to
// delete if it went through, or a write with PayPal-Request-Id, which PayPal
// applies once however often it comes. Anything else is sent once.
func TestWhatIsSentAgain(t *testing.T) {
	ok := answer(http.StatusOK, `{"id":"5O190127TN364715T"}`)
	dropped := answer(0, "")
	failed := func(status int) route { return answer(status, refusal("INTERNAL_SERVER_ERROR", "down")) }
	write := call{op: "capture the order", method: http.MethodPost, path: thingsPath, body: map[string]string{}}
	keyed := write
	keyed.key = "PAY-2026-0413"
	once := read
	once.once = true
	remove := call{op: "remove the account", method: http.MethodDelete, path: thingsPath}
	tests := []struct {
		name    string
		r       call
		answers []route
		sent    int
		err     error // nil when it succeeds
	}{
		{"a read PayPal fails once", read, []route{failed(503), ok}, 2, nil},
		{"a read asked too often", read, []route{failed(429), ok}, 2, nil},
		{"a read the network drops", read, []route{dropped, ok}, 2, nil},
		{"a read PayPal keeps failing", read, []route{failed(500), failed(502), failed(503), failed(504)}, 3,
			provider.ErrUnavailable},
		{"a keyed write", keyed, []route{failed(500), dropped, ok}, 3, nil},
		{"a delete", remove, []route{dropped, failed(503), answer(http.StatusNoContent, "")}, 3, nil},
		{"a write without a key", write, []route{failed(503), ok}, 1, provider.ErrUnavailable},
		{"a write without a key the network drops", write, []route{dropped, ok}, 1, provider.ErrUnavailable},
		{"a read sent once", once, []route{failed(503), ok}, 1, provider.ErrUnavailable},
		{"a read PayPal refuses", read, []route{answer(http.StatusBadRequest, refusal("INVALID_REQUEST", "no")), ok}, 1,
			errRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, tokenPath, tokens(""))
			f.on(tt.r.method, thingsPath, inTurn(tt.answers...))
			err := testClient(f, 2, logger()).do(t.Context(), tt.r, nil)
			switch {
			case tt.err == nil && err != nil:
				t.Fatalf("error %v", err)
			case errors.Is(tt.err, errRefused):
				var refused *apiError
				if !errors.As(err, &refused) || errors.Is(err, provider.ErrUnavailable) {
					t.Fatalf("error %v", err)
				}
			case tt.err != nil:
				wantErr(t, err, tt.err)
			}
			if got := f.count(tt.r.method, thingsPath); got != tt.sent {
				t.Fatalf("sent %d times, want %d", got, tt.sent)
			}
		})
	}
}

// errRefused stands for a refusal no sentinel fits, in a table of errors.
var errRefused = errors.New("refused")

// A write carries its JSON, its key and the request for the whole of what it
// wrote.
func TestAWrite(t *testing.T) {
	f := newFake(t)
	f.on(http.MethodPost, tokenPath, tokens(""))
	f.on(http.MethodPost, thingsPath, answer(http.StatusCreated, `{"id":"3C679366HH908993F","status":"COMPLETED"}`))
	var got struct {
		Status string `json:"status"`
	}
	err := testClient(f, 0, logger()).do(t.Context(), call{op: "capture the order", method: http.MethodPost, path: thingsPath,
		body: map[string]string{"note_to_payer": "Thank you"}, key: "PAY-2026-0413"}, &got)
	if err != nil || got.Status != "COMPLETED" {
		t.Fatalf("wrote %+v, %v", got, err)
	}
	r, body := f.last(http.MethodPost, thingsPath)
	if r.Header.Get("PayPal-Request-Id") != "PAY-2026-0413" || r.Header.Get("Content-Type") != "application/json" ||
		r.Header.Get("Prefer") != "return=representation" || body != `{"note_to_payer":"Thank you"}` {
		t.Fatalf("wrote %s with %v", body, r.Header)
	}
}

// What PayPal refuses is said in BillCycle's terms, with PayPal's own answer
// kept beside: the issues a caller acts on, and the debug ID.
func TestRefusalsInBillCyclesTerms(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		kind   error // nil for none
		issue  string
	}{
		{"nothing there", http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "The specified resource does not exist."),
			provider.ErrNotFound, ""},
		{"PayPal failing", http.StatusInternalServerError, refusal("INTERNAL_SERVER_ERROR", "An internal server error occurred."),
			provider.ErrUnavailable, ""},
		{"the same key still being worked", http.StatusConflict, refusal("RESOURCE_CONFLICT", "busy"),
			provider.ErrUnavailable, ""},
		{"the payer's account declined", http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", "The requested action could not be performed.", "INSTRUMENT_DECLINED"),
			nil, "INSTRUMENT_DECLINED"},
		{"not the app's to ask", http.StatusForbidden, refusal("NOT_AUTHORIZED", "Authorization failed."), nil, ""},
		{"no JSON at all", http.StatusBadGateway, "<html>Bad gateway</html>", provider.ErrUnavailable, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, tokenPath, tokens(""))
			f.on(http.MethodGet, thingsPath, answer(tt.status, tt.body))
			err := testClient(f, 0, logger()).do(t.Context(), read, nil)
			var refused *apiError
			if !errors.As(err, &refused) || refused.status != tt.status || !strings.HasPrefix(err.Error(), "read the order: ") {
				t.Fatalf("error %v", err)
			}
			if tt.kind != nil {
				wantErr(t, err, tt.kind)
			} else if errors.Is(err, provider.ErrNotFound) || errors.Is(err, provider.ErrUnavailable) {
				t.Fatalf("error %v is a sentinel's", err)
			}
			if tt.issue != "" && (!refused.has(tt.issue) || refused.has("ORDER_NOT_APPROVED") || refused.debugID == "") {
				t.Fatalf("issues %q, debug id %q", refused.issues, refused.debugID)
			}
		})
	}
}

// Keys PayPal refuses are said to be, at the token, in either of the ways
// OAuth says it; PayPal failing to sell one is said too, and an answer with
// no token in it.
func TestBuyingAToken(t *testing.T) {
	tests := []struct {
		name string
		r    route
		err  error // nil for a refusal no sentinel fits
	}{
		{"keys refused", answer(http.StatusUnauthorized,
			`{"error":"invalid_client","error_description":"Client Authentication failed"}`), ErrKeyRefused},
		{"keys refused as a bad request", answer(http.StatusBadRequest,
			`{"error":"invalid_client","error_description":"Client Authentication failed"}`), ErrKeyRefused},
		{"PayPal failing", answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "down")),
			provider.ErrUnavailable},
		{"the network failing", answer(0, ""), provider.ErrUnavailable},
		{"no token in the answer", answer(http.StatusOK, `{"token_type":"Bearer"}`), nil},
		{"refused for another reason", answer(http.StatusBadRequest,
			`{"error":"unsupported_grant_type","error_description":"Grant Type is NULL"}`), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, tokenPath, tt.r)
			_, err := testClient(f, 0, logger()).accessToken(t.Context())
			if err == nil {
				t.Fatal("bought a token")
			}
			if tt.err != nil {
				wantErr(t, err, tt.err)
			} else if errors.Is(err, ErrKeyRefused) || errors.Is(err, provider.ErrUnavailable) {
				t.Fatalf("error %v is a sentinel's", err)
			}
		})
	}
}

// What cannot be sent, or read, fails before PayPal is asked, or as it
// answers; and a wait to send again ends with the request it was for.
func TestRequestsThatCannotBeMade(t *testing.T) {
	f := newFake(t)
	f.on(http.MethodPost, tokenPath, tokens(""))
	f.on(http.MethodGet, thingsPath, answer(http.StatusOK, `not JSON`))
	f.on(http.MethodPost, thingsPath, answer(http.StatusNoContent, ""))
	c := testClient(f, 0, logger())
	var out struct{}
	if err := c.do(t.Context(), read, &out); err == nil || !strings.Contains(err.Error(), "read PayPal's answer") {
		t.Fatalf("read %v", err)
	}
	// Nothing written back is nothing to read.
	if err := c.do(t.Context(), call{op: "void", method: http.MethodPost, path: thingsPath, body: struct{}{}}, &out); err != nil {
		t.Fatal(err)
	}
	if err := c.do(t.Context(), call{op: "write", method: http.MethodPost, path: thingsPath, body: make(chan int)}, nil); err == nil {
		t.Fatal("wrote what JSON cannot say")
	}
	if err := c.do(t.Context(), call{op: "read", method: http.MethodGet, path: "/v2/%zz"}, nil); err == nil {
		t.Fatal("read an address that is none")
	}
	if f.count(http.MethodPost, thingsPath) != 1 {
		t.Fatalf("sent %d writes", f.count(http.MethodPost, thingsPath))
	}

	// An answer cut short is no answer, and is asked again as a read is.
	f.on(http.MethodGet, thingsPath, inTurn(answer(-1, ""), answer(http.StatusOK, `{}`)))
	if err := testClient(f, 1, logger()).do(t.Context(), read, nil); err != nil || f.count(http.MethodGet, thingsPath) != 3 {
		t.Fatalf("read %v, %d times", err, f.count(http.MethodGet, thingsPath))
	}

	// An address that is none buys no token.
	opts := f.options()
	opts.URL = "http://%zz"
	if _, err := newClient(opts, true, logger()).accessToken(t.Context()); err == nil {
		t.Fatal("bought a token from nowhere")
	}

	// A wait to send again ends with the request's context.
	f.on(http.MethodGet, thingsPath, answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "down")))
	c = testClient(f, 5, logger())
	c.backoff = time.Hour
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	wantErr(t, c.do(ctx, read, nil), provider.ErrUnavailable)
}

// Neither the app's keys, nor its token, nor a customer's address, reach an
// error's text or the log, whatever PayPal's answers quote.
func TestNothingSecretIsSaidOrLogged(t *testing.T) {
	log, written := logs()
	quoting := answer(http.StatusUnauthorized, `{"error":"invalid_client","error_description":"Client `+clientID+
		` with `+secret+` failed"}`)
	f := newFake(t)
	f.on(http.MethodPost, "/live"+tokenPath, quoting)
	f.on(http.MethodPost, tokenPath, inTurn(quoting, tokens(vaultScope)))
	f.on(http.MethodGet, "/v1/identity/oauth2/userinfo", answer(http.StatusForbidden, refusal("PERMISSION_DENIED",
		"Token A21AAExampleAccessTokenForTheFjordWorksRESTApp0001 may not read stay@blueheroninn.example")))
	f.on(http.MethodGet, thingsPath, answer(http.StatusUnprocessableEntity,
		refusal("UNPROCESSABLE_ENTITY", "Payer stay@blueheroninn.example declined with "+secret, "INSTRUMENT_DECLINED")))
	opts := f.options()
	opts.URL = f.srv.URL + "/live"

	// Both the live API and the sandbox refuse the keys, quoting them.
	_, err := Try(t.Context(), opts, hookURL, log)
	wantErr(t, err, ErrKeyRefused)
	said := []string{err.Error()}
	// The sandbox takes them the second time, and the account's refusal
	// quotes the token and an address, as does a declined payment.
	c := newClient(f.options(), false, log)
	c.backoff = 0
	if c.account(t.Context()) != (Account{}) {
		t.Fatal("named an account PayPal refused to")
	}
	said = append(said, c.do(t.Context(), read, nil).Error(), written.String())
	for _, s := range said {
		for _, secretly := range []string{clientID, secret, "A21AAExampleAccessToken", "stay@blueheroninn.example"} {
			if strings.Contains(s, secretly) {
				t.Fatalf("%q says %s", s, secretly)
			}
		}
	}
	if !strings.Contains(written.String(), "PayPal did not name the account") {
		t.Fatalf("logged %s", written)
	}
}

// An amount is written as PayPal reads it: with its currency's places.
func TestAmountsAsPayPalWritesThem(t *testing.T) {
	tests := []struct {
		minor    int64
		currency string
		want     string
	}{
		{26000, "USD", "260.00"},
		{26910, "USD", "269.10"},
		{5, "EUR", "0.05"},
		{0, "USD", "0.00"},
		{-910, "USD", "-9.10"},
		{260, "JPY", "260"},
	}
	for _, tt := range tests {
		if got := Amount(tt.minor, tt.currency); got != tt.want {
			t.Errorf("Amount(%d, %s) = %q, want %q", tt.minor, tt.currency, got, tt.want)
		}
	}
}

// Only what is shaped as PayPal's IDs goes into a request's path.
func TestIDsAreCheckedBeforeUse(t *testing.T) {
	for _, id := range []string{"5O190127TN364715T", "3C679366HH908993F", "8PT597110X687430LKGECATA", "WH-58D3-2X"} {
		if err := checkID("order", id); err != nil {
			t.Errorf("%s refused: %v", id, err)
		}
	}
	for _, id := range []string{"", "../webhooks", "5O19 0127", "-5O190127", strings.Repeat("A", 129), "ñandú"} {
		err := checkID("order", id)
		wantErr(t, err, provider.ErrNotFound)
		if len(id) > 40 && strings.Contains(err.Error(), id) {
			t.Errorf("%q is said whole: %v", id, err)
		}
	}
	if got := truncate("ñandú", 2); got != "ñ" {
		t.Errorf("truncate = %q", got)
	}
	if got := truncate("ñandú", 1); got != "" {
		t.Errorf("truncate = %q", got)
	}
}
