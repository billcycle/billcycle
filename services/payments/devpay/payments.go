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

package devpay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// intent is a payment, as Stripe's PaymentIntent.
type intent struct {
	id, secret string
	reference  string
	status     provider.Status
	amount     int64
	currency   string
	customer   string
	card       card
	// bank is the bank account a payment by bank is paid from, and nil for a
	// payment by card.
	bank *bank
	// cardID is the card it is paid with: the saved card it was asked for
	// with, or, for a card the form gave, the one saved for later payments
	// once it goes through, when the request asked for that.
	cardID   string
	saveCard bool
	// charge is the charge that moved the money, once one has.
	charge         string
	failureCode    string
	failureMessage string
}

func (in *intent) view() provider.Result {
	out := provider.Result{
		ID:             in.id,
		Status:         in.status,
		Amount:         in.amount,
		Currency:       in.currency,
		Customer:       in.customer,
		Reference:      in.reference,
		PaymentMethod:  in.cardID,
		ChargeID:       in.charge,
		FailureCode:    in.failureCode,
		FailureMessage: in.failureMessage,
	}
	if in.bank != nil {
		out.Bank = in.bank.shown()
	} else {
		out.Card = in.card.shown()
	}
	if in.status == provider.RequiresAction {
		out.ClientSecret = in.secret
	}
	return out
}

// charge is money that moved: a payment that went through. A disputed one
// has its dispute, as it stands, and inquiry says whether that is an
// inquiry, which moves no money until the bank escalates it; earlier are
// the disputes it had before, an inquiry escalated, the oldest first, as
// Stripe keeps each as a dispute of its own.
type charge struct {
	id       string
	payment  string
	customer string
	amount   int64
	refunded int64
	currency string
	refunds  []provider.Refund
	dispute  *provider.Dispute
	inquiry  bool
	earlier  []provider.Dispute
}

// disputeFee is what the stand-in keeps for a chargeback, as Stripe does
// for one in the United States: $15.00, or 1,500 of the minor units of any
// other currency, taken with the money the chargeback withdraws, in the
// charge's currency, which is the stand-in's balance's. It keeps it however
// the dispute ends, as Stripe does outside Mexico; for a charge in Mexican
// pesos it gives it back with the money a dispute won reinstates, as Stripe
// does for a business in Mexico. An inquiry moves no money, and costs
// nothing.
const disputeFee = 1500

// withdraw has a chargeback d of ch take its money, as Stripe's withdrawal
// does: the dispute's first balance transaction, with the dispute fee.
func (ch *charge) withdraw(d *provider.Dispute) {
	fee := int64(disputeFee)
	d.Fee, d.FeeCurrency, d.Moves = &fee, strings.ToUpper(ch.currency), 1
}

// reinstate has a dispute d of ch won give its money back, as Stripe's
// reinstatement does: one more balance transaction, which gives the fee
// back too for a charge in Mexican pesos (disputeFee). A dispute that took
// nothing, as one the stand-in did not remember taking, gives nothing back.
func (ch *charge) reinstate(d *provider.Dispute) {
	if d.Moves == 0 {
		return
	}
	d.Moves++
	if strings.EqualFold(ch.currency, "mxn") {
		fee := *d.Fee - disputeFee
		d.Fee = &fee
	}
}

// disputed reports whether its dispute is open, or was lost: either way the
// money is the bank's, and none of it can be refunded, as Stripe refuses.
func (ch *charge) disputed() bool {
	return ch.dispute != nil && ch.dispute.Status != provider.DisputeWon
}

func (ch *charge) view() provider.Charge {
	out := provider.Charge{
		ID:             ch.id,
		PaymentID:      ch.payment,
		Amount:         ch.amount,
		AmountRefunded: ch.refunded,
		Currency:       ch.currency,
		Refunds:        append([]provider.Refund(nil), ch.refunds...),
		Disputed:       ch.dispute != nil,
	}
	if ch.dispute != nil {
		d := *ch.dispute
		out.Dispute = &d
		out.Disputes = append(slices.Clone(ch.earlier), d)
	}
	return out
}

