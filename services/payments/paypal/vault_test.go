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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// The setup token the tests save an account with, the payment token it is
// saved as, PayPal's customer it is saved to, and the page the customer
// agrees on, as PayPal names and links them.
const (
	setupID    = "5C991763VB2781612"
	tokenID    = "8kk8451t"
	customerID = "customer_4029352050"
	agreeAt    = "https://www.paypal.com/agreements/approve?approval_session_id=" + setupID
	savedTo    = "https://billing.example.com/portal/payment-methods?saving=ref-7"
	leftTo     = "https://billing.example.com/portal/payment-methods?saving=ref-7&cancelled=1"
)

// setupJSON is a setup token as PayPal answers it, with status, of PayPal's
// customer when customer is not "".
func setupJSON(status, customer string) string {
	named := ""
	if customer != "" {
		named = fmt.Sprintf(`"customer":{"id":%q},`, customer)
	}
	return fmt.Sprintf(`{"id":%q,%s"status":%q,"payment_source":{"paypal":{"usage_type":"MERCHANT",`+
		`"customer_type":"CONSUMER"}},"links":[{"href":"https://api-m.paypal.com/v3/vault/setup-tokens/%s",`+
		`"rel":"self","method":"GET"},{"href":%q,"rel":"approve","method":"GET"}]}`,
		setupID, named, status, setupID, agreeAt)
}

// tokenJSON is the payment token a setup token is saved as, as PayPal
// answers it, of PayPal's customer when customer is not "".
func tokenJSON(customer string) string {
	named := ""
	if customer != "" {
		named = fmt.Sprintf(`"customer":{"id":%q},`, customer)
	}
	return fmt.Sprintf(`{"id":%q,%s"payment_source":{"paypal":{"email_address":%q,"account_id":"QYR5Z8XDVJNXQ",`+
		`"usage_type":"MERCHANT"}},"links":[{"href":"https://api-m.paypal.com/v3/vault/payment-tokens/%s",`+
		`"rel":"self","method":"GET"}]}`, tokenID, named, payerMail, tokenID)
}

// saving is an account to save, for the customer to agree to on PayPal's page.
func saving() provider.SetupRequest {
	return provider.SetupRequest{
		Reference: "ref-7", Method: provider.MethodPayPal, ReturnURL: savedTo, CancelURL: leftTo,
		CustomerReference: "harbor-pine", Business: "Fjord Works",
	}
}

// A setup token is made for the customer to agree to on PayPal's page: an
// account the business charges, saved once however often it is agreed to,
// with the addresses to come back to and the business's name, and the
// saving's reference as its request ID.
func TestSaveMethod(t *testing.T) {
	for _, tt := range []struct {
		name     string
		business string
		brand    bool
	}{
		{"the business named", "Fjord Works", true},
		{"no business named", " ", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, setupTokensPath, answer(http.StatusOK, setupJSON("PAYER_ACTION_REQUIRED", "")))
			req := saving()
			req.Business = tt.business
			got, err := testProvider(t, f).SaveMethod(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			if want := (provider.Setup{ID: setupID, Status: provider.RequiresAction, ApproveURL: agreeAt}); got != want {
				t.Errorf("SaveMethod =\n%+v, want\n%+v", got, want)
			}
			r, body := f.last(http.MethodPost, setupTokensPath)
			var sent struct {
				PaymentSource struct {
					PayPal struct {
						UsageType         string            `json:"usage_type"`
						CustomerType      string            `json:"customer_type"`
						Multiple          *bool             `json:"permit_multiple_payment_tokens"`
						ExperienceContext map[string]string `json:"experience_context"`
					} `json:"paypal"`
				} `json:"payment_source"`
			}
			if err := json.Unmarshal([]byte(body), &sent); err != nil {
				t.Fatal(err)
			}
			pal := sent.PaymentSource.PayPal
			ctx := pal.ExperienceContext
			if r.Header.Get("PayPal-Request-Id") != "setup:ref-7" || pal.UsageType != "MERCHANT" ||
				pal.CustomerType != "CONSUMER" || pal.Multiple == nil || *pal.Multiple ||
				ctx["return_url"] != savedTo || ctx["cancel_url"] != leftTo || ctx["shipping_preference"] != "NO_SHIPPING" ||
				(ctx["brand_name"] == "Fjord Works") != tt.brand {
				t.Errorf("asked with key %q for %s", r.Header.Get("PayPal-Request-Id"), body)
			}
		})
	}
}

