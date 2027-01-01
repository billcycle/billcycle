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
	"net/http"
	"slices"
	"sort"
	"strings"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// Pay makes a PaymentIntent and confirms it in the same request, which is
// Stripe's "finalize payments on the server": the browser has only made a
// confirmation token of the card, and the amount is this server's alone to
// say. Most payments are answered for good there and then; one whose bank
// wants it approved comes back waiting, with the client secret the browser
// approves it with.
//
// The request is idempotent on BillCycle's payment, so a request sent again,
// by a retry or after a restart, is the same payment and charges nothing
// twice. The payment carries BillCycle's ID in its metadata too, which is how a
// webhook about it finds it.
//
// A card the bank refuses is an answer, not an error: Stripe fails the
// request (402) and says why, and the payment it made comes back failed, with
// the bank's words.
func (p *Provider) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	params, err := payParams(req)
	if err != nil {
		return provider.Result{}, err
	}
	pi, err := p.client.V1PaymentIntents.Create(ctx, params)
	if err != nil {
		if se, ok := cardError(err); ok {
			return declinedPayment(se), nil
		}
		if se, ok := cardDetailsUnusable(err); ok && req.ConfirmationToken != "" {
			return provider.Result{}, fmt.Errorf("pay %s: %w: %s", req.Reference, provider.ErrCardDetails, describe(se))
		}
		return provider.Result{}, wrap("pay "+req.Reference, err)
	}
	if err := p.callOffUnverified(ctx, pi); err != nil {
		return provider.Result{}, err
	}
	return result(pi), nil
}

// callOffUnverified cancels a payment by bank that waits for its account to be
// verified by small deposits, which the customer would type in days later:
// BillCycle asks only for accounts verified at once, and answers such a
// payment as failed (result), so it must never go through after all. Any
// other payment is left as it is.
func (p *Provider) callOffUnverified(ctx context.Context, pi *sdk.PaymentIntent) error {
	if !waitsForDeposits(pi) {
		return nil
	}
	return p.CancelPayment(ctx, pi.ID)
}

// waitsForDeposits reports whether pi waits for its bank account to be
// verified by small deposits.
func waitsForDeposits(pi *sdk.PaymentIntent) bool {
	return pi.Status == sdk.PaymentIntentStatusRequiresAction && pi.NextAction != nil &&
		pi.NextAction.Type == sdk.PaymentIntentNextActionTypeVerifyWithMicrodeposits
}

