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
	"github.com/billcycle/billcycle/services/payments/devpaypal"
)

// removeAtProvider is the one thing done to a saved method at its stand-in:
// taking it off, as somebody would in Stripe's dashboard, or as a PayPal
// payer would in their PayPal settings by taking the business off.
const removeAtProvider = "remove"

// postPaymentMethodEvents does to saved method :id at its stand-in what the
// provider's own pages would: takes it off its customer there. The stand-in
// tells BillCycle as its provider would, and the events waiting are tried
// before the answer, as at postPaymentEvents, so that Payment methods no
// longer lists it.
func (h *Handler) postPaymentMethodEvents(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req methodEventRequest
	if !response.Bind(c, &req) {
		return
	}
	if req.Kind != removeAtProvider {
		response.Fail(c, apierr.Validation("kind must be %q.", removeAtProvider))
		return
	}
	ctx := c.Request.Context()
	m, err := h.payments.SavedMethod(ctx, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	// A method is found only of this server's providers (SavedMethod), and
	// a server this is mounted on has the two stand-ins alone.
	if m.Provider == devpaypal.Name {
		err = h.paypal.RemoveMethod(ctx, m.ProviderMethod)
		if err == nil {
			err = h.paypal.Flush(ctx)
		}
	} else {
		err = h.bank.RemoveMethod(ctx, m.ProviderMethod)
		if err == nil {
			err = h.bank.Flush(ctx)
		}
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