// What PayPal is never asked to save: a card, a saving of no reference, and
// one without the addresses to come back to. PayPal out of reach is said
// so, the request with its key sent again first.
func TestSaveMethodRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(*provider.SetupRequest)
		want   error
	}{
		{"a card", func(r *provider.SetupRequest) { r.Method = provider.MethodCard }, errors.ErrUnsupported},
		{"no reference", func(r *provider.SetupRequest) { r.Reference = "" }, nil},
		{"nowhere to come back to", func(r *provider.SetupRequest) { r.ReturnURL = "" }, nil},
		{"nowhere to cancel to", func(r *provider.SetupRequest) { r.CancelURL = "" }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			req := saving()
			tt.change(&req)
			_, err := testProvider(t, f).SaveMethod(t.Context(), req)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) || f.count(http.MethodPost, setupTokensPath) != 0 {
				t.Fatalf("SaveMethod = %v, with %d setup tokens made", err, f.count(http.MethodPost, setupTokensPath))
			}
		})
	}
	f := newFake(t)
	f.on(http.MethodPost, setupTokensPath, answer(http.StatusServiceUnavailable, refusal("INTERNAL_SERVICE_ERROR", "no")))
	_, err := testProvider(t, f).SaveMethod(t.Context(), saving())
	wantErr(t, err, provider.ErrUnavailable)
	if f.count(http.MethodPost, setupTokensPath) != 2 {
		t.Errorf("a setup token with its key was asked for %d times, want again once", f.count(http.MethodPost, setupTokensPath))
	}
}

// A setup token read back waits for the customer until they agree, is being
// saved once they have, and is saved once it was made into an account; one
// in no state BillCycle knows is an error, never a guess.
func TestSetup(t *testing.T) {
	tests := []struct {
		name   string
		token  string
		status provider.Status
		page   string
		owner  string
	}{
		{"made", setupJSON("CREATED", ""), provider.RequiresAction, agreeAt, ""},
		{"waiting for the payer", setupJSON("PAYER_ACTION_REQUIRED", ""), provider.RequiresAction, agreeAt, ""},
		{"agreed to", setupJSON("APPROVED", customerID), provider.Processing, "", customerID},
		{"saved", setupJSON("VAULTED", customerID), provider.Succeeded, "", customerID},
		{"no page to agree on", strings.Replace(setupJSON("CREATED", ""), `"rel":"approve"`, `"rel":"edit"`, 1),
			provider.RequiresAction, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, setupTokensPath+"/"+setupID, answer(http.StatusOK, tt.token))
			got, err := testProvider(t, f).Setup(t.Context(), setupID)
			if err != nil {
				t.Fatal(err)
			}
			if want := (provider.Setup{ID: setupID, Status: tt.status, ApproveURL: tt.page, Customer: tt.owner}); got != want {
				t.Errorf("Setup =\n%+v, want\n%+v", got, want)
			}
		})
	}
	f := newFake(t)
	f.on(http.MethodGet, setupTokensPath+"/"+setupID, inTurn(
		answer(http.StatusOK, setupJSON("EXPIRED", "")),
		answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no")),
	))
	p := testProvider(t, f)
	if got, err := p.Setup(t.Context(), setupID); err == nil || errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Setup of a token in no known state = %+v, %v", got, err)
	}
	_, err := p.Setup(t.Context(), setupID)
	wantErr(t, err, provider.ErrNotFound)
	_, err = p.Setup(t.Context(), "../v1/identity")
	wantErr(t, err, provider.ErrNotFound)
	if f.count(http.MethodGet, setupTokensPath+"/"+setupID) != 2 {
		t.Errorf("read %d setup tokens, want 2", f.count(http.MethodGet, setupTokensPath+"/"+setupID))
	}
}