// payParams is the PaymentIntent a request makes, or why it cannot be made.
//
// A payment the customer is making now is confirmed so that Stripe.js can
// handle what the bank asks for in the browser. A confirmation token says so
// itself (Stripe.js makes it with use_stripe_sdk on, and the return address
// in it), and the request only adds the return address when it has one. A
// saved card has no such token, so the request asks for it: without
// use_stripe_sdk the next action would be a redirect to the bank's page,
// which handleNextAction does not take. A payment made with nobody there is
// off_session, which makes a bank that wants an approval fail it at once
// (authentication_required) rather than leave it waiting for nobody.
func payParams(req provider.Request) (*sdk.PaymentIntentCreateParams, error) {
	switch {
	case req.Reference == "":
		return nil, fmt.Errorf("pay: no reference: %w", errBadRequest)
	case req.Amount <= 0:
		return nil, fmt.Errorf("pay %s: an amount of %d: %w", req.Reference, req.Amount, errBadRequest)
	case req.Currency == "":
		return nil, fmt.Errorf("pay %s: no currency: %w", req.Reference, errBadRequest)
	case (req.ConfirmationToken == "") == (req.PaymentMethod == ""):
		return nil, fmt.Errorf("pay %s: give a confirmation token or a saved card, one of the two: %w",
			req.Reference, errBadRequest)
	case req.ConfirmationToken != "" && req.OffSession:
		return nil, fmt.Errorf("pay %s: a card typed in just now is paid with somebody there: %w", req.Reference, errBadRequest)
	case req.Method != "" && req.Method != provider.MethodCard && req.Method != provider.MethodBankAccount:
		return nil, fmt.Errorf("pay %s: a method of %q: %w", req.Reference, req.Method, errBadRequest)
	case req.Method == provider.MethodBankAccount && req.SaveCard:
		return nil, fmt.Errorf("pay %s: a bank account is not saved by paying from it: %w", req.Reference, errBadRequest)
	}
	types := cardOnly
	if req.Method == provider.MethodBankAccount {
		types = bankOnly
	}
	params := &sdk.PaymentIntentCreateParams{
		Amount:                    sdk.Int64(req.Amount),
		Currency:                  sdk.String(strings.ToLower(req.Currency)),
		Confirm:                   sdk.Bool(true),
		AllowedPaymentMethodTypes: sdk.StringSlice(types),
		Metadata:                  map[string]string{metaPayment: req.Reference},
	}
	if req.Method == provider.MethodBankAccount {
		// Only an account verified at once, by the customer signing in to
		// their bank in Stripe's field. One verified by small deposits would
		// wait days for them to type the amounts in, which nothing in
		// BillCycle asks them to do; Stripe's field leaves typing the
		// account's numbers out when this is so.
		params.PaymentMethodOptions = &sdk.PaymentIntentCreatePaymentMethodOptionsParams{
			USBankAccount: &sdk.PaymentIntentCreatePaymentMethodOptionsUSBankAccountParams{
				VerificationMethod: sdk.String("instant"),
			},
		}
	}
	if req.Customer != "" {
		if err := checkID("customer", req.Customer); err != nil {
			return nil, err
		}
		params.Customer = sdk.String(req.Customer)
	}
	if req.Description != "" {
		params.Description = sdk.String(req.Description)
	}
	switch {
	case req.ConfirmationToken != "":
		if !objectID.MatchString(req.ConfirmationToken) {
			return nil, fmt.Errorf("pay %s: %w: the confirmation token is not one", req.Reference, provider.ErrCardDetails)
		}
		params.ConfirmationToken = sdk.String(req.ConfirmationToken)
		if req.SaveCard {
			// It must match what the card field was opened with, which
			// Stripe checks: the page opens it for saving whenever the
			// payment saves the card.
			params.SetupFutureUsage = sdk.String(string(sdk.PaymentIntentSetupFutureUsageOffSession))
		}
		if req.ReturnURL != "" {
			params.ReturnURL = sdk.String(req.ReturnURL)
		}
	case req.OffSession:
		if err := checkID("payment method", req.PaymentMethod); err != nil {
			return nil, err
		}
		params.PaymentMethod = sdk.String(req.PaymentMethod)
		params.OffSession = sdk.Bool(true)
	default:
		if err := checkID("payment method", req.PaymentMethod); err != nil {
			return nil, err
		}
		params.PaymentMethod = sdk.String(req.PaymentMethod)
		params.UseStripeSDK = sdk.Bool(true)
		if req.ReturnURL != "" {
			params.ReturnURL = sdk.String(req.ReturnURL)
		}
	}
	params.AddExpand(expandCharge)
	params.AddExpand("payment_method")
	params.SetIdempotencyKey("payment:" + req.Reference)
	return params, nil
}

// expandCharge has Stripe answer a payment with its latest charge, and the
// charge with its balance transaction, which says what Stripe kept of it
// (feeOf), in the same request.
const expandCharge = "latest_charge.balance_transaction"

// Payment reads a payment back, with the charge and the card it was paid
// with.
func (p *Provider) Payment(ctx context.Context, id string) (provider.Result, error) {
	if err := checkID("payment", id); err != nil {
		return provider.Result{}, err
	}
	params := &sdk.PaymentIntentRetrieveParams{}
	params.AddExpand(expandCharge)
	params.AddExpand("payment_method")
	pi, err := p.client.V1PaymentIntents.Retrieve(ctx, id, params)
	if err != nil {
		return provider.Result{}, wrap("read payment "+id, err)
	}
	// A payment read back as failed for want of an account verified at once
	// is called off here too, in case the cancelling when it was made did
	// not get through.
	if err := p.callOffUnverified(ctx, pi); err != nil {
		return provider.Result{}, err
	}
	return result(pi), nil
}

