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
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// The disputes of the test's capture, by PayPal's IDs for them, and the
// refund PayPal made of the capture for one the business lost.
const (
	disputeID  = "PP-D-27803"
	disputeID2 = "PP-R-NKX-24196551"
	reversalID = "9H630000A88687448"
)

// disputeJSON is a dispute of capture as PayPal answers one read on its own:
// id, for $2,337.30, in status, and once resolved with outcome, for reason
// ("" for none), refunded given back ("" for none written), and the refunds
// PayPal lists for it.
func disputeJSON(id, capture, status, outcome, reason, refunded string, refunds ...string) string {
	out := ""
	if outcome != "" {
		parts := []string{fmt.Sprintf(`"outcome_code":%q`, outcome)}
		if reason != "" {
			parts = append(parts, fmt.Sprintf(`"outcome_reason":%q`, reason))
		}
		if refunded != "" {
			parts = append(parts, fmt.Sprintf(`"amount_refunded":{"currency_code":"USD","value":%q}`, refunded))
		}
		out = `"dispute_outcome":{` + strings.Join(parts, ",") + `},`
	}
	var listed []string
	for _, r := range refunds {
		listed = append(listed, fmt.Sprintf(`{"id":%q,"gross_amount":{"currency_code":"USD","value":"1.00"},`+
			`"create_time":"2026-12-20T10:00:00Z"}`, r))
	}
	details := ""
	if len(listed) > 0 {
		details = `"refund_details":{"transactions":[` + strings.Join(listed, ",") + `]},`
	}
	return fmt.Sprintf(`{"dispute_id":%q,"create_time":"2026-12-10T09:00:00Z","update_time":"2026-12-20T10:00:00Z",`+
		`"disputed_transactions":[{"seller_transaction_id":%q,"transaction_status":"COMPLETED"}],`+
		`"reason":"MERCHANDISE_OR_SERVICE_NOT_AS_DESCRIBED","status":%q,`+
		`"dispute_amount":{"currency_code":"USD","value":"2337.30"},%s%s`+
		`"dispute_life_cycle_stage":"CHARGEBACK","dispute_channel":"INTERNAL"}`, id, capture, status, out, details)
}

// moved is dispute, as disputeJSON answers it, with the money it moved, each
// as PayPal lists it under fund_movements, or under list.
func moved(dispute, list string, movements ...string) string {
	return strings.Replace(dispute, `"dispute_life_cycle_stage"`,
		fmt.Sprintf(`%q:[%s],"dispute_life_cycle_stage"`, list, strings.Join(movements, ",")), 1)
}

// movement is money a dispute moved, as PayPal lists it: whose, which way,
// why, and how much, in currency.
func movement(party, typ, reason, value, currency string) string {
	return fmt.Sprintf(`{"party":%q,"type":%q,"reason":%q,"amount":{"currency_code":%q,"value":%q},`+
		`"initiated_time":"2026-12-12T10:00:00Z"}`, party, typ, reason, currency, value)
}

// listedDisputes is a capture's disputes as PayPal lists them: each by its ID
// and when it was made.
func listedDisputes(made ...[2]string) string {
	var items []string
	for _, m := range made {
		items = append(items, fmt.Sprintf(`{"dispute_id":%q,"create_time":%q,"status":"OPEN",`+
			`"dispute_amount":{"currency_code":"USD","value":"2337.30"}}`, m[0], m[1]))
	}
	return `{"items":[` + strings.Join(items, ",") + `]}`
}

