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

package settings

import (
	"encoding/json"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/payments/paypal"
	settingsvc "github.com/billcycle/billcycle/services/settings"
)

// postPayPalChecks tries PayPal's keys without saving or using them: those
// the request sends, over those saved, which is Check with PayPal before a
// save and Check connection after one. PayPal says whose app they are, for
// which of its APIs, whether it lets the business save accounts, and what
// stands in the way of its payment events.
//
// Like Stripe's check, it does not ask for the password: a saved secret goes
// only to PayPal, which is where a save would send it.
func (h *Handler) postPayPalChecks(c *gin.Context) {
	var values map[string]json.RawMessage
	if !response.Bind(c, &values) {
		return
	}
	answer(values, paypal.Connection{})
	p, _ := middlewares.Staff(c)
	next, err := h.settings.Preview(settingsvc.Edit{Section: settingsvc.SectionPayPal, Actor: p.Actor(), Values: values})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if next.PayPal.Secret == "" {
		response.Fail(c, apierr.Validation("PayPal's secret is needed to check with PayPal.").
			WithDetails(map[string]any{"setting": "paypal_secret"}))
		return
	}
	conn, err := h.connect.TryPayPal(c.Request.Context(), next.PayPal)
	if err != nil {
		response.Fail(c, err)
		return
	}
	a := conn.Account
	response.OK(c, paypalCheckResponse{
		Account:   paypalAccountResponse{Name: a.Name, Email: a.Email, Live: a.Live, Vault: a.Vault},
		WebhookID: conn.WebhookID,
		Problems:  orEmpty(conn.Problems),
	})
}