// Complete reads a payment the customer approved back, once the browser is
// back from approving it: Stripe takes the money as the customer approves it,
// so there is nothing left to do but read what came of it.
func (p *Provider) Complete(ctx context.Context, id string) (provider.Result, error) {
	return p.Payment(ctx, id)
}

// CancelPayment gives up a payment that has not gone through. One cancelled
// already is what was asked for; one that went through cannot be, and says
// so, since what it paid for is owed.
func (p *Provider) CancelPayment(ctx context.Context, id string) error {
	if err := checkID("payment", id); err != nil {
		return err
	}
	_, err := p.client.V1PaymentIntents.Cancel(ctx, id, &sdk.PaymentIntentCancelParams{})
	if err == nil {
		return nil
	}
	var se *sdk.Error
	if !errors.As(err, &se) || se.Code != sdk.ErrorCodePaymentIntentUnexpectedState {
		return wrap("cancel payment "+id, err)
	}
	// Stripe refuses to cancel what is not waiting any more. Whether that is
	// because it was cancelled already is the payment's to say.
	status := sdk.PaymentIntentStatus("")
	if se.PaymentIntent != nil {
		status = se.PaymentIntent.Status
	}
	if status == "" {
		pi, rerr := p.client.V1PaymentIntents.Retrieve(ctx, id, &sdk.PaymentIntentRetrieveParams{})
		if rerr != nil {
			return wrap("read payment "+id, rerr)
		}
		status = pi.Status
	}
	if status == sdk.PaymentIntentStatusCanceled {
		return nil
	}
	return fmt.Errorf("cancel payment %s: it is %s, which can't be cancelled: %s", id, status, describe(se))
}

// result maps a PaymentIntent.
//
// The client secret is kept only while the payment waits for the customer:
// it is what approves it, it goes to their browser for that, and there is no
// other reason for anything to hold it. The charge is kept only once it has
// moved the money, as a failed payment's charge is a record of the refusal
// that nothing refunds or disputes.
func result(pi *sdk.PaymentIntent) provider.Result {
	out := provider.Result{
		ID:        pi.ID,
		Amount:    pi.Amount,
		Currency:  string(pi.Currency),
		Reference: pi.Metadata[metaPayment],
	}
	if pi.Customer != nil {
		out.Customer = pi.Customer.ID
	}
	if pi.PaymentMethod != nil {
		out.PaymentMethod = pi.PaymentMethod.ID
		out.Card = cardOf(pi.PaymentMethod)
		out.Bank = bankOf(pi.PaymentMethod)
	}
	if out.Card == nil {
		out.Card = chargeCard(pi.LatestCharge)
	}
	if out.Bank == nil {
		out.Bank = chargeBank(pi.LatestCharge)
	}
	out.ProviderFee, out.ProviderFeeCurrency = feeOf(pi.LatestCharge)
	switch {
	case pi.Status == sdk.PaymentIntentStatusSucceeded:
		out.Status = provider.Succeeded
		if pi.LatestCharge != nil {
			out.ChargeID = pi.LatestCharge.ID
		}
	case waitsForDeposits(pi):
		// Called off as it came back (callOffUnverified): nothing waits for
		// the customer, so nothing of it goes to their browser.
		out.Status = provider.Failed
		out.FailureCode = provider.CodeBankNotVerified
		out.FailureMessage = apierr.English("Your bank account could not be verified at once.")
	case pi.Status == sdk.PaymentIntentStatusRequiresAction:
		out.Status = provider.RequiresAction
		out.ClientSecret = pi.ClientSecret
	case pi.Status == sdk.PaymentIntentStatusRequiresPaymentMethod:
		// Back to needing a card or an account: the last one was refused, its
		// approval failed, or the bank sent a payment back. This payment is
		// over as far as that one goes. A bank's refusal is on the charge
		// when the payment does not carry it.
		out.Status = provider.Failed
		out.FailureCode, out.FailureMessage = failure(pi.LastPaymentError)
		if out.FailureCode == "" && pi.LatestCharge != nil {
			out.FailureCode = truncate(pi.LatestCharge.FailureCode, 64)
			out.FailureMessage = truncate(redact(pi.LatestCharge.FailureMessage), 255)
		}
	case pi.Status == sdk.PaymentIntentStatusCanceled:
		out.Status = provider.Canceled
	default:
		// Processing, waiting to be confirmed or captured, or a state newer
		// than this adapter: not answered for good, so read again later.
		out.Status = provider.Processing
	}
	return out
}