// The account a customer agreed to is saved once they are back: a payment
// token is made of the setup token, with a request ID of its own, and the
// account saved is answered with its address and PayPal's customer. A
// token not agreed to yet waits, and PayPal refusing to save the account is
// a saving that failed, named by PayPal's first issue.
func TestCompleteSetup(t *testing.T) {
	tests := []struct {
		name  string
		setup string
		token route
		made  int
		want  provider.Setup
	}{
		{"agreed to", setupJSON("APPROVED", ""), answer(http.StatusCreated, tokenJSON(customerID)), 1, provider.Setup{
			ID: setupID, Status: provider.Succeeded, PaymentMethod: tokenID, Customer: customerID, PayerEmail: payerMail,
		}},
		{"its customer named by the setup token", setupJSON("APPROVED", customerID),
			answer(http.StatusCreated, tokenJSON("")), 1, provider.Setup{
				ID: setupID, Status: provider.Succeeded, PaymentMethod: tokenID, Customer: customerID, PayerEmail: payerMail,
			}},
		{"saved before, and answered again", setupJSON("VAULTED", customerID),
			answer(http.StatusOK, tokenJSON(customerID)), 1, provider.Setup{
				ID: setupID, Status: provider.Succeeded, PaymentMethod: tokenID, Customer: customerID, PayerEmail: payerMail,
			}},
		{"not agreed to yet", setupJSON("PAYER_ACTION_REQUIRED", ""), nil, 0, provider.Setup{
			ID: setupID, Status: provider.RequiresAction, ApproveURL: agreeAt,
		}},
		{"refused", setupJSON("APPROVED", ""),
			answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "TOKEN_ALREADY_USED", "OTHER")),
			1, provider.Setup{ID: setupID, Status: provider.Failed, FailureCode: "token_already_used"}},
		{"refused, no issue named", setupJSON("APPROVED", ""),
			answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no")),
			1, provider.Setup{ID: setupID, Status: provider.Failed, FailureCode: "unprocessable_entity"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, setupTokensPath+"/"+setupID, answer(http.StatusOK, tt.setup))
			if tt.token != nil {
				f.on(http.MethodPost, paymentTokensPath, tt.token)
			}
			got, err := testProvider(t, f).CompleteSetup(t.Context(), setupID)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want || f.count(http.MethodPost, paymentTokensPath) != tt.made {
				t.Errorf("CompleteSetup =\n%+v, want\n%+v, after %d payment tokens made", got, tt.want,
					f.count(http.MethodPost, paymentTokensPath))
			}
			r, body := f.last(http.MethodPost, paymentTokensPath)
			if r != nil && (r.Header.Get("PayPal-Request-Id") != "token:"+setupID ||
				body != `{"payment_source":{"token":{"id":"`+setupID+`","type":"SETUP_TOKEN"}}}`) {
				t.Errorf("made a payment token with key %q of %s", r.Header.Get("PayPal-Request-Id"), body)
			}
		})
	}
}

// What else goes wrong saving the account is an error: a setup token that
// cannot be read, or read as anything, PayPal out of reach, and an account
// saved as nothing.
func TestCompleteSetupFails(t *testing.T) {
	tests := []struct {
		name  string
		id    string
		setup route
		token route
		want  error
	}{
		{"not a setup token", "not a token", nil, nil, provider.ErrNotFound},
		{"one PayPal has not", setupID, answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no")), nil,
			provider.ErrNotFound},
		{"in no known state", setupID, answer(http.StatusOK, setupJSON("EXPIRED", "")), nil, nil},
		{"PayPal out of reach", setupID, answer(http.StatusOK, setupJSON("APPROVED", "")),
			answer(http.StatusServiceUnavailable, refusal("INTERNAL_SERVICE_ERROR", "no")), provider.ErrUnavailable},
		{"saved as nothing", setupID, answer(http.StatusOK, setupJSON("APPROVED", "")),
			answer(http.StatusCreated, `{"payment_source":{}}`), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			if tt.setup != nil {
				f.on(http.MethodGet, setupTokensPath+"/"+setupID, tt.setup)
			}
			if tt.token != nil {
				f.on(http.MethodPost, paymentTokensPath, tt.token)
			}
			got, err := testProvider(t, f).CompleteSetup(t.Context(), tt.id)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Fatalf("CompleteSetup = %+v, %v", got, err)
			}
		})
	}
}