// PayPal's status for a dispute, and its outcome once resolved, come to
// BillCycle's statuses: open until resolved; won for the business, by the
// payer calling it off, or under PayPal's protection; lost for the payer,
// unless the business's own refund settled it; closed undecided.
func TestDisputeStatus(t *testing.T) {
	tests := []struct {
		status, outcome, reason string
		want                    provider.DisputeStatus
	}{
		{"OPEN", "", "", provider.DisputeOpen},
		{"WAITING_FOR_SELLER_RESPONSE", "", "", provider.DisputeOpen},
		{"WAITING_FOR_BUYER_RESPONSE", "", "", provider.DisputeOpen},
		{"UNDER_REVIEW", "RESOLVED_BUYER_FAVOUR", "", provider.DisputeOpen},
		{"OTHER", "", "", provider.DisputeOpen},
		{"RESOLVED", "RESOLVED_SELLER_FAVOUR", "", provider.DisputeWon},
		{"RESOLVED", "DENIED", "", provider.DisputeWon},
		{"RESOLVED", "CANCELED_BY_BUYER", "BUYER_CANCELLED_CASE", provider.DisputeWon},
		{"RESOLVED", "RESOLVED_WITH_PAYOUT", "PROTECTED_BY_PAYPAL", provider.DisputeWon},
		{"RESOLVED", "RESOLVED_BUYER_FAVOUR", "", provider.DisputeLost},
		{"RESOLVED", "ACCEPTED", "", provider.DisputeLost},
		{"RESOLVED", "RESOLVED_BUYER_FAVOUR", "SELLER_ISSUED_REFUND", provider.DisputeClosed},
		{"RESOLVED", "NONE", "", provider.DisputeClosed},
		{"RESOLVED", "", "", provider.DisputeOpen},
		{"RESOLVED", "RESOLVED_SOME_NEW_WAY", "", provider.DisputeOpen},
	}
	for _, tt := range tests {
		t.Run(tt.status+" "+tt.outcome+" "+tt.reason, func(t *testing.T) {
			if got := DisputeStatus(tt.status, tt.outcome, tt.reason); got != tt.want {
				t.Errorf("DisputeStatus = %q, want %q", got, tt.want)
			}
		})
	}
}