// feeOf is what Stripe kept of charge ch as its fee, and the currency it kept
// it in, from the charge's balance transaction, read with it: the currency
// Stripe pays the business in, which can be another than the payment's. A
// charge with no balance transaction yet, or one named and not read, says
// nothing, and the payment learns its fee from a later answer.
//
// Verify: a card's charge carries its balance transaction once its payment
// has succeeded, and a bank payment's once the bank has answered, and not
// while it was still processing.
func feeOf(ch *sdk.Charge) (*int64, string) {
	if ch == nil || ch.BalanceTransaction == nil || ch.BalanceTransaction.Currency == "" {
		return nil, ""
	}
	fee := ch.BalanceTransaction.Fee
	return &fee, strings.ToUpper(string(ch.BalanceTransaction.Currency))
}

// declinedPayment is a payment Stripe refused because of the card, from the
// error it answered with, which carries the payment it made when it made one.
func declinedPayment(se *sdk.Error) provider.Result {
	out := provider.Result{Status: provider.Failed}
	if pi := se.PaymentIntent; pi != nil {
		out = result(pi)
		out.Status, out.ClientSecret, out.ChargeID = provider.Failed, "", ""
	}
	out.FailureCode, out.FailureMessage = failure(se)
	return out
}

// Refund gives back an amount of a payment, or all that is left of it. It
// is idempotent on BillCycle's refund, so a request sent again gives nothing
// back twice.
//
// A payment refunded in full already, or with less left than asked for, is
// provider.ErrNothingToRefund. Any other refund Stripe documents refusing,
// such as one of a disputed payment, and one Stripe took and could not make
// at once, is a provider.RefusedError saying why, for staff to read.
func (p *Provider) Refund(ctx context.Context, req provider.RefundRequest) (provider.Refund, error) {
	switch {
	case req.Reference == "":
		return provider.Refund{}, fmt.Errorf("refund: no reference: %w", errBadRequest)
	case req.Amount < 0:
		return provider.Refund{}, fmt.Errorf("refund %s: an amount of %d: %w", req.Reference, req.Amount, errBadRequest)
	}
	if err := checkID("payment", req.PaymentID); err != nil {
		return provider.Refund{}, err
	}
	params := &sdk.RefundCreateParams{
		PaymentIntent: sdk.String(req.PaymentID),
		// Stripe's word for a refund the seller chose to give, which is
		// every refund staff make in BillCycle, whatever its reason: Stripe's
		// other words are for a payment made twice and for a fraud.
		Reason:   sdk.String(string(sdk.RefundReasonRequestedByCustomer)),
		Metadata: map[string]string{metaRefund: req.Reference},
	}
	if req.Amount > 0 {
		params.Amount = sdk.Int64(req.Amount)
	}
	params.SetIdempotencyKey("refund:" + req.Reference)
	r, err := p.client.V1Refunds.Create(ctx, params)
	if err != nil {
		if se, ok := nothingLeft(err, req.Amount); ok {
			return provider.Refund{}, fmt.Errorf("refund payment %s: %w: %s", req.PaymentID, provider.ErrNothingToRefund, describe(se))
		}
		if se, why, ok := refusedRefund(err); ok {
			return provider.Refund{}, &provider.RefusedError{
				Why: why, Err: fmt.Errorf("refund payment %s: %s", req.PaymentID, describe(se)),
			}
		}
		return provider.Refund{}, wrap("refund payment "+req.PaymentID, err)
	}
	if r.Status == sdk.RefundStatusFailed || r.Status == sdk.RefundStatusCanceled {
		// Stripe took the request and could not return the money, which
		// it says straight away only when the card is gone for good. Nothing
		// went back, and staff are told why.
		return provider.Refund{}, &provider.RefusedError{
			Why: refundFailed(r.FailureReason),
			Err: fmt.Errorf("refund payment %s: refund %s is %s: %s", req.PaymentID, r.ID, r.Status, r.FailureReason),
		}
	}
	return provider.Refund{ID: r.ID, Amount: r.Amount, Currency: string(r.Currency)}, nil
}