// An account saved is removed by deleting its payment token, which is sent
// again while PayPal is out of reach; one PayPal no longer has is said so,
// and an ID that is none of PayPal's is never sent.
func TestRemoveMethod(t *testing.T) {
	path := paymentTokensPath + "/" + tokenID
	tests := []struct {
		name    string
		id      string
		answers []route
		sent    int
		want    error
	}{
		{"removed", tokenID, []route{answer(http.StatusNoContent, "")}, 1, nil},
		{"removed once PayPal answers", tokenID, []route{
			answer(http.StatusServiceUnavailable, refusal("INTERNAL_SERVICE_ERROR", "no")),
			answer(http.StatusNoContent, ""),
		}, 2, nil},
		{"gone already", tokenID, []route{answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no"))}, 1,
			provider.ErrNotFound},
		{"not a payment token", "../v1/identity", nil, 0, provider.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			if tt.answers != nil {
				f.on(http.MethodDelete, path, inTurn(tt.answers...))
			}
			err := testProvider(t, f).RemoveMethod(t.Context(), tt.id)
			if tt.want == nil && err != nil {
				t.Fatal(err)
			}
			if tt.want != nil {
				wantErr(t, err, tt.want)
			}
			if f.count(http.MethodDelete, path) != tt.sent {
				t.Errorf("deleted %d times, want %d", f.count(http.MethodDelete, path), tt.sent)
			}
		})
	}
}

