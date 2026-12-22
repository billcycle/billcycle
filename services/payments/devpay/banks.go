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
	"fmt"
	"strings"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// bankBehaviour is what a payment from a US bank account does when its bank
// answers, chosen by the account's number as Stripe's test accounts are, so
// the same numbers work with either provider. Whatever the account, the
// payment waits, processing, until the development dashboard clears it or
// has it returned (Simulate): a bank takes days, and nothing in development
// should wait that long.
type bankBehaviour int

const (
	// clears is every account not named below: 000123456789 is the usual
	// one.
	clears bankBehaviour = iota
	// accountClosed is 000111111113, noAccount 000111111116, shortOfMoney
	// 000222222227 and debitsRefused 000333333335: each is returned by its
	// bank when it would clear, saying why.
	accountClosed
	noAccount
	shortOfMoney
	debitsRefused
	// clearsThenDisputed is 000555555559: it clears, and then its owner's
	// bank disputes it, as a debit returned after it cleared arrives.
	clearsThenDisputed
)

// bankBehaviourOf is what paying from account does.
func bankBehaviourOf(account string) bankBehaviour {
	switch account {
	case "000111111113":
		return accountClosed
	case "000111111116":
		return noAccount
	case "000222222227":
		return shortOfMoney
	case "000333333335":
		return debitsRefused
	case "000555555559":
		return clearsThenDisputed
	}
	return clears
}

// testRouting is the routing number of Stripe's test bank, the only bank there
// is here, as in Stripe's test mode, and testBankName its name as Stripe gives
// it.
const (
	testRouting  = "110000000"
	testBankName = "TEST BANK"
)

// Why a bank sends a payment back, in the codes Stripe gives and in words the
// customer can be shown, which is what the emails and pages say.
const (
	codeAccountClosed                = "account_closed"
	codeNoAccount                    = "no_account"
	codeDebitsRefused                = "debit_not_authorized"
	messageClosed      apierr.Phrase = "The bank account has been closed."
	messageNoAccount   apierr.Phrase = "No bank account could be found with those details."
	messageShortOfFund apierr.Phrase = "The bank account has insufficient funds to cover this payment."
	messageNotAllowed  apierr.Phrase = "The account's owner told their bank this payment was not authorized."
)

// bank is a US bank account as the provider knows it.
type bank struct {
	routing string
	account string
}

func (b bank) behaviour() bankBehaviour { return bankBehaviourOf(b.account) }

// shown is the account as a payment shows it. An account recorded again after
// a restart, whose number the provider never learnt, shows its bank alone.
func (b bank) shown() *provider.Bank {
	last4 := b.account
	if len(last4) > 4 {
		last4 = last4[len(last4)-4:]
	}
	return &provider.Bank{Name: testBankName, Last4: last4}
}

// readBankToken reads a confirmation token BillCycle's development bank form
// made:
//
//	ctok_dev_bank_<routing number>_<account number>
//
// Stripe's field has the customer sign in to their bank and answers a token
// standing for the account; the development form has the numbers typed, which
// nothing about a development account makes secret. A routing number other
// than the test bank's, or an account number that is not one, is refused as
// details the customer types again.
func readBankToken(token string) (bank, error) {
	bad := func(why string) (bank, error) {
		return bank{}, fmt.Errorf("%w: %s", provider.ErrCardDetails, why)
	}
	rest, ok := strings.CutPrefix(token, prefixBankToken)
	if !ok {
		return bad("not a development bank account's confirmation token")
	}
	routing, account, ok := strings.Cut(rest, "_")
	switch {
	case !ok:
		return bad("a development bank account's token is the routing number and the account number")
	case routing != testRouting:
		return bad("the routing number is not the test bank's, " + testRouting)
	case len(account) < 4 || len(account) > 17 || !digits(account):
		return bad("the account number is not one")
	}
	return bank{routing: routing, account: account}, nil
}

// bankID makes a saved bank account's ID:
//
//	pm_dev_bank_<account number>_<random>
//
// The account's number, which says what paying from it does, is in the ID
// itself, as a saved card's details are in its, so an account saved before
// the server restarted can still be shown and paid from. Nothing about a
// development account is secret.
func bankID(b bank) string { return prefixBank + b.account + "_" + randomHex(8) }

// readBankID reads a saved bank account's ID back.
func readBankID(id string) (bank, error) {
	unknown := fmt.Errorf("bank account %q: %w", id, provider.ErrNotFound)
	rest, ok := strings.CutPrefix(id, prefixBank)
	if !ok {
		return bank{}, unknown
	}
	account, random, ok := strings.Cut(rest, "_")
	if !ok || len(account) < 4 || len(account) > 17 || !digits(account) || random == "" {
		return bank{}, unknown
	}
	return bank{routing: testRouting, account: account}, nil
}

// savedBank reads a saved bank account for a payment by customer, with p.mu
// held, as savedCard reads a card.
func (p *Provider) savedBank(id, customer string) (bank, error) {
	b, err := readBankID(id)
	if err != nil {
		return bank{}, err
	}
	if err := p.stillSaved(id, customer); err != nil {
		return bank{}, err
	}
	return b, nil
}

// BankToken is the confirmation token BillCycle's development bank form makes
// for an account, for whatever pays the way the form does with no browser:
// the tests.
func BankToken(routing, account string) string { return prefixBankToken + routing + "_" + account }

// settleBank clears a bank payment or has it returned, as its bank would days
// later, and tells BillCycle with the event Stripe would send:
// payment_intent.succeeded, or payment_intent.payment_failed with the bank's
// reason. A payment the provider does not remember, made before the server
// restarted, is recorded again from what the caller passed, as one clearing
// from an account it never learnt the number of.
//
// It waits for the events to be delivered, as Simulate does.
func (p *Provider) settleBank(ctx context.Context, s Simulation) error {
	p.mu.Lock()
	in, ok := p.payments[s.PaymentID]
	if !ok {
		if s.PaymentID == "" || s.Amount == 0 {
			p.mu.Unlock()
			return apierr.NotFound("The provider doesn't remember that payment. Say how much it was for.")
		}
		in = &intent{
			id: s.PaymentID, status: provider.Processing, amount: s.Amount, currency: strings.ToLower(s.Currency),
			customer: s.Customer, bank: &bank{routing: testRouting},
		}
		p.payments[in.id] = in
	}
	if in.bank == nil || in.status != provider.Processing {
		p.mu.Unlock()
		return apierr.Conflict("That payment isn't a bank payment that is clearing.")
	}
	b := in.bank.behaviour()
	switch {
	case s.Kind == SimulateReturn, b == shortOfMoney:
		in.fail(codeInsufficientFunds, messageShortOfFund)
	case b == accountClosed:
		in.fail(codeAccountClosed, messageClosed)
	case b == noAccount:
		in.fail(codeNoAccount, messageNoAccount)
	case b == debitsRefused:
		in.fail(codeDebitsRefused, messageNotAllowed)
	default:
		p.succeed(in)
	}
	p.queueEvent(ctx, paymentEventType(in.status), p.now(), event{
		Payment: in.id, Customer: in.customer, Charge: in.charge,
	})
	if in.status == provider.Succeeded && b == clearsThenDisputed {
		p.dispute(ctx, p.charges[in.charge])
	}
	p.mu.Unlock()
	return p.Flush(ctx)
}