// refusedRefund returns Stripe's answer, and why in a sentence for staff,
// when Stripe refused a refund for a reason of its own that its error codes
// document for refunds, other than there being nothing left to give back:
// the payment being disputed, the business's Stripe balance being too low to
// cover it, or the payment being one Stripe can't refund. Any other refusal
// is a request this service should not have made, and stays its own error.
func refusedRefund(err error) (*sdk.Error, apierr.Phrase, bool) {
	var se *sdk.Error
	if !errors.As(err, &se) {
		return nil, "", false
	}
	switch se.Code {
	case sdk.ErrorCodeChargeDisputed, sdk.ErrorCodeRefundDisputedPayment:
		return se, "The customer disputed it with their bank, and Stripe doesn't refund a disputed payment: " +
			"answer the dispute in Stripe instead.", true
	case sdk.ErrorCodeBalanceInsufficient:
		return se, lowBalance, true
	case sdk.ErrorCodeChargeNotRefundable:
		// Stripe's message says why, as for one too old to give back.
		if msg := redact(se.Msg); msg != "" {
			return se, apierr.Phrase(msg), true
		}
		return se, "Stripe says it can't be refunded.", true
	}
	return nil, "", false
}

// lowBalance is why Stripe won't give money back that the business's Stripe
// balance does not hold: it holds a card's refund until it does, and
// refuses the rest.
const lowBalance apierr.Phrase = "The business's Stripe balance is too low to cover it. Try again once payments have come in, " +
	"or add funds to the balance in Stripe."

// refundFailed is why a refund Stripe took could not give the money back, by
// the reason Stripe gave, as a sentence for staff.
func refundFailed(reason sdk.RefundFailureReason) apierr.Phrase {
	switch reason {
	case sdk.RefundFailureReasonExpiredOrCanceledCard:
		return "The card it was paid with has expired or been cancelled, so the money can't go back to it."
	case sdk.RefundFailureReasonLostOrStolenCard:
		return "The card it was paid with was reported lost or stolen, so the money can't go back to it."
	case "insufficient_funds":
		return lowBalance
	case "declined":
		return "The bank the money would go back to turned the refund down."
	}
	return "Stripe couldn't give the money back, and didn't say why."
}

// nothingLeft returns Stripe's answer when it refused a refund because the
// payment has nothing left to give back: refunded in full already, or less
// left than asked for. It is the only call that can be answered so.
func nothingLeft(err error, amount int64) (*sdk.Error, bool) {
	var se *sdk.Error
	if !errors.As(err, &se) {
		return nil, false
	}
	return se, se.Code == sdk.ErrorCodeChargeAlreadyRefunded ||
		amount > 0 && se.Type == sdk.ErrorTypeInvalidRequest && se.Param == "amount" &&
			se.HTTPStatusCode == http.StatusBadRequest
}

