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
	settingsvc "github.com/billcycle/billcycle/services/settings"
)

// postStripeChecks tries Stripe's keys without saving or using them: those
// the request sends, over those saved, which is Check with Stripe before a
// save and Check connection after one. Stripe says whose account they are,
// and what stands in the way of its payment events; and, of the keys in
// force, of Apple Pay and Google Pay, so that what was put right since shows
// at once.
//
// Like Sending mail's test, it does not ask for the password: a saved key
// goes only to Stripe, which is where a save would send it.
func (h *Handler) postStripeChecks(c *gin.Context) {
	var values map[string]json.RawMessage
	if !response.Bind(c, &values) {
		return
	}
	delete(values, "stripe_account")
	delete(values, "stripe_account_name")
	p, _ := middlewares.Staff(c)
	next, err := h.settings.Preview(settingsvc.Edit{Section: settingsvc.SectionStripe, Actor: p.Actor(), Values: values})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if next.Stripe.SecretKey == "" {
		response.Fail(c, apierr.Validation("Stripe's secret key is needed to check with Stripe.").
			WithDetails(map[string]any{"setting": "stripe_secret_key"}))
		return
	}
	conn, err := h.connect.Try(c.Request.Context(), next.Stripe)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := stripeCheckResponse{
		Account:  stripeAccountResponse{ID: conn.Account.ID, Name: conn.Account.Name, Live: conn.Account.Live},
		Problems: orEmpty(conn.Problems),
	}
	if next.Stripe == h.settings.Current().Stripe {
		h.connect.CheckWallets(c.Request.Context())
		out.Wallets = newWallets(response.Locale(c), h.connect.Wallets())
	}
	response.OK(c, out)
}
