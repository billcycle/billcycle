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

package dev

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
)

// postPaymentEvents does to payment :number at its stand-in what the
// provider's own pages or the customer's bank would. Through Stripe's: it
// refunds it, or asks about it as an inquiry, or disputes it, escalating
// an inquiry, or has its dispute decided, won or lost, or a loss undone
// later, or, for a bank payment still clearing, clears it or returns it,
// as its bank would days later. Through PayPal's: it refunds it, as the
// business would in PayPal's pages, or disputes it, as the payer would
// there, or has PayPal decide its dispute, won or lost; PayPal does nothing
// else to a payment it took. The stand-in tells BillCycle as its provider
// would, and the events waiting are tried before the answer, as the worker
// would a moment later, so that the payment's page shows what came of it;
// an event the worker took first may still be mid-try.
//
// The stand-ins forget their payments when the server stops, so each is told
// what BillCycle knows of this one, should it have to record it again: what
// is left of it, as what the payment was, for an inquiry, a dispute and its
// being decided, and all of it for a loss undone and for a bank payment,
// which nothing has been taken from yet. A refund of all of such a payment
// through Stripe's needs an amount, as the stand-in cannot know what all of
// it was; PayPal's is told what is left.
func (h *Handler) postPaymentEvents(c *gin.Context) {
	var req simulationRequest
	if !response.Bind(c, &req) {
		return
	}
	ctx := c.Request.Context()
	found, err := h.payments.Get(ctx, c.Param("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	p := found.Payment
	switch {
	case p.Provider == devpaypal.Name && p.ProviderCharge != "":
		err = h.atPayPal(c, req, found)
	case p.Provider == devpay.Name && p.ProviderPayment != "":
		amount := req.Amount
		switch req.Kind {
		case devpay.SimulateInquiry, devpay.SimulateDispute, devpay.SimulateDisputeWon, devpay.SimulateDisputeLost:
			amount = p.Gross() - found.Refunded()
		case devpay.SimulateDisputeReversed, devpay.SimulateClear, devpay.SimulateReturn:
			amount = p.Gross()
		}
		err = h.bank.Simulate(ctx, devpay.Simulation{
			Kind: req.Kind, PaymentID: p.ProviderPayment, Currency: p.Currency, Amount: amount,
		})
	default:
		err = apierr.Conflict("%s wasn't paid through the development provider.", p.Number)
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	if _, err := h.payments.ApplyEvents(ctx); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}

// atPayPal does to a payment PayPal's stand-in took what req asks, as in
// PayPal's own pages: a refund of req's amount, or all that is left when it
// is 0, a dispute, or its dispute decided, for the business or for the
// payer, under Stripe's stand-in's names for the same.
func (h *Handler) atPayPal(c *gin.Context, req simulationRequest, found *payments.Found) error {
	p := found.Payment
	paid := devpaypal.Paid{
		Order: p.ProviderPayment, Capture: p.ProviderCharge, Currency: p.Currency, Left: p.Gross() - found.Refunded(),
	}
	switch req.Kind {
	case devpay.SimulateRefund:
		return h.paypal.RefundAtPayPal(c.Request.Context(), paid, req.Amount)
	case devpay.SimulateDispute:
		return h.paypal.Dispute(c.Request.Context(), paid)
	case devpay.SimulateDisputeWon, devpay.SimulateDisputeLost:
		return h.paypal.DecideDispute(c.Request.Context(), paid, req.Kind == devpay.SimulateDisputeWon)
	}
	return apierr.Validation("kind must be %q, %q, %q or %q for a payment made with PayPal.", devpay.SimulateRefund,
		devpay.SimulateDispute, devpay.SimulateDisputeWon, devpay.SimulateDisputeLost)
}