// Charge reads a charge, as a refund or a dispute names it, with its refunds.
// The refunds are listed rather than expanded on the charge, which carries
// ten at most; a refund that failed or was cancelled gave nothing back and
// is left out.
func (p *Provider) Charge(ctx context.Context, id string) (provider.Charge, error) {
	if err := checkID("charge", id); err != nil {
		return provider.Charge{}, err
	}
	ch, err := p.client.V1Charges.Retrieve(ctx, id, &sdk.ChargeRetrieveParams{})
	if err != nil {
		return provider.Charge{}, wrap("read charge "+id, err)
	}
	out := provider.Charge{
		ID:             ch.ID,
		Amount:         ch.Amount,
		AmountRefunded: ch.AmountRefunded,
		Currency:       string(ch.Currency),
		Disputed:       ch.Disputed,
		Refunds:        []provider.Refund{},
	}
	if ch.PaymentIntent != nil {
		out.PaymentID = ch.PaymentIntent.ID
	}
	params := &sdk.RefundListParams{Charge: sdk.String(id)}
	params.Limit = sdk.Int64(100)
	type made struct {
		refund  provider.Refund
		created int64
	}
	var refunds []made
	for r, err := range p.client.V1Refunds.List(ctx, params).All(ctx) {
		if err != nil {
			return provider.Charge{}, wrap("list the refunds of charge "+id, err)
		}
		if r.Status == sdk.RefundStatusFailed || r.Status == sdk.RefundStatusCanceled {
			continue
		}
		refunds = append(refunds, made{
			refund:  provider.Refund{ID: r.ID, Amount: r.Amount, Currency: string(r.Currency)},
			created: r.Created,
		})
	}
	// Stripe lists the newest first; the oldest first is the order they
	// were given in, which is how BillCycle records them.
	sort.SliceStable(refunds, func(i, j int) bool { return refunds[i].created < refunds[j].created })
	for _, r := range refunds {
		out.Refunds = append(out.Refunds, r.refund)
	}
	if !ch.Disputed {
		return out, nil
	}
	if out.Dispute, out.Disputes, err = p.disputesOf(ctx, id); err != nil {
		return provider.Charge{}, err
	}
	return out, nil
}

// disputesOf is the latest dispute of the charge with id, as it stands now,
// and all of its disputes, the oldest first: Stripe's charge says only that
// it was disputed. A charge's chargeback is disputed once, but an inquiry
// the bank escalates is a dispute of its own before it, so they are listed
// all the same, and the latest taken for where the charge stands.
func (p *Provider) disputesOf(ctx context.Context, id string) (*provider.Dispute, []provider.Dispute, error) {
	params := &sdk.DisputeListParams{Charge: sdk.String(id)}
	params.Limit = sdk.Int64(100)
	var listed []*sdk.Dispute
	for d, err := range p.client.V1Disputes.List(ctx, params).All(ctx) {
		if err != nil {
			return nil, nil, wrap("list the disputes of charge "+id, err)
		}
		listed = append(listed, d)
	}
	if len(listed) == 0 {
		return nil, nil, nil
	}
	// Stripe lists the newest first; ties keep its order, reversed.
	slices.Reverse(listed)
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].Created < listed[j].Created })
	all := make([]provider.Dispute, len(listed))
	for i, d := range listed {
		all[i] = provider.Dispute{
			ID: d.ID, Amount: d.Amount, Currency: string(d.Currency), Status: disputeStatus(d.Status),
		}
		all[i].Fee, all[i].FeeCurrency, all[i].Moves = disputeFee(d.BalanceTransactions)
	}
	latest := all[len(all)-1]
	return &latest, all, nil
}