// Pay takes a payment with a card BillCycle's card form gave, or a saved
// one, and answers at once: it went through, the bank wants it approved
// (Authenticate), or it was declined. A payment from a bank account the bank
// form gave is answered processing, and waits for the development dashboard
// to clear it or have it returned (Simulate). A request sent again with the
// same reference is the same payment, as Stripe's idempotency key makes it.
func (p *Provider) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	if err := p.reachable(); err != nil {
		return provider.Result{}, err
	}
	if err := checkRequest(req); err != nil {
		return provider.Result{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.paymentsByRef[req.Reference]; ok && req.Reference != "" {
		return p.payments[id].view(), nil
	}
	now := p.now()
	in := &intent{
		id:        newID(prefixPayment),
		reference: req.Reference,
		amount:    req.Amount,
		currency:  strings.ToLower(req.Currency),
		customer:  req.Customer,
		saveCard:  req.SaveCard,
	}
	in.secret = in.id + "_secret_" + randomHex(12)

	switch {
	case req.Method == provider.MethodBankAccount && req.ConfirmationToken != "":
		b, err := readBankToken(req.ConfirmationToken)
		if err != nil {
			return provider.Result{}, err
		}
		in.bank, in.status = &b, provider.Processing
	case req.Method == provider.MethodBankAccount:
		b, err := p.savedBank(req.PaymentMethod, req.Customer)
		if err != nil {
			return provider.Result{}, err
		}
		in.bank, in.cardID, in.status = &b, req.PaymentMethod, provider.Processing
	case req.ConfirmationToken != "":
		c, err := readToken(req.ConfirmationToken, now)
		if err != nil {
			return provider.Result{}, err
		}
		in.card = c
		switch c.behaviour() {
		case declined, chargesDeclined:
			in.fail(codeDeclined, messageDeclined)
		case insufficientFunds:
			in.fail(codeInsufficientFunds, messageInsufficientFunds)
		case approvesOnce, approvesAlways:
			in.status = provider.RequiresAction
		default:
			p.succeed(in)
		}
	default:
		c, err := p.savedCard(req.PaymentMethod, req.Customer)
		if err != nil {
			return provider.Result{}, err
		}
		in.card, in.cardID = c, req.PaymentMethod
		switch b := c.behaviour(); {
		case c.expired(now):
			in.fail(codeExpired, messageExpired)
		case b == declined || b == chargesDeclined:
			in.fail(codeDeclined, messageDeclined)
		case b == insufficientFunds:
			in.fail(codeInsufficientFunds, messageInsufficientFunds)
		case b == approvesAlways && req.OffSession:
			// Nobody is there to approve it: Stripe fails it at once rather
			// than leave it waiting, and the customer pays it themselves.
			in.fail(provider.CodeAuthenticationRequired, messageAuthenticationNeed)
		case b == approvesAlways:
			in.status = provider.RequiresAction
		default:
			// Including a card that wanted approving once: it was, when it
			// was saved.
			p.succeed(in)
		}
	}
	p.payments[in.id] = in
	if req.Reference != "" {
		p.paymentsByRef[req.Reference] = in.id
	}
	p.queueEvent(ctx, paymentEventType(in.status), now, event{
		Payment: in.id, Customer: in.customer, PaymentMethod: in.cardID, Charge: in.charge,
	})
	if in.status == provider.Succeeded && in.card.behaviour() == disputes {
		// The bank disputes it once it has gone through, so its event comes
		// after the payment's, as Stripe's does.
		p.dispute(ctx, p.charges[in.charge])
	}
	return in.view(), nil
}

// checkRequest refuses a payment no provider would take: those are
// BillCycle's mistakes, never a customer's.
func checkRequest(req provider.Request) error {
	switch {
	case req.Amount <= 0:
		return fmt.Errorf("%w: a payment is for more than nothing", errInvalid)
	case len(req.Currency) != 3:
		return fmt.Errorf("%w: %q is not a currency", errInvalid, req.Currency)
	case (req.ConfirmationToken == "") == (req.PaymentMethod == ""):
		return fmt.Errorf("%w: a payment is made with a card the form gave or a saved one, and only one", errInvalid)
	case req.OffSession && req.PaymentMethod == "":
		return fmt.Errorf("%w: a payment with nobody there is made with a saved card", errInvalid)
	case req.SaveCard && req.Customer == "":
		return fmt.Errorf("%w: a card is saved to a customer", errInvalid)
	case req.PaymentMethod != "" && req.Customer == "":
		return fmt.Errorf("%w: a saved card is charged to its customer", errInvalid)
	case req.Method != "" && req.Method != provider.MethodCard && req.Method != provider.MethodBankAccount:
		return fmt.Errorf("%w: %q is no way to pay", errInvalid, req.Method)
	case req.Method == provider.MethodBankAccount && req.SaveCard:
		return fmt.Errorf("%w: a bank account is not saved by paying from it", errInvalid)
	}
	if req.Customer != "" {
		return knownCustomer(req.Customer)
	}
	return nil
}

func (in *intent) fail(code string, message apierr.Phrase) {
	in.status, in.failureCode, in.failureMessage = provider.Failed, code, string(message)
}

// succeed takes the money, with p.mu held: a charge, and the card saved for
// later payments when that was asked for.
func (p *Provider) succeed(in *intent) {
	in.status = provider.Succeeded
	in.failureCode, in.failureMessage = "", ""
	if in.cardID == "" && in.saveCard {
		in.cardID = cardID(in.card)
		p.owners[in.cardID] = in.customer
	}
	ch := &charge{
		id: newID(prefixCharge), payment: in.id, customer: in.customer, amount: in.amount, currency: in.currency,
	}
	p.charges[ch.id] = ch
	in.charge = ch.id
}

// Payment reads a payment back.
func (p *Provider) Payment(_ context.Context, id string) (provider.Result, error) {
	if err := p.reachable(); err != nil {
		return provider.Result{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	in, ok := p.payments[id]
	if !ok {
		return provider.Result{}, fmt.Errorf("payment %q: %w", id, provider.ErrNotFound)
	}
	return in.view(), nil
}

// Complete reads a payment the customer approved back, as Stripe's adapter
// does: the money is taken as the customer approves it.
func (p *Provider) Complete(ctx context.Context, id string) (provider.Result, error) {
	return p.Payment(ctx, id)
}

// CancelPayment gives up a payment that has not gone through. One given up
// already is left as it is; one that went through can't be, as Stripe's
// can't.
func (p *Provider) CancelPayment(ctx context.Context, id string) error {
	if err := p.reachable(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	in, ok := p.payments[id]
	switch {
	case !ok:
		return fmt.Errorf("payment %q: %w", id, provider.ErrNotFound)
	case in.status == provider.Canceled:
		return nil
	case in.status == provider.Succeeded:
		return fmt.Errorf("%w: payment %s went through, and is refunded rather than cancelled", errInvalid, id)
	}
	in.status = provider.Canceled
	p.queueEvent(ctx, paymentEventType(in.status), p.now(), event{Payment: in.id, Customer: in.customer})
	return nil
}

// Authenticate is the bank's approval window: BillCycle's development card
// form calls it, through the development API, with the client secret it was
// given for a payment or a card being saved. Approving makes it go through;
// refusing fails it, as a failed approval does at Stripe, and the customer
// tries another card.
//
// It waits for its event to be delivered, so the payment's webhook has
// arrived by the time the page goes on; it is never called inside a
// transaction, where that wait could be for the transaction itself.
func (p *Provider) Authenticate(ctx context.Context, clientSecret string, approve bool) error {
	p.mu.Lock()
	in, s, ok := p.matchSecret(clientSecret)
	if !ok {
		p.mu.Unlock()
		return apierr.NotFound("Nothing is waiting for approval with that secret.")
	}
	now := p.now()
	switch {
	case in != nil && in.status != provider.RequiresAction, s != nil && s.status != provider.RequiresAction:
		p.mu.Unlock()
		return apierr.Conflict("It isn't waiting for approval any more.")
	case in != nil && approve:
		p.succeed(in)
	case in != nil:
		in.fail(codeAuthenticationFail, messageAuthenticationFail)
	case approve:
		p.saveSetup(s)
	default:
		s.status, s.failureCode, s.failureMessage = provider.Failed, codeAuthenticationFail,
			string(messageAuthenticationFail)
	}
	if in != nil {
		p.queueEvent(ctx, paymentEventType(in.status), now, event{
			Payment: in.id, Customer: in.customer, PaymentMethod: in.cardID, Charge: in.charge,
		})
	} else {
		p.queueEvent(ctx, setupEventType(s.status), now, event{Setup: s.id, Customer: s.customer, PaymentMethod: s.cardID})
	}
	p.mu.Unlock()
	return p.Flush(ctx)
}

// Refund gives back part of a payment, or all that is left of it when the
// amount is 0. A request sent again with the same reference is the same
// refund.
//
// A payment the provider does not remember, made before the server
// restarted, is refunded the amount asked for, as if it had been at least
// that: BillCycle knows what it was, and in development nothing checks.
// Without an amount there is no knowing what all of it was, and it is refused
// as unknown. Its currency is not known either, and is answered empty.
func (p *Provider) Refund(ctx context.Context, req provider.RefundRequest) (provider.Refund, error) {
	if err := p.reachable(); err != nil {
		return provider.Refund{}, err
	}
	if req.Amount < 0 {
		return provider.Refund{}, fmt.Errorf("%w: a refund is of more than nothing", errInvalid)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if r, ok := p.refunds[req.Reference]; ok && req.Reference != "" {
		return r, nil
	}
	ch, err := p.chargeOf(req.PaymentID, req.Amount)
	if err != nil {
		return provider.Refund{}, err
	}
	r, err := p.refund(ctx, ch, req.Amount)
	if err != nil {
		return provider.Refund{}, err
	}
	if req.Reference != "" {
		p.refunds[req.Reference] = r
	}
	return r, nil
}

// chargeOf finds the charge of a payment that went through, with p.mu held,
// or records one for a payment made before the server started, of amount.
func (p *Provider) chargeOf(paymentID string, amount int64) (*charge, error) {
	if in, ok := p.payments[paymentID]; ok {
		if in.charge == "" {
			return nil, fmt.Errorf("payment %s has not gone through: %w", paymentID, provider.ErrNothingToRefund)
		}
		return p.charges[in.charge], nil
	}
	if ch := p.recorded(paymentID); ch != nil {
		return ch, nil
	}
	if amount == 0 {
		return nil, fmt.Errorf("payment %q: %w", paymentID, provider.ErrNotFound)
	}
	ch := &charge{id: newID(prefixCharge), payment: paymentID, amount: amount}
	p.charges[ch.id] = ch
	return ch, nil
}

// recorded finds the charge recorded for a payment made before the server
// started, by an earlier refund or simulation, with p.mu held; nil if none
// was. There are few enough in development to look through.
func (p *Provider) recorded(paymentID string) *charge {
	if paymentID == "" {
		return nil
	}
	for _, ch := range p.charges {
		if ch.payment == paymentID {
			return ch
		}
	}
	return nil
}

// refund gives back amount of a charge, or all that is left, with p.mu held,
// and tells BillCycle as Stripe does, with charge.refunded.
func (p *Provider) refund(ctx context.Context, ch *charge, amount int64) (provider.Refund, error) {
	left := ch.amount - ch.refunded
	switch {
	case ch.disputed():
		// The bank has taken the money back already: there is nothing of it
		// to give, and Stripe refuses as well.
		return provider.Refund{}, fmt.Errorf("charge %s is disputed: %w", ch.id, provider.ErrNothingToRefund)
	case left <= 0:
		return provider.Refund{}, fmt.Errorf("charge %s: %w", ch.id, provider.ErrNothingToRefund)
	case amount == 0:
		amount = left
	case amount > left:
		return provider.Refund{}, fmt.Errorf("%w: %d asked back of a charge with %d left", errInvalid, amount, left)
	}
	r := provider.Refund{ID: newID(prefixRefund), Amount: amount, Currency: ch.currency}
	ch.refunded += amount
	ch.refunds = append(ch.refunds, r)
	p.queueEvent(ctx, "charge.refunded", p.now(), event{Charge: ch.id, Payment: ch.payment, Customer: ch.customer})
	return r, nil
}

// Charge reads a charge, with its refunds.
func (p *Provider) Charge(_ context.Context, id string) (provider.Charge, error) {
	if err := p.reachable(); err != nil {
		return provider.Charge{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	ch, ok := p.charges[id]
	if !ok {
		return provider.Charge{}, fmt.Errorf("charge %q: %w", id, provider.ErrNotFound)
	}
	return ch.view(), nil
}

// The simulations: what would be done in Stripe's dashboard, by support or by
// a card holder's bank, and what a bank does with a payment from an account
// days after it was made: SimulateClear has it go through or come back, as
// its account does (bankBehaviour), and SimulateReturn has it come back
// whatever the account, for want of money. SimulateInquiry has the card
// holder's bank ask about a payment, which takes nothing, and
// SimulateDispute dispute it, or escalate its inquiry into a chargeback.
// SimulateDisputeWon and SimulateDisputeLost have the bank decide a
// dispute, for the business or for the card holder, as Stripe's test mode
// does with the evidence it is given, an inquiry won being closed, and
// SimulateDisputeReversed has it undo a loss later, by a late win or a
// dispute withdrawn late, which gives the business its money back.
const (
	SimulateRefund          = "refund"
	SimulateInquiry         = "inquiry"
	SimulateDispute         = "dispute"
	SimulateDisputeWon      = "dispute_won"
	SimulateDisputeLost     = "dispute_lost"
	SimulateDisputeReversed = "dispute_reversed"
	SimulateClear           = "clear"
	SimulateReturn          = "return"
)

// simulations are the kinds of simulation, as a refusal lists them.
var simulations = []string{
	SimulateRefund, SimulateInquiry, SimulateDispute, SimulateDisputeWon, SimulateDisputeLost, SimulateDisputeReversed,
	SimulateClear, SimulateReturn,
}

// Simulation is a refund or a chargeback made at the provider rather than
// through BillCycle, or a bank payment's bank answering.
//
// The provider may not remember the payment, if the server has restarted
// since it was made, so the caller passes what BillCycle stored: the payment,
// its charge, its customer and its currency. A charge it does not remember is
// recorded from them, as of Amount.
type Simulation struct {
	// Kind is one of the simulations.
	Kind string
	// PaymentID and ChargeID are the provider's; either finds a charge it
	// remembers.
	PaymentID string
	ChargeID  string
	Customer  string
	Currency  string
	// Amount is what a refund gives back, 0 for all that is left; for a
	// charge the provider does not remember, it is what the charge is taken
	// to have been, so pass what is left of the payment. For a bank payment
	// it does not remember, it is what the payment was.
	Amount int64
}

// kinds is the kinds of simulation, as a refusal lists them: "refund",
// "dispute", … or "return".
func kinds() string {
	quoted := make([]string, len(simulations))
	for i, k := range simulations {
		quoted[i] = strconv.Quote(k)
	}
	return strings.Join(quoted[:len(quoted)-1], ", ") + " or " + quoted[len(quoted)-1]
}

// Simulate makes a refund or a chargeback as if from Stripe's dashboard, and
// tells BillCycle with the event Stripe would send.
//
// It waits for that event to be delivered, so that once it returns BillCycle
// has it stored and the caller can have it worked at once; it is never called
// inside a transaction, where that wait could be for the transaction itself.
func (p *Provider) Simulate(ctx context.Context, s Simulation) error {
	switch {
	case !slices.Contains(simulations, s.Kind):
		return apierr.Validation("kind must be %s.", kinds())
	case s.Amount < 0:
		return apierr.Validation("amount must not be below zero.")
	case s.Kind == SimulateClear || s.Kind == SimulateReturn:
		return p.settleBank(ctx, s)
	}
	p.mu.Lock()
	remembered := p.rememberedCharge(s) != nil
	ch := p.simulatedCharge(s)
	if ch == nil {
		p.mu.Unlock()
		return apierr.NotFound("The provider doesn't remember that payment. Say how much it was for.")
	}
	var err error
	switch s.Kind {
	case SimulateRefund:
		if _, err = p.refund(ctx, ch, s.Amount); errors.Is(err, provider.ErrNothingToRefund) {
			err = apierr.Conflict("Nothing is left of that payment to refund.").Wrap(err)
		} else if err != nil {
			err = apierr.Validation("That's more than is left of the payment.").Wrap(err)
		}
	case SimulateInquiry:
		if ch.dispute != nil {
			err = apierr.Conflict("That payment is disputed already.")
		} else {
			p.ask(ctx, ch)
		}
	case SimulateDispute:
		// An inquiry still open escalates; any other dispute is one already.
		if ch.dispute != nil && (!ch.inquiry || ch.dispute.Status != provider.DisputeOpen) {
			err = apierr.Conflict("That payment is disputed already.")
		} else {
			p.dispute(ctx, ch)
		}
	case SimulateDisputeReversed:
		err = p.reverse(ctx, ch, remembered)
	default:
		err = p.decide(ctx, ch, s.Kind == SimulateDisputeWon, remembered)
	}
	p.mu.Unlock()
	if err != nil {
		return err
	}
	return p.Flush(ctx)
}

// dispute has the card holder's bank dispute a charge, all that is left of
// it, with p.mu held, and tells BillCycle as Stripe does, with
// charge.dispute.created. Stripe's dispute names the charge and its payment,
// not the customer: BillCycle finds them from the payment. The chargeback
// takes the money and the dispute fee (withdraw). An inquiry open is
// escalated: it is closed, kept among the charge's disputes, and the
// chargeback is a dispute of its own, as Stripe makes it.
func (p *Provider) dispute(ctx context.Context, ch *charge) {
	if ch.dispute != nil {
		ch.dispute.Status = provider.DisputeInquiryClosed
		ch.earlier = append(ch.earlier, *ch.dispute)
	}
	ch.dispute, ch.inquiry = &provider.Dispute{
		ID: newID(prefixDispute), Amount: ch.amount - ch.refunded, Currency: ch.currency, Status: provider.DisputeOpen,
	}, false
	ch.withdraw(ch.dispute)
	p.queueEvent(ctx, "charge.dispute.created", p.now(), event{Charge: ch.id, Payment: ch.payment})
}

// ask has the card holder's bank ask about a charge, all that is left of it,
// with p.mu held, as an inquiry, which takes no money, and tells BillCycle as
// Stripe does, with charge.dispute.created.
func (p *Provider) ask(ctx context.Context, ch *charge) {
	ch.dispute, ch.inquiry = &provider.Dispute{
		ID: newID(prefixDispute), Amount: ch.amount - ch.refunded, Currency: ch.currency, Status: provider.DisputeOpen,
	}, true
	p.queueEvent(ctx, "charge.dispute.created", p.now(), event{Charge: ch.id, Payment: ch.payment})
}

// decide has the card holder's bank decide the charge's dispute, for the
// business (won) or for them, with p.mu held, and tells BillCycle as Stripe
// does, with charge.dispute.closed. A dispute won gives the money back
// (reinstate). An inquiry is not decided: won, the bank closes it, and it
// is lost only once escalated into a chargeback (dispute). A charge the
// provider did not remember (remembered), as it forgets them when the
// server stops, is taken to be disputed, as the caller asks for its
// dispute to be decided: what that dispute took is not known, and it is
// taken to have taken nothing.
func (p *Provider) decide(ctx context.Context, ch *charge, won, remembered bool) error {
	switch {
	case ch.dispute == nil && remembered:
		return apierr.Conflict("That payment isn't disputed.")
	case ch.dispute == nil:
		ch.dispute = &provider.Dispute{
			ID: newID(prefixDispute), Amount: ch.amount, Currency: ch.currency, Status: provider.DisputeOpen,
		}
	case ch.dispute.Status != provider.DisputeOpen:
		return apierr.Conflict("That payment's dispute has been decided already.")
	case ch.inquiry && won:
		ch.dispute.Status = provider.DisputeInquiryClosed
		p.queueEvent(ctx, "charge.dispute.closed", p.now(), event{Charge: ch.id, Payment: ch.payment})
		return nil
	case ch.inquiry:
		return apierr.Conflict("That payment's inquiry isn't a chargeback yet: escalate it with %q first.",
			SimulateDispute)
	}
	ch.dispute.Status = provider.DisputeLost
	if won {
		ch.dispute.Status = provider.DisputeWon
		ch.reinstate(ch.dispute)
	}
	p.queueEvent(ctx, "charge.dispute.closed", p.now(), event{Charge: ch.id, Payment: ch.payment})
	return nil
}

// reverse has the card holder's bank undo the loss of the charge's dispute,
// with p.mu held, by a late win or a dispute withdrawn late, and tells
// BillCycle as Stripe does, with charge.dispute.funds_reinstated: the
// dispute reads as won, and the business has the money back. A charge the
// provider did not remember (remembered) is taken to have lost its
// dispute, as the caller asks for the loss to be undone.
func (p *Provider) reverse(ctx context.Context, ch *charge, remembered bool) error {
	switch {
	case ch.dispute == nil && remembered:
		return apierr.Conflict("That payment isn't disputed.")
	case ch.dispute == nil:
		ch.dispute = &provider.Dispute{
			ID: newID(prefixDispute), Amount: ch.amount, Currency: ch.currency, Status: provider.DisputeLost,
		}
	case ch.dispute.Status != provider.DisputeLost:
		return apierr.Conflict("That payment's dispute wasn't lost.")
	}
	ch.dispute.Status = provider.DisputeWon
	ch.reinstate(ch.dispute)
	p.queueEvent(ctx, "charge.dispute.funds_reinstated", p.now(), event{Charge: ch.id, Payment: ch.payment})
	return nil
}

// rememberedCharge finds the charge a simulation is about, with p.mu held:
// nil when the provider does not remember it.
func (p *Provider) rememberedCharge(s Simulation) *charge {
	if ch, ok := p.charges[s.ChargeID]; ok {
		return ch
	}
	if in, ok := p.payments[s.PaymentID]; ok && in.charge != "" {
		return p.charges[in.charge]
	}
	return p.recorded(s.PaymentID)
}

// simulatedCharge finds the charge a simulation is about, with p.mu held, or
// records it from what the caller passed; nil when there is too little to.
func (p *Provider) simulatedCharge(s Simulation) *charge {
	if ch := p.rememberedCharge(s); ch != nil {
		return ch
	}
	if s.Amount == 0 || (s.PaymentID == "" && s.ChargeID == "") {
		return nil
	}
	ch := &charge{
		id: s.ChargeID, payment: s.PaymentID, customer: s.Customer, amount: s.Amount,
		currency: strings.ToLower(s.Currency),
	}
	if ch.id == "" {
		ch.id = newID(prefixCharge)
	}
	p.charges[ch.id] = ch
	return ch
}

// paymentEventType is Stripe's event for a payment's new state. Only a
// payment from a bank account is left processing here, as a card never is.
func paymentEventType(status provider.Status) string {
	switch status {
	case provider.Succeeded:
		return "payment_intent.succeeded"
	case provider.RequiresAction:
		return "payment_intent.requires_action"
	case provider.Processing:
		return "payment_intent.processing"
	case provider.Canceled:
		return "payment_intent.canceled"
	}
	return "payment_intent.payment_failed"
}

// setupEventType is Stripe's event for a card setup's new state.
func setupEventType(status provider.Status) string {
	switch status {
	case provider.Succeeded:
		return "setup_intent.succeeded"
	case provider.RequiresAction:
		return "setup_intent.requires_action"
	}
	return "setup_intent.setup_failed"
}
