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

// patchStripe connects Stripe, or changes its keys: they are tried with
// Stripe first, and saved only once it has taken them, with the account it
// says they belong to. Keys that are not all there are saved without a try,
// as there is nothing to try; Stripe is in force only with all three.
func (h *Handler) patchStripe(c *gin.Context) {
	var values map[string]json.RawMessage
	if !response.Bind(c, &values) {
		return
	}
	// The account is Stripe's to say, from the keys, and never typed.
	delete(values, "stripe_account")
	delete(values, "stripe_account_name")
	p, _ := middlewares.Staff(c)
	edit := settingsvc.Edit{
		Section: settingsvc.SectionStripe, Actor: p.Actor(), Values: values, Recent: h.staff.RequireRecent(p) == nil,
	}
	next, err := h.settings.Preview(edit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	keys, saved := next.Stripe, h.settings.Current().Stripe
	if keys == saved {
		response.OK(c, savedResponse{Changed: []string{}, Cleared: []string{}, Settings: h.afterSave(c)})
		return
	}
	// The keys are each changed only with the password typed lately, which
	// is asked for before Stripe is, as the save would refuse them anyway.
	if !edit.Recent {
		response.Fail(c, apierr.RecentSignInRequired("For this, type your password again."))
		return
	}
	var account stripeAccountResponse
	if keys.SecretKey != "" {
		conn, err := h.connect.Try(c.Request.Context(), keys)
		if err != nil {
			response.Fail(c, err)
			return
		}
		account = stripeAccountResponse{ID: conn.Account.ID, Name: conn.Account.Name}
	}
	values["stripe_account"], _ = json.Marshal(account.ID)
	values["stripe_account_name"], _ = json.Marshal(account.Name)
	done, err := h.settings.Save(c.Request.Context(), edit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, savedResponse{Changed: orEmpty(done.Changed), Cleared: orEmpty(done.Cleared), Settings: h.afterSave(c)})
}
