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

// patchPayPal connects PayPal, or changes its keys: they are tried with
// PayPal first, and saved only once it has taken them, with what it said of
// them (answer). Unlike Stripe's, the same keys saved again are tried again:
// what PayPal says of them changes in PayPal, as a webhook is added to the
// app or saving accounts is turned on for the business, and a save is how
// the page takes that in. Keys removed take what PayPal said with them.
func (h *Handler) patchPayPal(c *gin.Context) {
	var values map[string]json.RawMessage
	if !response.Bind(c, &values) {
		return
	}
	// What PayPal said is PayPal's to say, and never typed: it is emptied
	// here, and written from PayPal's answer below.
	answer(values, paypal.Connection{})
	p, _ := middlewares.Staff(c)
	edit := settingsvc.Edit{
		Section: settingsvc.SectionPayPal, Actor: p.Actor(), Values: values, Recent: h.staff.RequireRecent(p) == nil,
	}
	next, err := h.settings.Preview(edit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	// The keys are each changed only with the password typed lately, which
	// is asked for before PayPal is, as the save would refuse them anyway.
	keys, saved := next.PayPal, h.settings.Current().PayPal
	if (keys.ClientID != saved.ClientID || keys.Secret != saved.Secret) && !edit.Recent {
		response.Fail(c, apierr.RecentSignInRequired("For this, type your password again."))
		return
	}
	// The check has made sure the secret comes with the client ID.
	if keys.ClientID != "" {
		conn, err := h.connect.TryPayPal(c.Request.Context(), keys)
		if err != nil {
			response.Fail(c, err)
			return
		}
		answer(values, conn)
	}
	done, err := h.settings.Save(c.Request.Context(), edit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, savedResponse{Changed: orEmpty(done.Changed), Cleared: orEmpty(done.Cleared), Settings: h.afterSave(c)})
}

// answer writes what PayPal said of the keys into values, by the names of the
// settings it is kept in: which of PayPal's APIs they are for, the webhook it
// sends this server's events from, the business's account, and whether
// PayPal lets the business save accounts. A Connection's zero value, for keys
// PayPal has not been asked about, empties them.
func answer(values map[string]json.RawMessage, conn paypal.Connection) {
	for name, v := range map[string]any{
		"paypal_live":          conn.Account.Live,
		"paypal_webhook_id":    conn.WebhookID,
		"paypal_account_name":  conn.Account.Name,
		"paypal_account_email": conn.Account.Email,
		"paypal_vault":         conn.Account.Vault,
	} {
		values[name], _ = json.Marshal(v)
	}
}
