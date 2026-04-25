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

package subscriptions

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getSubscriptions is the signed-in customer's subscriptions, those that
// bill first, each with the invoice its next run will make and what its
// invoices paid this year.
func (h *Handler) getSubscriptions(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	subs, err := h.subscriptions.Portal(c.Request.Context(), p.Customer)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := subscriptionsResponse{Subscriptions: make([]subscriptionResponse, 0, len(subs)), Today: h.subscriptions.Today()}
	for _, s := range subs {
		out.Subscriptions = append(out.Subscriptions, newSubscriptionResponse(s))
	}
	response.OK(c, out)
}