// disputeFee is what Stripe kept for a dispute, from its balance
// transactions: the fees of each, which Stripe gives as positive when it
// takes one, as it does with the money a chargeback withdraws, and below
// zero when it gives one back, as it can with the money a dispute won
// reinstates; the currency they are in, which is the business's balance's,
// and so can be another than the charge's; and how many there are. A
// dispute that moved no money, as an inquiry, has no fee: nil. Stripe
// takes the fee for countering a dispute, and its own for Smart Disputes,
// in balance transactions of their own, which the dispute does not list,
// so they are not among them. A dispute whose transactions were in more
// than one currency, which Stripe never makes, says no fee, as they cannot
// be added up, with how many there were.
func disputeFee(txs []*sdk.BalanceTransaction) (*int64, string, int) {
	if len(txs) == 0 {
		return nil, "", 0
	}
	var fee int64
	currency := strings.ToUpper(string(txs[0].Currency))
	for _, tx := range txs {
		if !strings.EqualFold(string(tx.Currency), currency) {
			return nil, "", len(txs)
		}
		fee += tx.Fee
	}
	return &fee, currency, len(txs)
}

// disputeStatus is where a dispute at Stripe stands, in BillCycle's words. An
// inquiry Stripe closed without its becoming a chargeback took nothing, and
// is said as what it was, not as a dispute won; one prevented ended with a
// refund of its own. Any other is still being decided, an appeal of one
// included.
func disputeStatus(s sdk.DisputeStatus) provider.DisputeStatus {
	switch s {
	case sdk.DisputeStatusWon:
		return provider.DisputeWon
	case sdk.DisputeStatusWarningClosed:
		return provider.DisputeInquiryClosed
	case sdk.DisputeStatusLost:
		return provider.DisputeLost
	case sdk.DisputeStatusPrevented:
		return provider.DisputeClosed
	}
	return provider.DisputeOpen
}

// cardOf is what of a payment method's card is shown, or nil for one that is
// not a card, or was named and not read.
func cardOf(pm *sdk.PaymentMethod) *provider.Card {
	if pm == nil || pm.Card == nil {
		return nil
	}
	c := &provider.Card{
		Brand:    string(pm.Card.Brand),
		Last4:    pm.Card.Last4,
		ExpMonth: int(pm.Card.ExpMonth),
		ExpYear:  int(pm.Card.ExpYear),
	}
	if bd := pm.BillingDetails; bd != nil {
		c.Name = bd.Name
		if bd.Address != nil {
			c.Country, c.PostalCode = bd.Address.Country, bd.Address.PostalCode
		}
	}
	return c
}

// bankOf is what of a payment method's US bank account is shown, or nil for
// one that is not a bank account, or was named and not read.
func bankOf(pm *sdk.PaymentMethod) *provider.Bank {
	if pm == nil || pm.USBankAccount == nil {
		return nil
	}
	return &provider.Bank{Name: pm.USBankAccount.BankName, Last4: pm.USBankAccount.Last4}
}

// chargeBank is the bank account a charge was made from, for a payment whose
// payment method was not read with it.
func chargeBank(ch *sdk.Charge) *provider.Bank {
	if ch == nil || ch.PaymentMethodDetails == nil || ch.PaymentMethodDetails.USBankAccount == nil {
		return nil
	}
	b := ch.PaymentMethodDetails.USBankAccount
	return &provider.Bank{Name: b.BankName, Last4: b.Last4}
}

// chargeCard is the card a charge was made with, for a payment whose payment
// method was not read with it.
func chargeCard(ch *sdk.Charge) *provider.Card {
	if ch == nil || ch.PaymentMethodDetails == nil || ch.PaymentMethodDetails.Card == nil {
		return nil
	}
	card := ch.PaymentMethodDetails.Card
	c := &provider.Card{
		Brand:    string(card.Brand),
		Last4:    card.Last4,
		ExpMonth: int(card.ExpMonth),
		ExpYear:  int(card.ExpYear),
	}
	if bd := ch.BillingDetails; bd != nil {
		c.Name = bd.Name
		if bd.Address != nil {
			c.Country, c.PostalCode = bd.Address.Country, bd.Address.PostalCode
		}
	}
	return c
}