// A capture's latest dispute is read with it, as PayPal has it now, by the
// capture; what PayPal took back for one the business lost is the dispute's,
// and never a refund too. Reading fails as PayPal does, but for an app
// PayPal won't list disputes to, which reads the capture as one without.
func TestChargeReadsItsDispute(t *testing.T) {
	capturePath, orderPath := capturesPath+"/"+captureID, ordersPath+"/"+orderID
	first := refundJSON(refundID, "COMPLETED", "500.00", "2026-12-05T10:12:44Z")
	reversal := refundJSON(reversalID, "COMPLETED", "1837.30", "2026-12-20T10:00:00Z")
	one := answer(http.StatusOK, listedDisputes([2]string{disputeID, "2026-12-10T09:00:00Z"}))
	charge := provider.Charge{
		ID: captureID, PaymentID: orderID, Amount: 233730, Currency: "USD", Disputed: true,
		Refunds: []provider.Refund{{ID: refundID, Amount: 50000, Currency: "USD"}}, AmountRefunded: 50000,
	}
	with := func(ds ...provider.Dispute) provider.Charge {
		c := charge
		c.Dispute, c.Disputes = &ds[len(ds)-1], ds
		return c
	}
	fee := func(n int64) *int64 { return &n }
	tests := []struct {
		name     string
		capture  string
		list     route
		read     route
		order    route
		want     provider.Charge
		is       error
		fails    bool
		readOf   string
		warnings string
	}{
		{"open", capturedJSON("PENDING", "BUYER_COMPLAINT", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "UNDER_REVIEW", "", "", "")),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeOpen}),
			nil, false, disputeID, ""},
		{"won", capturedJSON("COMPLETED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_SELLER_FAVOUR", "", "")),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeWon}),
			nil, false, disputeID, ""},
		{"called off by the payer", capturedJSON("COMPLETED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "CANCELED_BY_BUYER", "", "")),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeWon}),
			nil, false, disputeID, ""},
		{"lost, what PayPal took back the dispute's alone", capturedJSON("REVERSED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_BUYER_FAVOUR", "", "1837.30",
				reversalID)),
			answer(http.StatusOK, refundedOrder(first, reversal)),
			with(provider.Dispute{ID: disputeID, Amount: 183730, Currency: "USD", Status: provider.DisputeLost}),
			nil, false, disputeID, ""},
		{"lost, with PayPal's fee for it", capturedJSON("REVERSED", "", orderID), one,
			answer(http.StatusOK, moved(disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_BUYER_FAVOUR", "",
				"1837.30", reversalID), "fund_movements",
				movement("SELLER", "DEBIT", "DISPUTE_SETTLEMENT", "1837.30", "USD"),
				movement("SELLER", "DEBIT", "DISPUTE_FEE", "15.00", "USD"),
				movement("BUYER", "CREDIT", "DISPUTE_SETTLEMENT", "1837.30", "USD"))),
			answer(http.StatusOK, refundedOrder(first, reversal)),
			with(provider.Dispute{ID: disputeID, Amount: 183730, Currency: "USD", Status: provider.DisputeLost,
				Fee: fee(1500), FeeCurrency: "USD", Moves: 2}),
			nil, false, disputeID, ""},
		{"lost, for all it was without an amount given back", capturedJSON("REVERSED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_BUYER_FAVOUR", "", "")),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeLost}),
			nil, false, disputeID, ""},
		{"settled by the business's own refund, which stays a refund", capturedJSON("PARTIALLY_REFUNDED", "", orderID),
			one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_BUYER_FAVOUR",
				"SELLER_ISSUED_REFUND", "500.00", refundID)),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeClosed}),
			nil, false, disputeID, ""},
		{"the latest of two, listed first or not, both read", capturedJSON("PENDING", "BUYER_COMPLAINT", orderID),
			answer(http.StatusOK, listedDisputes([2]string{disputeID, "2026-12-10T09:00:00Z"},
				[2]string{disputeID2, "2026-12-15T09:00:00Z"}, [2]string{"no/id", "2026-12-16T09:00:00Z"})),
			answer(http.StatusOK, moved(disputeJSON(disputeID2, captureID, "WAITING_FOR_SELLER_RESPONSE", "", "", ""),
				"fund_movements", movement("SELLER", "DEBIT", "CHARGEBACK_FEE", "20.00", "USD"))),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeWon,
				Fee: fee(1500), FeeCurrency: "USD", Moves: 1},
				provider.Dispute{ID: disputeID2, Amount: 233730, Currency: "USD", Status: provider.DisputeOpen,
					Fee: fee(2000), FeeCurrency: "USD", Moves: 1}),
			nil, false, disputeID2, ""},
		{"ended in a way BillCycle does not know", capturedJSON("COMPLETED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_SOME_NEW_WAY", "", "")),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Amount: 233730, Currency: "USD", Status: provider.DisputeOpen}),
			nil, false, disputeID, "resolved a dispute in a way BillCycle does not know"},
		{"open, with no amount written", capturedJSON("PENDING", "BUYER_COMPLAINT", orderID), one,
			answer(http.StatusOK, strings.Replace(disputeJSON(disputeID, captureID, "OPEN", "", "", ""),
				`"dispute_amount":{"currency_code":"USD","value":"2337.30"},`, "", 1)),
			answer(http.StatusOK, refundedOrder(first)),
			with(provider.Dispute{ID: disputeID, Status: provider.DisputeOpen}), nil, false, disputeID, ""},
		{"disputes PayPal won't list to the app", capturedJSON("PENDING", "BUYER_COMPLAINT", orderID),
			answer(http.StatusForbidden, refusal("NOT_AUTHORIZED", "Authorization failed due to insufficient permissions.")),
			nil, answer(http.StatusOK, refundedOrder(first)), charge, nil, false, "",
			"turn on Disputes among the app's features"},
		{"never disputed", capturedJSON("COMPLETED", "", orderID), answer(http.StatusOK, `{}`), nil,
			answer(http.StatusOK, refundedOrder(first)),
			func() provider.Charge { c := charge; c.Disputed = false; return c }(), nil, false, "", ""},
		{"disputes unlisted", capturedJSON("COMPLETED", "", orderID),
			answer(http.StatusServiceUnavailable, refusal("SERVICE_UNAVAILABLE", "no")), nil, nil,
			provider.Charge{}, provider.ErrUnavailable, true, "", ""},
		{"disputes refused", capturedJSON("COMPLETED", "", orderID),
			answer(http.StatusBadRequest, refusal("INVALID_REQUEST", "no", "INVALID_PARAMETER_VALUE")), nil, nil,
			provider.Charge{}, nil, true, "", ""},
		{"its dispute unread", capturedJSON("COMPLETED", "", orderID), one,
			answer(http.StatusNotFound, refusal("RESOURCE_NOT_FOUND", "no", "INVALID_RESOURCE_ID")), nil,
			provider.Charge{}, provider.ErrNotFound, true, disputeID, ""},
		{"a dispute of another payment", capturedJSON("COMPLETED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, "3C679366HH908993F", "OPEN", "", "", "")), nil,
			provider.Charge{}, nil, true, disputeID, ""},
		{"an amount given back PayPal writes wrong", capturedJSON("REVERSED", "", orderID), one,
			answer(http.StatusOK, disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_BUYER_FAVOUR", "", "1.234")),
			nil, provider.Charge{}, nil, true, disputeID, ""},
	}
	// earlier is, by case, the read of the capture's earlier dispute,
	// disputeID, where it has two: won, though PayPal kept its fee, which it
	// writes under the money_movements it has since replaced.
	earlier := map[string]route{
		"the latest of two, listed first or not, both read": answer(http.StatusOK,
			moved(disputeJSON(disputeID, captureID, "RESOLVED", "RESOLVED_SELLER_FAVOUR", "", ""), "money_movements",
				`{"affected_party":"SELLER","type":"DEBIT","reason":"DISPUTE_FEE",`+
					`"amount":{"currency_code":"USD","value":"15.00"}}`)),
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t)
			f.on(http.MethodGet, capturePath, answer(http.StatusOK, tt.capture))
			f.on(http.MethodGet, disputesPath, tt.list)
			if tt.read != nil {
				f.on(http.MethodGet, disputesPath+"/"+tt.readOf, tt.read)
			}
			if r, ok := earlier[tt.name]; ok {
				f.on(http.MethodGet, disputesPath+"/"+disputeID, r)
			}
			if tt.order != nil {
				f.on(http.MethodGet, orderPath, tt.order)
			}
			p, logged := loggedProvider(t, f)
			got, err := p.Charge(t.Context(), captureID)
			switch {
			case tt.fails && err == nil, !tt.fails && err != nil:
				t.Fatalf("Charge = %+v, %v", got, err)
			case tt.is != nil && !errors.Is(err, tt.is):
				t.Fatalf("Charge's error = %v, want %v", err, tt.is)
			case !reflect.DeepEqual(got, tt.want):
				t.Fatalf("Charge =\n%+v, want\n%+v", got, tt.want)
			}
			if tt.warnings != "" && !strings.Contains(logged.String(), tt.warnings) {
				t.Errorf("the log says %q, want %q in it", logged.String(), tt.warnings)
			}
			if tt.warnings == "" && strings.Contains(logged.String(), "level=WARN") {
				t.Errorf("the log warns: %s", logged.String())
			}
			// The capture's disputes are asked for by the capture, as many
			// as PayPal lists.
			if r, _ := f.last(http.MethodGet, disputesPath); r == nil ||
				r.URL.Query().Get("disputed_transaction_id") != captureID || r.URL.Query().Get("page_size") != "50" {
				t.Errorf("the disputes were asked for as %v", r)
			}
		})
	}
}