// An invoice paid with an account saved is an order made from it, which
// PayPal completes as it is made, or BillCycle captures at once; the
// customer is sent to PayPal's page only when PayPal wants them there all
// the same, and PayPal refusing the account's funding is a payment that
// failed, not an error.
func TestPaySaved(t *testing.T) {
	tests := []struct {
		name     string
		order    route
		capture  route
		captures int
		want     provider.Result
	}{
		{"completed as it is made", answer(http.StatusCreated, orderJSON("COMPLETED", "COMPLETED")), nil, 0,
			provider.Result{ID: orderID, Status: provider.Succeeded, Amount: 233730, Currency: "USD", Reference: "ref-1",
				PayerEmail: payerMail, ChargeID: captureID}},
		{"approved, and captured at once", answer(http.StatusCreated, orderJSON("APPROVED", "")),
			answer(http.StatusCreated, orderJSON("COMPLETED", "COMPLETED")), 1,
			provider.Result{ID: orderID, Status: provider.Succeeded, Amount: 233730, Currency: "USD", Reference: "ref-1",
				PayerEmail: payerMail, ChargeID: captureID}},
		{"wanted on PayPal's page", answer(http.StatusCreated, orderJSON("PAYER_ACTION_REQUIRED", "")), nil, 0,
			provider.Result{ID: orderID, Status: provider.RequiresAction, Amount: 233730, Currency: "USD",
				Reference: "ref-1", ApproveURL: approve}},
		{"the funding refused", answer(http.StatusUnprocessableEntity,
			refusal("UNPROCESSABLE_ENTITY", "no", "INSTRUMENT_DECLINED")), nil, 0,
			provider.Result{Status: provider.Failed, FailureCode: codeInstrumentDeclined, Amount: 233730,
				Currency: "USD", Reference: "ref-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, ordersPath, tt.order)
			if tt.capture != nil {
				f.on(http.MethodPost, ordersPath+"/"+orderID+"/capture", tt.capture)
			}
			req := request()
			req.PaymentMethod = tokenID
			got, err := testProvider(t, f).Pay(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want || f.count(http.MethodPost, ordersPath+"/"+orderID+"/capture") != tt.captures {
				t.Errorf("Pay =\n%+v, want\n%+v, after %d captures", got, tt.want,
					f.count(http.MethodPost, ordersPath+"/"+orderID+"/capture"))
			}
			_, body := f.last(http.MethodPost, ordersPath)
			if !strings.Contains(body, `"vault_id":"`+tokenID+`"`) || !strings.Contains(body, `"return_url":"`+returnTo+`"`) {
				t.Errorf("asked for %s", body)
			}
		})
	}
}

// An order from an account saved needs no address to come back to, as the
// customer stays where they paid; one whose account is none of PayPal's
// IDs is never asked for, and PayPal refusing it otherwise is an error.
func TestPaySavedAsked(t *testing.T) {
	f := newFake(t)
	f.on(http.MethodPost, ordersPath, inTurn(
		answer(http.StatusCreated, orderJSON("COMPLETED", "COMPLETED")),
		answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", "PAYEE_ACCOUNT_RESTRICTED")),
	))
	p := testProvider(t, f)
	req := request()
	req.PaymentMethod, req.ReturnURL, req.CancelURL = tokenID, "", ""
	if got, err := p.Pay(t.Context(), req); err != nil || got.Status != provider.Succeeded {
		t.Fatalf("Pay = %+v, %v", got, err)
	}
	_, body := f.last(http.MethodPost, ordersPath)
	if strings.Contains(body, "return_url") || strings.Contains(body, "cancel_url") {
		t.Errorf("asked for %s", body)
	}
	if got, err := p.Pay(t.Context(), req); err == nil {
		t.Errorf("Pay refused = %+v", got)
	}
	req.PaymentMethod = "not/a/token"
	_, err := p.Pay(t.Context(), req)
	wantErr(t, err, provider.ErrNotFound)
	if f.count(http.MethodPost, ordersPath) != 2 {
		t.Errorf("made %d orders, want 2", f.count(http.MethodPost, ordersPath))
	}
}

// A payment with nobody there, as autopay makes, is an order from the
// account saved that the business starts. One PayPal would have its payer
// approve fails at once, as nobody is coming to PayPal's page, whether PayPal
// says so as it makes the order, as it answers it, or as BillCycle captures
// it; PayPal refusing the funding is a decline as with somebody there.
func TestPayNobodyThere(t *testing.T) {
	refused := func(issue string) route {
		return answer(http.StatusUnprocessableEntity, refusal("UNPROCESSABLE_ENTITY", "no", issue))
	}
	failed := provider.Result{
		ID: orderID, Status: provider.Failed, FailureCode: provider.CodeAuthenticationRequired, Amount: 233730,
		Currency: "USD", Reference: "ref-1",
	}
	tests := []struct {
		name    string
		order   route
		capture route
		want    provider.Result
	}{
		{"completed as it is made", answer(http.StatusCreated, orderJSON("COMPLETED", "COMPLETED")), nil,
			provider.Result{ID: orderID, Status: provider.Succeeded, Amount: 233730, Currency: "USD", Reference: "ref-1",
				PayerEmail: payerMail, ChargeID: captureID}},
		{"wanted on PayPal's page", answer(http.StatusCreated, orderJSON("PAYER_ACTION_REQUIRED", "")), nil, failed},
		{"refused for its payer", refused("PAYER_ACTION_REQUIRED"), nil,
			provider.Result{Status: provider.Failed, FailureCode: provider.CodeAuthenticationRequired, Amount: 233730,
				Currency: "USD", Reference: "ref-1"}},
		{"its capture wanting its payer", answer(http.StatusCreated, orderJSON("APPROVED", "")),
			refused("PAYER_ACTION_REQUIRED"), func() provider.Result { r := failed; r.PayerEmail = payerMail; return r }()},
		{"the funding refused", refused("INSTRUMENT_DECLINED"), nil,
			provider.Result{Status: provider.Failed, FailureCode: codeInstrumentDeclined, Amount: 233730,
				Currency: "USD", Reference: "ref-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodPost, ordersPath, tt.order)
			if tt.capture != nil {
				f.on(http.MethodPost, ordersPath+"/"+orderID+"/capture", tt.capture)
			}
			req := request()
			req.PaymentMethod, req.OffSession, req.ReturnURL, req.CancelURL = tokenID, true, "", ""
			got, err := testProvider(t, f).Pay(t.Context(), req)
			if err != nil || got != tt.want {
				t.Fatalf("Pay =\n%+v, %v, want\n%+v", got, err, tt.want)
			}
			_, body := f.last(http.MethodPost, ordersPath)
			if !strings.Contains(body, `"vault_id":"`+tokenID+`"`) ||
				!strings.Contains(body, `"stored_credential":{"payment_initiator":"MERCHANT","usage":"SUBSEQUENT"}`) ||
				strings.Contains(body, "return_url") {
				t.Errorf("asked for %s", body)
			}
		})
	}
	// Somebody paying from the account saved is no payment the business
	// starts.
	f := newFake(t)
	f.on(http.MethodPost, ordersPath, answer(http.StatusCreated, orderJSON("COMPLETED", "COMPLETED")))
	req := request()
	req.PaymentMethod = tokenID
	if _, err := testProvider(t, f).Pay(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, body := f.last(http.MethodPost, ordersPath); strings.Contains(body, "stored_credential") {
		t.Errorf("asked for %s", body)
	}
}
