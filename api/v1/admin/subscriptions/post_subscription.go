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

// postSubscription saves a new subscription, for a customer on the lists and
// in their currency. It is scheduled until its first run, on the day it
// starts, which is today or later.
func (h *Handler) postSubscription(c *gin.Context) {
	var req subscriptionRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	one, err := h.subscriptions.Make(c.Request.Context(), p.Actor(), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newSubscriptionResponse(one, h.subscriptions.Today()))
}