// TestWhatPayPalKeptForADispute reads a dispute's fee from the money it
// moved: the business's fees for the dispute, less any given back, in their
// currency, with every movement of the business's money counted, and no fee
// where the fees cannot be read or are in more than one currency.
func TestWhatPayPalKeptForADispute(t *testing.T) {
	fee := func(n int64) *int64 { return &n }
	tests := []struct {
		name     string
		fund     []fundMovement
		money    []fundMovement
		want     *int64
		currency string
		moves    int
	}{
		{"nothing moved", nil, nil, nil, "", 0},
		{"only the payer's money moved", []fundMovement{
			{Party: "BUYER", Type: "CREDIT", Reason: "DISPUTE_SETTLEMENT", Amount: money{"USD", "10.00"}},
		}, nil, nil, "", 0},
		{"the business's money held, at no fee", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "HOLD_PLACED", Amount: money{"USD", "10.00"}},
		}, nil, fee(0), "", 1},
		{"a dispute fee", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "DISPUTE_SETTLEMENT", Amount: money{"USD", "10.00"}},
			{Party: "SELLER", Type: "DEBIT", Reason: "DISPUTE_FEE", Amount: money{"usd", "15.00"}},
		}, nil, fee(1500), "USD", 2},
		{"a chargeback fee", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "CHARGEBACK_FEE", Amount: money{"EUR", "20"}},
		}, nil, fee(2000), "EUR", 1},
		{"a fee given back", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "DISPUTE_FEE", Amount: money{"USD", "15.00"}},
			{Party: "SELLER", Type: "CREDIT", Reason: "DISPUTE_FEE", Amount: money{"USD", "15.00"}},
		}, nil, fee(0), "USD", 2},
		{"the payment's own fee given back, no fee for the dispute", []fundMovement{
			{Party: "SELLER", Type: "CREDIT", Reason: "REVERSED_TRANSACTION_FEE", Amount: money{"USD", "0.79"}},
		}, nil, fee(0), "", 1},
		{"as money_movements wrote it", nil, []fundMovement{
			{AffectedParty: "SELLER", Type: "DEBIT", Reason: "DISPUTE_SETTLEMENT_FEE", Amount: money{"USD", "15.00"}},
			{AffectedParty: "BUYER", Type: "CREDIT", Reason: "DISPUTE_SETTLEMENT", Amount: money{"USD", "10.00"}},
		}, fee(1500), "USD", 1},
		{"fund_movements before money_movements", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "DISPUTE_FEE", Amount: money{"USD", "30.00"}},
		}, []fundMovement{
			{AffectedParty: "SELLER", Type: "DEBIT", Reason: "DISPUTE_FEE", Amount: money{"USD", "15.00"}},
		}, fee(3000), "USD", 1},
		{"fees in two currencies", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "DISPUTE_FEE", Amount: money{"USD", "15.00"}},
			{Party: "SELLER", Type: "DEBIT", Reason: "CHARGEBACK_FEE", Amount: money{"EUR", "20.00"}},
		}, nil, nil, "", 2},
		{"a fee PayPal writes wrong", []fundMovement{
			{Party: "SELLER", Type: "DEBIT", Reason: "DISPUTE_FEE", Amount: money{"USD", "15.001"}},
		}, nil, nil, "", 1},
		{"a fee moved a way BillCycle does not know", []fundMovement{
			{Party: "SELLER", Type: "HELD", Reason: "DISPUTE_FEE", Amount: money{"USD", "15.00"}},
		}, nil, nil, "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := dispute{FundMovements: tt.fund, MoneyMovements: tt.money}
			got, currency, moves := d.fee()
			if !reflect.DeepEqual(got, tt.want) || currency != tt.currency || moves != tt.moves {
				t.Errorf("fee = %v %q %d, want %v %q %d", show(got), currency, moves, show(tt.want), tt.currency, tt.moves)
			}
		})
	}
}

// show is a fee for a test's message: its amount, or nil.
func show(fee *int64) any {
	if fee == nil {
		return nil
	}
	return *fee
}

// loggedProvider is testProvider with a log that keeps what it writes.
func loggedProvider(t *testing.T, f *fake) (*Provider, *bytes.Buffer) {
	t.Helper()
	f.on(http.MethodPost, tokenPath, tokens(""))
	opts := f.options()
	opts.WebhookID, opts.Live, opts.Retries = webhookID, true, 1
	log, buf := logs()
	p, err := New(opts, log)
	if err != nil {
		t.Fatal(err)
	}
	p.client.backoff = 0
	return p, buf
}
