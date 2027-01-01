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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getPayPal is the order with :token, as the stand-in's approval page shows
// it, in place of PayPal's page, or the PayPal account being saved with it.
// One the stand-in never made, or has forgotten since the server started,
// is a 404.
func (h *Handler) getPayPal(c *gin.Context) {
	o, err := h.paypal.Order(c.Request.Context(), c.Param("token"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, paypalOrderResponse{
		Token: o.Token, Amount: o.Amount, Currency: o.Currency, Description: o.Description, Business: o.Business,
		Open: o.Open, Saving: o.Saving,
	})
}
