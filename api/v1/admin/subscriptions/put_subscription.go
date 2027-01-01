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

// putSubscription saves the editor over a subscription. Saved as it was,
// nothing is written. Until it has made an invoice its customer and start can
// change too; after, they stay, and a change takes effect from its next run.
// An ended one is refused with 409: it is kept as it ended.
func (h *Handler) putSubscription(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req subscriptionRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	one, err := h.subscriptions.Change(c.Request.Context(), p.Actor(), id, req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSubscriptionResponse(one, h.subscriptions.Today()))
}
