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

	"github.com/billcycle/billcycle/middlewares/response"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// getSubscription is the subscription with the ID, as its page shows it and
// the editor opens it: what it bills and how often, its next three runs, why
// its next run waits, if it does, the invoices it issued, and its history,
// the latest first.
func (h *Handler) getSubscription(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	one, err := h.subscriptions.Get(ctx, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	history, err := h.subscriptions.History(ctx, id, historyLimit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	issued, err := h.subscriptions.Issued(ctx, one.Subscription, issuedShown)
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.subscriptions.Today()
	response.OK(c, pageResponse{
		subscriptionResponse: newSubscriptionResponse(one, today),
		Waits:                subsvc.Waits(one),
		Invoices:             issuedOf(issued, today),
		ThisYear:             yearResponse{Count: issued.Count, Total: issued.Total},
		History:              historyOf(history),
	})
}
