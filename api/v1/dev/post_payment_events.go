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
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// postPaymentEvents does to payment :number at the stand-in what Stripe's
// dashboard or the customer's bank would: refunds it, or disputes it, or,
// for a bank payment still clearing, clears it or returns it, as its bank
// would days later. The stand-in tells BillCycle as Stripe would, and the
// events waiting are tried before the answer, as the worker would a moment
// later, so that the payment's page shows what came of it; an event the
// worker took first may still be mid-try.
//
// The stand-in forgets its payments when the server stops, so it is told what
// BillCycle knows of this one, should it have to record it again: what is
// left of it, as what the payment was, for a dispute, and all of it for a
// bank payment, which nothing has been taken from yet. A refund of all of
// such a payment needs an amount, as the stand-in cannot know what all of it
// was.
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
	if p.Provider != devpay.Name || p.ProviderPayment == "" {
		response.Fail(c, apierr.Conflict("%s wasn't paid through the development provider.", p.Number))
		return
	}
	amount := req.Amount
	switch req.Kind {
	case devpay.SimulateDispute:
		amount = p.Gross() - found.Refunded()
	case devpay.SimulateClear, devpay.SimulateReturn:
		amount = p.Gross()
	}
	err = h.bank.Simulate(ctx, devpay.Simulation{
		Kind: req.Kind, PaymentID: p.ProviderPayment, Currency: p.Currency, Amount: amount,
	})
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
